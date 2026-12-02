package library

import (
	"context"
	"encoding/json"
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
	// 关键：A 必须真的改一条内容，B 拉取时才会走「应用」而不是一路 skip。
	// 修正说明（2026-12-02）：原先这里没改内容，B 的回执一直是 Applied:0、Skipped:3——
	// 那 `Applied+Skipped+Conflicts != 0` 被 Skipped 满足，快照断言又曾因**无条件**写快照而成立，
	// 于是这条「真实 WebDAV 端到端」其实从没验过应用。
	aNote, err := a.get(ctx, "note-active")
	if err != nil || aNote == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A 改过的标题", Body: "A 改过的正文"}, aNote.Revision, 150); err != nil {
		t.Fatalf("A 写笔记: %v", err)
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
	if pullB.Applied == 0 {
		t.Fatalf("B 必须真的应用一次（否则这条用例没验到应用路径），得到 %+v", pullB)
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
	// A 删除该笔记。**只走产品真实入口**（Library.Delete），不再手动补 MarkSyncDeleted：
	// 这个用例要守的正是「删除自己会写墓碑」——手动补一下就把被测行为绕过去了，
	// 于是 Delete 不推进同步状态这个真实缺陷在这里永远测不出来。
	if deleted, err := a.Delete(ctx, "note-active", 400); err != nil || !deleted {
		t.Fatalf("A 删除: %v, %v", deleted, err)
	}
	// 删除必须自己被推出去：查 A 的墓碑真的写进了同步状态。
	var aRev int64
	var aDeleted interface{}
	if err := a.db.QueryRowContext(ctx,
		"SELECT revision, deleted_at FROM sync_state WHERE entity_kind = ? AND entity_id = ?", "note", "note-active").Scan(&aRev, &aDeleted); err != nil {
		t.Fatalf("A 删除后应留下同步状态，查不到说明删除没接线: %v", err)
	}
	if aDeleted == nil {
		t.Fatalf("A 删除后同步状态里应有 deleted_at（rev %d），得到空值——墓碑没写", aRev)
	}
	if _, err := a.Push(ctx, adapter, 0, 500); err != nil {
		t.Fatalf("A 推送墓碑: %v", err)
	}
	result, err := b.Pull(ctx, adapter, 600)
	if err != nil {
		t.Fatalf("B 拉取墓碑: %v", err)
	}
	// 关键断言：B 的本库里这篇笔记必须处于删除态。
	// 旧版这个用例结尾只有 `_ = result` 与一个「查不到就 return」的分支，
	// 等于零断言：Delete 不写墓碑、应用分片丢删除态，它都照样绿。
	after, err := b.get(ctx, "note-active")
	if err != nil || after == nil {
		t.Fatalf("B 应仍保留该笔记（墓碑不是物理删）: %v", err)
	}
	if !after.Deleted {
		t.Fatalf("A 已删除并同步，B 拉取后应处于删除态；Tombstone 未传播（回执 %+v）", result)
	}
	var bRev int64
	var bDeleted interface{}
	if err := b.db.QueryRowContext(ctx,
		"SELECT revision, deleted_at FROM sync_state WHERE entity_kind = ? AND entity_id = ?", "note", "note-active").Scan(&bRev, &bDeleted); err != nil {
		t.Fatalf("B 同步状态应存在（同步过的实体必须有）: %v", err)
	}
	if bDeleted == nil {
		t.Fatalf("B 的同步状态应记下墓碑，得到空值（rev %d）", bRev)
	}
	if restored, err := a.Restore(ctx, "note-active"); err != nil || !restored {
		t.Fatalf("A 从回收站恢复: %v, %v", restored, err)
	}
	if _, err := a.Push(ctx, adapter, 0, 700); err != nil {
		t.Fatalf("A 推送恢复: %v", err)
	}
	if _, err := b.Pull(ctx, adapter, 800); err != nil {
		t.Fatalf("B 拉取恢复: %v", err)
	}
	restored, err := b.get(ctx, "note-active")
	if err != nil || restored == nil || restored.Deleted || restored.DeletedAt != nil || restored.Revision != after.Revision {
		t.Fatalf("B 应恢复笔记并保留原内容修订: %+v, %v", restored, err)
	}
	if err := b.db.QueryRowContext(ctx, "SELECT revision, deleted_at FROM sync_state WHERE entity_kind = 'note' AND entity_id = 'note-active'").Scan(&bRev, &bDeleted); err != nil || bDeleted != nil || bRev <= aRev {
		t.Fatalf("B 应清掉墓碑并推进同步修订: %d, %v, %v", bRev, bDeleted, err)
	}
}

// 真实 WebDAV 上的完整闭环：两端各改一次 → 冲突可见 → 采纳远端 → 本端变成远端内容。
// 这条串起 §9 的「冲突项可见并能人工合并」，也是 P3-1.3 的验收定义。
func TestResolveConflictThroughRealWebDAV(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	source, sourceDir := newDocumentLibrary(t)
	target, targetDir := newDocumentLibrary(t)
	for _, dir := range []string{sourceDir, targetDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := newRealWebDAV(t)
	const noteID = "note-active"
	for _, lib := range []*Library{source, target} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatal(err)
		}
	}
	// 来源端改一版并推上去。
	srcNote, err := source.get(ctx, noteID)
	if err != nil || srcNote == nil {
		t.Fatal(err)
	}
	if _, err := source.Upsert(ctx, Note{ID: noteID, Title: "来源端的写法", Body: "来源端正文"}, srcNote.Revision, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := source.Push(ctx, adapter, 0, 300); err != nil {
		t.Fatal(err)
	}
	// 目标端也改一版（各自推进），再拉取 → 必须记冲突且不覆盖本端。
	tgtNote, err := target.get(ctx, noteID)
	if err != nil || tgtNote == nil {
		t.Fatal(err)
	}
	if _, err := target.Upsert(ctx, Note{ID: noteID, Title: "目标端的写法", Body: "目标端正文"}, tgtNote.Revision, 400); err != nil {
		t.Fatal(err)
	}
	pull, err := target.Pull(ctx, adapter, 500)
	if err != nil || pull.Conflicts != 1 {
		t.Fatalf("两端各改一次应记一条冲突: %+v, %v", pull, err)
	}
	if got, _ := target.get(ctx, noteID); got == nil || got.Title != "目标端的写法" {
		t.Fatalf("冲突时本端内容不许被覆盖，得到 %v", got)
	}
	conflicts, err := target.ListSyncConflicts(ctx)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("读冲突: %+v, %v", conflicts, err)
	}
	// 采纳远端：本端必须变成来源端那份内容。
	if err := target.ResolveSyncConflictWithBody(ctx, conflicts[0].ID, "keep_remote", "", "", 600); err != nil {
		t.Fatalf("采纳远端: %v", err)
	}
	got, err := target.get(ctx, noteID)
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Title != "来源端的写法" || got.Body != "来源端正文" {
		t.Fatalf("采纳远端后本端应是来源端内容，得到 %q / %q", got.Title, got.Body)
	}
	if remaining, _ := target.ListSyncConflicts(ctx); len(remaining) != 0 {
		t.Fatalf("处理完应不再有待处理冲突: %+v", remaining)
	}
}

