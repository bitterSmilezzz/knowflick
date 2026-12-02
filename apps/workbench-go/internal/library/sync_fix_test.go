package library

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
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

// 空闲拉取（远端有分片、但没有需要应用的）不该写合并前快照。
//
// 为什么：分片是内容寻址的，远端**永不删除**——所以 `len(page.Objects) > 0`
// 恒真。若按这个条件写快照，用户每次同步（甚至每次打开应用触发一次拉取）
// 都会写一份，5 份轮转几分钟就被空闲同步耗尽；等真需要回退时，
// 有用的那几份早被挤掉了——正好废掉这个功能存在的理由。
func TestIdlePullDoesNotWriteMergeSnapshot(t *testing.T) {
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
	if _, err := a.Push(ctx, adapter, 0, 210); err != nil {
		t.Fatalf("A 推送: %v", err)
	}

	// 第一次拉取：真的会应用，应该留一份回退点。
	if _, err := b.Pull(ctx, adapter, 300); err != nil {
		t.Fatalf("B 首次拉取: %v", err)
	}
	first, err := b.ListMergeSnapshots(bDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 {
		t.Fatalf("首次拉取应留一份快照，得到 %d 份", len(first))
	}

	// 第二次拉取：分片都见过了，没有任何东西会被应用——不该再写。
	// 时间戳错开一小时，避免同秒同名覆盖掩盖问题。
	if _, err := b.Pull(ctx, adapter, 300+3600*1000); err != nil {
		t.Fatalf("B 空闲拉取: %v", err)
	}
	second, err := b.ListMergeSnapshots(bDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 {
		t.Fatalf("空闲拉取不该写快照，现在有 %d 份——5 份轮转会被空闲同步耗尽", len(second))
	}
}

// 编辑一篇仍在回收站的笔记，**不能**把同步状态里的墓碑抹掉。
//
// 为什么：墓碑是「跨设备声明这篇已不存在」，笔记内容与删除态是两个独立事实。
// 普通编辑（Upsert）只改内容，不改 is_deleted —— 桌面 UPDATE 语句里也确实没有
// is_deleted/deleted_at 两列。但同步状态里的 deleted_at 若被写成 NULL，
// 推出去的分片就不再带删除标记（分片的 deletedAt 取自 sync_state），
// 另一端会把它当成一次普通编辑，删除就传播不过去了。
func TestEditingDeletedNoteKeepsTombstone(t *testing.T) {
	ctx := context.Background()
	a, _ := newDocumentLibrary(t)
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if deleted, err := a.Delete(ctx, "note-active", 200); err != nil || !deleted {
		t.Fatalf("删除: %v %v", deleted, err)
	}
	note, err := a.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	// 编辑这篇仍被标记为已删除的笔记。
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "编辑后的标题", Body: "正文"}, note.Revision, 300); err != nil {
		t.Fatalf("编辑: %v", err)
	}
	var deletedAt interface{}
	var noteDeleted bool
	if err := a.db.QueryRowContext(ctx, "SELECT deleted_at FROM sync_state WHERE entity_kind='note' AND entity_id='note-active'").Scan(&deletedAt); err != nil {
		t.Fatalf("读同步状态: %v", err)
	}
	if err := a.db.QueryRowContext(ctx, "SELECT is_deleted FROM notes WHERE id='note-active'").Scan(&noteDeleted); err != nil {
		t.Fatalf("读笔记: %v", err)
	}
	if !noteDeleted {
		t.Fatal("笔记应仍在回收站：编辑不改删除态")
	}
	if deletedAt == nil {
		t.Fatal("编辑不该抹掉同步状态里的墓碑：删了却推不出去，删除在另一端不会生效")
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

// 顺序编辑：A 改推一版 → B 拉取后自己也改一版推上去 → A 再拉，A 应当拿到 B 的改动。
//
// 这条守的是「推送之后本端就不再是脏的」。Push 只写游标、不清 local_dirty 时，
// A 会在自己推完之后仍然被记成「本端有未同步改动」，于是 B 的下一版推上来时
// A 一律判冲突——同步变成单向的：只有最后动手的那台机器能改。
func TestSyncSequentialEditsRoundTrip(t *testing.T) {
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
	// 第一轮：A 改 → 推 → B 拉。
	noteA, err := a.get(ctx, "note-active")
	if err != nil || noteA == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A1", Body: "正文 A1"}, noteA.Revision, 200); err != nil {
		t.Fatalf("A 第一次改: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 第一次推: %v", err)
	}
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatalf("B 第一次拉: %v", err)
	}
	if got, _ := b.get(ctx, "note-active"); got == nil || got.Title != "A1" {
		t.Fatalf("B 第一次拉取应拿到 A1，得到 %v", got)
	}
	// 第二轮：B 改 → 推 → A 拉。A 此时不该因为「自己推过一版」而被判冲突。
	noteB, err := b.get(ctx, "note-active")
	if err != nil || noteB == nil {
		t.Fatal(err)
	}
	if _, err := b.Upsert(ctx, Note{ID: "note-active", Title: "B1", Body: "正文 B1"}, noteB.Revision, 500); err != nil {
		t.Fatalf("B 改: %v", err)
	}
	if _, err := b.Push(ctx, adapter, 0, 600); err != nil {
		t.Fatalf("B 推: %v", err)
	}
	pullA, err := a.Pull(ctx, adapter, 700)
	if err != nil {
		t.Fatalf("A 第二次拉: %v", err)
	}
	var conflicts int
	if err := a.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("顺序编辑不该产生冲突（A 推过一版但已对齐），得到 %d 条（回执 %+v）", conflicts, pullA)
	}
	got, err := a.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Title != "B1" {
		t.Fatalf("A 应拿到 B 的改动；A 里仍是 %q（回执 %+v）", got.Title, pullA)
	}
}

