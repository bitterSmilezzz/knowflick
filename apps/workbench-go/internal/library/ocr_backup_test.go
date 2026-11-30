package library

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/mail"
)

// emptyTargetLibrary 造一个只有表结构的空库：恢复要把内容放进去，不是覆盖已有数据。
func emptyTargetLibrary(t *testing.T) (*Library, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	created, err := Create(t.Context(), path)
	if err != nil {
		t.Fatalf("建目标空库: %v", err)
	}
	// 真实用户的库由桌面端建出，邮箱表结构是在的；这里补上同样的表。
	if err := mail.EnsureSchema(t.Context(), created.db); err != nil {
		t.Fatalf("建目标邮箱表: %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("关闭目标空库: %v", err)
	}
	lib, err := OpenForWrite(t.Context(), path)
	if err != nil {
		t.Fatalf("打开目标库: %v", err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	return lib, dir
}

// exportFixtureBackup 补齐夹具引用的附件并导出一次完整备份。
func exportFixtureBackup(t *testing.T, lib *Library, dir string, at int64) []byte {
	t.Helper()
	// 夹具引用的附件必须真实存在，否则导出会按设计中止。
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	var output bytes.Buffer
	if err := lib.WriteSystemBackupV4(t.Context(), &output, dir, time.UnixMilli(at)); err != nil {
		t.Fatalf("导出备份: %v", err)
	}
	return output.Bytes()
}

func backupManifestStats(t *testing.T, data []byte) (int, map[string]any) {
	t.Helper()
	backup, err := archive.ReadSystemBackup(data)
	if err != nil {
		t.Fatalf("校验备份包: %v", err)
	}
	var manifest struct {
		SchemaVersion int            `json:"schemaVersion"`
		Stats         map[string]any `json:"stats"`
	}
	if err := json.Unmarshal(backup.Manifest, &manifest); err != nil {
		t.Fatalf("解析清单: %v", err)
	}
	return manifest.SchemaVersion, manifest.Stats
}

// dropBackupEntry 从包里删掉一个条目，清单保持原样——模拟「声明了却没带文件」。
func dropBackupEntry(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("读备份包: %v", err)
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, file := range reader.File {
		if file.Name == name {
			continue
		}
		if err := writer.Copy(file); err != nil {
			t.Fatalf("复制条目 %s: %v", file.Name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("收尾: %v", err)
	}
	return output.Bytes()
}

// 采集：有纠错返回行与内容；无纠错返回空数组；空纠错文本不进包。
func TestOcrCorrectionsCapture(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	empty, err := lib.OCRCorrections(ctx)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("无纠错应返回空数组，得到 %#v (%v)", empty, err)
	}
	seedOCRText(t, lib, "rawtoken")
	if ok, err := lib.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "correctedtoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错: %v, %v", ok, err)
	}
	items, err := lib.OCRCorrections(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("应采集一条纠错，得到 %#v (%v)", items, err)
	}
	item := items[0]
	if item.OwnerKind != "material" || item.OwnerID != ocrMaterial || item.RelativePath != ocrImage || item.Page != 1 {
		t.Fatalf("纠错归属不符: %+v", item)
	}
	if item.CorrectedText != "correctedtoken" || item.Text != "rawtoken" || item.Provider != "vision" {
		t.Fatalf("纠错内容不符: %+v", item)
	}
	if item.Confidence == nil || *item.Confidence != 0.8 || item.UpdatedAt != 3 {
		t.Fatalf("置信度或更新时间不符: %+v", item)
	}
	// 空字符串纠错等价于「没有纠错」：SaveOCRCorrection 存的是 NULL，直接写 '' 也必须排除。
	if _, err := lib.db.ExecContext(ctx, "UPDATE ocr_texts SET corrected_text = '' WHERE owner_kind = 'material'"); err != nil {
		t.Fatal(err)
	}
	if items, err := lib.OCRCorrections(ctx); err != nil || len(items) != 0 {
		t.Fatalf("空纠错文本不应进包，得到 %#v (%v)", items, err)
	}
	// 共享工作台的采集入口必须与库层同一份数据，否则两条备份路径会各带一份。
	captured, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.OCRCorrectionsError != nil || string(captured.OCRCorrections) != "[]" {
		t.Fatalf("空纠错应编码为数组，得到 %s，纠错错误 %v，采集错误 %v", captured.OCRCorrections, captured.OCRCorrectionsError, err)
	}
}

// 回收站素材的纠错必须带上：OCR 检索被移除但纠错保留，恢复素材后还得能搜到。
func TestOcrCorrectionsIncludeDeletedMaterial(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "rawtoken")
	if ok, err := lib.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "recycledtoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错: %v, %v", ok, err)
	}
	if ok, err := lib.DeleteMaterial(ctx, ocrMaterial, 4); err != nil || !ok {
		t.Fatalf("软删除素材: %v, %v", ok, err)
	}
	items, err := lib.OCRCorrections(ctx)
	if err != nil || len(items) != 1 || items[0].CorrectedText != "recycledtoken" {
		t.Fatalf("回收站素材的纠错应随备份采集，得到 %#v (%v)", items, err)
	}
	captured, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.OCRCorrectionsError != nil {
		t.Fatalf("采集回收站纠错失败，采集错误 %v，纠错错误 %v", err, captured.OCRCorrectionsError)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(captured.OCRCorrections, &rows); err != nil || len(rows) != 1 {
		t.Fatalf("期望一条纠错记录，得到 %s (%v)", captured.OCRCorrections, err)
	}
}

