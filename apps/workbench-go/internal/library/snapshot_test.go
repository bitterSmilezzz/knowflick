package library

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/mail"
)

// 网页快照（P1-2）的用例。全部按用户故事写：剪藏当时存一份，在线来源没了也要读得回。

const snapshotFixtureHTML = `<html><body><h1>季度复盘</h1><p>本季度预算 1200 万</p></body></html>`

const snapshotFixtureText = "季度复盘\n本季度预算 1200 万"

// 剪藏 → 落盘 → 删掉在线来源（素材进回收站）→ 仍能读回当时的正文。
func TestSnapshotRoundTripOnSeededLibrary(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	info, err := lib.SaveSnapshot(t.Context(), dir, "material-active", 1700000100000, snapshotFixtureHTML, snapshotFixtureText)
	if err != nil {
		t.Fatalf("保存网页快照: %v", err)
	}
	if !strings.HasPrefix(info.HTMLPath, "media/snapshot/") || !strings.HasPrefix(info.TextPath, "media/snapshot/") {
		t.Fatalf("快照必须落在 media/snapshot/ 下: %+v", info)
	}
	sum := sha256.Sum256([]byte(snapshotFixtureHTML))
	if info.ContentHash != hex.EncodeToString(sum[:]) {
		t.Fatalf("指纹应为 sha256(正文): %s", info.ContentHash)
	}
	body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(info.HTMLPath)))
	if err != nil || string(body) != snapshotFixtureHTML {
		t.Fatalf("正文文件内容不符: %q, %v", body, err)
	}

	snap, err := lib.ReadSnapshot(t.Context(), dir, "material-active", 0)
	if err != nil {
		t.Fatalf("读回快照: %v", err)
	}
	if snap.HTML != snapshotFixtureHTML || snap.Text != snapshotFixtureText || snap.CapturedAt != 1700000100000 {
		t.Fatalf("读回内容与写入不一致: %+v", snap)
	}

	// 在线来源消失：素材进回收站。快照是用户数据，不能跟着失去正文。
	if deleted, err := lib.DeleteMaterial(t.Context(), "material-active", 1700000200000); err != nil || !deleted {
		t.Fatalf("删除来源素材: %v, %v", deleted, err)
	}
	after, err := lib.ReadSnapshot(t.Context(), dir, "material-active", 0)
	if err != nil {
		t.Fatalf("来源删除后读回快照: %v", err)
	}
	if after.Text != snapshotFixtureText || after.HTML != snapshotFixtureHTML {
		t.Fatalf("来源删除后快照内容变了: %+v", after)
	}

	usage, err := lib.ListSnapshots(t.Context(), dir)
	if err != nil {
		t.Fatalf("列出快照占用: %v", err)
	}
	if usage.TotalCount != 1 || usage.TotalBytes != int64(len(snapshotFixtureHTML)+len(snapshotFixtureText)) {
		t.Fatalf("占用统计不符: %+v", usage)
	}
	group := usage.Materials[0]
	if group.MaterialID != "material-active" || !group.MaterialInTrash || group.MaterialGone {
		t.Fatalf("素材删除态没有如实标出来: %+v", group)
	}
	if group.Snapshots[0].Missing || group.Snapshots[0].ContentHash != info.ContentHash ||
		group.Snapshots[0].MaterialID != "material-active" {
		t.Fatalf("清单条目不符: %+v", group.Snapshots[0])
	}
}

