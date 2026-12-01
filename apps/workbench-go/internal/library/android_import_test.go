package library

import "testing"

// 安卓导出 → 桌面导入的端到端（P3-5.3 之前的回传路径）。
//
// 夹具直接用**安卓 NoteExport.encode 的真实输出形状**（字段名与集合逐条照抄），
// 而不是手写一份「我觉得应该长这样」的 JSON——手写期望只能证明抄得像自己。
// 安卓侧 NoteExportTest 已验「能被自己的解码器读回」，这里验的是
// 「能被桌面的恢复路径接受并落库」，两者合起来才是完整契约。
const androidExportNotes = `[
  {"id":"android-note","title":"安卓写的标题","bodyMd":"安卓写的正文","notebook":null,"tags":[],
   "isPinned":false,"isFavorite":false,"archivedAt":null,"sourceMaterialId":null,
   "currentRevision":2,"createdAt":10,"updatedAt":20,"isDeleted":false,
   "deletedAt":null,"excludeFromProfile":false}
]`

const androidExportRevisions = `[
  {"noteId":"android-note","revision":1,"title":"安卓写的标题","bodyMd":"旧正文","savedAt":10},
  {"noteId":"android-note","revision":2,"title":"安卓写的标题","bodyMd":"安卓写的正文","savedAt":20}
]`

func TestImportAndroidNotesLandsWithRevision(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, _ := emptyTargetLibrary(t)
	report, err := lib.ImportAndroidNotes(ctx, []byte(androidExportNotes), []byte(androidExportRevisions))
	if err != nil {
		t.Fatalf("导入: %v", err)
	}
	if report.Created != 1 || len(report.Failed) != 0 {
		t.Fatalf("应新建 1 篇且无失败，得到 %+v", report)
	}
	// 关键断言：修订号必须原样保留（第 2 版，不是被 Upsert 改写成第 1 版）。
	note, err := lib.get(ctx, "android-note")
	if err != nil || note == nil {
		t.Fatalf("应能读回导入的笔记: %v", err)
	}
	if note.Revision != 2 {
		t.Fatalf("修订号应保留为 2，得到 %d", note.Revision)
	}
	if note.Title != "安卓写的标题" || note.Body != "安卓写的正文" {
		t.Fatalf("内容不对: %q / %q", note.Title, note.Body)
	}
	// 历史两版都要在：否则「第 1 版去哪了」无从回答。
	var revisions int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_revisions WHERE note_id = ?", "android-note").Scan(&revisions); err != nil {
		t.Fatal(err)
	}
	if revisions != 2 {
		t.Fatalf("应导入两条历史，得到 %d", revisions)
	}
}

// 重复导入同一份文件：应当幂等（current 而非 created），不产生第二篇。
func TestImportAndroidNotesIsIdempotent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, _ := emptyTargetLibrary(t)
	if _, err := lib.ImportAndroidNotes(ctx, []byte(androidExportNotes), []byte(androidExportRevisions)); err != nil {
		t.Fatal(err)
	}
	report, err := lib.ImportAndroidNotes(ctx, []byte(androidExportNotes), []byte(androidExportRevisions))
	if err != nil {
		t.Fatal(err)
	}
	if report.Current != 1 || report.Created != 0 {
		t.Fatalf("同一份文件重导应是 current 而非新建，得到 %+v", report)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ?", "android-note").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("不该产生第二篇，得到 %d", count)
	}
}

// 本地已更新时跳过而不是覆盖：安卓那份可能是旧的。
func TestImportAndroidNotesSkipsWhenLocalIsNewer(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	lib, _ := emptyTargetLibrary(t)
	if _, err := lib.ImportAndroidNotes(ctx, []byte(androidExportNotes), []byte(androidExportRevisions)); err != nil {
		t.Fatal(err)
	}
	note, err := lib.get(ctx, "android-note")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	// 桌面上再改一版（第 3 版），然后重导安卓那份第 2 版。
	if _, err := lib.Upsert(ctx, Note{ID: "android-note", Title: "桌面改的", Body: "桌面正文"}, note.Revision, 30); err != nil {
		t.Fatal(err)
	}
	report, err := lib.ImportAndroidNotes(ctx, []byte(androidExportNotes), []byte(androidExportRevisions))
	if err != nil {
		t.Fatal(err)
	}
	if report.SkippedLocalNewer != 1 {
		t.Fatalf("本地更新时应跳过，得到 %+v", report)
	}
	after, err := lib.get(ctx, "android-note")
	if err != nil || after == nil || after.Body != "桌面正文" {
		t.Fatalf("本地内容不该被旧导出覆盖: %+v, %v", after, err)
	}
}