// 纠错行读坏时不静默丢弃：上传回执单独报错；整包导出则中止，不生成「看着完整」的包。
func TestCaptureDatabaseBackupReportsOcrCorrectionReadError(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	// SQLite 列类型是动态的：把 REAL 列写成文本，扫描时就必然失败。
	if _, err := lib.db.ExecContext(ctx, `INSERT INTO ocr_texts
		(owner_kind, owner_id, relative_path, page, text, corrected_text, provider, confidence, status, created_at, updated_at)
		VALUES ('material', 'material-active', 'media/image/material.png', 1, 'rawtoken', 'broken', 'vision', '不是数值', 'done', 1, 2)`); err != nil {
		t.Fatal(err)
	}
	captured, err := lib.CaptureDatabaseSnapshot(ctx)
	if err != nil || len(captured.Materials) == 0 || captured.OCRCorrections != nil || captured.OCRCorrectionsError == nil ||
		!strings.Contains(*captured.OCRCorrectionsError, "文字识别纠错读取失败") {
		t.Fatalf("纠错读取错误应单独报告，得到纠错 %s，错误 %v，采集错误 %v", captured.OCRCorrections, captured.OCRCorrectionsError, err)
	}
	writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	var output bytes.Buffer
	if err := lib.WriteSystemBackupV4(ctx, &output, dir, time.UnixMilli(3)); err == nil ||
		!strings.Contains(err.Error(), "读取备份文字识别纠错失败") || output.Len() != 0 {
		t.Fatalf("读不出纠错时应中止导出，得到 %v，已写 %d 字节", err, output.Len())
	}
}