// 原页改版后仍返回当时那份：这是 P1-2 用户故事的核心，也是快照存在的理由。
//
// 为什么必须单独钉：素材行是"现在"的真相，快照是"当时"的真相。两者混用的话，
// 改版后就变成"用现在的正文冒充当时"——用户点开以为看到历史，其实看到的是新内容。
func TestSnapshotKeepsOriginalWhenMaterialBodyChanges(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	ctx := t.Context()
	const first = "<p>当时的正文：复购率 38%</p>"
	const revised = "改版后的正文：复购率 51%"
	if _, err := lib.SaveSnapshot(ctx, dir, "material-active", 1700000100000, first, "当时的正文"); err != nil {
		t.Fatalf("保存首份快照: %v", err)
	}
	// 模拟原页改版后重新剪藏：素材正文被换成新内容。
	if _, err := lib.db.ExecContext(ctx,
		"UPDATE materials SET raw_text = ?, cleaned_markdown = ?, updated_at = 1700000300000 WHERE id = 'material-active'",
		revised, revised); err != nil {
		t.Fatal(err)
	}
	snap, err := lib.ReadSnapshot(ctx, dir, "material-active", 0)
	if err != nil {
		t.Fatalf("读回快照: %v", err)
	}
	if snap.HTML != first {
		t.Fatalf("原页改版后快照必须仍是当时那份，实际: %q", snap.HTML)
	}
	// 再抓一次：读最新取到新的，按时间点仍能取到旧的——两个时刻都在。
	const second = "<p>第二次抓取：复购率 51%</p>"
	if _, err := lib.SaveSnapshot(ctx, dir, "material-active", 1700000400000, second, "第二次抓取"); err != nil {
		t.Fatalf("保存第二份快照: %v", err)
	}
	latest, err := lib.ReadSnapshot(ctx, dir, "material-active", 0)
	if err != nil || latest.HTML != second || latest.CapturedAt != 1700000400000 {
		t.Fatalf("不传时间应取最新一条: %+v, %v", latest, err)
	}
	old, err := lib.ReadSnapshot(ctx, dir, "material-active", 1700000100000)
	if err != nil || old.HTML != first {
		t.Fatalf("按时间点应取到当时那份: %+v, %v", old, err)
	}
	if usage, err := lib.ListSnapshots(ctx, dir); err != nil || usage.TotalCount != 2 {
		t.Fatalf("两次抓取都应留着: %+v, %v", usage, err)
	}
}

// 删快照：释放字节、文件消失、素材与笔记正文都还在。
func TestSnapshotDeleteFreesBytesAndKeepsMaterial(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	html := strings.Repeat("<p>正文段落</p>", 120)
	text := strings.Repeat("正文段落\n", 120)
	info, err := lib.SaveSnapshot(t.Context(), dir, "material-active", 1700000300000, html, text)
	if err != nil {
		t.Fatalf("保存网页快照: %v", err)
	}
	before := snapshotRowCount(t, lib.db, "materials")

	result, err := lib.DeleteSnapshot(t.Context(), dir, "material-active", 1700000300000)
	if err != nil {
		t.Fatalf("删除网页快照: %v", err)
	}
	if !result.Found || result.FreedBytes != int64(len(html)+len(text)) {
		t.Fatalf("删除回执不符: %+v（期望释放 %d）", result, len(html)+len(text))
	}
	for _, path := range []string{info.HTMLPath, info.TextPath} {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(path))); !os.IsNotExist(err) {
			t.Fatalf("快照文件应已删除: %s (%v)", path, err)
		}
	}
	if after := snapshotRowCount(t, lib.db, "materials"); after != before {
		t.Fatalf("删快照不能动素材行: %d -> %d", before, after)
	}
	if snapshotRowCount(t, lib.db, "source_snapshots") != 0 {
		t.Fatal("快照行应已删除")
	}
	// 笔记正文与它的引用完好。
	var noteBody string
	if err := lib.db.QueryRow("SELECT body_md FROM notes WHERE id = 'note-active'").Scan(&noteBody); err != nil {
		t.Fatalf("读笔记: %v", err)
	}
	if !strings.Contains(noteBody, "media/image/material.png") {
		t.Fatalf("笔记正文被改动了: %q", noteBody)
	}
	// 幂等：再删一次返回「没找到」而不是报错。
	again, err := lib.DeleteSnapshot(t.Context(), dir, "material-active", 1700000300000)
	if err != nil || again.Found || again.FreedBytes != 0 {
		t.Fatalf("重复删除: %+v, %v", again, err)
	}
}

func snapshotRowCount(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var rows int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&rows); err != nil {
		t.Fatalf("数 %s: %v", table, err)
	}
	return rows
}

