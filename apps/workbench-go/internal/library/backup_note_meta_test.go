package library

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/mail"
)

// 标签 / 别名 / 视图 / 类型 / 核实记录都要随 .kfbackup 往返（v15）。
// 只测库层 catalog 不够——真正会丢数据的是采集与写包那一段。
func TestNoteMetaSurvivesKfBackup(t *testing.T) {
	source, dir := newDocumentLibrary(t)
	ctx := t.Context()
	// 标签
	if _, err := source.CreateTag(ctx, "工作/会议", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetNoteTags(ctx, "note-active", []string{"工作/会议"}, 2); err != nil {
		t.Fatal(err)
	}
	// 别名
	if err := source.AddNoteAlias(ctx, "note-active", "周会", 3); err != nil {
		t.Fatal(err)
	}
	// 视图
	if err := source.CreateNoteView(ctx, NoteView{ID: "v1", Name: "在读", Kind: "table"}, 4); err != nil {
		t.Fatal(err)
	}
	// 类型 + 核实
	if err := source.CreateNoteType(ctx, NoteType{ID: "t1", Name: "书", PropertyIDs: "[]"}, 5); err != nil {
		t.Fatal(err)
	}
	due := int64(1000)
	if _, err := source.SetVerification(ctx, Verification{
		TargetKind: "note", TargetID: "note-active", State: "verified", DueAt: &due,
	}, 6); err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))

	var output bytes.Buffer
	if err := source.WriteSystemBackupV4(ctx, &output, dir, time.UnixMilli(7)); err != nil {
		t.Fatalf("写备份：%v", err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
	if err != nil {
		t.Fatalf("读备份包：%v", err)
	}
	// 版本下界比较：后续再加数据会把版本继续抬高，用「恰好等于 15」会在那时失效。
	if backup.SchemaVersion < 15 || len(backup.NoteMeta) == 0 {
		t.Fatalf("五类数据应随 v15+ 包写入，得到 v%d", backup.SchemaVersion)
	}
	// 供前端「反向互通」用例使用：那份包必须是**真 v15**。
	// 不能复用 KF_GO_SQLITE_BACKUP_FIXTURE——那条变量归 v11 用例所有，
	// 我第一版复用了它，前端拿到的是 v11 包，而当时的断言被 if 包着，
	// 于是「反向互通已验证」这个结论其实一条断言都没跑。
	if dest := os.Getenv("KF_GO_V15_BACKUP_FIXTURE"); dest != "" {
		writeFixtureFile(t, dest, output.Bytes())
	}

	targetDir := t.TempDir()
	target, err := Create(ctx, filepath.Join(targetDir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := mail.EnsureSchema(ctx, target.db); err != nil {
		t.Fatal(err)
	}
	if _, err := target.RestoreCoreBackup(ctx, backup, targetDir); err != nil {
		t.Fatalf("恢复：%v", err)
	}
	// 逐类验证回来了。
	tags, err := target.ListTags(ctx)
	if err != nil || len(tags) == 0 {
		t.Fatalf("标签应恢复：%+v, %v", tags, err)
	}
	got, err := target.NativeNoteTags(ctx, "note-active")
	if err != nil || len(got) == 0 {
		t.Fatalf("标签关联应恢复：%+v, %v", got, err)
	}
	aliases, err := target.NoteAliases(ctx, "note-active")
	if err != nil || len(aliases) == 0 {
		t.Fatalf("别名应恢复：%+v, %v", aliases, err)
	}
	views, err := target.ListNoteViews(ctx)
	if err != nil || len(views) == 0 {
		t.Fatalf("视图应恢复：%+v, %v", views, err)
	}
	types, err := target.ListNoteTypes(ctx)
	if err != nil || len(types) == 0 {
		t.Fatalf("类型应恢复：%+v, %v", types, err)
	}
	verification, err := target.GetVerification(ctx, "note", "note-active", 8)
	if err != nil || verification.State != "verified" {
		t.Fatalf("核实状态应恢复：%+v, %v", verification, err)
	}
}

// 目标库已有同名同路径但 id 不同的标签时，笔记的标签关联必须仍然恢复。
//
// 这是恢复端最容易漏的一处：按 path 去重会跳过该标签，而后面的关联仍用包里
// 的旧 id 去插，可达性检查失败后整条被跳过——用户恢复完发现笔记一个标签都没了，
// 回执上却只写「已存在，跳过」，看不出丢了什么。
func TestNoteMetaRestoreMapsTagIDsWhenPathExists(t *testing.T) {
	ctx := t.Context()
	source, dir := newDocumentLibrary(t)
	// 包里的标签 id 是自动生成的，与目标库必然不同——正是要复现的场景。
	if _, err := source.CreateTag(ctx, "工作/会议", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := source.SetNoteTags(ctx, "note-active", []string{"工作/会议"}, 2); err != nil {
		t.Fatal(err)
	}
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	var output bytes.Buffer
	if err := source.WriteSystemBackupV4(ctx, &output, dir, time.UnixMilli(9)); err != nil {
		t.Fatalf("写备份：%v", err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
	if err != nil || len(backup.NoteMeta) == 0 {
		t.Fatalf("读备份包：%v", err)
	}

	target, targetDir := newDocumentLibrary(t)
	// 目标库先放一个**同路径但 id 不同**的标签。
	//
	// 不能用 CreateTag：标签 id 是按路径确定性散列出来的（hashTagPath），
	// 同一路径建两次拿到同一个 id，那样根本造不出「id 不同」这个条件——
	// 我第一版就是这么写的，用例在退化实现下照样通过，属于伪证据。
	// 真实形成方式是跨机各自建过、或 id 规则变过一次，所以这里直接写库。
	existingID := "tag-legacy-id-different"
	if _, err := target.db.ExecContext(ctx,
		"INSERT INTO tags (id, path, parent_id, created_at, updated_at) VALUES (?, ?, NULL, 100, 100)",
		existingID, "工作/会议"); err != nil {
		t.Fatalf("预置目标库标签: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.RestoreCoreBackup(ctx, backup, targetDir); err != nil {
		t.Fatalf("恢复：%v", err)
	}
	// 关键断言：关联落在**本库那个 id**上，而不是被跳过。
	// 目标夹具库的笔记本来就带「活动」标签，所以这里只要求「工作/会议」也在，
	// 且它指向的是本库已有的那个 id（不是包里那个）。
	got, err := target.NativeNoteTags(ctx, "note-active")
	if err != nil {
		t.Fatalf("读标签关联：%v", err)
	}
	if !slices.Contains(got, "工作/会议") {
		t.Fatalf("同名不同 id 时关联必须仍写进本库那个标签，得到 %v（关联被整条跳过）", got)
	}
	// 用 id 侧再确认一次：note_tags 里指向的必须是本库 id，而不是包里那个 id。
	var mapped int
	if err := target.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM note_tags WHERE note_id = ? AND tag_id = ?", "note-active", existingID).Scan(&mapped); err != nil {
		t.Fatal(err)
	}
	if mapped != 1 {
		t.Fatalf("关联必须落在本库 id %s 上，得到 %d 条", existingID, mapped)
	}
	// 且不能出现第二个同路径标签（会造成层级树里两条「工作/会议」）。
	var samePath int
	if err := target.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM tags WHERE path = ?", "工作/会议").Scan(&samePath); err != nil {
		t.Fatal(err)
	}
	if samePath != 1 {
		t.Fatalf("同路径标签只应有一条，得到 %d", samePath)
	}
}