// v13 往返：建纠错 → 导出 → 空库恢复 → 纠错仍在且检索用纠错值。
func TestOcrCorrectionSurvivesBackupRestore(t *testing.T) {
	ctx := t.Context()
	source, sourceDir := newDocumentLibrary(t)
	seedOCRText(t, source, "rawtoken")
	if ok, err := source.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "correctedtoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错: %v, %v", ok, err)
	}
	data := exportFixtureBackup(t, source, sourceDir, 1700000900000)
	version, stats := backupManifestStats(t, data)
	// 版本下界比较：后续版本（15）仍含纠错，不该被判失败。
	if version < 13 {
		t.Fatalf("含纠错的包应是 v13，得到 %d", version)
	}
	if declared, ok := stats["ocrCorrections"].(float64); !ok || int(declared) != 1 {
		t.Fatalf("清单必须声明纠错条数 1，得到 %v", stats["ocrCorrections"])
	}
	backup, err := archive.ReadSystemBackup(data)
	if err != nil || len(backup.OCRCorrections) == 0 {
		t.Fatalf("读回纠错: %s (%v)", backup.OCRCorrections, err)
	}

	target, targetDir := emptyTargetLibrary(t)
	counts, err := target.RestoreCoreBackup(ctx, backup, targetDir)
	if err != nil {
		t.Fatalf("恢复备份: %v", err)
	}
	if counts.OCRCorrections != 1 || counts.OCRCorrectionsConflicts != 0 {
		t.Fatalf("恢复纠错计数: %+v", counts)
	}
	items, err := target.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(items) != 1 || items[0].CorrectedText != "correctedtoken" || items[0].Text != "rawtoken" ||
		items[0].Status != "done" || items[0].Provider != "vision" || items[0].Confidence == nil || *items[0].Confidence != 0.8 {
		t.Fatalf("恢复后的纠错行: %+v, %v", items, err)
	}
	assertOCRMatch(t, target, "correctedtoken", 1)
	assertOCRMatch(t, target, "rawtoken", 0)
	again, err := target.RestoreCoreBackup(ctx, backup, targetDir)
	if err != nil || again.OCRCorrections != 0 || again.OCRCorrectionsSkipped != 1 || again.OCRCorrectionsConflicts != 0 {
		t.Fatalf("重复恢复应跳过同一份纠错: %+v, %v", again, err)
	}
	// 目标库的 FTS 若曾缺失，同值恢复仍要重建——否则「纠错在、却搜不到」。
	if _, err := target.db.ExecContext(ctx, "DELETE FROM fts_ocr_texts"); err != nil {
		t.Fatal(err)
	}
	assertOCRMatch(t, target, "correctedtoken", 0)
	if _, err := target.RestoreOCRCorrections(ctx, backup.OCRCorrections); err != nil {
		t.Fatalf("重放纠错: %v", err)
	}
	assertOCRMatch(t, target, "correctedtoken", 1)
}

// 清单声明条数与包内不符：校验阶段就拒绝，不留「少带了一条纠错」的包。
func TestOcrCorrectionBackupRejectsDeclaredCountMismatch(t *testing.T) {
	ctx := t.Context()
	source, sourceDir := newDocumentLibrary(t)
	seedOCRText(t, source, "rawtoken")
	if ok, err := source.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "correctedtoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错: %v, %v", ok, err)
	}
	data := exportFixtureBackup(t, source, sourceDir, 1700001000000)
	if _, err := archive.ReadSystemBackup(data); err != nil {
		t.Fatalf("原包应校验通过: %v", err)
	}
	patched := rewriteBackupManifest(t, data, func(manifest map[string]any) {
		stats, ok := manifest["stats"].(map[string]any)
		if !ok {
			t.Fatal("清单缺少 stats")
		}
		stats["ocrCorrections"] = float64(2)
	})
	if _, err := archive.ReadSystemBackup(patched); err == nil ||
		!strings.Contains(err.Error(), "文字识别纠错") || !strings.Contains(err.Error(), "数量") {
		t.Fatalf("声明条数与包内不符应被拒绝，得到 %v", err)
	}
}

// 清单声明了 ocr_corrections.json、包里却没这个文件：报错，不静默当「没有纠错」。
func TestOcrCorrectionBackupRejectsDeclaredButMissingFile(t *testing.T) {
	ctx := t.Context()
	source, sourceDir := newDocumentLibrary(t)
	seedOCRText(t, source, "rawtoken")
	if ok, err := source.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "correctedtoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错: %v, %v", ok, err)
	}
	data := exportFixtureBackup(t, source, sourceDir, 1700001100000)
	if _, err := archive.ReadSystemBackup(data); err != nil {
		t.Fatalf("原包应校验通过: %v", err)
	}
	broken := dropBackupEntry(t, data, "ocr_corrections.json")
	if _, err := archive.ReadSystemBackup(broken); err == nil || !strings.Contains(err.Error(), "ocr_corrections.json") {
		t.Fatalf("声明有纠错文件但缺失应被拒绝，得到 %v", err)
	}
}