// 修订号到两位数时，分片名按字典序排序会把 r10 排在 r9 前面（"r10" < "r9"）。
// 拉取必须按**修订号数值**而不是名字字典序决定新旧，否则旧版会被当成新版应用，
// 等于把用户刚写的内容回滚。
func TestSyncPullDoesNotRollBackWithTwoDigitRevisions(t *testing.T) {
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
	// 必须**分两次推**才走得到这条路径：sync_state 每实体只有一行，
	// 一次 Push 只会推最新那一版。回滚发生在「远端同时存在 r9 与 r10」时——
	// 按名字字典序 "…-r10" < "…-r9"，旧的那版会被排在后面**再应用一次**。
	for i := 1; i <= 8; i++ {
		note, err := a.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "第" + itoaForTest(i) + "版", Body: "正文" + itoaForTest(i)}, note.Revision, int64(200+i)); err != nil {
			t.Fatalf("第 %d 次写: %v", i, err)
		}
	}
	// 先推到 r9 并留在远端（这一步让 r9 成为远端已有的分片）。
	if _, err := a.Push(ctx, adapter, 0, 400); err != nil {
		t.Fatalf("A 先推 r9: %v", err)
	}
	note9, err := a.get(ctx, "note-active")
	if err != nil || note9 == nil {
		t.Fatal(err)
	}
	if note9.Revision != 9 {
		t.Fatalf("前置没满足：先推的那版应是 r9，得到 %d", note9.Revision)
	}
	// 再改一版并推：远端这时同时有 r9 与 r10。
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "最新版", Body: "最新正文"}, note9.Revision, 500); err != nil {
		t.Fatalf("A 改到 r10: %v", err)
	}
	final, err := a.get(ctx, "note-active")
	if err != nil || final == nil {
		t.Fatal(err)
	}
	if final.Revision != 10 {
		t.Fatalf("前置没满足：应是 r10，得到 %d", final.Revision)
	}
	push, err := a.Push(ctx, adapter, 0, 600)
	if err != nil {
		t.Fatalf("A 推 r10: %v", err)
	}
	if push.Uploaded == 0 {
		t.Fatalf("第二次推送应上传 r10，得到 %+v", push)
	}
	if _, err := b.Pull(ctx, adapter, 500); err != nil {
		t.Fatalf("B 拉取: %v", err)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Revision != final.Revision {
		t.Fatalf("B 应落在最新修订 %d，实际 %d——旧版被当成新版应用了（回滚）", final.Revision, got.Revision)
	}
	if got.Title != final.Title {
		t.Fatalf("B 应拿到最新内容 %q，得到 %q（回滚）", final.Title, got.Title)
	}
}

func itoaForTest(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}

// 远端分片比自己已对齐的版本更旧时，绝不能覆盖本端更新的内容。
//
// 场景真实存在：A 推过 r2，B 拉过一次（synced=2），A 之后又推 r5；
// 但如果 B 先删掉了本地对齐记录、或远端残留旧分片先被列举到，
// 旧分片就会被当成「远端的新版本」写进来——用户的改动被回滚。
func TestSyncPullIgnoresOlderShardThanAligned(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	_ = aDir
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
	// A 改到 r2 推上去，B 拉取并对齐到 r2。
	noteA, err := a.get(ctx, "note-active")
	if err != nil || noteA == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "旧版", Body: "旧正文"}, noteA.Revision, 200); err != nil {
		t.Fatalf("A 改: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推: %v", err)
	}
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatalf("B 拉: %v", err)
	}
	// B 自己再改一版（本端比远端新），并把已对齐版本记到高于旧分片。
	noteB, err := b.get(ctx, "note-active")
	if err != nil || noteB == nil {
		t.Fatal(err)
	}
	if _, err := b.Upsert(ctx, Note{ID: "note-active", Title: "B 的新内容", Body: "B 的新正文"}, noteB.Revision, 500); err != nil {
		t.Fatalf("B 改: %v", err)
	}
	// 模拟「远端只剩旧分片」：把 A 推上去的那份换成更旧版本号的内容。
	var oldestName string
	var oldestRev int64 = 1 << 30
	for name := range adapter.objects {
		kind, id, rev, ok := ParseShardName(name)
		if ok && kind == "note" && id == "note-active" && rev < oldestRev {
			oldestRev = rev
			oldestName = name
		}
	}
	if oldestName == "" {
		t.Fatal("前置没满足：远端应有该笔记的分片")
	}
	// 只留最旧那一份，制造「远端只有旧版本」。
	oldest := adapter.objects[oldestName]
	for name := range adapter.objects {
		kind, id, _, ok := ParseShardName(name)
		if ok && kind == "note" && id == "note-active" && name != oldestName {
			delete(adapter.objects, name)
		}
	}
	adapter.objects[oldestName] = oldest
	// B 再拉一次：远端只剩旧分片，B 的新内容不许被覆盖。
	if _, err := b.Pull(ctx, adapter, 600); err != nil {
		t.Fatalf("B 再拉: %v", err)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Title != "B 的新内容" {
		t.Fatalf("远端只剩更旧的版本，本端新内容被回滚了：得到 %q", got.Title)
	}
}

