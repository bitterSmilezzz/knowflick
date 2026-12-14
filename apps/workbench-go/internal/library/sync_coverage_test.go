package library

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"knowflick.local/workbench-go/internal/materials"
)

// 非内容字段的改动也必须推进同步版本。
//
// 2026-12-14（独立审查 H1）：Upsert 只在 title/body 变化时才推进 sync_state，
// touchSyncStateTx 深藏在 afterContentChange 里。于是「只取消收藏 / 只置顶 /
// 只归档 / 只换笔记本」时 UPDATE 已提交、local_seq 不动——界面显示同步成功，
// 另一台机器永远收不到，且该实体此后若无内容变更就永远不会被推出去。
func TestNoteMetadataChangeAdvancesSyncRevision(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	n, err := lib.get(ctx, "note-active")
	if err != nil || n == nil {
		t.Fatalf("读夹具笔记: %v", err)
	}
	before := syncRevisionOf(t, lib, "note", "note-active")

	// 只改收藏，正文与标题都不动。
	n.Favorite = !n.Favorite
	if _, err := lib.Upsert(ctx, *n, n.Revision, 1000); err != nil {
		t.Fatalf("写笔记: %v", err)
	}
	after := syncRevisionOf(t, lib, "note", "note-active")

	if after <= before {
		t.Fatalf("只改收藏也必须推进同步版本（之前 %d、之后 %d）——"+
			"否则另一端永远收不到这次改动", before, after)
	}
}

// 改标签也必须推进同步版本。
func TestSetNoteTagsAdvancesSyncRevision(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	before := syncRevisionOf(t, lib, "note", "note-active")
	if _, err := lib.SetNoteTags(ctx, "note-active", []string{"周会"}, 1000); err != nil {
		t.Fatalf("写标签: %v", err)
	}
	after := syncRevisionOf(t, lib, "note", "note-active")
	if after <= before {
		t.Fatalf("改标签也必须推进同步版本（之前 %d、之后 %d）", before, after)
	}
}

// 素材的编辑与删除都必须进同步状态；删除要留墓碑。
func TestMaterialWritesAdvanceSyncRevision(t *testing.T) {
	lib, _ := newWritable(t)
	ctx := context.Background()
	id, err := lib.UpsertMaterial(ctx, materials.Material{
		ID: "mat-sync", Title: "素材", RawText: "正文", InboxStatus: "inbox", MetadataJSON: "{}",
	})
	if err != nil {
		t.Fatalf("写素材: %v", err)
	}
	created := syncRevisionOf(t, lib, "material", id)

	// 再写一次：同步版本要前进。
	if _, err := lib.UpsertMaterial(ctx, materials.Material{
		ID: id, Title: "素材改过", RawText: "正文", InboxStatus: "inbox", MetadataJSON: "{}",
	}); err != nil {
		t.Fatalf("再写素材: %v", err)
	}
	updated := syncRevisionOf(t, lib, "material", id)
	if updated <= created {
		t.Fatalf("素材编辑必须推进同步版本（之前 %d、之后 %d）", created, updated)
	}

	// 删除：必须留墓碑，否则另一端收不到。
	if _, err := lib.DeleteMaterial(ctx, id, 2000); err != nil {
		t.Fatalf("删素材: %v", err)
	}
	var deletedAt *int64
	if err := lib.db.QueryRowContext(ctx,
		"SELECT deleted_at FROM sync_state WHERE entity_kind='material' AND entity_id=?", id).Scan(&deletedAt); err != nil {
		t.Fatalf("删素材后应有 sync_state 行: %v", err)
	}
	if deletedAt == nil {
		t.Fatal("删素材必须留墓碑，否则另一端永远收不到「被删了」，删除会在两台机器之间还魂")
	}
}

// syncRevisionOf 读某实体当前的同步版本。
//
// **查询出错必须让测试失败，不能静默返回 0**（2026-12-14 自查）：调用方的断言是
// `after <= before`，如果两侧都因查询错误返回 0，0 <= 0 成立、测试会报
// 「必须推进（之前 0、之后 0）」——看上去像「没推进」，实际是查询本身坏了。
// 那会把排查引向错误的方向。
//
// 只有「没有行」才返回 0（调用方据此判断「还没有同步状态」是合法语义）。
func syncRevisionOf(t *testing.T, lib *Library, kind, id string) int64 {
	t.Helper()
	var rev int64
	err := lib.db.QueryRowContext(context.Background(),
		"SELECT revision FROM sync_state WHERE entity_kind=? AND entity_id=?", kind, id).Scan(&rev)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0
		}
		t.Fatalf("读 sync_state 失败（不是「没有行」而是查询出错，别当成「没推进」）: %v", err)
	}
	return rev
}

// UpdateMaterialStatus 只改 inbox/processed/dismissed，也是用户可见的同步改动（2026-12-15 审查）。
func TestMaterialStatusChangeAdvancesSyncRevision(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	before := syncRevisionOf(t, lib, "material", "material-active")
	if before == 0 {
		// 夹具素材可能还没登记 sync_state：先补一次，测「状态变更推进」而不是「从无到有」。
		if _, err := lib.BackfillSyncState(ctx, 500); err != nil {
			t.Fatal(err)
		}
		before = syncRevisionOf(t, lib, "material", "material-active")
	}
	if err := lib.UpdateMaterialStatus(ctx, "material-active", "processed", 1000); err != nil {
		t.Fatalf("改收件箱状态: %v", err)
	}
	after := syncRevisionOf(t, lib, "material", "material-active")
	if after <= before {
		t.Fatalf("只改收件箱状态也必须推进同步版本（之前 %d、之后 %d）——否则另一端永远收不到「已处理」", before, after)
	}
}

// Backfill 对已删除实体必须写墓碑，不能把回收站里的内容补成「未删」同步态。
func TestBackfillDeletedNoteRegistersTombstone(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM sync_state WHERE entity_kind='note' AND entity_id='note-deleted'"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.BackfillSyncState(ctx, 2000); err != nil {
		t.Fatal(err)
	}
	var deletedAt *int64
	if err := lib.db.QueryRowContext(ctx,
		"SELECT deleted_at FROM sync_state WHERE entity_kind='note' AND entity_id='note-deleted'").Scan(&deletedAt); err != nil {
		t.Fatalf("回收站笔记应补出 sync_state 行: %v", err)
	}
	if deletedAt == nil {
		t.Fatal("Backfill 已删笔记必须带墓碑，否则首次同步推不出删除，另一端会一直留着这篇笔记")
	}
}

func TestBackfillDeletedMaterialRegistersTombstone(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM sync_state WHERE entity_kind='material' AND entity_id='material-deleted'"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.BackfillSyncState(ctx, 2100); err != nil {
		t.Fatal(err)
	}
	var deletedAt *int64
	if err := lib.db.QueryRowContext(ctx,
		"SELECT deleted_at FROM sync_state WHERE entity_kind='material' AND entity_id='material-deleted'").Scan(&deletedAt); err != nil {
		t.Fatalf("回收站素材应补出 sync_state 行: %v", err)
	}
	if deletedAt == nil {
		t.Fatal("Backfill 已删素材必须带墓碑，否则首次同步把删除当成正常内容推出去——删除还魂")
	}
}