// 目标库已有同一主键的行、但还没有纠错：写纠错并在同一事务里重建该页 FTS。
func TestRestoreOcrCorrectionsAddsCorrectionToExistingRow(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "rawtoken")
	assertOCRMatch(t, lib, "rawtoken", 1)
	data := json.RawMessage(`[{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"restoredtoken","text":"rawtoken","provider":"vision","confidence":0.8,"updatedAt":3}]`)
	counts, err := lib.RestoreOCRCorrections(ctx, data)
	if err != nil || counts.Updated != 1 || counts.Inserted != 0 || counts.Conflicts != 0 {
		t.Fatalf("写纠错计数: %+v, %v", counts, err)
	}
	assertOCRMatch(t, lib, "restoredtoken", 1)
	assertOCRMatch(t, lib, "rawtoken", 0)
	items, err := lib.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(items) != 1 {
		t.Fatalf("读回纠错后的状态: %+v, %v", items, err)
	}
	// 目标库的识别历史属于它自己：引擎文本、提供方与状态都不该被恢复改写。
	if items[0].Text != "rawtoken" || items[0].Provider != "vision" || items[0].Status != "done" || items[0].CorrectedText != "restoredtoken" {
		t.Fatalf("恢复不应改写引擎结果: %+v", items[0])
	}
}

// 目标库没有这一行：先建行（status=done、文本/提供方/置信度照抄），再写纠错并重建 FTS。
func TestRestoreOcrCorrectionsInsertsMissingRow(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	data := json.RawMessage(`[{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/imported.png","page":1,"correctedText":"insertedtoken","text":"enginetoken","provider":"vision","confidence":0.25,"updatedAt":7}]`)
	counts, err := lib.RestoreOCRCorrections(ctx, data)
	if err != nil || counts.Inserted != 1 || counts.Updated != 0 || counts.Conflicts != 0 {
		t.Fatalf("新增纠错计数: %+v, %v", counts, err)
	}
	var status, text, provider string
	var confidence float64
	if err := lib.db.QueryRowContext(ctx, `SELECT status, text, provider, confidence FROM ocr_texts
		WHERE owner_kind = 'material' AND relative_path = 'media/image/imported.png'`).Scan(&status, &text, &provider, &confidence); err != nil {
		t.Fatal(err)
	}
	if status != "done" || text != "enginetoken" || provider != "vision" || confidence != 0.25 {
		t.Fatalf("新增行的识别字段不符: %s %q %q %.3f", status, text, provider, confidence)
	}
	assertOCRMatch(t, lib, "insertedtoken", 1)
	assertOCRMatch(t, lib, "enginetoken", 0)
	if counts, err := lib.RestoreOCRCorrections(ctx, data); err != nil || counts.Skipped != 1 {
		t.Fatalf("重复恢复应跳过: %+v, %v", counts, err)
	}
}

// 冲突策略：目标已有不同的非空纠错 → 保留目标值、计入冲突并逐条列出，不静默覆盖。
func TestRestoreOcrCorrectionsKeepsConflict(t *testing.T) {
	ctx := t.Context()
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "rawtoken")
	if ok, err := lib.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "kepttoken", 3); err != nil || !ok {
		t.Fatalf("保存目标库纠错: %v, %v", ok, err)
	}
	data := json.RawMessage(`[{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"packagetoken","text":"rawtoken","provider":"vision","confidence":0.8,"updatedAt":9}]`)
	counts, err := lib.RestoreOCRCorrections(ctx, data)
	if err != nil || counts.Conflicts != 1 || counts.Updated != 0 || counts.Inserted != 0 || len(counts.ConflictRecords) != 1 {
		t.Fatalf("冲突计数: %+v, %v", counts, err)
	}
	if !strings.Contains(counts.ConflictRecords[0], "material-active") || !strings.Contains(counts.ConflictRecords[0], "第 1 页") {
		t.Fatalf("冲突记录应可读且指向具体页: %q", counts.ConflictRecords[0])
	}
	items, err := lib.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(items) != 1 || items[0].CorrectedText != "kepttoken" {
		t.Fatalf("冲突时目标库纠错必须保留: %+v, %v", items, err)
	}
	assertOCRMatch(t, lib, "kepttoken", 1)
	assertOCRMatch(t, lib, "packagetoken", 0)
}