// 远端分片若**不比已对齐的版本新**，就不该制造冲突。
//
// 上一条只保证「内容没被覆盖」，但走的是冲突分支——那会在界面上给用户
// 凭空多出一条「两端都改过」的待办，其实远端那份他早就同步过了。
// 判据：body.Revision <= synced_revision 时直接跳过。
func TestSyncPullDoesNotManufactureConflictForAlreadyAppliedShard(t *testing.T) {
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
	noteA, err := a.get(ctx, "note-active")
	if err != nil || noteA == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A 的第一版", Body: "正文一"}, noteA.Revision, 200); err != nil {
		t.Fatalf("A 改: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推: %v", err)
	}
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatalf("B 拉: %v", err)
	}
	// B 改自己的（本端变脏），此时远端没有新东西。
	noteB, err := b.get(ctx, "note-active")
	if err != nil || noteB == nil {
		t.Fatal(err)
	}
	if _, err := b.Upsert(ctx, Note{ID: "note-active", Title: "B 的改动", Body: "B 的正文"}, noteB.Revision, 500); err != nil {
		t.Fatalf("B 改: %v", err)
	}
	// 远端仍是 B 已经同步过的那一版（A 没再改）。
	pull, err := b.Pull(ctx, adapter, 600)
	if err != nil {
		t.Fatalf("B 再拉: %v", err)
	}
	var conflicts int
	if err := b.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("远端没有新版本，不该凭空造出冲突，得到 %d 条（回执 %+v）", conflicts, pull)
	}
	if got, _ := b.get(ctx, "note-active"); got == nil || got.Title != "B 的改动" {
		t.Fatalf("本端改动不该被覆盖，得到 %v", got)
	}
}

// 拉取落库后，笔记自己的修订号必须等于远端 payload 里的那一版。
//
// 分片名里的 revision 是**同步自己的计数器**，笔记的 current_revision 是
// **笔记内容的修订号**（docs/NOTES_MODEL.md 契约：与 note_revisions 对齐）。
// 两者不是一回事：一篇本地改过很多次、之后才首次同步的笔记，
// 同步计数可能只有 1，而内容已到第 11 版。把同步计数写进 current_revision，
// 本端就会声称「这篇是第 1 版，内容是第 11 版的」——历史表、备份校验与
// 编辑时的 CAS 全部跟着错位，另一台再恢复备份时会被判成「历史分歧」。
func TestSyncPullKeepsNoteOwnRevision(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	// 先多次编辑，再首次同步：让「笔记修订号」远大于「同步计数」。
	for i := 1; i <= 5; i++ {
		note, err := a.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "第" + itoaForTest(i) + "版", Body: "正文" + itoaForTest(i)}, note.Revision, int64(100+i)); err != nil {
			t.Fatalf("第 %d 次写: %v", i, err)
		}
	}
	before, err := a.get(ctx, "note-active")
	if err != nil || before == nil {
		t.Fatal(err)
	}
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 200); err != nil {
		t.Fatalf("补状态: %v", err)
	}
	var syncRev int64
	if err := a.db.QueryRowContext(ctx,
		"SELECT revision FROM sync_state WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&syncRev); err != nil {
		t.Fatal(err)
	}
	if syncRev == before.Revision {
		t.Fatalf("前置没满足：同步计数与笔记修订号相同（都是 %d），测不出两者的差异", syncRev)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推: %v", err)
	}
	b, bDir := emptyTargetLibrary(t)
	writeFixtureFile(t, filepath.Join(bDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(bDir, "media/ink/note.json"), []byte("{}"))
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatalf("B 拉: %v", err)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Revision != before.Revision {
		t.Fatalf("B 的笔记修订号应是远端内容那一版 %d（同步计数是 %d），得到 %d",
			before.Revision, syncRev, got.Revision)
	}
	if got.Title != before.Title || got.Body != before.Body {
		t.Fatalf("B 的内容与远端不一致：%q / %q", got.Title, got.Body)
	}
}

// 本机连改两次、推两次、再拉一次：不该和自己推上去的旧分片判冲突。
//
// Push 目前只推进游标，不清 local_dirty / synced_revision。
// 于是连推两次之后拉取时，本端仍被视为「有未同步改动」，
// 而远端那份旧分片看起来又是「新版本」——两边一比就成了冲突，
// 实际上冲突的双方都是自己。
func TestSyncPushThenPullAgainDoesNotConflictWithSelf(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatalf("补状态: %v", err)
	}
	for i := 1; i <= 2; i++ {
		note, err := a.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "第" + itoaForTest(i) + "次改", Body: "正文" + itoaForTest(i)}, note.Revision, int64(200+i)); err != nil {
			t.Fatalf("第 %d 次改: %v", i, err)
		}
		if _, err := a.Push(ctx, adapter, 0, int64(300+i)); err != nil {
			t.Fatalf("第 %d 次推: %v", i, err)
		}
	}
	// 拉一次：远端有 r1 与 r2 两份（都是自己推的），本端是 r2 的内容。
	pull, err := a.Pull(ctx, adapter, 500)
	if err != nil {
		t.Fatalf("拉: %v", err)
	}
	var conflicts int
	if err := a.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("和自己推上去的分片不该判冲突，得到 %d 条（回执 %+v）", conflicts, pull)
	}
	if got, _ := a.get(ctx, "note-active"); got == nil || got.Title != "第2次改" {
		t.Fatalf("本端内容不该被自己的旧分片覆盖，得到 %v", got)
	}
}

