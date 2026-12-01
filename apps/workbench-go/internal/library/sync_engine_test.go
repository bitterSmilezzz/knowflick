package library

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/syncback"
)

// memAdapter 是进程内的同步后端，用来把引擎的上传/下载跑成真闭环。
// 不 mock 引擎，只 mock 传输——这与 syncback 那边「mock 服务端不 mock 适配器」同一思路。
type memAdapter struct {
	objects  map[string][]byte
	failNext error
}

func newMemAdapter() *memAdapter { return &memAdapter{objects: map[string][]byte{}} }

func (m *memAdapter) List(ctx context.Context, cursor string) (syncback.Page, error) {
	if m.failNext != nil {
		err := m.failNext
		m.failNext = nil
		return syncback.Page{}, err
	}
	page := syncback.Page{}
	for name, data := range m.objects {
		page.Objects = append(page.Objects, syncback.ObjectRef{Name: name, Size: int64(len(data))})
	}
	// 按名字排序是适配器契约之外、引擎依赖的稳定前提：
	// 同一实体的多个版本要先旧后新地应用。
	sort.Slice(page.Objects, func(i, j int) bool { return page.Objects[i].Name < page.Objects[j].Name })
	return page, nil
}

func (m *memAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	data, ok := m.objects[ref.Name]
	if !ok {
		return nil, syncback.ErrNotFound
	}
	return data, nil
}

func (m *memAdapter) Upload(ctx context.Context, ref syncback.ObjectRef, data []byte) error {
	m.objects[ref.Name] = data
	return nil
}

func (m *memAdapter) Delete(ctx context.Context, ref syncback.ObjectRef) error {
	delete(m.objects, ref.Name)
	return nil
}

// 分片名解析：合法名能反解，杂项文件不报错也不被当作实体。
func TestParseShardName(t *testing.T) {
	t.Parallel()
	kind, id, rev, ok := ParseShardName("note-abc123-r7")
	if !ok || kind != "note" || id != "abc123" || rev != 7 {
		t.Fatalf("解析结果不对: %s %s %d %v", kind, id, rev, ok)
	}
	for _, name := range []string{"", "no-rev", "note-abc", "other-tool-file.txt", "-r5"} {
		if _, _, _, ok := ParseShardName(name); ok {
			t.Fatalf("%q 不该被解析成同步分片", name)
		}
	}
}

// 分片名必须自洽：同一实体同一版本生成同一个名字（幂等上传的依据）。
func TestSyncShardNameIsStable(t *testing.T) {
	t.Parallel()
	first := SyncShardName("note", "abc-123", 4)
	second := SyncShardName("note", "abc-123", 4)
	if first != second {
		t.Fatalf("同一实体同一版本必须同名，得到 %q 与 %q", first, second)
	}
	if first == SyncShardName("note", "abc-123", 5) {
		t.Fatal("不同版本必须不同名")
	}
}

// 增量：只推**变化过**的实体。这条是同步与备份的核心差别——
// 备份每次全量，同步只传变化；推全量会把带宽和冲突面都放大。
func TestSyncPushUploadsOnlyChangedEntities(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	// 夹具里的实体是建库时直接插入的，没有走过写入路径，所以同步状态是空的。
	// 真实场景里这正是「用了半年的老库首次同步」——必须先补，否则会推 0 条
	// 而回执说成功，另一台机器什么也拿不到。
	if backfilled, err := lib.BackfillSyncState(ctx, 50); err != nil || backfilled == 0 {
		t.Fatalf("首次同步前应补出既有实体，得到 %d, %v", backfilled, err)
	}

	// 先把当前状态整体同步出去（游标 0 表示从头）。
	first, err := lib.Push(ctx, adapter, 0, 100)
	if err != nil {
		t.Fatalf("首次推送: %v", err)
	}
	if first.Uploaded == 0 {
		t.Fatal("首次推送应至少上传一条（夹具里有笔记与素材）")
	}
	before := len(adapter.objects)

	// 从最新游标再推一次：没有新改动，不该再上传。
	second, err := lib.Push(ctx, adapter, first.Cursor, 200)
	if err != nil {
		t.Fatalf("第二次推送: %v", err)
	}
	if second.Uploaded != 0 {
		t.Fatalf("没有新改动时不该上传，得到 %d 条", second.Uploaded)
	}
	if len(adapter.objects) != before {
		t.Fatalf("远端对象数不该变化，得到 %d（原 %d）", len(adapter.objects), before)
	}

	// 改一条笔记：只应多出一个分片。
	existing, err := lib.get(ctx, "note-active")
	if err != nil || existing == nil {
		t.Fatalf("读夹具笔记: %v", err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: "同步测试标题", Body: "正文"}, existing.Revision, 300); err != nil {
		t.Fatalf("写笔记: %v", err)
	}
	third, err := lib.Push(ctx, adapter, second.Cursor, 400)
	if err != nil {
		t.Fatalf("第三次推送: %v", err)
	}
	if third.Uploaded != 1 {
		t.Fatalf("改一条笔记应只上传 1 个分片，得到 %d（%v）", third.Uploaded, third.Shards)
	}
}