// 校验口径与 parseBackupSnapshots 同级：坏记录整批拒绝，一条都不写。
func TestRestoreOcrCorrectionsRejectsInvalidRecords(t *testing.T) {
	ctx := t.Context()
	const valid = `{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"goodtoken","text":"rawtoken","provider":"vision","confidence":null,"updatedAt":3}`
	lib, _ := newDocumentLibrary(t)
	for _, tc := range []struct{ name, record, message string }{
		{"未知归属", `{"ownerKind":"card","ownerId":"card-active","relativePath":"media/image/material.png","page":1,"correctedText":"x","updatedAt":3}`, "归属无效"},
		{"空归属", `{"ownerKind":"material","ownerId":" ","relativePath":"media/image/material.png","page":1,"correctedText":"x","updatedAt":3}`, "归属无效"},
		{"零页", `{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":0,"correctedText":"x","updatedAt":3}`, "页码从 1 开始"},
		{"越界路径", `{"ownerKind":"material","ownerId":"material-active","relativePath":"media/../private.png","page":1,"correctedText":"x","updatedAt":3}`, "附件路径无效"},
		{"非media路径", `{"ownerKind":"material","ownerId":"material-active","relativePath":"notes/a.md","page":1,"correctedText":"x","updatedAt":3}`, "附件路径无效"},
		{"空纠错", `{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"","updatedAt":3}`, "缺少纠错文本"},
		{"缺更新时间", `{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"x"}`, "缺少更新时间"},
		{"重复记录", valid + "," + valid, "记录重复"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := json.RawMessage("[" + valid + "," + tc.record + "]")
			if counts, err := lib.RestoreOCRCorrections(ctx, data); err == nil || !strings.Contains(err.Error(), tc.message) ||
				counts.Inserted != 0 || counts.Updated != 0 || counts.Skipped != 0 {
				t.Fatalf("应拒绝恢复且返回中文错误 %q，得到 %+v (%v)", tc.message, counts, err)
			}
			if got := snapshotRowCount(t, lib.db, "ocr_texts"); got != 0 {
				t.Fatalf("被拒绝的恢复不应写行，得到 %d 行", got)
			}
		})
	}
	t.Run("非数组", func(t *testing.T) {
		if _, err := lib.RestoreOCRCorrections(ctx, json.RawMessage(`{"ownerKind":"material"}`)); err == nil || !strings.Contains(err.Error(), "必须是有效的 JSON 数组") {
			t.Fatalf("对象不是有效数组，得到 %v", err)
		}
	})
	t.Run("只读库", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "knowflick.db")
		if err := BuildFixtureLibrary(ctx, path); err != nil {
			t.Fatal(err)
		}
		reader, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		if _, err := reader.RestoreOCRCorrections(ctx, json.RawMessage("["+valid+"]")); err != ErrReadOnly {
			t.Fatalf("只读库应返回 ErrReadOnly，得到 %v", err)
		}
	})
}