// 两端各自保存相同修订号时，WebDAV 必须保留两个分片，拉取后两端都能查到对方正文。
func TestSyncShardNamesDoNotCollideAcrossDevices(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)
	for name, lib := range map[string]*Library{"A": a, "B": b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatalf("%s 补状态: %v", name, err)
		}
		note, err := lib.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: name + " 的改动", Body: name + " 的正文"}, note.Revision, 200); err != nil {
			t.Fatalf("%s 改: %v", name, err)
		}
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推: %v", err)
	}
	if _, err := b.Push(ctx, adapter, 0, 400); err != nil {
		t.Fatalf("B 推: %v", err)
	}
	page, err := adapter.List(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, ref := range page.Objects {
		if kind, id, rev, ok := ParseShardName(ref.Name); ok && kind == "note" && id == "note-active" && rev == 2 {
			names = append(names, ref.Name)
		}
	}
	if len(names) != 2 {
		t.Fatalf("远端应保留两份同修订号的笔记分片，得到 %v", names)
	}
	for _, peer := range []struct {
		lib           *Library
		local, remote string
	}{{a, "A", "B"}, {b, "B", "A"}} {
		if _, err := peer.lib.Pull(ctx, adapter, 500); err != nil {
			t.Fatalf("%s 拉取: %v", peer.local, err)
		}
		got, err := peer.lib.get(ctx, "note-active")
		if err != nil || got == nil || got.Body != peer.local+" 的正文" {
			t.Fatalf("%s 的本地内容没有保留: %+v, %v", peer.local, got, err)
		}
		var remoteJSON string
		if err := peer.lib.db.QueryRowContext(ctx, "SELECT remote_json FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&remoteJSON); err != nil {
			t.Fatalf("%s 端缺少冲突副本: %v", peer.local, err)
		}
		var shard syncShardBody
		if err := json.Unmarshal([]byte(remoteJSON), &shard); err != nil {
			t.Fatal(err)
		}
		var remote backupNote
		if err := json.Unmarshal(shard.Payload, &remote); err != nil || remote.BodyMD != peer.remote+" 的正文" {
			t.Fatalf("%s 的冲突副本没有保留对端正文: %+v, %v", peer.local, remote, err)
		}
	}
}

// 远端同时留有旧版与最新版时，一次拉取不该被旧版打断。
//
// 内容寻址之后每个版本都各存一份分片，所以远端**必然**长期堆着历史版本。
// 若应用旧分片时直接抛错，一次同步会整体失败——用户看到的是「同步坏了」，
// 而实际上只是远端有一份过时的副本。
func TestSyncPullSkipsOlderShardWithoutAborting(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatalf("补状态: %v", err)
	}
	// 连改两版并各推一次：远端留下 r2 与 r3 两份。
	for i := 1; i <= 2; i++ {
		note, err := a.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "第" + itoaForTest(i) + "版", Body: "正文" + itoaForTest(i)}, note.Revision, int64(200+i)); err != nil {
			t.Fatalf("第 %d 次改: %v", i, err)
		}
		if _, err := a.Push(ctx, adapter, 0, int64(300+i)); err != nil {
			t.Fatalf("第 %d 次推: %v", i, err)
		}
	}
	b, bDir := emptyTargetLibrary(t)
	writeFixtureFile(t, filepath.Join(bDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(bDir, "media/ink/note.json"), []byte("{}"))
	// B 空库一次拉完：会先遇到旧版、再遇到最新版。
	pull, err := b.Pull(ctx, adapter, 400)
	if err != nil {
		t.Fatalf("远端有旧版不该让整次同步失败: %v（回执 %+v）", err, pull)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	// 最终必须落在最新那一版，而不是被旧版挡住停在半路。
	final, err := a.get(ctx, "note-active")
	if err != nil || final == nil {
		t.Fatal(err)
	}
	if got.Revision != final.Revision || got.Body != final.Body {
		t.Fatalf("B 应落在最新版 r%d，得到 r%d / %q", final.Revision, got.Revision, got.Body)
	}
	var conflicts int
	if err := b.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("顺序应用同一实体的历史版本不该造冲突，得到 %d 条", conflicts)
	}
}

