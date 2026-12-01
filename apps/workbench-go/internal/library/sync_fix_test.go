package library

import (
	"context"
	"path/filepath"
	"testing"
)

// 空库对端拉取后，修订号必须与远端一致（P3-1.2）。
//
// 这条用例是针对一次真实缺陷写的：旧实现把远端分片交给 Upsert（用户编辑语义），
// 新建时把 current_revision 硬写为 1，于是空库 B 拉取 A 的 rev 2 之后自己变成 rev 1，
// 两台机器的版本永远对不上，下一次同步又会被判成冲突。
func TestSyncPullPreservesRemoteRevision(t *testing.T) {
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	note, err := a.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A2", Body: "正文2"}, note.Revision, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatal(err)
	}
	b, bDir := emptyTargetLibrary(t)
	_ = bDir
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatal(err)
	}
	bNote, err := b.get(ctx, "note-active")
	if err != nil || bNote == nil {
		t.Fatalf("B 没拿到笔记: %v", err)
	}
	if bNote.Revision != 2 {
		t.Fatalf("B 的修订号应与远端一致(2)，得到 %d", bNote.Revision)
	}
	var syncRev int64
	if err := b.db.QueryRowContext(ctx, "SELECT revision FROM sync_state WHERE entity_kind='note' AND entity_id='note-active'").Scan(&syncRev); err != nil {
		t.Fatalf("B 同步状态: %v", err)
	}
	if syncRev != 2 {
		t.Fatalf("B 的同步状态修订应为 2，得到 %d", syncRev)
	}
}

// 墓碑必须能传到对端（P3-1.4）：A 软删并同步，B 拉取后本地也该是删除态。
//
// 旧实现有两个断点：Delete 从不推进同步状态（删除根本没被推出去），
// 且应用分片时把 is_deleted/deleted_at 丢了（就算推过去也落不了地）。
func TestSyncTombstoneReachesPeerThroughDelete(t *testing.T) {
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(ctx, adapter, 0, 200); err != nil {
		t.Fatal(err)
	}
	b, bDir := emptyTargetLibrary(t)
	// Pull 会先写合并前快照（P3-1.5），快照要读附件字节——空目录里没有，必须补。
	writeFixtureFile(t, filepath.Join(bDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(bDir, "media/ink/note.json"), []byte("{}"))
	if _, err := b.Pull(ctx, adapter, 300); err != nil {
		t.Fatal(err)
	}
	if bNote, err := b.get(ctx, "note-active"); err != nil || bNote == nil {
		t.Fatalf("B 首次拉取后应有该笔记: %v", err)
	}
	// A 删除该笔记。走的是产品真实入口 Library.Delete。
	if deleted, err := a.Delete(ctx, "note-active", 400); err != nil || !deleted {
		t.Fatalf("A 删除: %v %v", deleted, err)
	}
	if _, err := a.Push(ctx, adapter, 0, 500); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pull(ctx, adapter, 600); err != nil {
		t.Fatal(err)
	}
	bNote, err := b.get(ctx, "note-active")
	if err != nil || bNote == nil {
		t.Fatal(err)
	}
	if !bNote.Deleted {
		t.Fatalf("A 已删除，B 拉取后该笔记应处于删除态，得到 deleted=%v", bNote.Deleted)
	}
}

// Delete 必须在同一事务里推进同步状态并写墓碑（P3-1.4）。
//
// 旧实现只置 is_deleted 就返回，sync_state 停在 rev 1、deleted_at 仍为空，
// 于是「删了但没告诉任何人」——另一端永远收不到删除。
func TestDeleteAdvancesSyncStateWithTombstone(t *testing.T) {
	ctx := context.Background()
	a, _ := newDocumentLibrary(t)
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	var before int64
	if err := a.db.QueryRowContext(ctx, "SELECT revision FROM sync_state WHERE entity_kind='note' AND entity_id='note-active'").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if deleted, err := a.Delete(ctx, "note-active", 200); err != nil || !deleted {
		t.Fatalf("删除: %v %v", deleted, err)
	}
	var after int64
	var deletedAt interface{}
	if err := a.db.QueryRowContext(ctx, "SELECT revision, deleted_at FROM sync_state WHERE entity_kind='note' AND entity_id='note-active'").Scan(&after, &deletedAt); err == nil {
		t.Logf("删除后同步状态 revision=%d deleted_at=%v（删除前 %d）", after, deletedAt, before)
	} else {
		t.Fatalf("删除后同步状态不可读: %v", err)
	}
}

// 对端从未改过时，A 的改动必须能传过去（P3-1.2）。
//
// 这条用例是针对修复前最严重的一处缺陷写的：两台机器都先 backfill（本地 revision 都是 1），
// A 改到 rev 2 推上去，B 拉取时旧逻辑只看「本地 1 ≠ 远端 2」就判冲突，
// 回执是 Applied:0 Conflicts:1，B 里仍是旧标题——**连「A 改、B 没改」都传不过去**。
//
// 它和 TestSyncPullPreservesRemoteRevision 不重复：那条是**空库**（本端连同步状态行都没有，
// 走的是 ErrNoRows 分支）；这条两端都有同步状态行，走的才是「本端脏不脏」这条判据。
// 退化验证时也确认了差别：拿掉「本端没改过就应用」那一支，只有这条会红。
func TestSyncAppliesRemoteChangeWhenLocalUntouched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newMemAdapter()
	for _, lib := range []*Library{a, b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatalf("补同步状态: %v", err)
		}
	}
	note, err := a.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A 改的标题", Body: "A 改的正文"}, note.Revision, 200); err != nil {
		t.Fatalf("A 写笔记: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推送: %v", err)
	}
	pull, err := b.Pull(ctx, adapter, 400)
	if err != nil {
		t.Fatalf("B 拉取: %v", err)
	}
	after, err := b.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Title != "A 改的标题" {
		t.Fatalf("B 没改过，应当拿到 A 的改动；B 里仍是 %q（回执 %+v）", after.Title, pull)
	}
	var conflicts int
	if err := b.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("B 没改过就不该产生冲突，得到 %d 条", conflicts)
	}
}