// 只读库拒绝写入；读操作照常（只读打开也要能看快照）。
func TestSnapshotRejectsReadOnlyLibrary(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	if _, err := lib.SaveSnapshot(t.Context(), dir, "material-active", 1700000400000, snapshotFixtureHTML, snapshotFixtureText); err != nil {
		t.Fatalf("保存网页快照: %v", err)
	}
	ro, err := Open(t.Context(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatalf("只读打开: %v", err)
	}
	defer ro.Close()
	if _, err := ro.SaveSnapshot(t.Context(), dir, "material-active", 1700000401000, "<p>只读</p>", "只读"); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("只读保存应报 ErrReadOnly，得到 %v", err)
	}
	if _, err := ro.DeleteSnapshot(t.Context(), dir, "material-active", 1700000400000); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("只读删除应报 ErrReadOnly，得到 %v", err)
	}
	if snap, err := ro.ReadSnapshot(t.Context(), dir, "material-active", 0); err != nil || snap.Text != snapshotFixtureText {
		t.Fatalf("只读读回: %+v, %v", snap, err)
	}
	if usage, err := ro.ListSnapshots(t.Context(), dir); err != nil || usage.TotalCount != 1 {
		t.Fatalf("只读清单: %+v, %v", usage, err)
	}
}

// 未知素材、已删素材、空正文、空标识都要拒绝，且不留文件。
func TestSnapshotRejectsUnknownAndDeletedMaterial(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	cases := []struct {
		name       string
		materialID string
		html       string
		contains   string
	}{
		{name: "未知素材", materialID: "no-such-material", html: "<p>正文</p>", contains: "不存在或已删除"},
		{name: "已删素材", materialID: "material-deleted", html: "<p>正文</p>", contains: "不存在或已删除"},
		{name: "空标识", materialID: "  ", html: "<p>正文</p>", contains: "缺少来源素材标识"},
		{name: "空正文", materialID: "material-active", html: "   ", contains: "正文为空"},
	}
	for _, tc := range cases {
		if _, err := lib.SaveSnapshot(t.Context(), dir, tc.materialID, 1700000500000, tc.html, "文本"); err == nil || !strings.Contains(err.Error(), tc.contains) {
			t.Fatalf("%s: 应报「%s」，得到 %v", tc.name, tc.contains, err)
		}
	}
	if snapshotRowCount(t, lib.db, "source_snapshots") != 0 {
		t.Fatal("被拒绝的保存不应留下快照行")
	}
	assertSnapshotDirEmpty(t, dir)
}

// 超上限拒绝：正文 8 MB、提取文本 4 MB；拒绝时一个文件都不能留下。
func TestSnapshotRejectsOversizeBody(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	if _, err := lib.SaveSnapshot(t.Context(), dir, "material-active", 1700000600000, strings.Repeat("a", MaxSnapshotHTML+1), "文本"); err == nil ||
		!strings.Contains(err.Error(), "8 MB") {
		t.Fatalf("超长正文应报 8 MB 上限，得到 %v", err)
	}
	if _, err := lib.SaveSnapshot(t.Context(), dir, "material-active", 1700000600001, "<p>正文</p>", strings.Repeat("b", MaxSnapshotText+1)); err == nil ||
		!strings.Contains(err.Error(), "4 MB") {
		t.Fatalf("超长文本应报 4 MB 上限，得到 %v", err)
	}
	if snapshotRowCount(t, lib.db, "source_snapshots") != 0 {
		t.Fatal("被拒绝的保存不应留下快照行")
	}
	assertSnapshotDirEmpty(t, dir)
}

func assertSnapshotDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dir, "media", "snapshot"))
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatalf("读快照目录: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("被拒绝的保存留下了文件: %v", entries)
	}
}