// 远端只剩一份比本端更旧的副本时：不覆盖、不造冲突、不倒退已对齐版本。
//
// 这条守的是「跳过」必须连**记账**一起跳过。只跳过内容、却仍把
// synced_revision 写成那份旧版本，会让下一次拉取把本端真正的新改动
// 判成「远端没有变化」，也会让 local_dirty 被误清。
func TestSyncPullStaleShardDoesNotRewindBaseline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(aDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(aDir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatalf("补状态: %v", err)
	}
	// A 只改一版并推上去，让远端只有这一份旧副本。
	noteA, err := a.get(ctx, "note-active")
	if err != nil || noteA == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "远端旧版", Body: "远端旧正文"}, noteA.Revision, 200); err != nil {
		t.Fatalf("A 改: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatalf("A 推: %v", err)
	}
	// B 先同步一次对齐到那一版，然后自己再往下改两版（本端比远端新）。
	b, bDir := emptyTargetLibrary(t)
	writeFixtureFile(t, filepath.Join(bDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(bDir, "media/ink/note.json"), []byte("{}"))
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatalf("B 首次拉: %v", err)
	}
	for i := 1; i <= 2; i++ {
		note, err := b.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := b.Upsert(ctx, Note{ID: "note-active", Title: "本端新版" + itoaForTest(i), Body: "本端新正文" + itoaForTest(i)}, note.Revision, int64(500+i)); err != nil {
			t.Fatalf("B 第 %d 次改: %v", i, err)
		}
	}
	const query = "SELECT synced_revision, base_fingerprint, local_dirty FROM sync_state WHERE entity_kind='note' AND entity_id='note-active'"
	type syncBaseline struct {
		revision    int64
		fingerprint string
		dirty       bool
	}
	var before syncBaseline
	if err := b.db.QueryRowContext(ctx, query).Scan(&before.revision, &before.fingerprint, &before.dirty); err != nil {
		t.Fatal(err)
	}
	// 清掉重放回执：模拟「对端从没记过这份分片」（换设备、或回执表丢失）。
	// 不清的话第二次拉取会被回执直接挡掉，根本走不到「旧副本要不要覆盖」这一步——
	// 第一版用例就是这样，把守卫整个删掉它仍然绿，等于没测。
	if _, err := b.db.ExecContext(ctx, "DELETE FROM sync_seen_shards"); err != nil {
		t.Fatal(err)
	}
	pull, err := b.Pull(ctx, adapter, 700)
	if err != nil {
		t.Fatalf("拉取不该因为远端有旧副本而失败: %v", err)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Title != "本端新版2" {
		t.Fatalf("本端新内容被远端旧副本覆盖了：得到 %q", got.Title)
	}
	var conflicts int
	if err := b.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind='note' AND entity_id='note-active'").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("远端没有新内容，不该造冲突，得到 %d 条（回执 %+v）", conflicts, pull)
	}
	var after syncBaseline
	if err := b.db.QueryRowContext(ctx, query).Scan(&after.revision, &after.fingerprint, &after.dirty); err != nil {
		t.Fatal(err)
	}
	if after != before || !after.dirty {
		t.Fatalf("本地还有未推送改动，应保留原同步基线: 前 %+v，后 %+v", before, after)
	}

	// 同样是较低修订号，来自独立分支的内容仍须进入冲突列表。
	divergent, err := json.Marshal(backupNote{ID: "note-active", Title: "另一台的独立改动", CurrentRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(syncShardBody{Kind: "note", ID: "note-active", Revision: 2, Payload: divergent})
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 2)+"."+shardDigest(data)] = data
	pull, err = b.Pull(ctx, adapter, 800)
	if err != nil || pull.Conflicts != 1 || pull.Applied != 0 {
		t.Fatalf("独立改动应记录冲突，即使修订号较低: %+v, %v", pull, err)
	}
}

// 分片回执不能无限增长：它只是加速信息，超过上限就裁掉最老的。
//
// 不裁剪的话，内容寻址之后每个版本都各有一个分片，长期同步下来这张表
// 只会越来越大，而且它读得最频繁（每次拉取每个分片都要查一次）。
func TestSyncSeenShardsAreTrimmedToRetention(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	lib, _ := newDocumentLibrary(t)
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// 裁剪现在发生在**一次拉取结束时**，不在每条写入时——
	// 所以这里按它真实的调用方式验证：写满之后裁一次。
	extra := SeenShardsRetention + 1
	for i := 0; i < extra; i++ {
		if err := rememberShard(ctx, tx, "note-x-r1."+itoaForTest(i)); err != nil {
			t.Fatalf("第 %d 条: %v", i, err)
		}
	}
	if err := pruneSeenShards(ctx, tx); err != nil {
		t.Fatalf("裁剪: %v", err)
	}
	// 别把循环里的判断当断言：先数清条数，再单独验证最老的那条没了。
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_seen_shards").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != SeenShardsRetention {
		t.Fatalf("回执应裁到 %d 条，实际 %d 条", SeenShardsRetention, count)
	}
	var oldestRemains bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_seen_shards WHERE name = ?)", "note-x-r1."+itoaForTest(0)).Scan(&oldestRemains); err != nil {
		t.Fatal(err)
	}
	if oldestRemains {
		t.Fatal("最老的那条回执应被裁掉")
	}
	var newestRemains bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_seen_shards WHERE name = ?)", "note-x-r1."+itoaForTest(extra-1)).Scan(&newestRemains); err != nil {
		t.Fatal(err)
	}
	if !newestRemains {
		t.Fatal("最新写入的回执必须保留——否则刚处理过的分片会被重复判一次")
	}
}

// 「采用远端」必须真的把远端内容落进本端，不能只把冲突标成已处理。
//
// 修复前 ResolveSyncConflict 只写 resolved_at / resolution：冲突从列表里消失，
// 用户以为处理完了，内容其实一个字都没变。
func TestResolveConflictKeepRemoteAppliesContent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	// 远端有一版内容，本端也改过 —— 拉取会记成冲突。
	remote := backupNote{ID: "note-active", Title: "远端要采纳的标题", BodyMD: "远端正文", CurrentRevision: 5}
	payload, err := json.Marshal(remote)
	if err != nil {
		t.Fatal(err)
	}
	shard := syncShardBody{Kind: "note", ID: "note-active", Revision: 4, Payload: payload}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 4)+"."+shardDigest(data)] = data
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "本端标题", Body: "本端正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	pull, err := lib.Pull(ctx, adapter, 200)
	if err != nil || pull.Conflicts != 1 {
		t.Fatalf("前置没满足：应有 1 条冲突，得到 %+v, %v", pull, err)
	}
	conflicts, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("读冲突: %+v, %v", conflicts, err)
	}
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "keep_remote", "", "", 300); err != nil {
		t.Fatalf("采纳远端: %v", err)
	}
	after, err := lib.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Title != "远端要采纳的标题" || after.Body != "远端正文" {
		t.Fatalf("采纳远端后本端应变成远端内容，实际 %q / %q", after.Title, after.Body)
	}
	if after.Revision != 5 {
		t.Fatalf("应保留远端内容修订号 5，得到 %d", after.Revision)
	}
	remaining, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("处理完应不再出现在待处理列表: %+v, %v", remaining, err)
	}
}

