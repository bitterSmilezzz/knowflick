package library

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/media"
)

func TestCaptureDatabaseBackupSnapshots(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	empty, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || empty.SnapshotsError != nil || string(empty.Snapshots) != "[]" {
		t.Fatalf("空快照应编码为数组，得到 %s，采集错误 %v，快照错误 %v", empty.Snapshots, err, empty.SnapshotsError)
	}

	first, err := lib.SaveSnapshot(ctx, dir, "material-active", 1, snapshotFixtureHTML, snapshotFixtureText)
	if err != nil {
		t.Fatal(err)
	}
	second, err := lib.SaveSnapshot(ctx, dir, "material-active", 2, "<p>第二版</p>", "")
	if err != nil {
		t.Fatal(err)
	}
	captured, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.SnapshotsError != nil {
		t.Fatalf("采集网页快照失败，采集错误 %v，快照错误 %v", err, captured.SnapshotsError)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(captured.Snapshots, &rows); err != nil || len(rows) != 2 {
		t.Fatalf("期望两条网页快照记录，得到 %s (%v)", captured.Snapshots, err)
	}
	for i, info := range []SnapshotInfo{second, first} {
		var textPath any
		if info.TextPath != "" {
			textPath = info.TextPath
		}
		want := map[string]any{
			"sourceId": info.MaterialID, "capturedAt": info.CapturedAt, "contentHash": info.ContentHash,
			"htmlPath": info.HTMLPath, "textPath": textPath,
		}
		if len(rows[i]) != len(want) {
			t.Fatalf("网页快照字段数不符，得到 %v", rows[i])
		}
		for key, value := range want {
			encoded, err := json.Marshal(value)
			if err != nil || !bytes.Equal(rows[i][key], encoded) {
				t.Fatalf("网页快照字段 %s = %s，期望 %s (%v)", key, rows[i][key], encoded, err)
			}
		}
	}
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	var output bytes.Buffer
	if err := lib.WriteSystemBackupV4(ctx, &output, dir, time.UnixMilli(3)); err != nil {
		t.Fatal(err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
	if err != nil || !bytes.Equal(backup.Snapshots, captured.Snapshots) {
		t.Fatalf("桌面采集和 snapshots.json 的输出不一致，得到 %s (%v)", backup.Snapshots, err)
	}
}

func TestCaptureDatabaseBackupReportsSnapshotReadError(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	if _, err := lib.db.ExecContext(ctx, "INSERT INTO source_snapshots VALUES ('material-active', '非法抓取时间', 'hash', 'media/snapshot/body.html', NULL)"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || len(snapshot.Materials) == 0 || snapshot.Snapshots != nil || snapshot.SnapshotsError == nil ||
		!strings.Contains(*snapshot.SnapshotsError, "网页快照读取失败") {
		t.Fatalf("快照读取错误应单独报告，快照为 %s，错误 %v，采集错误 %v", snapshot.Snapshots, snapshot.SnapshotsError, err)
	}
}

func TestSnapshotMediaPathsIncludesTrashAndDeduplicates(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	info, err := lib.SaveSnapshot(ctx, dir, "material-active", 1, snapshotFixtureHTML, snapshotFixtureText)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, `INSERT INTO source_snapshots VALUES
		(?, 2, ?, ?, ?), (?, 3, ?, ?, '')`,
		info.MaterialID, info.ContentHash, info.HTMLPath, info.TextPath, info.MaterialID, info.ContentHash, info.HTMLPath); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(ctx, filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	want := []string{info.HTMLPath, info.TextPath}
	slices.Sort(want)
	paths, err := reader.SnapshotMediaPaths(ctx)
	if err != nil || !slices.Equal(paths, want) {
		t.Fatalf("快照路径 = %v，期望 %v (%v)", paths, want, err)
	}
	if deleted, err := lib.DeleteMaterial(ctx, info.MaterialID, 4); err != nil || !deleted {
		t.Fatalf("删除来源素材 = %v (%v)", deleted, err)
	}
	paths, err = reader.SnapshotMediaPaths(ctx)
	if err != nil || !slices.Equal(paths, want) {
		t.Fatalf("回收站快照路径 = %v，期望 %v (%v)", paths, want, err)
	}
}

func TestRestoreSnapshotsSnapshotRoundTrip(t *testing.T) {
	ctx := t.Context()
	source, sourceDir := newDocumentLibrary(t)
	first, err := source.SaveSnapshot(ctx, sourceDir, "material-active", 1, snapshotFixtureHTML, snapshotFixtureText)
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.SaveSnapshot(ctx, sourceDir, "material-active", 2, "<p>第二版</p>", "")
	if err != nil {
		t.Fatal(err)
	}
	captured, err := source.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.SnapshotsError != nil {
		t.Fatalf("采集网页快照失败，采集错误 %v，快照错误 %v", err, captured.SnapshotsError)
	}
	paths, err := source.SnapshotMediaPaths(ctx)
	if err != nil || len(paths) != 3 {
		t.Fatalf("期望三个待恢复的快照文件，得到 %v (%v)", paths, err)
	}
	target, targetDir := newDocumentLibrary(t)
	for _, path := range paths {
		body, err := media.Read(sourceDir, path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := media.Restore(targetDir, path, body); err != nil {
			t.Fatal(err)
		}
	}
	if inserted, skipped, err := target.RestoreSnapshotsSnapshot(ctx, captured.Snapshots); err != nil || inserted != 2 || skipped != 0 {
		t.Fatalf("首次恢复得到新增 %d、跳过 %d (%v)", inserted, skipped, err)
	}
	if inserted, skipped, err := target.RestoreSnapshotsSnapshot(ctx, captured.Snapshots); err != nil || inserted != 0 || skipped != 2 {
		t.Fatalf("重复恢复得到新增 %d、跳过 %d (%v)", inserted, skipped, err)
	}
	if got := snapshotRowCount(t, target.db, "source_snapshots"); got != 2 {
		t.Fatalf("恢复后的快照记录数 = %d", got)
	}
	for _, info := range []SnapshotInfo{first, second} {
		want, err := source.ReadSnapshot(ctx, sourceDir, info.MaterialID, info.CapturedAt)
		if err != nil {
			t.Fatal(err)
		}
		got, err := target.ReadSnapshot(ctx, targetDir, info.MaterialID, info.CapturedAt)
		if err != nil || got != want {
			t.Fatalf("恢复后的快照行或正文字节不符，得到 %+v，期望 %+v (%v)", got, want, err)
		}
	}
}

func TestRestoreSnapshotsSnapshotRejectsWithoutWriting(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	if _, err := media.Restore(dir, "media/snapshot/body.html", []byte(snapshotFixtureHTML)); err != nil {
		t.Fatal(err)
	}
	const valid = `{"sourceId":"material-active","capturedAt":1,"contentHash":"hash","htmlPath":"media/snapshot/body.html","textPath":null}`
	for _, tc := range []struct{ name, record, message string }{
		{"MissingHTML", `{"sourceId":"material-active","capturedAt":2,"contentHash":"hash","htmlPath":"media/snapshot/missing.html"}`, "网页快照正文文件不存在（media/snapshot/missing.html）"},
		{"MissingText", `{"sourceId":"material-active","capturedAt":2,"contentHash":"hash","htmlPath":"media/snapshot/body.html","textPath":"media/snapshot/missing.txt"}`, "网页快照提取文本文件不存在"},
		{"MissingField", `{"sourceId":"material-active","capturedAt":2,"htmlPath":"media/snapshot/body.html"}`, "网页快照记录格式无效"},
		{"EscapingHTMLPath", `{"sourceId":"material-active","capturedAt":2,"contentHash":"hash","htmlPath":"media/snapshot/../body.html"}`, "网页快照记录格式无效"},
		{"EscapingTextPath", `{"sourceId":"material-active","capturedAt":2,"contentHash":"hash","htmlPath":"media/snapshot/body.html","textPath":"../body.txt"}`, "网页快照记录格式无效"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := json.RawMessage("[" + valid + "," + tc.record + "]")
			if inserted, skipped, err := lib.RestoreSnapshotsSnapshot(ctx, data); err == nil || !strings.Contains(err.Error(), tc.message) || inserted != 0 || skipped != 0 {
				t.Fatalf("应拒绝恢复且返回中文错误 %q，得到新增 %d、跳过 %d (%v)", tc.message, inserted, skipped, err)
			}
			if got := snapshotRowCount(t, lib.db, "source_snapshots"); got != 0 {
				t.Fatalf("恢复失败后应有 0 行，得到 %d", got)
			}
		})
	}
	t.Run("RollbackOnInsertError", func(t *testing.T) {
		if _, err := lib.db.ExecContext(ctx, `CREATE TRIGGER reject_second_snapshot BEFORE INSERT ON source_snapshots
			WHEN NEW.captured_at = 2 BEGIN SELECT RAISE(ABORT, '故意拒绝第二条快照'); END`); err != nil {
			t.Fatal(err)
		}
		second := strings.Replace(valid, `"capturedAt":1`, `"capturedAt":2`, 1)
		data := json.RawMessage("[" + valid + "," + second + "]")
		if inserted, skipped, err := lib.RestoreSnapshotsSnapshot(ctx, data); err == nil || !strings.Contains(err.Error(), "恢复网页快照失败") || inserted != 0 || skipped != 0 {
			t.Fatalf("应撤销整批写入，得到新增 %d、跳过 %d (%v)", inserted, skipped, err)
		}
		if got := snapshotRowCount(t, lib.db, "source_snapshots"); got != 0 {
			t.Fatalf("恢复回滚后应有 0 行，得到 %d", got)
		}
	})
}

func TestDatabaseBackupSnapshotsOnReadOnlyLegacyLibrary(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	if _, err := lib.db.ExecContext(ctx, "DROP TABLE source_snapshots"); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(ctx, filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	paths, err := reader.SnapshotMediaPaths(ctx)
	if err != nil || paths == nil || len(paths) != 0 {
		t.Fatalf("老库快照路径应为空数组，得到 %#v (%v)", paths, err)
	}
	captured, err := reader.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.SnapshotsError != nil || string(captured.Snapshots) != "[]" {
		t.Fatalf("老库快照应为空数组，得到 %s，快照错误 %v，采集错误 %v", captured.Snapshots, captured.SnapshotsError, err)
	}
}