// 旧库没有 ocr_texts 表：采集返回空数组，恢复被拒绝时给中文原因。
func TestOcrCorrectionsOnLibraryWithoutTable(t *testing.T) {
	ctx := t.Context()
	lib, dir := newDocumentLibrary(t)
	if _, err := lib.db.ExecContext(ctx, "DROP TRIGGER sync_ocr_material_visibility; DROP TABLE fts_ocr_texts; DROP TABLE ocr_texts"); err != nil {
		t.Fatal(err)
	}
	reader, err := Open(ctx, filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatalf("打开旧库: %v", err)
	}
	defer reader.Close()
	if items, err := reader.OCRCorrections(ctx); err != nil || items == nil || len(items) != 0 {
		t.Fatalf("无表旧库的纠错应为空数组，得到 %#v (%v)", items, err)
	}
	captured, err := reader.CaptureDatabaseSnapshot(ctx)
	if err != nil || captured.OCRCorrectionsError != nil || string(captured.OCRCorrections) != "[]" {
		t.Fatalf("无表旧库的纠错应编码为数组，得到 %s，纠错错误 %v，采集错误 %v", captured.OCRCorrections, captured.OCRCorrectionsError, err)
	}
	// 恢复端：可写库在建表后才被去掉表，模拟「目标库缺文字识别表」。
	writable, dir := newDocumentLibrary(t)
	if _, err := writable.db.ExecContext(ctx, "DROP TRIGGER sync_ocr_material_visibility; DROP TABLE fts_ocr_texts; DROP TABLE ocr_texts"); err != nil {
		t.Fatal(err)
	}
	data := json.RawMessage(`[{"ownerKind":"material","ownerId":"material-active","relativePath":"media/image/material.png","page":1,"correctedText":"x","text":"rawtoken","provider":"vision","confidence":null,"updatedAt":3}]`)
	if _, err := writable.RestoreOCRCorrections(ctx, data); err == nil || !strings.Contains(err.Error(), "文字识别表") {
		t.Fatalf("缺表时应给中文原因，得到 %v", err)
	}
	if _, err := writable.RestoreOCRCorrections(ctx, json.RawMessage("[]")); err != nil {
		t.Fatalf("空数组不需要表也能通过，得到 %v", err)
	}
}

// 没有纠错的库仍是 v11：空表不升版本，老包继续能恢复。
// 这里用「新建的空库」而不是夹具库——夹具自带标签（note_tags），会把它抬到 v15，
// 那是别的数据抬的；本用例要盯的是「OCR 空表别单独抬版本」，得先把别的东西清空。
func TestLibraryWithoutOcrCorrectionsExportsV11AndRestores(t *testing.T) {
	ctx := t.Context()
	sourceDir := t.TempDir()
	source, err := Create(ctx, filepath.Join(sourceDir, "knowflick.db"))
	if err != nil {
		t.Fatalf("建源空库: %v", err)
	}
	t.Cleanup(func() { _ = source.Close() })
	var output bytes.Buffer
	if err := source.WriteSystemBackupV4(ctx, &output, sourceDir, time.UnixMilli(1700001200000)); err != nil {
		t.Fatalf("导出备份: %v", err)
	}
	data := output.Bytes()
	// 空库的版本号就是 11：任何「空表也升版本」的错误都会把它顶上去。
	// 未来若有新数据在空库里就有内容，这条会红——那是该被看见的信号，不是噪声。
	version, stats := backupManifestStats(t, data)
	if version != 11 {
		t.Fatalf("无纠错的空库应保持 v11，得到 %d", version)
	}
	if _, present := stats["ocrCorrections"]; present {
		t.Fatalf("无纠错时清单不该声明 ocrCorrections，得到 %v", stats["ocrCorrections"])
	}
	backup, err := archive.ReadSystemBackup(data)
	if err != nil {
		t.Fatalf("校验 v11 包: %v", err)
	}
	target, targetDir := emptyTargetLibrary(t)
	counts, err := target.RestoreCoreBackup(ctx, backup, targetDir)
	if err != nil || counts.OCRCorrections != 0 || counts.OCRCorrectionsConflicts != 0 {
		t.Fatalf("v11 包恢复: %+v, %v", counts, err)
	}
	if items, err := target.OCRStatus(ctx, "material", ocrMaterial); err != nil || len(items) != 0 {
		t.Fatalf("v11 包不该带出纠错: %#v (%v)", items, err)
	}
}