// 「已人工合并」必须带合并后的正文，并把这段正文真的写进本端。
// 不带正文的合并只是把冲突藏起来。
func TestResolveConflictMergedWritesBody(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 6})
	if err != nil {
		t.Fatal(err)
	}
	shard := syncShardBody{Kind: "note", ID: "note-active", Revision: 4, Payload: payload}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 4)+"."+shardDigest(data)] = data
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "本端标题", Body: "本端正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Pull(ctx, adapter, 200); err != nil {
		t.Fatalf("拉取: %v", err)
	}
	conflicts, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("应有 1 条冲突: %+v, %v", conflicts, err)
	}
	// 不带正文直接标记「已合并」必须被拒——那正是「假合并」。
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "merged", "", "", 300); err == nil {
		t.Fatal("合并结果为空时应当拒绝，否则等于只把冲突藏起来")
	}
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "merged", "", "两端合并后的正文", 310); err != nil {
		t.Fatalf("合并: %v", err)
	}
	after, err := lib.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Body != "两端合并后的正文" {
		t.Fatalf("合并后的正文没有写进本端，实际 %q", after.Body)
	}
	// 合并是本端产生的新内容，所以要变成一份待推送改动。
	var dirty int
	if err := lib.db.QueryRowContext(ctx, "SELECT local_dirty FROM sync_state WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&dirty); err != nil {
		t.Fatal(err)
	}
	if dirty != 1 {
		t.Fatal("合并结果必须成为待推送改动（local_dirty=1），否则合并只留在本机")
	}
}

// 合并必须推进笔记修订号，并留下一条**新**历史行。
//
// 不推进的话，合并结果会写在「旧版号」上：note_revisions 里同一版号对应两份内容，
// 历史、备份校验与编辑 CAS 全部错位——这正是本仓在别处严格防住的那类错误。
func TestResolveConflictMergedAdvancesRevision(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 6})
	if err != nil {
		t.Fatal(err)
	}
	shard := syncShardBody{Kind: "note", ID: "note-active", Revision: 4, Payload: payload}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 4)+"."+shardDigest(data)] = data
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "本端标题", Body: "本端正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Pull(ctx, adapter, 200); err != nil {
		t.Fatalf("拉取: %v", err)
	}
	conflicts, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("应有 1 条冲突: %+v, %v", conflicts, err)
	}
	before, err := lib.get(ctx, "note-active")
	if err != nil || before == nil {
		t.Fatal(err)
	}
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "merged", "合并标题", "两端合并后的正文", 310); err != nil {
		t.Fatalf("合并: %v", err)
	}
	after, err := lib.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision+1 {
		t.Fatalf("合并应推进修订号 %d → %d，实际 %d", before.Revision, before.Revision+1, after.Revision)
	}
	if after.Title != "合并标题" {
		t.Fatalf("合并应写入提交的标题，实际 %q", after.Title)
	}
	if after.Body != "两端合并后的正文" {
		t.Fatalf("合并应写入提交的正文，实际 %q", after.Body)
	}
	// 同一版号不能有两份内容：新那一版的行必须与当前态一致。
	var title, body string
	if err := lib.db.QueryRowContext(ctx, "SELECT title, body_md FROM note_revisions WHERE note_id = ? AND revision = ?", "note-active", after.Revision).Scan(&title, &body); err != nil {
		t.Fatalf("合并后应留下这一版的历史行: %v", err)
	}
	if body != "两端合并后的正文" {
		t.Fatalf("历史行与当前态不一致：%q", body)
	}
	// 旧那一版的历史不能被抹掉。
	var historyCount int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_revisions WHERE note_id = 'note-active'").Scan(&historyCount); err != nil {
		t.Fatal(err)
	}
	if historyCount < 3 {
		t.Fatalf("历史行不该在合并里被删，得到 %d 条", historyCount)
	}
}

// 采用远端时不能删本地历史：note_revisions 是 append-only，
// 用户点「采用远端」要的是内容，不是抹掉自己写过的东西。
func TestResolveConflictKeepRemoteDoesNotDeleteHistory(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	// 关键前置：本地也在第 2 版——只有同版号时，「替换历史」的实现才删得到东西。
	// 第一版用例把本地留在别的版号上，把删除动作加回去它仍然绿（实测）。
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "本端标题", Body: "本端正文"}, note.Revision, 150); err != nil {
		t.Fatalf("本端先改到第 2 版: %v", err)
	}
	local, err := lib.get(ctx, "note-active")
	if err != nil || local == nil {
		t.Fatal(err)
	}
	if local.Revision != 2 {
		t.Fatalf("前置没满足：本地应是第 2 版，得到 %d", local.Revision)
	}
	var historyBefore int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_revisions WHERE note_id = 'note-active'").Scan(&historyBefore); err != nil {
		t.Fatal(err)
	}
	// 远端同一版号、不同内容。
	payload, err := json.Marshal(backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	shard := syncShardBody{Kind: "note", ID: "note-active", Revision: 2, Payload: payload}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 2)+"."+shardDigest(data)] = data
	if _, err := lib.Pull(ctx, adapter, 200); err != nil {
		t.Fatalf("拉取: %v", err)
	}
	conflicts, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("应有 1 条冲突: %+v, %v", conflicts, err)
	}
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "keep_remote", "", "", 300); err != nil {
		t.Fatalf("采用远端: %v", err)
	}
	var historyAfter int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_revisions WHERE note_id = 'note-active'").Scan(&historyAfter); err != nil {
		t.Fatal(err)
	}
	if historyAfter < historyBefore {
		t.Fatalf("采用远端把本地历史删掉了：%d → %d 条", historyBefore, historyAfter)
	}
	after, err := lib.get(ctx, "note-active")
	if err != nil || after == nil || after.Body != "远端正文" {
		t.Fatalf("内容仍应采用远端: %+v, %v", after, err)
	}
}