// 同一篇笔记、两端改**不同段落**：当前引擎不会自动合并，而是两边各留本地版本
// 并各产生一条冲突（人工处理）。这条用例把「实际行为」钉住，免得规格里
// 「两边都保留改动」被读成「自动合并不同段落」。
func TestSyncSameNoteDifferentParagraphsBecomesConflictThroughRealWebDAV(t *testing.T) {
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
	base, err := a.get(ctx, "note-active")
	if err != nil || base == nil {
		t.Fatal(err)
	}
	// 两端从**同一修订**出发，各改一段。
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: base.Title, Body: "第一段改过\n第二段"}, base.Revision, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Upsert(ctx, Note{ID: "note-active", Title: base.Title, Body: "第一段\n第二段改过"}, base.Revision, 210); err != nil {
		t.Fatal(err)
	}
	for _, lib := range []*Library{a, b} {
		if _, err := lib.Push(ctx, adapter, 0, 300); err != nil {
			t.Fatalf("推送: %v", err)
		}
	}
	for _, lib := range []*Library{a, b} {
		if _, err := lib.Pull(ctx, adapter, 400); err != nil {
			t.Fatalf("拉取: %v", err)
		}
	}
	// 不静默选边：两边都保留自己的正文，并各自有冲突待处理。
	for name, lib := range map[string]*Library{"A": a, "B": b} {
		note, err := lib.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatalf("%s 读笔记: %v", name, err)
		}
		want := "第一段改过\n第二段"
		if name == "B" {
			want = "第一段\n第二段改过"
		}
		if note.Body != want {
			t.Fatalf("%s 不该被对端覆盖：得到 %q，应为 %q", name, note.Body, want)
		}
		conflicts, err := lib.ListSyncConflicts(ctx)
		if err != nil || len(conflicts) != 1 {
			t.Fatalf("%s 应有一条待处理冲突（当前引擎不自动合并不同段落）: %+v, %v", name, conflicts, err)
		}
		// 冲突里必须能看到**对方的正文**：这正是用户人工合并的依据。
		// 少了它，冲突面板只剩一条「有冲突」的记录，没有可合并的内容。
		wantRemote := "第一段\n第二段改过"
		if name == "B" {
			wantRemote = "第一段改过\n第二段"
		}
		if conflicts[0].EntityID != "note-active" {
			t.Fatalf("%s 冲突应指向 note-active，得到 %q", name, conflicts[0].EntityID)
		}
		// 比对解析后的正文而不是原始 JSON：JSON 里换行是 \n 转义，
		// 直接子串匹配会假红/假绿（实测踩过）。
		var payload struct {
			Payload struct {
				BodyMD string `json:"bodyMd"`
			} `json:"payload"`
		}
		if err := json.Unmarshal([]byte(conflicts[0].RemoteJSON), &payload); err != nil {
			t.Fatalf("%s 冲突里的远端内容解析失败: %v", name, err)
		}
		if payload.Payload.BodyMD != wantRemote {
			t.Fatalf("%s 冲突里应带上对方正文 %q，得到 %q", name, wantRemote, payload.Payload.BodyMD)
		}
	}
}

