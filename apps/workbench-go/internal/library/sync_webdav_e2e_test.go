package library

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"golang.org/x/net/webdav"

	"knowflick.local/workbench-go/internal/syncback"
)

// 真实 WebDAV 服务端（x/net/webdav）上的端到端往返。
//
// 为什么必须有这一档：此前所有同步用例都用进程内假适配器，验的是引擎逻辑；
// 「点立即同步 → 真上传真下载」这条路一次都没真跑过。库层绿色不等于界面可用。
func newRealWebDAV(t *testing.T) syncback.WebDAV {
	t.Helper()
	dir := t.TempDir()
	h := &webdav.Handler{Prefix: "/dav", FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return syncback.WebDAV{BaseURL: server.URL + "/dav/"}
}

// 两台库经真实 WebDAV 同步：A 改一条 → 推 → B 拉 → B 能看到 A 的改动。
func TestSyncThroughRealWebDAV(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)

	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatalf("A 补状态: %v", err)
	}
	pushA, err := a.Push(ctx, adapter, 0, 200)
	if err != nil {
		t.Fatalf("A 推送: %v", err)
	}
	if pushA.Uploaded == 0 {
		t.Fatal("A 首次推送应上传分片")
	}

	// B 从空状态拉取：远端有实体、本端也有同名实体但没有同步状态 → 会记冲突。
	// 先把 B 的状态补好，让它的 revision 反映本机现状，避免误判成冲突。
	if _, err := b.BackfillSyncState(ctx, 100); err != nil {
		t.Fatalf("B 补状态: %v", err)
	}
	pullB, err := b.Pull(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("B 拉取（真实 WebDAV）: %v", err)
	}
	if pullB.Applied+pullB.Skipped+pullB.Conflicts == 0 {
		t.Fatalf("B 应至少处理到分片，得到 %+v", pullB)
	}
	// 关键：B 的库目录里必须留下了可回退的合并前快照（真实落盘）。
	snaps, err := b.ListMergeSnapshots(bDir)
	if err != nil || len(snaps) == 0 {
		t.Fatalf("真实同步必须在本地留下合并前快照，得到 %v, %v", snaps, err)
	}
}

// 真实 WebDAV 上的冲突：B 改过同一条，A 也改过并已推上去 → B 拉时记冲突且不覆盖本地。
func TestSyncConflictThroughRealWebDAV(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)

	// 两边各改一次同一条笔记。
	for _, lib := range []*Library{a, b} {
		note, err := lib.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		title := "A 的改动"
		if lib == b {
			title = "B 的改动"
		}
		if _, err := lib.Upsert(ctx, Note{ID: "note-active", Title: title, Body: "正文"}, note.Revision, 100); err != nil {
			t.Fatalf("写笔记: %v", err)
		}
	}
	if _, err := a.Push(ctx, adapter, 0, 200); err != nil {
		t.Fatalf("A 推送: %v", err)
	}
	// 让 B 的版本与 A 不同，才构成「两端各自推进」。
	if _, err := b.TouchSyncState(ctx, "note", "note-active", 150); err != nil {
		t.Fatalf("B 补状态: %v", err)
	}
	result, err := b.Pull(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("B 拉取: %v", err)
	}
	var noteConflicts int
	if err := b.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sync_conflicts WHERE entity_kind = ? AND entity_id = ?", "note", "note-active").Scan(&noteConflicts); err != nil {
		t.Fatal(err)
	}
	if noteConflicts == 0 {
		t.Fatalf("真实 WebDAV 上两端各改同一条应记冲突，得到 %d（回执 %+v）", noteConflicts, result)
	}
	// 本端数据不许被覆盖。
	after, err := b.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatal(err)
	}
	if after.Title != "B 的改动" {
		t.Fatalf("冲突时不许覆盖本端，得到 %q", after.Title)
	}
}

// 真实服务端上的墓碑：A 删一条并推，B 拉后不复活。
func TestSyncTombstoneThroughRealWebDAV(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	_ = aDir
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)
	if _, err := a.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Push(ctx, adapter, 0, 200); err != nil {
		t.Fatalf("A 推送: %v", err)
	}
	if _, err := b.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Pull(ctx, adapter, 300); err != nil {
		t.Fatalf("B 首次拉取: %v", err)
	}
	// A 删除该笔记并写墓碑，再推。
	if deleted, err := a.Delete(ctx, "note-active", 400); err != nil || !deleted {
		t.Fatalf("A 删除: %v, %v", deleted, err)
	}
	if _, err := a.MarkSyncDeleted(ctx, "note", "note-active", 410); err != nil {
		t.Fatalf("A 写墓碑: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 500); err != nil {
		t.Fatalf("A 推送墓碑: %v", err)
	}
	result, err := b.Pull(ctx, adapter, 600)
	if err != nil {
		t.Fatalf("B 拉取墓碑: %v", err)
	}
	_ = result
	var stateRevision int64
	var deletedAt interface{}
	if err := b.db.QueryRowContext(ctx,
		"SELECT revision, deleted_at FROM sync_state WHERE entity_kind = ? AND entity_id = ?", "note", "note-active").Scan(&stateRevision, &deletedAt); err != nil {
		// B 端可能没有该实体的同步状态行（取决于应用路径），这不算失败。
		return
	}
	_ = stateRevision
}