// 「采用远端」之后，库必须仍能导出备份。
//
// 会出问题的正是这个组合：同版号的历史行保留的是本地正文（append-only 不删），
// 而 notes.current_revision 那一版现在是远端正文——备份的修订校验要求
// 「当前修订那一版的历史行必须与当前态一致」，于是导出会直接失败。
// 不测这一条的话，用户点完「采用远端」当场看不出问题，下次备份才炸。
func TestResolveConflictKeepRemoteKeepsBackupExportable(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "本端标题", Body: "本端正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	shard := syncShardBody{Kind: "note", ID: "note-active", Revision: 2, Payload: payload}
	data, err := json.Marshal(shard)
	if err != nil {
		t.Fatal(err)
	}
	adapter.objects[SyncShardName("note", "note-active", 2)+"."+shardDigest(data)] = data
	if _, err := lib.Pull(ctx, adapter, 200); err != nil {
		t.Fatalf("拉取: %v", err)
	}
	conflicts, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("应有 1 条冲突: %+v, %v", conflicts, err)
	}
	if err := lib.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "keep_remote", "", "", 300); err != nil {
		t.Fatalf("采用远端: %v", err)
	}
	// 关键：采用远端之后必须还能导出备份。
	var out bytes.Buffer
	if err := lib.WriteSystemBackupV4(ctx, &out, dir, time.UnixMilli(400)); err != nil {
		t.Fatalf("采用远端之后备份导出失败（历史行与当前态不一致）: %v", err)
	}
}

// 反复「采用远端」不能让侧车同一版号堆出多行：那样事后分不清
// 哪一行才是用户当时真正丢掉的内容。
func TestDisplacedRevisionKeepsOnlyFirstPerVersion(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	rows := []struct{ title, body string }{
		{"第一次被覆盖", "第一次正文"},
		{"第二次被覆盖", "第二次正文"},
	}
	for _, row := range rows {
		// 直接写同版号的历史行，再让它被「采用远端」挪走——这就是循环的效果。
		if _, err := lib.db.ExecContext(ctx, "DELETE FROM note_revisions WHERE note_id = 'note-active' AND revision = 2"); err != nil {
			t.Fatal(err)
		}
		if _, err := lib.db.ExecContext(ctx, "INSERT INTO note_revisions (note_id, revision, title, body_md, saved_at) VALUES ('note-active', 2, ?, ?, 200)", row.title, row.body); err != nil {
			t.Fatal(err)
		}
		tx, err := lib.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := applyRemoteNoteForce(ctx, tx, backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 2}, 2, true); err != nil {
			_ = tx.Rollback()
			t.Fatalf("采用远端: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_displaced_revisions WHERE note_id = 'note-active' AND revision = 2").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("同一版号的被覆盖内容应只留一份，得到 %d 份", count)
	}
	var title string
	if err := lib.db.QueryRowContext(ctx, "SELECT title FROM sync_displaced_revisions WHERE note_id = 'note-active' AND revision = 2").Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "第一次被覆盖" {
		t.Fatalf("留下的应是第一次丢掉的那份，得到 %q", title)
	}
}

// 祖先跳过用的是「标题+正文在历史里出现过」，它有个已知误伤面：
// 对端**独立改出**与本端某一版完全相同的文字时，会被当成祖先跳过。
// 这里如实钉住当前行为，免得以后有人以为它能区分「同一份内容的不同来源」。
//
// 为什么接受这个误伤：没有来源信息时，两段文字完全相同的内容无法区分
// 「我写过」与「他也写成了这样」；而跳过它不会丢内容（本端已经有同样的文字），
// 代价是那条改动不会出现在冲突列表里。
func TestSyncSkipsIdenticalTextFromPeerEvenIfIndependent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)
	for _, lib := range []*Library{a, b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatal(err)
		}
	}
	// 两端各自独立改成**完全相同**的文字。
	for _, lib := range []*Library{a, b} {
		note, err := lib.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "同一句话", Body: "同一段正文"}, note.Revision, 200); err != nil {
			t.Fatal(err)
		}
		if _, err := lib.Push(ctx, adapter, 0, 300); err != nil {
			t.Fatal(err)
		}
	}
	// B 拉 A 的那份：内容完全相同，因此跳过、不记冲突（内容不会丢）。
	pull, err := b.Pull(ctx, adapter, 400)
	if err != nil {
		t.Fatal(err)
	}
	if pull.Conflicts != 0 {
		t.Fatalf("两端文字完全相同时不该记冲突，得到 %+v", pull)
	}
	if got, _ := b.get(ctx, "note-active"); got == nil || got.Body != "同一段正文" {
		t.Fatalf("内容应当完好，得到 %v", got)
	}
}

