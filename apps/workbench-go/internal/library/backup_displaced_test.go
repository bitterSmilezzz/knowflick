package library

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
)

// 被「采用远端」覆盖掉的本地历史必须随备份往返（v16）。
//
// 为什么单独立一条：这些行是用户**真正丢掉**的那一版内容，
// 之前只在库里可查、备份带不走——换台机器就永久丢失。
// 用例走真实备份字节（WriteSystemBackupV4 → ReadSystemBackup → RestoreCoreBackup），
// 而不是只测编码函数。
func TestDisplacedRevisionsSurviveBackupRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, dir := newDocumentLibrary(t)
	// 导出会读附件字节：夹具库引用了附件但没落盘，这里补上（与其它导出用例同一前置）。
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	if _, err := source.BackfillSyncState(ctx, 100); err != nil {
		t.Fatal(err)
	}
	note, err := source.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := source.Upsert(ctx, Note{ID: "note-active", Title: "我写的那一版", Body: "我写的正文"}, note.Revision, 150); err != nil {
		t.Fatal(err)
	}
	// 采用远端：本地那一版被挪进侧车表。
	tx, err := source.db.BeginTx(ctx, nil)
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
	items, err := source.ListDisplacedRevisions(ctx, 0, 0)
	if err != nil || len(items) != 1 {
		t.Fatalf("前置没满足：应有一条被覆盖修订，得到 %+v, %v", items, err)
	}

	// 导出：必须抬到 v16 并带上这份文件。
	var out bytes.Buffer
	if err := source.WriteSystemBackupV4(ctx, &out, dir, time.UnixMilli(400)); err != nil {
		t.Fatalf("导出: %v", err)
	}
	restored, err := archive.ReadSystemBackup(out.Bytes())
	if err != nil {
		t.Fatalf("读回: %v", err)
	}
	if restored.SchemaVersion != 16 {
		t.Fatalf("有被覆盖历史时应抬到 v16，得到 v%d", restored.SchemaVersion)
	}
	if len(restored.DisplacedRevisions) == 0 {
		t.Fatal("包内应带上被覆盖的笔记修订")
	}

	// 恢复到空库：侧车表里必须真的写回去。
	target, targetDir := emptyTargetLibrary(t)
	counts, err := target.RestoreCoreBackup(ctx, restored, targetDir)
	if err != nil {
		t.Fatalf("恢复: %v", err)
	}
	_ = counts
	var title, body string
	if err := target.db.QueryRowContext(ctx,
		"SELECT title, body_md FROM sync_displaced_revisions WHERE note_id = ? AND revision = ?",
		"note-active", 2).Scan(&title, &body); err != nil {
		t.Fatalf("恢复后被覆盖历史应能查到: %v", err)
	}
	if title != "我写的那一版" || body != "我写的正文" {
		t.Fatalf("被覆盖内容应原样往返，得到 %q / %q", title, body)
	}
	// 条数也要对上：清单声明与实际一致（否则读取端会报「数量与包内实际不一致」）。
	var raw []json.RawMessage
	if err := json.Unmarshal(restored.DisplacedRevisions, &raw); err != nil || len(raw) != 1 {
		t.Fatalf("包内条数应为 1，得到 %d, %v", len(raw), err)
	}
}
