package library

import (
	"bytes"
	"path/filepath"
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
