package library

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// 惰性建：老库打开后 sync_state 为空，读到某实体才补该行。
// 这一条是 P3 规格 §1.1 点名的验收项——预先铺满全库会让打开大库变慢，
// 而同步状态对绝大多数实体其实用不上。
func TestSyncStateBackfillIsLazy(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_state").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("新库的同步状态应为空，得到 %d 行（惰性建失效）", count)
	}
	if _, err := lib.TouchSyncState(ctx, "note", "note-active", 100); err != nil {
		t.Fatalf("推进同步状态: %v", err)
	}
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_state").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("推进一个实体后应只有 1 行，得到 %d 行（惰性建失效）", count)
	}
	var kind, id string
	if err := lib.db.QueryRowContext(ctx, "SELECT entity_kind, entity_id FROM sync_state").Scan(&kind, &id); err != nil {
		t.Fatal(err)
	}
	if kind != "note" || id != "note-active" {
		t.Fatalf("补的行应是刚推动的那个实体，得到 %s/%s", kind, id)
	}
}

// 同一实体连写两次，版本必须 1→2，而不是停在 1。
// 版本是同步的唯一依据：停住就等于「改过的实体永远不会被推出去」。
func TestSyncRevisionIncrementsOnWrite(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	first, err := lib.TouchSyncState(ctx, "note", "note-active", 100)
	if err != nil || first != 1 {
		t.Fatalf("首次推进应是 rev 1，得到 %d, %v", first, err)
	}
	second, err := lib.TouchSyncState(ctx, "note", "note-active", 200)
	if err != nil || second != 2 {
		t.Fatalf("第二次推进应是 rev 2，得到 %d, %v", second, err)
	}
}

// 墓碑：删除后 deleted_at 有值；清墓碑后归空但**版本继续推进**——
// 否则另一端看到「同版本但墓碑没了」无法判断该不该跟着恢复。
func TestSyncTombstoneAndClear(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	if _, err := lib.TouchSyncState(ctx, "note", "note-active", 100); err != nil {
		t.Fatal(err)
	}
	rev, err := lib.MarkSyncDeleted(ctx, "note", "note-active", 200)
	if err != nil || rev != 2 {
		t.Fatalf("标记墓碑应推进到 rev 2，得到 %d, %v", rev, err)
	}
	var deleted interface{}
	if err := lib.db.QueryRowContext(ctx, "SELECT deleted_at FROM sync_state WHERE entity_id = 'note-active'").Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if deleted == nil {
		t.Fatal("墓碑应有 deleted_at")
	}
	rev, err = lib.ClearSyncDeleted(ctx, "note", "note-active", 300)
	if err != nil || rev != 3 {
		t.Fatalf("撤销墓碑必须继续推进版本（rev 3），得到 %d, %v", rev, err)
	}
	if err := lib.db.QueryRowContext(ctx, "SELECT deleted_at FROM sync_state WHERE entity_id = 'note-active'").Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if deleted != nil {
		t.Fatalf("撤销后墓碑应为空，得到 %v", deleted)
	}
}