// 冲突：两端同一实体各自推进时，**本端数据不许被覆盖**，冲突要落库等人工。
// 这是 P3-1.3 的硬要求，也是同步与备份策略最关键的差别。
func TestSyncPullRecordsConflictWithoutOverwritingLocal(t *testing.T) {
	t.Parallel()
	source, _ := newDocumentLibrary(t)
	target, targetDir := newDocumentLibrary(t)
	// Pull 会先写合并前快照（P3-1.5），而快照是完整的 .kfbackup——它要读附件字节。
	// 夹具库引用了附件但没落盘，这里补上（与 exportFixtureBackup 同一前置）。
	writeFixtureFile(t, filepath.Join(targetDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(targetDir, "media/ink/note.json"), []byte("{}"))
	ctx := context.Background()

	// 两端都先有一条同 id 笔记，但内容不同——模拟两台机器各自改过。
	if err := source.db.QueryRowContext(ctx, "SELECT 1").Scan(new(int)); err != nil {
		t.Fatal(err)
	}
	srcNote, err := source.get(ctx, "note-active")
	if err != nil || srcNote == nil {
		t.Fatal(err)
	}
	if _, err := source.Upsert(ctx, Note{ID: "note-active", Title: "远端版本", Body: "远端正文"}, srcNote.Revision, 100); err != nil {
		t.Fatal(err)
	}
	tgtNote, err := target.get(ctx, "note-active")
	if err != nil || tgtNote == nil {
		t.Fatal(err)
	}
	if _, err := target.Upsert(ctx, Note{ID: "note-active", Title: "本端版本", Body: "本端正文"}, tgtNote.Revision, 100); err != nil {
		t.Fatal(err)
	}
	// 两端都要有同步状态：这才是「两边都同步过、各自又改了一次」的真实场景。
	// 目标库只有实体没有 sync_state 时走的是另一条分支（本端有内容但没登记），
	// 那条分支也在守「不覆盖」，但它不是冲突判定的主路径。
	// 第一版用例漏了这一步，导致退化「不记冲突」时用例仍然绿——无效的退化验证。
	for _, lib := range []*Library{source, target} {
		if _, err := lib.TouchSyncState(ctx, "note", "note-active", 150); err != nil {
			t.Fatalf("补同步状态: %v", err)
		}
	}

	// 两边的同步 revision 必须**不同**才构成「各自改过一次」。
	// 上面各写一次、再补一次状态，两边都恰好是 rev 2 —— 那样会被判成「已同步过」而跳过，
	// 冲突根本不会产生（第一版就是这样，精确断言之后才暴露）。
	if _, err := target.TouchSyncState(ctx, "note", "note-active", 160); err != nil {
		t.Fatalf("让本端版本再前进一格: %v", err)
	}

	adapter := newMemAdapter()
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	if _, err := source.Push(ctx, adapter, 0, 200); err != nil {
		t.Fatalf("远端推送: %v", err)
	}
	result, err := target.Pull(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("本端拉取: %v", err)
	}
	// 断言必须**精确到 note**：Conflicts 是整次拉取的合计，
	// 远端还带着 material 等其它实体，它们也会因「本端有内容但没登记同步状态」产生冲突。
	// 第一版只断言 Conflicts != 0，结果退化「note 冲突不记」时用例仍然绿——无效证据。
	var noteConflicts int
	if err := target.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&noteConflicts); err != nil {
		t.Fatal(err)
	}
	if noteConflicts == 0 {
		t.Fatalf("note 版本不同必须记冲突，得到 %d 条（整次回执 %+v）", noteConflicts, result)
	}
	// 关键断言：本端数据原封不动。
	after, err := target.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Title != "本端版本" {
		t.Fatalf("冲突时不许覆盖本端数据，得到 %q", after.Title)
	}
	open, err := target.ListSyncConflicts(ctx)
	if err != nil || len(open) == 0 {
		t.Fatalf("冲突应落库可查，得到 %+v, %v", open, err)
	}
}

// 空库拉取：本端从没见过的实体直接应用（不是冲突）。
func TestSyncPullAppliesIntoEmptyLibrary(t *testing.T) {
	t.Parallel()
	source, _ := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	if _, err := source.Push(ctx, adapter, 0, 100); err != nil {
		t.Fatalf("远端推送: %v", err)
	}

	target, _ := emptyTargetLibrary(t)
	result, err := target.Pull(ctx, adapter, 200)
	if err != nil {
		t.Fatalf("拉取到空库: %v", err)
	}
	if result.Applied == 0 {
		t.Fatalf("空库应应用远端分片，得到 %+v", result)
	}
	if result.Conflicts != 0 {
		t.Fatalf("空库不该产生冲突，得到 %d", result.Conflicts)
	}
}

// 分片内容与文件名不一致时必须拒绝，不能把错的内容写进库。
func TestSyncPullRejectsMismatchedShard(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	ctx := context.Background()
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	adapter := newMemAdapter()
	// 名字说是 note-xyz-r1，内容却是 note-active。
	body := syncShardBody{Kind: "note", ID: "another-note", Revision: 1,
		Payload: json.RawMessage(`{"id":"another-note","title":"不该写进来"}`)}
	data, _ := json.Marshal(body)
	adapter.objects["note-xyz-r1"] = data
	_, err := lib.Pull(ctx, adapter, 100)
	if err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("内容与文件名不一致应报错，得到 %v", err)
	}
}

// 已撤销的设备不许推拉。
func TestSyncRejectsRevokedDevice(t *testing.T) {
	t.Parallel()
	lib, _ := newDocumentLibrary(t)
	ctx := context.Background()
	self, err := lib.CurrentDeviceID(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// 直接把本机设备标成撤销（正常路径有「不能撤销本机」的保护，这里绕过它测引擎）。
	if _, err := lib.db.ExecContext(ctx, "UPDATE sync_devices SET revoked_at = 500 WHERE id = ?", self); err != nil {
		t.Fatal(err)
	}
	adapter := newMemAdapter()
	if _, err := lib.Push(ctx, adapter, 0, 600); err != ErrDeviceRevoked {
		t.Fatalf("撤销后推送应被拒，得到 %v", err)
	}
	if _, err := lib.Pull(ctx, adapter, 600); err != ErrDeviceRevoked {
		t.Fatalf("撤销后拉取应被拒，得到 %v", err)
	}
}