// 两台设备各自改**不同内容**，双向同步后两边都要有对方的改动。
// 这是 P3 验收定义（§9）里「两边都保留改动」的无冲突那一半。
func TestSyncBothDevicesKeepTheirOwnChangesThroughRealWebDAV(t *testing.T) {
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
	// A 改既有笔记；B 新建一篇（不同实体，互不冲突）。
	noteA, err := a.get(ctx, "note-active")
	if err != nil || noteA == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "A 改过的", Body: "A 的正文"}, noteA.Revision, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Upsert(ctx, Note{ID: "note-from-b", Title: "B 新建的", Body: "B 的正文"}, 0, 200); err != nil {
		t.Fatal(err)
	}
	// 双向：各自推，再各自拉。
	for _, lib := range []*Library{a, b} {
		if _, err := lib.Push(ctx, adapter, 0, 300); err != nil {
			t.Fatalf("推送: %v", err)
		}
	}
	for _, lib := range []*Library{a, b} {
		if _, err := lib.Pull(ctx, adapter, 400); err != nil {
			t.Fatalf("拉取: %v", err)
		}
	}
	// 两边都必须同时具备两份改动，且零冲突。
	for name, lib := range map[string]*Library{"A": a, "B": b} {
		edited, err := lib.get(ctx, "note-active")
		if err != nil || edited == nil || edited.Title != "A 改过的" {
			t.Fatalf("%s 应有 A 的改动: %+v, %v", name, edited, err)
		}
		created, err := lib.get(ctx, "note-from-b")
		if err != nil || created == nil || created.Title != "B 新建的" {
			t.Fatalf("%s 应有 B 新建的笔记: %+v, %v", name, created, err)
		}
		conflicts, err := lib.ListSyncConflicts(ctx)
		if err != nil || len(conflicts) != 0 {
			t.Fatalf("%s 不该有冲突: %+v, %v", name, conflicts, err)
		}
	}
}

// 同一篇两端各改：两边都要保留自己的内容，并各自看到冲突（§9 的冲突那一半）。
// 一端合并并推上去之后，另一端再拉，**不应**堆出第二条指向旧版本的冲突。
func TestSyncSameNoteConflictDoesNotAccumulateThroughRealWebDAV(t *testing.T) {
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
	for _, pair := range []struct {
		lib   *Library
		title string
	}{{a, "A 的写法"}, {b, "B 的写法"}} {
		note, err := pair.lib.get(ctx, "note-active")
		if err != nil || note == nil {
			t.Fatal(err)
		}
		if _, err := pair.lib.Upsert(ctx, Note{ID: "note-active", Title: pair.title, Body: pair.title}, note.Revision, 200); err != nil {
			t.Fatal(err)
		}
		if _, err := pair.lib.Push(ctx, adapter, 0, 300); err != nil {
			t.Fatal(err)
		}
	}
	// B 拉：看到 A 的版本，本端不被覆盖，记一条冲突。
	if _, err := b.Pull(ctx, adapter, 400); err != nil {
		t.Fatal(err)
	}
	if got, _ := b.get(ctx, "note-active"); got == nil || got.Title != "B 的写法" {
		t.Fatalf("冲突时本端不许被覆盖，得到 %v", got)
	}
	first, err := b.ListSyncConflicts(ctx)
	if err != nil || len(first) != 1 {
		t.Fatalf("B 应有 1 条冲突: %+v, %v", first, err)
	}
	// A 用「已人工合并」写一份合并结果并推上去。
	conflictsA, err := a.ListSyncConflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Pull(ctx, adapter, 500); err != nil {
		t.Fatal(err)
	}
	conflictsA, err = a.ListSyncConflicts(ctx)
	if err != nil || len(conflictsA) != 1 {
		t.Fatalf("A 也应看到 1 条冲突: %+v, %v", conflictsA, err)
	}
	if err := a.ResolveSyncConflictWithBody(ctx, conflictsA[0].ID, "merged", "合并后的标题", "A 与 B 的合并正文", 600); err != nil {
		t.Fatalf("合并: %v", err)
	}
	if _, err := a.Push(ctx, adapter, 0, 700); err != nil {
		t.Fatalf("A 推合并结果: %v", err)
	}
	// B 再拉：仍然是 1 条待处理冲突（指向最新的远端），不是 2 条。
	if _, err := b.Pull(ctx, adapter, 800); err != nil {
		t.Fatal(err)
	}
	second, err := b.ListSyncConflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 1 {
		t.Fatalf("同一篇的冲突应只有 1 条待处理，得到 %d 条——旧版本那条已经没有意义，会让人重复处理", len(second))
	}
	if second[0].RemoteRev <= first[0].RemoteRev {
		t.Fatalf("保留的应是更新的那一版远端：%d → %d", first[0].RemoteRev, second[0].RemoteRev)
	}
}