// 增量：ChangesSince 只返回版本更大的实体。
func TestChangesSinceReturnsOnlyNewer(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	// 两个数字分工不同，这条用例同时钉住两件事：
	//   revision 是**每实体各自**的版本（判断冲突用）；
	//   local_seq 是**全局单调序号**（判断「自上次以来变了什么」用）。
	for i, id := range []string{"a", "b", "c"} {
		if _, err := lib.TouchSyncState(ctx, "note", id, int64(100+i)); err != nil {
			t.Fatal(err)
		}
	}
	// 三个新实体的 revision 都是 1（各自计数），但 local_seq 分别是 1、2、3。
	all, err := lib.ChangesSince(ctx, 0)
	if err != nil {
		t.Fatalf("读取全部变更: %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("应返回三个实体，得到 %+v", all)
	}
	for _, item := range all {
		if item.Revision != 1 {
			t.Fatalf("新实体的 revision 应各自是 1（不是全局自增），得到 %s=%d", item.EntityID, item.Revision)
		}
	}
	// 从序号 2 之后取增量：只应剩 c（seq 3）。
	items, err := lib.ChangesSince(ctx, 2)
	if err != nil {
		t.Fatalf("读取变更: %v", err)
	}
	if len(items) != 1 || items[0].EntityID != "c" {
		t.Fatalf("游标 2 之后应只有 c，得到 %+v", items)
	}
}

// 设备身份：首次取用时生成并登记；同一库再取是同一个 id。
// 「同一个库拷到另一台机器仍是同一身份」是设计目标——否则每次拷库都变成新设备。
func TestSyncDeviceIDIsStablePerLibrary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	if err := BuildFixtureLibrary(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	first, err := OpenForWrite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	id1, err := first.CurrentDeviceID(context.Background())
	if err != nil || !strings.HasPrefix(id1, "device-") {
		t.Fatalf("设备 id 应以 device- 开头，得到 %q, %v", id1, err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	// 重新打开同一个库：身份必须一致（存在 meta 里，不是进程内随机）。
	second, err := OpenForWrite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	id2, err := second.CurrentDeviceID(context.Background())
	if err != nil || id2 != id1 {
		t.Fatalf("同一个库的设备身份必须稳定，得到 %q vs %q, %v", id1, id2, err)
	}
}

// 撤销设备：撤销后推拉都被拒；不能撤销本机；撤销不存在的设备要报错而不是静默成功。
func TestRevokeSyncDeviceRules(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	self, err := lib.CurrentDeviceID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := "device-other0000000000"
	if _, err := lib.db.ExecContext(ctx, "INSERT INTO sync_devices (id, name, last_seen_at) VALUES (?, ?, 50)", other, "另一台"); err != nil {
		t.Fatal(err)
	}
	if err := lib.RevokeSyncDevice(ctx, self, 100); err == nil || !strings.Contains(err.Error(), "本机") {
		t.Fatalf("不能撤销本机设备，得到 %v", err)
	}
	if err := lib.RevokeSyncDevice(ctx, "device-not-exist", 100); err == nil || !strings.Contains(err.Error(), "找不到") {
		t.Fatalf("撤销不存在的设备应报错，得到 %v", err)
	}
	if err := lib.RevokeSyncDevice(ctx, other, 100); err != nil {
		t.Fatalf("撤销另一台设备: %v", err)
	}
	if err := lib.AssertSyncDeviceAllowed(ctx, other); err != ErrDeviceRevoked {
		t.Fatalf("撤销后应被拒（ErrDeviceRevoked），得到 %v", err)
	}
	// 幂等：重复撤销不报错。
	if err := lib.RevokeSyncDevice(ctx, other, 200); err != nil {
		t.Fatalf("重复撤销应幂等成功，得到 %v", err)
	}
}

// 冲突副本：记录后**本端数据不被覆盖**，且能查到未解决的冲突。
// 这是同步与备份最大的差别——备份冲突是「保本库值」，同步必须让人看见再决定。
func TestSyncConflictKeepsLocalData(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	localBefore := "本端内容"
	if _, err := lib.db.ExecContext(ctx, "UPDATE notes SET title = ? WHERE id = 'note-active'", localBefore); err != nil {
		t.Fatal(err)
	}
	item := SyncConflict{
		ID: "c1", EntityKind: "note", EntityID: "note-active",
		LocalJSON:  `{"title":"本端内容"}`,
		RemoteJSON: `{"title":"远端内容"}`,
		LocalRev:   1, RemoteRev: 2, DetectedAt: 100,
	}
	if err := lib.RecordSyncConflict(ctx, item); err != nil {
		t.Fatalf("记录冲突: %v", err)
	}
	// 关键断言：本端数据原封不动。
	var title string
	if err := lib.db.QueryRowContext(ctx, "SELECT title FROM notes WHERE id = 'note-active'").Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != localBefore {
		t.Fatalf("记录冲突不该改动本端数据，得到 %q", title)
	}
	open, err := lib.ListSyncConflicts(ctx)
	if err != nil || len(open) != 1 || open[0].ID != "c1" {
		t.Fatalf("应有一条未解决冲突，得到 %+v, %v", open, err)
	}
	if err := lib.ResolveSyncConflict(ctx, "c1", "keep_local", 200); err != nil {
		t.Fatalf("处理冲突: %v", err)
	}
	open, err = lib.ListSyncConflicts(ctx)
	if err != nil || len(open) != 0 {
		t.Fatalf("处理后不该再出现在未解决列表，得到 %+v, %v", open, err)
	}
	// 非法处理方式必须被拒：写别的值说明调用方没想清楚。
	if err := lib.ResolveSyncConflict(ctx, "c1", "whatever", 300); err == nil || !strings.Contains(err.Error(), "无效") {
		t.Fatalf("非法处理方式应被拒，得到 %v", err)
	}
}

// 版本推进必须**经过真实写入路径**，不能只测 helper。
//
// 这条是刻意的：只测 TouchSyncState 等于测了个没人调用的函数，
// 真实路径（Upsert）没接线时它照样绿——本仓把这种形态叫伪证据。
func TestNoteUpsertAdvancesSyncRevision(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	// 夹具里已有 note-active；先读它的真实修订号再写，避免撞 CAS。
	existing, err := lib.get(ctx, "note-active")
	if err != nil || existing == nil {
		t.Fatalf("读夹具笔记: %v", err)
	}
	outcome, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "改过的标题", Body: "正文"}, existing.Revision, 1000)
	if err != nil {
		t.Fatalf("写笔记: %v", err)
	}
	if outcome.Revision != existing.Revision+1 {
		t.Fatalf("内容改动应让笔记修订 +1，得到 %d（原 %d）", outcome.Revision, existing.Revision)
	}
	var revision int64
	if err := lib.db.QueryRowContext(ctx,
		"SELECT revision FROM sync_state WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&revision); err != nil {
		t.Fatalf("Upsert 必须在同一事务里建同步状态，查不到说明没接线: %v", err)
	}
	if revision != 1 {
		t.Fatalf("首次接线应是 rev 1，得到 %d", revision)
	}
	// 再写一次：同步版本推进到 2。
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "再改", Body: "正文"}, outcome.Revision, 2000); err != nil {
		t.Fatalf("再写笔记: %v", err)
	}
	if err := lib.db.QueryRowContext(ctx,
		"SELECT revision FROM sync_state WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if revision != 2 {
		t.Fatalf("第二次写入后同步版本应是 2，得到 %d", revision)
	}
}

