package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/archive"
)

// itoaTest 是测试用的小整数转字符串（避免为一个用例引入依赖）。
func itoaTest(n int) string {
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

// 合并前快照必须是**真正能被恢复器读回**的包，不是随便一个文件。
func TestMergeSnapshotIsReadableBackup(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	// 夹具库引用了附件，导出会因缺字节而中止——与 exportFixtureBackup 同一个前置。
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	path, err := lib.WriteMergeSnapshot(context.Background(), dir, 1000)
	if err != nil {
		t.Fatalf("写合并前快照: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读快照文件: %v", err)
	}
	backup, err := archive.ReadSystemBackup(data)
	if err != nil {
		t.Fatalf("快照必须能被备份读取器读回: %v", err)
	}
	if backup.SchemaVersion == 0 || len(backup.Notes) == 0 {
		t.Fatalf("快照内容不完整: v%d, %d 条笔记", backup.SchemaVersion, len(backup.Notes))
	}
	if !strings.HasPrefix(filepath.Base(path), "merge-") || !strings.HasSuffix(path, ".kfbackup") {
		t.Fatalf("快照命名应带 merge- 前缀与 .kfbackup 后缀，得到 %s", filepath.Base(path))
	}
}

// 轮转：只留最新的，且**最新那份不能删**。
func TestMergeSnapshotRetentionKeepsNewest(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	snapDir := syncSnapshotDir(dir)
	if err := os.MkdirAll(snapDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 8; i++ {
		name := filepath.Join(snapDir, "merge-20260101-00000"+itoaTest(i)+".kfbackup")
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneMergeSnapshots(snapDir, 3); err != nil {
		t.Fatalf("轮转: %v", err)
	}
	names, err := (&Library{}).ListMergeSnapshots(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 3 {
		t.Fatalf("应只留 3 份，得到 %d（%v）", len(names), names)
	}
	if !strings.Contains(names[0], "000008") {
		t.Fatalf("最新的快照必须保留，得到 %v", names)
	}
	for _, name := range names {
		if strings.Contains(name, "000001") {
			t.Fatalf("最旧的快照应被轮转掉，得到 %v", names)
		}
	}
}

// 空拉取不该产生快照：同步空闲时反复轮转会把有用的那份挤掉。
func TestPullWithoutRemoteObjectsMakesNoSnapshot(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	if _, err := lib.Pull(context.Background(), newMemAdapter(), 500); err != nil {
		t.Fatalf("空拉取: %v", err)
	}
	names, err := lib.ListMergeSnapshots(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) != 0 {
		t.Fatalf("空拉取不该写快照，得到 %v", names)
	}
}
func TestRestoreMergeSnapshotOverwritesNote(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	path, err := lib.WriteMergeSnapshot(context.Background(), dir, 1000)
	if err != nil {
		t.Fatalf("写快照: %v", err)
	}
	ctx := context.Background()
	if _, err := lib.db.ExecContext(ctx, "UPDATE notes SET title = '被合并改坏' WHERE id = 'note-active'"); err != nil {
		t.Fatal(err)
	}
	counts, err := lib.RestoreMergeSnapshot(ctx, dir, path)
	if err != nil || counts.Notes < 1 {
		t.Fatalf("回退: %+v, %v", counts, err)
	}
	var title string
	if err := lib.db.QueryRowContext(ctx, "SELECT title FROM notes WHERE id = 'note-active'").Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title == "被合并改坏" {
		t.Fatalf("回退后标题应恢复为快照里的值，仍是被合并改坏")
	}
}

func TestValidateMergeSnapshotPathRejectsOutsideDir(t *testing.T) {
	t.Parallel()
	if err := validateMergeSnapshotPath(t.TempDir(), "/tmp/evil.kfbackup"); err == nil {
		t.Fatal("库外路径必须拒绝")
	}
}

// 真的会应用时才写快照——且必须写在应用**之前**。
//
// 修正说明（2026-12-02）：这条例程原先没有让 A 改内容，
// 于是目标端拉到的是与本地相同的分片，判据一路 skip（Applied:0），
// 从未真正走「应用」这条路；它能通过只是因为当时**无条件**写快照。
// 现在快照改成懒写，用例必须真的构造出一次应用。
func TestPullWritesSnapshotBeforeApplying(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, _ := newDocumentLibrary(t)
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatal(err)
	}
	// 关键：让源端内容与目标端不同，目标端拉取时才会真的应用。
	note, err := source.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := source.Upsert(ctx, Note{ID: "note-active", Title: "源端改过的标题", Body: "源端改过的正文"}, note.Revision, 60); err != nil {
		t.Fatalf("源端写笔记: %v", err)
	}
	adapter := newMemAdapter()
	if _, err := source.Push(ctx, adapter, 0, 100); err != nil {
		t.Fatal(err)
	}
	target, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	if _, err := target.BackfillSyncState(ctx, 150); err != nil {
		t.Fatal(err)
	}
	res, err := target.Pull(ctx, adapter, 200)
	if err != nil {
		t.Fatalf("拉取: %v", err)
	}
	if res.Applied == 0 {
		t.Fatalf("这条例程必须真的应用一次，回执 %+v", res)
	}
	names, err := target.ListMergeSnapshots(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(names) == 0 {
		t.Fatal("真的应用时必须先写合并前快照")
	}
}

// 快照写不出来时，合并必须中止。
func TestPullAbortsWhenSnapshotFails(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	adapter.objects["note-somebody-r9"] = []byte(`{"kind":"note","id":"somebody","revision":9,"payload":{"id":"somebody","title":"远端"}}`)
	blocker := syncSnapshotDir(dir)
	if err := os.WriteFile(blocker, []byte("挡住"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := lib.Pull(ctx, adapter, 300)
	if err == nil {
		t.Fatal("快照写不出来时拉取必须中止，不能静默继续")
	}
	if !strings.Contains(err.Error(), "快照") {
		t.Fatalf("错误应说明是快照问题，得到 %v", err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ?", "somebody").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("快照失败时不该应用任何远端变更，但 note 已被写入")
	}
}

// 回退改的是本库内容：必须标脏，否则下一次 Push 不会把这些行推出去，
// 另一台设备会一直显示合并后的内容——「我回退了但对面没变」。
func TestRestoreMergeSnapshotMarksEntitiesDirty(t *testing.T) {
	t.Parallel()
	lib, dir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	path, err := lib.WriteMergeSnapshot(context.Background(), dir, 1000)
	if err != nil {
		t.Fatalf("写快照: %v", err)
	}
	ctx := context.Background()
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM sync_state"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.RestoreMergeSnapshot(ctx, dir, path); err != nil {
		t.Fatalf("回退: %v", err)
	}
	var dirty int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_state WHERE entity_id = 'note-active' AND local_dirty = 1").Scan(&dirty); err != nil {
		t.Fatal(err)
	}
	if dirty != 1 {
		t.Fatalf("回退后的笔记必须标脏，得到 %d", dirty)
	}
}