// 老库（没有 source_snapshots 表）打开即迁移，且重复打开幂等；迁移后立刻可用。
func TestSnapshotTableAppearsOnOldLibrary(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "老库无快照表.db")
	dir := filepath.Dir(path)
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.ReplaceAll(SchemaSQL,
		"CREATE TABLE IF NOT EXISTS source_snapshots", "CREATE TABLE IF NOT EXISTS legacy_skipped_source_snapshots")
	if _, err := raw.Exec(legacy); err != nil {
		t.Fatalf("建老库: %v", err)
	}
	if _, err := raw.Exec("DROP TABLE legacy_skipped_source_snapshots"); err != nil {
		t.Fatalf("移除快照表: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO materials (id,source_type,title,source_url,raw_text,content_hash,metadata_json,inbox_status,created_at,updated_at)
		VALUES ('legacy-web','web','老剪藏','https://example.com/legacy','老正文','h-legacy','{}','processed',1,1)`); err != nil {
		t.Fatalf("播种老素材: %v", err)
	}
	raw.Close()

	for i := 0; i < 2; i++ {
		lib, err := OpenForWrite(ctx, path)
		if err != nil {
			t.Fatalf("第 %d 次打开老库: %v", i+1, err)
		}
		var exists int
		if err := lib.db.QueryRow("SELECT COUNT(*) FROM sqlite_schema WHERE name = 'source_snapshots' AND type = 'table'").Scan(&exists); err != nil {
			lib.Close()
			t.Fatalf("查表: %v", err)
		}
		if exists != 1 {
			lib.Close()
			t.Fatalf("第 %d 次打开后缺少 source_snapshots 表", i+1)
		}
		if i == 0 {
			if _, err := lib.SaveSnapshot(ctx, dir, "legacy-web", 1700000700000, "<p>老正文</p>", "老正文"); err != nil {
				lib.Close()
				t.Fatalf("迁移后保存快照: %v", err)
			}
		}
		rows := snapshotRowCount(t, lib.db, "source_snapshots")
		if err := lib.Close(); err != nil {
			t.Fatalf("关闭: %v", err)
		}
		if rows != 1 {
			t.Fatalf("第 %d 次打开后快照行数应为 1，得到 %d（迁移不能清数据）", i+1, rows)
		}
	}
}

// 备份导出 + 恢复必须保住快照的行与字节，并在清单里声明条数（用户数据保证）。
func TestSnapshotSurvivesBackupRestore(t *testing.T) {
	ctx := t.Context()
	sourceLib, sourceDir := newDocumentLibrary(t)
	// 夹具引用的附件要真实存在，否则导出会按设计中止。
	writeFixtureFile(t, filepath.Join(sourceDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(sourceDir, "media/ink/note.json"), []byte("{}"))
	info, err := sourceLib.SaveSnapshot(ctx, sourceDir, "material-active", 1700000800000, snapshotFixtureHTML, snapshotFixtureText)
	if err != nil {
		t.Fatalf("保存网页快照: %v", err)
	}
	var output bytes.Buffer
	if err := sourceLib.WriteSystemBackupV4(ctx, &output, sourceDir, time.UnixMilli(1700000900000)); err != nil {
		t.Fatalf("导出备份: %v", err)
	}
	backup, err := archive.ReadSystemBackup(output.Bytes())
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
	// 版本下界比较：后续版本（15）仍含快照，不该被判失败。
	if manifest.SchemaVersion < 13 {
		t.Fatalf("含快照的包应是 v13+，得到 %d", manifest.SchemaVersion)
	}
	if declared, ok := manifest.Stats["snapshots"].(float64); !ok || int(declared) != 1 {
		t.Fatalf("清单必须声明快照条数 1，得到 %v", manifest.Stats["snapshots"])
	}

	restoreDir := t.TempDir()
	restoreDB := filepath.Join(restoreDir, "knowflick.db")
	empty, err := Create(ctx, restoreDB)
	if err != nil {
		t.Fatalf("建目标空库: %v", err)
	}
	if err := mail.EnsureSchema(ctx, empty.db); err != nil {
		t.Fatalf("建目标邮箱表: %v", err)
	}
	empty.Close()
	restored, err := OpenForWrite(ctx, restoreDB)
	if err != nil {
		t.Fatalf("打开目标库: %v", err)
	}
	defer restored.Close()
	counts, err := restored.RestoreCoreBackup(ctx, backup, restoreDir)
	if err != nil {
		t.Fatalf("恢复备份: %v", err)
	}
	if counts.Snapshots != 1 {
		t.Fatalf("恢复快照条数: %d", counts.Snapshots)
	}
	snap, err := restored.ReadSnapshot(ctx, restoreDir, "material-active", info.CapturedAt)
	if err != nil {
		t.Fatalf("恢复后读回快照: %v", err)
	}
	if snap.HTML != snapshotFixtureHTML || snap.Text != snapshotFixtureText || snap.ContentHash != info.ContentHash {
		t.Fatalf("恢复后内容不符: %+v", snap)
	}
	body, err := os.ReadFile(filepath.Join(restoreDir, filepath.FromSlash(snap.HTMLPath)))
	if err != nil || string(body) != snapshotFixtureHTML {
		t.Fatalf("恢复后的正文文件字节不符: %q, %v", body, err)
	}
}

// 清单声明 2 条、包内只有 1 条：校验阶段就要拒绝。
// 否则恢复端无法区分「本来就没有」与「应带而漏带」，快照会静默少一份。
func TestSnapshotBackupRejectsDeclaredCountMismatch(t *testing.T) {
	ctx := t.Context()
	sourceLib, sourceDir := newDocumentLibrary(t)
	writeFixtureFile(t, filepath.Join(sourceDir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
	writeFixtureFile(t, filepath.Join(sourceDir, "media/ink/note.json"), []byte("{}"))
	if _, err := sourceLib.SaveSnapshot(ctx, sourceDir, "material-active", 1700001000000, snapshotFixtureHTML, snapshotFixtureText); err != nil {
		t.Fatalf("保存网页快照: %v", err)
	}
	var output bytes.Buffer
	if err := sourceLib.WriteSystemBackupV4(ctx, &output, sourceDir, time.UnixMilli(1700001100000)); err != nil {
		t.Fatalf("导出备份: %v", err)
	}
	// 原包必须能过校验（否则这条用例守的是别的问题）。
	if _, err := archive.ReadSystemBackup(output.Bytes()); err != nil {
		t.Fatalf("原包应校验通过: %v", err)
	}
	patched := rewriteBackupManifest(t, output.Bytes(), func(manifest map[string]any) {
		stats, ok := manifest["stats"].(map[string]any)
		if !ok {
			t.Fatal("清单缺少 stats")
		}
		stats["snapshots"] = float64(2)
	})
	if _, err := archive.ReadSystemBackup(patched); err == nil ||
		!strings.Contains(err.Error(), "快照") || !strings.Contains(err.Error(), "数量") {
		t.Fatalf("声明条数与包内不符应被拒绝，得到 %v", err)
	}
}

// rewriteBackupManifest 重写包内 manifest.json。manifest 自身不带校验和，
// 所以只改它不会连带破坏其它条目的 SHA-256。
func rewriteBackupManifest(t *testing.T, data []byte, mutate func(map[string]any)) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("读备份包: %v", err)
	}
	files := make(map[string][]byte, len(reader.File))
	order := make([]string, 0, len(reader.File))
	for _, entry := range reader.File {
		opened, err := entry.Open()
		if err != nil {
			t.Fatalf("读条目 %s: %v", entry.Name, err)
		}
		body, err := io.ReadAll(opened)
		opened.Close()
		if err != nil {
			t.Fatalf("读条目 %s: %v", entry.Name, err)
		}
		files[entry.Name] = body
		order = append(order, entry.Name)
	}
	var manifest map[string]any
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatalf("解析清单: %v", err)
	}
	mutate(manifest)
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("编码清单: %v", err)
	}
	files["manifest.json"] = encoded
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range order {
		entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
		if err != nil {
			t.Fatalf("写条目 %s: %v", name, err)
		}
		if _, err := entry.Write(files[name]); err != nil {
			t.Fatalf("写条目 %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("收尾: %v", err)
	}
	return buffer.Bytes()
}

// 清单声明了快照、包内却缺正文文件：恢复必须报缺，不能落一条读不回的空记录。
func TestSnapshotRestoreReportsDeclaredButMissingFile(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	lib, err := Create(ctx, filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatalf("建目标库: %v", err)
	}
	defer lib.Close()
	backup := archive.SystemBackup{
		SchemaVersion:  13,
		Cards:          json.RawMessage("[]"),
		Materials:      json.RawMessage("[]"),
		Artifacts:      json.RawMessage("[]"),
		Notes:          json.RawMessage("[]"),
		KnowledgeBases: json.RawMessage(`{"knowledgeBases":[],"membership":{}}`),
		Snapshots:      json.RawMessage(`[{"sourceId":"material-active","capturedAt":1700000800000,"contentHash":"h","htmlPath":"media/snapshot/missing.html","textPath":null}]`),
		Media:          map[string][]byte{},
	}
	_, err = lib.RestoreCoreBackup(ctx, backup, dir)
	if err == nil || !strings.Contains(err.Error(), "网页快照") || !strings.Contains(err.Error(), "缺少") {
		t.Fatalf("应报快照正文缺失，得到 %v", err)
	}
	if snapshotRowCount(t, lib.db, "source_snapshots") != 0 {
		t.Fatal("被拒绝的恢复不应留下空壳快照行")
	}
}
