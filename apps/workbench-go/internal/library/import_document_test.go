package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/mail"
	"knowflick.local/workbench-go/internal/media"
)

type documentMetadata struct {
	MIME       string `json:"mime"`
	FileName   string `json:"fileName"`
	FileSha256 string `json:"fileSha256"`
}

func newDocumentLibrary(t *testing.T) (*Library, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "knowflick.db")
	if err := BuildFixtureLibrary(t.Context(), dbPath); err != nil {
		t.Fatal(err)
	}
	lib, err := OpenForWrite(t.Context(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	return lib, dir
}

// 真实字节、元数据与规范素材行：原文必须与传入字节逐字节一致，fileSha256 是小写十六进制。
func TestImportDocumentStoresExactOriginalAndMetadata(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	payload := []byte("%PDF-1.7\n原文 测试 文档\x00\xff\xfe bytes")
	sum := sha256.Sum256(payload)
	item, err := lib.ImportDocument(t.Context(), dir, "  ../../季度 报告.pdf  ", "", "  季度正文  ", payload, 1700000002000)
	if err != nil {
		t.Fatal(err)
	}
	if item.SourceType != "document" || item.RawText != "  季度正文  " || item.MediaSizeBytes != int64(len(payload)) ||
		item.MediaPath == nil || !strings.HasPrefix(*item.MediaPath, "media/document/") || !strings.HasSuffix(*item.MediaPath, ".pdf") {
		t.Fatalf("canonical material: %+v", item)
	}
	if item.Title != "季度 报告" || item.InboxStatus != "inbox" || item.CreatedAt != 1700000002000 {
		t.Fatalf("canonical material fields: %+v", item)
	}
	var metadata documentMetadata
	if err := json.Unmarshal([]byte(item.MetadataJSON), &metadata); err != nil {
		t.Fatal(err)
	}
	if metadata.MIME != "application/pdf" || metadata.FileName != "季度 报告.pdf" || metadata.FileSha256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("metadata: %+v", metadata)
	}
	stored, err := media.Read(dir, *item.MediaPath)
	if err != nil || !bytes.Equal(stored, payload) {
		t.Fatalf("stored bytes differ from the original: %d, %v", len(stored), err)
	}
	loaded, err := lib.GetMaterial(t.Context(), item.ID)
	if err != nil || loaded.MediaPath == nil || *loaded.MediaPath != *item.MediaPath || loaded.RawText != item.RawText ||
		loaded.MediaSizeBytes != int64(len(payload)) || loaded.MetadataJSON != item.MetadataJSON {
		t.Fatalf("stored row differs from the returned material: %+v, %v", loaded, err)
	}
}

// 扫描件没有可提取文字：仍要导入，正文用中文占位，原件照常保存。
func TestImportDocumentKeepsScannedDocumentWithPlaceholder(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	payload := []byte("scanned-pdf-bytes")
	for _, text := range []string{"", "   \n\t "} {
		item, err := lib.ImportDocument(t.Context(), dir, "扫描件.pdf", "扫描件", text, payload, 1700000003000)
		if err != nil {
			t.Fatalf("blank text must still import: %v", err)
		}
		if strings.TrimSpace(item.RawText) == "" || !strings.Contains(item.RawText, "扫描件") {
			t.Fatalf("placeholder text missing: %q", item.RawText)
		}
		if _, err := media.Read(dir, *item.MediaPath); err != nil {
			t.Fatalf("original missing after blank-text import: %v", err)
		}
	}
}

// 不同文件即使正文完全相同也要各自保留：Go 不按正文去重，交给前端按 fileName + fileSha256 判断。
func TestImportDocumentKeepsDifferentFilesWithSameText(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	text := "同名扫描件的正文相同"
	for _, data := range [][]byte{[]byte("first-bytes"), []byte("second-bytes")} {
		item, err := lib.ImportDocument(t.Context(), dir, "报告.pdf", "报告", text, data, 1700000004000)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := media.Read(dir, *item.MediaPath)
		if err != nil || !bytes.Equal(stored, data) {
			t.Fatalf("distinct file lost: %q, %v", *item.MediaPath, err)
		}
	}
}

func TestImportDocumentRejectsOversizeAndDisallowedFormats(t *testing.T) {
	db := openImportDB(t)
	lib := &Library{db: db, writable: true}
	dir := t.TempDir()
	for _, name := range []string{"表格.xlsx", "旧版.doc", "压缩.zip", "没有扩展名", "图片.png"} {
		if _, err := lib.ImportDocument(t.Context(), dir, name, "标题", "正文", []byte("bytes"), 100); err == nil {
			t.Fatalf("accepted disallowed format %q", name)
		}
	}
	// 文件名只影响元数据展示：目录段被剥掉、落盘名随机；控制字符与占位名必须拒绝。
	for _, name := range []string{"..", ".", " \x01隐藏.pdf", strings.Repeat("长", 80) + ".pdf"} {
		if _, err := lib.ImportDocument(t.Context(), dir, name, "标题", "正文", []byte("bytes"), 100); err == nil {
			t.Fatalf("accepted unsafe file name %q", name)
		}
	}
	// 大小按真实字节（解码后）判断，不是文件名或调用方自报。
	oversize := make([]byte, media.MaxDocument+1)
	if _, err := lib.ImportDocument(t.Context(), dir, "大文件.pdf", "标题", "正文", oversize, 100); err == nil || !strings.Contains(err.Error(), "32 MiB") {
		t.Fatalf("oversize accepted: %v", err)
	}
	if _, err := lib.ImportDocument(t.Context(), dir, "空.pdf", "标题", "正文", nil, 100); err == nil {
		t.Fatal("empty document accepted")
	}
	files, err := os.ReadDir(filepath.Join(dir, "media", "document"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("rejected imports left files: %v", files)
	}
}

// 附件关联失败时素材行与全文索引都必须回滚，且不留下可见文件。
func TestImportDocumentRollsBackOnAttachmentFailure(t *testing.T) {
	db := openImportDB(t)
	lib := &Library{db: db, writable: true}
	dir := t.TempDir()
	if _, err := db.Exec("CREATE TRIGGER reject_document BEFORE UPDATE OF media_path ON materials BEGIN SELECT RAISE(ABORT, '测试拒绝文档关联'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportDocument(t.Context(), dir, "冻结.pdf", "冻结", "正文", []byte("pdf-bytes"), 100); err == nil || !strings.Contains(err.Error(), "测试拒绝文档关联") {
		t.Fatalf("document import failure: %v", err)
	}
	files, err := os.ReadDir(filepath.Join(dir, "media", "document"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("failed import left files: %v", files)
	}
	var records, indexed int
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM materials), (SELECT COUNT(*) FROM fts_materials)").Scan(&records, &indexed); err != nil || records != 0 || indexed != 0 {
		t.Fatalf("failed import left records: %d indexed %d, %v", records, indexed, err)
	}
}

