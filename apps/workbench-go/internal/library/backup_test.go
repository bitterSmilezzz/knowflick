package library

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWriteSystemBackupV4FromSeededLibrary 验证备份包的结构与失败语义。
//
// 为什么不再跟 Rust 的产物逐字节比对：Rust 壳已随 ADR-0042 删除，
// 它的参考输出（knowflick.json）永远拿不到了——那条断言只能是永远跳过。
// 现在改成「对着 Go 自己造的夹具断言 Go 自己的产物」，守的是**当前实现**的契约：
// 缺附件必须中止、损坏字段必须中止、附件字节不能变、回收站与 R4 必须带上。
func TestWriteSystemBackupV4FromSeededLibrary(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	if err := BuildFixtureLibrary(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	repo, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })

	material := []byte{0x89, 0x50, 0x4e, 0x47, 0xff}
	ink := []byte(`{"strokes":[]}`)
	writeFixtureFile(t, filepath.Join(dir, "media", "image", "material.png"), material)
	writeFixtureFile(t, filepath.Join(dir, "search_history.json"), []byte(`["迁移测试","备份"]`))
	writeFixtureFile(t, filepath.Join(dir, "settings.json"), []byte(`{"ui":{"theme":"dark"},"sync":{"password":"fixture-value","username":"demo"}}`))
	var output bytes.Buffer
	at := time.UnixMilli(1_700_000_000_123)
	if err := repo.WriteSystemBackupV4(t.Context(), &output, dir, at); err == nil || !strings.Contains(err.Error(), "media/ink/note.json") || output.Len() != 0 {
		t.Fatalf("missing attachment should abort the export before writing: %v", err)
	}
	writeFixtureFile(t, filepath.Join(dir, "media", "ink", "note.json"), ink)
	if err := repo.WriteSystemBackupV4(t.Context(), &output, dir, at); err != nil {
		t.Fatal(err)
	}

	reader, err := zip.NewReader(bytes.NewReader(output.Bytes()), int64(output.Len()))
	if err != nil {
		t.Fatal(err)
	}
	// 每一类权威数据都要有对应文件，且内容是合法 JSON。
	for _, name := range []string{
		"cards.json", "materials.json", "artifacts.json", "note_revisions.json",
		"subscriptions.json", "mail.json", "review_history.json", "deleted_records.json",
		"knowledge_bases.json", "r4.json",
	} {
		data := readZIPFixtureFile(t, reader, name)
		var decoded any
		if err := json.Unmarshal(data, &decoded); err != nil {
			t.Fatalf("%s is not valid JSON: %v", name, err)
		}
	}
	assertZIPContains(t, reader, "cards.json", "card-active")
	assertZIPContains(t, reader, "materials.json", "material-active")
	assertZIPContains(t, reader, "artifacts.json", "artifact-active")
	assertZIPContains(t, reader, "r4.json", "projects")
	if !bytes.Equal(readZIPFixtureFile(t, reader, "media/image/material.png"), material) ||
		!bytes.Equal(readZIPFixtureFile(t, reader, "media/ink/note.json"), ink) {
		t.Fatal("attachment bytes changed during export")
	}
	if dest := os.Getenv("KF_GO_SQLITE_BACKUP_FIXTURE"); dest != "" {
		writeFixtureFile(t, dest, output.Bytes())
	}

	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = writer.Close() })
	for _, statement := range []struct{ corrupt, repair, expected string }{
		{`UPDATE cards SET tags_json='[null]' WHERE id='card-active'`, `UPDATE cards SET tags_json='[]' WHERE id='card-active'`, "卡片"},
		{`UPDATE cards SET links_json='[{"title":null}]' WHERE id='card-active'`, `UPDATE cards SET links_json='[]' WHERE id='card-active'`, "卡片"},
		{`UPDATE notes SET tags_json='null' WHERE id='note-active'`, `UPDATE notes SET tags_json='[]' WHERE id='note-active'`, "笔记"},
		{`UPDATE artifacts SET source_note_ids='[' WHERE id='artifact-active'`, `UPDATE artifacts SET source_note_ids='[]' WHERE id='artifact-active'`, "产物"},
	} {
		execute(t, writer, statement.corrupt)
		output.Reset()
		err := repo.WriteSystemBackupV4(t.Context(), &output, dir, at)
		if err == nil || !strings.Contains(err.Error(), statement.expected) || output.Len() != 0 {
			t.Fatalf("invalid SQLite fields should abort the export before writing: %v", err)
		}
		execute(t, writer, statement.repair)
	}
}

// assertZIPContains 断言包里某个 JSON 文件里出现了给定的标识。
func assertZIPContains(t *testing.T, reader *zip.Reader, name, needle string) {
	t.Helper()
	data := readZIPFixtureFile(t, reader, name)
	if !strings.Contains(string(data), needle) {
		t.Fatalf("%s does not contain %q: %s", name, needle, data)
	}
}

func readFixtureFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func writeFixtureFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readZIPFixtureFile(t *testing.T, reader *zip.Reader, name string) []byte {
	t.Helper()
	data, err := reader.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer data.Close()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(data); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