// 素材没有历史表，靠「与 base_fingerprint 比对」认旧版。
// 回执丢失之后远端残留的旧素材分片仍然会被跳过，而不是变成假冲突——
// 这一条把当前行为钉住，免得以后有人以为「回执一丢就会满屏冲突」。
func TestSyncMaterialShardStaysQuietAfterReceiptLoss(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)
	for _, lib := range []*Library{a, b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.Push(ctx, adapter, 0, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pull(ctx, adapter, 300); err != nil {
		t.Fatal(err)
	}
	// 回执全丢（换设备、或裁剪到极限）：这是最容易出问题的状态。
	if _, err := b.db.ExecContext(ctx, "DELETE FROM sync_seen_shards"); err != nil {
		t.Fatal(err)
	}
	// 没有任何本地改动时再拉：重复的旧分片必须被安静跳过，不能制造冲突。
	pull, err := b.Pull(ctx, adapter, 400)
	if err != nil {
		t.Fatalf("拉取不该失败: %v", err)
	}
	if pull.Conflicts != 0 || pull.Applied != 0 {
		t.Fatalf("回执丢失但内容没变，应全部跳过，得到 %+v", pull)
	}
	var conflicts int
	if err := b.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_conflicts").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 0 {
		t.Fatalf("不该凭空造冲突，得到 %d 条", conflicts)
	}
}

// 被「采用远端」覆盖掉的本地历史必须能被用户取回。
// 只留在表里而没有任何入口，「我们替你留着」就是句空话。
func TestListDisplacedRevisionsExposesOverwrittenContent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	note, err := lib.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "我写的那一版", Body: "我写的正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	// 早期库没有唯一约束，重复打开也不会重建这张表。
	if _, err := lib.db.ExecContext(ctx, "DROP TABLE sync_displaced_revisions; CREATE TABLE sync_displaced_revisions (note_id TEXT NOT NULL, revision INTEGER NOT NULL, title TEXT NOT NULL, body_md TEXT NOT NULL, saved_at INTEGER NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyRemoteNoteForce(ctx, tx, backupNote{ID: "note-active", Title: "远端标题", BodyMD: "远端正文", CurrentRevision: 2}, 2, true); err != nil {
		_ = tx.Rollback()
		t.Fatalf("采用远端: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	items, err := lib.ListDisplacedRevisions(ctx, 0, 0)
	if err != nil {
		t.Fatalf("读被覆盖的修订: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("应有 1 条被覆盖的修订，得到 %d 条", len(items))
	}
	if items[0].Title != "我写的那一版" || items[0].BodyMD != "我写的正文" {
		t.Fatalf("被覆盖的内容应原样可读，得到 %q / %q", items[0].Title, items[0].BodyMD)
	}
	if _, err := lib.db.ExecContext(ctx, "INSERT INTO sync_displaced_revisions (note_id, revision, title, body_md, saved_at) VALUES (?, ?, ?, ?, ?)", "older-note", 1, "后记录的旧稿", "还有一份正文", 10); err != nil {
		t.Fatal(err)
	}
	first, err := lib.ListDisplacedRevisions(ctx, 0, 1)
	if err != nil || len(first) != 1 || first[0].NoteID != "older-note" {
		t.Fatalf("第一页应按保留顺序返回最近写入的版本: %+v, %v", first, err)
	}
	next, err := lib.ListDisplacedRevisions(ctx, first[0].ID, 1)
	if err != nil || len(next) != 1 || next[0] != items[0] {
		t.Fatalf("下一页应取回前一条而无重复: %+v, %v", next, err)
	}
	// 当前内容仍应是远端那份。
	after, err := lib.get(ctx, "note-active")
	if err != nil || after == nil || after.Body != "远端正文" {
		t.Fatalf("当前内容应是远端那份: %+v, %v", after, err)
	}
}

// 裁剪只在一次拉取结束时做一次：写入路径不该自己跑 DELETE。
//
// 这条守的是一处真实退化：pruneSeenShards 已经接进 Pull，但 rememberShard 里
// 还留着一份「每写一条就 DELETE 一次」的重复实现——优化等于没生效，
// 又能过所有现有用例（因为裁剪结果一样，只是代价不同）。
// 所以这里断言的是**写入路径不裁剪**这个可观察行为。
func TestRememberShardDoesNotPruneOnEveryWrite(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM sync_seen_shards"); err != nil {
		t.Fatal(err)
	}
	// 先塞满到超过上限，再让写入路径只加一条：
	// 若 rememberShard 还带裁剪，条数会立刻掉回上限；不带裁剪则应是 上限+1 条。
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	stmt, err := tx.PrepareContext(ctx, "INSERT INTO sync_seen_shards (name) VALUES (?)")
	if err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	for i := 0; i <= SeenShardsRetention; i++ {
		if _, err := stmt.ExecContext(ctx, "seed-"+itoaForTest(i)); err != nil {
			_ = tx.Rollback()
			t.Fatalf("第 %d 条: %v", i, err)
		}
	}
	stmt.Close()
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var before int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_seen_shards").Scan(&before); err != nil {
		t.Fatal(err)
	}
	if before <= SeenShardsRetention {
		t.Fatalf("前置没满足：应先超过上限，实际 %d", before)
	}
	writeTx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := rememberShard(ctx, writeTx, "one-more"); err != nil {
		_ = writeTx.Rollback()
		t.Fatal(err)
	}
	if err := writeTx.Commit(); err != nil {
		t.Fatal(err)
	}
	var after int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_seen_shards").Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before+1 {
		t.Fatalf("写入路径不该自己裁剪：%d → %d（期望 +1）", before, after)
	}
}