// 导出 → 校验 → 恢复到空库 → 读回原文：走的是正式 .kfbackup 读写两条路径。
func TestDocumentOriginalSurvivesBackupRestore(t *testing.T) {
	lib, sourceDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(sourceDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(sourceDir, "media/ink/note.json"), []byte("{\"strokes\":[]}"))
	payload := []byte("%PDF-1.7 backup round trip \x00\xff")
	item, err := lib.ImportDocument(context.Background(), sourceDir, "备份 文档.pdf", "备份文档", "备份正文", payload, 1700000005000)
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := lib.WriteSystemBackupV4(context.Background(), &output, sourceDir, time.UnixMilli(1700000005000)); err != nil {
		t.Fatal(err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(backup.Media[*item.MediaPath], payload) {
		t.Fatalf("backup dropped the document original: %v", backup.Media)
	}
	// 笔记正文引用文档原件时也要被采集：白名单扩展后附件清单不能只靠素材行。
	referenced := "media/document/note-referenced.docx"
	writeFixtureFile(t, filepath.Join(sourceDir, referenced), []byte("docx-bytes"))
	note := Note{ID: "note-doc-ref", Title: "引用文档的笔记", Body: "![文档](" + referenced + ")", CreatedAt: 1700000006000, UpdatedAt: 1700000006000}
	if _, err := lib.Upsert(context.Background(), note, 0, 1700000006000); err != nil {
		t.Fatal(err)
	}
	var second bytes.Buffer
	if err := lib.WriteSystemBackupV4(context.Background(), &second, sourceDir, time.UnixMilli(1700000007000)); err != nil {
		t.Fatal(err)
	}
	withNote, err := archive.ReadSystemBackup(second.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(withNote.Media[referenced], []byte("docx-bytes")) {
		t.Fatalf("note reference was not collected: %v", withNote.Media)
	}
	restoreDir := t.TempDir()
	restoreDB := filepath.Join(restoreDir, "knowflick.db")
	empty, err := Create(t.Context(), restoreDB)
	if err != nil {
		t.Fatal(err)
	}
	// 真实用户的库由桌面端建出，邮箱表结构是在的；恢复流程会写入邮箱快照。
	if err := mail.EnsureSchema(t.Context(), empty.db); err != nil {
		t.Fatal(err)
	}
	if err := empty.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenForWrite(context.Background(), restoreDB)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	// 目标库没有原附件；恢复若只搬素材行就会留下指向空文件的 mediaPath。
	counts, err := restored.RestoreCoreBackup(context.Background(), backup, restoreDir)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Media != 3 {
		t.Fatalf("restore did not place every attachment: %+v", counts)
	}
	loaded, err := restored.GetMaterial(context.Background(), item.ID)
	if err != nil || loaded.MediaPath == nil || loaded.MediaSizeBytes != int64(len(payload)) || loaded.MetadataJSON != item.MetadataJSON {
		t.Fatalf("restored material row: %+v, %v", loaded, err)
	}
	stored, err := media.Read(restoreDir, *loaded.MediaPath)
	if err != nil || !bytes.Equal(stored, payload) {
		t.Fatalf("restored original differs: %d bytes, %v", len(stored), err)
	}
}

// 旧库 / 旧备份里的纯文本文档没有原件，恢复时不能被凭空造出附件。
func TestLegacyTextOnlyDocumentRestoreDoesNotSynthesizeOriginal(t *testing.T) {
	dir := t.TempDir()
	repo, err := Create(t.Context(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	legacy := backupMaterial{ID: "legacy-doc", SourceType: "document", Title: "旧文档", RawText: "旧正文", ContentHash: "hash", MetadataJSON: "{}", InboxStatus: "inbox", CreatedAt: 1, UpdatedAt: 1}
	if _, err := repo.RestoreMaterial(context.Background(), false, nil, legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "media")); !os.IsNotExist(err) {
		t.Fatalf("legacy restore created a media directory: %v", err)
	}
	loaded, err := repo.GetMaterial(context.Background(), "legacy-doc")
	if err != nil || loaded.MediaPath != nil || loaded.MediaSizeBytes != 0 {
		t.Fatalf("legacy row should stay without an original: %+v, %v", loaded, err)
	}
}