// 没有同步表的老库：内容写入照常成功，不因为同步表缺失而失败。
// 同步是附加能力，不能变成写入的前置条件——这是全量测试里
// TestRestoreNoteCreatesUpdatesSkips 真实红过之后补的用例。
func TestNoteWriteWorksWithoutSyncTables(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	for _, stmt := range []string{
		"DROP TABLE sync_state",
		"DROP TABLE sync_conflicts",
	} {
		if _, err := lib.db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("准备无同步表的库: %v", err)
		}
	}
	existing, err := lib.get(ctx, "note-active")
	if err != nil || existing == nil {
		t.Fatalf("读夹具笔记: %v", err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "无同步表时也要能写", Body: "正文"}, existing.Revision, 1000); err != nil {
		t.Fatalf("没有同步表时写入不该失败: %v", err)
	}
	var title string
	if err := lib.db.QueryRowContext(ctx, "SELECT title FROM notes WHERE id = 'note-active'").Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "无同步表时也要能写" {
		t.Fatalf("内容应已写入，得到 %q", title)
	}
}

// 并发首调必须拿到同一个设备 id。
// 两个 goroutine 同时首次调用时，各自会生成一个 id；如果直接「谁写谁赢」，
// 先返回的调用方拿到的是自己那份、库里存的却是后写的，同一个库就有了两个本机身份，
// 同步状态会认不出自己的历史。
func TestSyncDeviceIDIsStableUnderConcurrency(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	const n = 8
	ids := make([]string, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ids[idx], errs[idx] = lib.CurrentDeviceID(context.Background())
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("第 %d 次取设备身份失败: %v", i, err)
		}
	}
	first := ids[0]
	for i, id := range ids {
		if id != first {
			t.Fatalf("并发首调必须拿到同一个设备 id，第 %d 次得到 %q，第一次是 %q", i, id, first)
		}
	}
}

// 只读库没有设备身份，且要报清原因——不能静默返回空串让调用方以为同步可用。
func TestReadOnlyLibraryHasNoDeviceIdentity(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(context.Background(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if _, err := reader.CurrentDeviceID(context.Background()); err == nil || !strings.Contains(err.Error(), "只读") {
		t.Fatalf("只读库取设备身份应报中文原因，得到 %v", err)
	}
}
