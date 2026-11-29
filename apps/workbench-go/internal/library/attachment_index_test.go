package library

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

// emptyDocumentLibrary 建一个**空**的完整结构库（零素材）：回滚类断言要能从 0 开始数。
// newDocumentLibrary 用的是夹具库（含 2 条种子素材），只适合「有没有写进去」这类断言。
func emptyDocumentLibrary(t *testing.T) (*Library, string) {
	t.Helper()
	dir := t.TempDir()
	lib, err := Create(t.Context(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	return lib, dir
}

// attachmentCounts 读三张表的行数：素材、附件分段、分段全文索引。
// 三张表必须同生同灭——只清实体表不清 FTS，或反之，都会留下「检索得到、回不到原件」的鬼行。
func attachmentCounts(t *testing.T, db *sql.DB) (materialsCount, segments, indexed int) {
	t.Helper()
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM materials), (SELECT COUNT(*) FROM attachment_texts), (SELECT COUNT(*) FROM fts_attachment_texts)").
		Scan(&materialsCount, &segments, &indexed); err != nil {
		t.Fatalf("读索引计数: %v", err)
	}
	return materialsCount, segments, indexed
}

// materialSegments 读一条素材的分段/索引行数（夹具库里还有别的素材，不能数全表）。
func materialSegments(t *testing.T, db *sql.DB, materialID string) (segments, indexed int) {
	t.Helper()
	if err := db.QueryRow("SELECT (SELECT COUNT(*) FROM attachment_texts WHERE material_id = ?), (SELECT COUNT(*) FROM fts_attachment_texts WHERE material_id = ?)", materialID, materialID).
		Scan(&segments, &indexed); err != nil {
		t.Fatalf("读素材索引计数: %v", err)
	}
	return segments, indexed
}

func marshalSegments(t *testing.T, segments []AttachmentSegment) string {
	t.Helper()
	raw, err := json.Marshal(segments)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// 导入时带分段：分段按「第几页」落库，检索命中能带出素材、附件路径与页号。
func TestImportDocumentWithSegmentsPersistsAndSearchable(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := marshalSegments(t, []AttachmentSegment{
		{Kind: "page", Index: 1, Label: "第 1 页", Text: "封面：季度经营复盘"},
		{Kind: "page", Index: 2, Label: "第 2 页", Text: "本季度预算 1200 万，收入增长 20%"},
		{Kind: "page", Index: 3, Label: "第 3 页", Text: "下一步：把复购率做上去"},
	})
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "季度复盘.pdf", "季度复盘", "季度经营复盘正文", segments, []byte("%PDF-1.7 segments"), 1700000010000)
	if err != nil {
		t.Fatal(err)
	}
	segments2, indexed := materialSegments(t, lib.db, item.ID)
	if segments2 != 3 || indexed != 3 {
		t.Fatalf("分段/索引行数: 分段 %d、索引 %d", segments2, indexed)
	}
	// 每行都要带解析器身份与修订号：换解析器、素材改版都以它们为过期判据。
	var parser string
	var revision int64
	if err := lib.db.QueryRow("SELECT parser, content_revision FROM attachment_texts WHERE material_id = ? AND position_index = 2", item.ID).
		Scan(&parser, &revision); err != nil {
		t.Fatal(err)
	}
	if parser != "pdf-textlayer" || revision != 1 {
		t.Fatalf("索引行身份: parser=%q revision=%d", parser, revision)
	}

	hits, err := lib.SearchAttachmentTexts(t.Context(), "复购率", AttachmentHitLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 {
		t.Fatalf("命中条数: %d (%+v)", len(hits), hits)
	}
	hit := hits[0]
	if hit.MaterialID != item.ID || hit.MaterialTitle != "季度复盘" || hit.RelativePath != *item.MediaPath ||
		hit.PositionKind != "page" || hit.PositionIndex != 3 || hit.Label != "第 3 页" || hit.Parser != "pdf-textlayer" {
		t.Fatalf("命中定位: %+v（附件路径应为 %q）", hit, *item.MediaPath)
	}
	if !strings.Contains(hit.Snippet, "复购率") {
		t.Fatalf("片段应含命中词: %q", hit.Snippet)
	}
}

// 连续中文走不到 FTS5 分词，两字词必须由 LIKE 兜底命中——与 materials.Search 同一口径。
func TestSearchAttachmentTextsFallsBackToLikeForTwoCharacterChinese(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := marshalSegments(t, []AttachmentSegment{
		{Kind: "page", Index: 2, Text: "本季度预算口径已与财务对齐"},
	})
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "预算说明.docx", "预算说明", "预算说明", segments, []byte("docx-bytes"), 1700000011000)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].MaterialID != item.ID || hits[0].PositionIndex != 2 {
		t.Fatalf("LIKE 兜底命中: %+v, %v", hits, err)
	}
	// 空查询不返回任何命中：附件检索没有「列出全部」语义。
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "  ", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("空查询: %d, %v", len(hits), err)
	}
}

// 结果条数与片段长度都封顶：一份长 PDF 不能把整篇正文塞回界面。
func TestSearchAttachmentTextsCapsResultsAndSnippet(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := make([]AttachmentSegment, 0, 40)
	for i := 1; i <= 40; i++ {
		segments = append(segments, AttachmentSegment{Kind: "page", Index: i, Text: "预算口径说明 " + strings.Repeat("长正文", 400)})
	}
	if _, err := lib.ImportDocumentWithSegments(t.Context(), dir, "长报告.pdf", "长报告", "长报告", marshalSegments(t, segments), []byte("long-pdf"), 1700000012000); err != nil {
		t.Fatal(err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit+5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != AttachmentHitLimit {
		t.Fatalf("结果条数应封顶到 %d，得到 %d", AttachmentHitLimit, len(hits))
	}
	for _, hit := range hits {
		if units := len([]rune(hit.Snippet)); units > attachmentSnippetChars+2 {
			t.Fatalf("片段超长: %d 字符（上限 %d）", units, attachmentSnippetChars)
		}
	}
	// 只读库也能检索，且不因为只读而报错。
	ro, err := Open(t.Context(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if hits, err := ro.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit); err != nil || len(hits) == 0 {
		t.Fatalf("只读检索: %d, %v", len(hits), err)
	}
}

// 拒绝：坏 JSON、未知口径、序号从 0 起、重复序号、超长单段。失败时一条素材都不能留下。
func TestImportDocumentWithSegmentsRejectsBadSegmentsAtomically(t *testing.T) {
	lib, dir := emptyDocumentLibrary(t)
	db := lib.db
	cases := []struct {
		name     string
		segments string
		contains string
	}{
		{name: "坏 JSON", segments: "[{\"kind\":\"page\"", contains: "分段格式无效"},
		{name: "未知口径", segments: `[{"kind":"chapter","index":1,"text":"正文"}]`, contains: "分段类型无效"},
		{name: "序号从 0", segments: `[{"kind":"page","index":0,"text":"正文"}]`, contains: "序号从 1 开始"},
		{name: "重复序号", segments: `[{"kind":"page","index":1,"text":"甲"},{"kind":"page","index":1,"text":"乙"}]`, contains: "序号重复"},
		{name: "单段超长", segments: marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: strings.Repeat("长", attachmentSegmentTextLimit+1)}}), contains: "20 万字符"},
	}
	for _, tc := range cases {
		item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "拒绝.pdf", "拒绝", "正文", tc.segments, []byte("pdf-bytes"), 100)
		if err == nil || !strings.Contains(err.Error(), tc.contains) {
			t.Fatalf("%s: 应报「%s」，得到 %v（素材 %+v）", tc.name, tc.contains, err, item)
		}
	}
	records, segments, indexed := attachmentCounts(t, db)
	if records != 0 || segments != 0 || indexed != 0 {
		t.Fatalf("被拒绝的导入留下了行: 素材 %d、分段 %d、索引 %d", records, segments, indexed)
	}
	files, err := os.ReadDir(filepath.Join(dir, "media", "document"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("被拒绝的导入留下了文件: %v", files)
	}
}

// 附件关联失败（触发器拒绝 media_path 更新）时，素材、索引、分段一起回滚。
func TestImportDocumentWithSegmentsRollsBackOnAttachmentFailure(t *testing.T) {
	lib, dir := emptyDocumentLibrary(t)
	db := lib.db
	if _, err := db.Exec("CREATE TRIGGER reject_document_segments BEFORE UPDATE OF media_path ON materials BEGIN SELECT RAISE(ABORT, '测试拒绝文档关联'); END"); err != nil {
		t.Fatal(err)
	}
	segments := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "本季度预算口径"}})
	if _, err := lib.ImportDocumentWithSegments(t.Context(), dir, "冻结.pdf", "冻结", "正文", segments, []byte("pdf-bytes"), 100); err == nil || !strings.Contains(err.Error(), "测试拒绝文档关联") {
		t.Fatalf("导入失败: %v", err)
	}
	records, segs, indexed := attachmentCounts(t, db)
	if records != 0 || segs != 0 || indexed != 0 {
		t.Fatalf("回滚后仍有行: 素材 %d、分段 %d、索引 %d", records, segs, indexed)
	}
	files, err := os.ReadDir(filepath.Join(dir, "media", "document"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("回滚后仍有文件: %v", files)
	}
}

// 空分段（扫描件、图片型 PDF）仍要导入素材与原件，只是不建索引行。
func TestImportDocumentWithEmptySegmentsStillImports(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	for _, segments := range []string{"", "null", " [] ", "[{\"kind\":\"page\",\"index\":1,\"text\":\"   \"}]"} {
		item, err := lib.ImportDocument(t.Context(), dir, "扫描件.pdf", "扫描件", "", []byte("scanned-"+segments), 1700000013000)
		if segments != "" {
			item, err = lib.ImportDocumentWithSegments(t.Context(), dir, "扫描件.pdf", "扫描件", "", segments, []byte("scanned-"+segments), 1700000013000)
		}
		if err != nil {
			t.Fatalf("分段 %q 应仍可导入: %v", segments, err)
		}
		if item.MediaPath == nil || !strings.HasPrefix(*item.MediaPath, "media/document/") {
			t.Fatalf("原件未保存: %+v", item)
		}
	}
	var rows int
	if err := lib.db.QueryRow("SELECT COUNT(*) FROM attachment_texts").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("空分段不应建索引行: %d, %v", rows, err)
	}
	if _, err := lib.SearchAttachmentTexts(t.Context(), "扫描件", AttachmentHitLimit); err != nil {
		t.Fatalf("空索引检索不应报错: %v", err)
	}
}

// 软删除素材必须连带清掉附件分段与全文索引；恢复后素材索引回来、分段由重新索引重建。
func TestDeleteMaterialRemovesAttachmentIndex(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := marshalSegments(t, []AttachmentSegment{
		{Kind: "slide", Index: 1, Text: "季度复盘"},
		{Kind: "slide", Index: 2, Text: "本季度预算 1200 万"},
	})
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "演示.pptx", "演示", "演示正文", segments, []byte("pptx-bytes"), 1700000014000)
	if err != nil {
		t.Fatal(err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit)
	if err != nil || len(hits) != 1 {
		t.Fatalf("删除前应能命中: %+v, %v", hits, err)
	}
	deleted, err := lib.DeleteMaterial(t.Context(), item.ID, 1700000015000)
	if err != nil || !deleted {
		t.Fatalf("删除素材: %v, %v", deleted, err)
	}
	_, segments2, indexed := attachmentCounts(t, lib.db)
	if segments2 != 0 || indexed != 0 {
		t.Fatalf("软删除后仍有索引行: 分段 %d、索引 %d", segments2, indexed)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("删除后不应再命中: %+v, %v", hits, err)
	}
	if _, err := lib.GetMaterial(t.Context(), item.ID); err != nil {
		t.Fatalf("删除后读素材应返回 nil: %v", err)
	}
	// 幂等：再删一次返回 false，且不改动其它行。
	if deleted, err := lib.DeleteMaterial(t.Context(), item.ID, 1700000016000); err != nil || deleted {
		t.Fatalf("重复删除: %v, %v", deleted, err)
	}
	if deleted, err := lib.UndeleteMaterial(t.Context(), item.ID, 1700000017000); err != nil || !deleted {
		t.Fatalf("恢复素材: %v, %v", deleted, err)
	}
	if loaded, err := lib.GetMaterial(t.Context(), item.ID); err != nil || loaded == nil {
		t.Fatalf("恢复后读素材: %+v, %v", loaded, err)
	}
	// 恢复后分段索引不回来（原文已随删除清掉），但检索不会因为残留行报错。
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("恢复后不应凭空命中: %+v, %v", hits, err)
	}
	// 只读库删除被拒绝。
	if ro, err := Open(t.Context(), filepath.Join(dir, "knowflick.db")); err != nil {
		t.Fatal(err)
	} else {
		defer ro.Close()
		if _, err := ro.DeleteMaterial(t.Context(), item.ID, 1700000018000); err != ErrReadOnly {
			t.Fatalf("只读删除应报 ErrReadOnly，得到 %v", err)
		}
	}
}

// 旧库（没有 attachment_texts / fts_attachment_texts）打开时补齐，且重复打开幂等。
func TestCreateMigratesLegacyLibraryWithoutAttachmentIndex(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "老库无附件索引.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// 模拟 Rust 时代的库：完整结构里去掉这两张表，并留下一条素材。
	legacySQL := strings.ReplaceAll(SchemaSQL, "CREATE TABLE IF NOT EXISTS attachment_texts", "CREATE TABLE IF NOT EXISTS legacy_skipped_attachment_texts")
	legacySQL = strings.ReplaceAll(legacySQL, "CREATE INDEX IF NOT EXISTS idx_attachment_texts_path ON attachment_texts(relative_path)", "")
	legacySQL = strings.ReplaceAll(legacySQL, "CREATE VIRTUAL TABLE IF NOT EXISTS fts_attachment_texts", "CREATE VIRTUAL TABLE IF NOT EXISTS legacy_skipped_fts_attachment_texts")
	if _, err := raw.Exec(legacySQL); err != nil {
		t.Fatalf("建老库: %v", err)
	}
	if _, err := raw.Exec("DROP TABLE legacy_skipped_attachment_texts"); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("DROP TABLE legacy_skipped_fts_attachment_texts"); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`INSERT INTO materials (id,source_type,title,raw_text,content_hash,metadata_json,inbox_status,created_at,updated_at)
		VALUES ('legacy-doc','document','老文档','老正文','h','{}','processed',1,1)`); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	for i := 0; i < 2; i++ {
		lib, err := OpenForWrite(ctx, path)
		if err != nil {
			t.Fatalf("第 %d 次打开老库: %v", i+1, err)
		}
		for _, name := range []string{"attachment_texts", "fts_attachment_texts"} {
			var exists int
			if err := lib.db.QueryRow("SELECT COUNT(*) FROM sqlite_schema WHERE name = ? AND type IN ('table','view')", name).Scan(&exists); err != nil {
				lib.Close()
				t.Fatalf("查表 %s: %v", name, err)
			}
			if exists != 1 {
				lib.Close()
				t.Fatalf("第 %d 次打开后缺少表 %s", i+1, name)
			}
		}
		// 迁移后即可写入与检索：空表不是「没迁移」的意思，而是还没有文档导进来。
		var segments int
		if err := lib.db.QueryRow("SELECT COUNT(*) FROM attachment_texts").Scan(&segments); err != nil {
			lib.Close()
			t.Fatal(err)
		}
		if hits, err := lib.SearchAttachmentTexts(ctx, "老正文", AttachmentHitLimit); err != nil || len(hits) != 0 {
			lib.Close()
			t.Fatalf("老库空索引检索: %d, %v", len(hits), err)
		}
		// 迁移完必须真能用：导入一份带分段的文档，检索立刻命中（表不是建了就摆着）。
		// 只在第一次打开时导入，第二次打开只验「重复迁移幂等」。
		if i == 0 {
			item, err := lib.ImportDocumentWithSegments(ctx, filepath.Dir(path), "迁移后导入.pdf", "迁移后导入", "迁移后正文",
				marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Label: "第 1 页", Text: "迁移后附件正文 预算口径"}}),
				[]byte("migrated-pdf"), 1700000020000)
			if err != nil {
				lib.Close()
				t.Fatalf("迁移后导入: %v", err)
			}
			hits, err := lib.SearchAttachmentTexts(ctx, "预算口径", AttachmentHitLimit)
			if err != nil || len(hits) != 1 || hits[0].MaterialID != item.ID || hits[0].PositionIndex != 1 {
				lib.Close()
				t.Fatalf("迁移后检索: %+v, %v", hits, err)
			}
		} else if hits, err := lib.SearchAttachmentTexts(ctx, "预算口径", AttachmentHitLimit); err != nil || len(hits) != 1 {
			lib.Close()
			t.Fatalf("重复迁移后检索: %+v, %v", hits, err)
		}
		_ = lib.Close()
	}
}

// FTS 命中的长页也要把片段挪到命中词附近：用户看到的必须是「命中那一段」，不是第 1 行。
func TestAttachmentSnippetCentersOnMatchForLongText(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	text := strings.Repeat("无关的前文 ", 80) + "预算口径在这里" + strings.Repeat("无关的后文 ", 80)
	segments := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: text}})
	if _, err := lib.ImportDocumentWithSegments(t.Context(), dir, "长页.pdf", "长页", "长页", segments, []byte("pdf-long"), 1700000021000); err != nil {
		t.Fatal(err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit)
	if err != nil || len(hits) != 1 {
		t.Fatalf("命中: %+v, %v", hits, err)
	}
	if !strings.Contains(hits[0].Snippet, "预算口径") {
		t.Fatalf("长页片段应围绕命中词: %q", hits[0].Snippet)
	}
}

// 片段截断按 UTF-16 码元：含 emoji 的正文不能在半个代理对处切开（前端 slice 也是同口径）。
func TestAttachmentSnippetKeepsSurrogatePairsIntact(t *testing.T) {
	text := strings.Repeat("😀", 200) + "预算" + strings.Repeat("尾", 200)
	snippet := attachmentSnippet(text, []string{"预算"})
	if len(utf16Units(snippet)) > attachmentSnippetChars+2 {
		t.Fatalf("片段超长: %d", len(utf16Units(snippet)))
	}
	if !utf8Valid(snippet) {
		t.Fatalf("片段切坏了代理对: %q", snippet)
	}
	if !strings.Contains(snippet, "预算") {
		t.Fatalf("片段应围绕命中词: %q", snippet)
	}
	if snippet := attachmentSnippet("短正文 预算 口径", []string{"预算"}); snippet != "短正文 预算 口径" {
		t.Fatalf("短文不应被截断: %q", snippet)
	}
}

func utf16Units(text string) []uint16 {
	return utf16.Encode([]rune(text))
}

func utf8Valid(text string) bool {
	return utf8.ValidString(text)
}

// 索引行与素材修订号对齐：素材改版（version 前进）后旧分段不得再被检索命中。
func TestSearchAttachmentTextsSkipsStaleRevisionRows(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	segments := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "上一版预算口径"}})
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "旧版.pdf", "旧版", "旧版正文", segments, []byte("pdf-v1"), 1700000019000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.Exec("UPDATE materials SET version = version + 1, raw_text = '新版正文' WHERE id = ?", item.ID); err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("过期修订仍被命中: %+v, %v", hits, err)
	}
	// 素材本身也不该被当作「有索引」：行还在，但检索按修订号排除。
	var rows int
	if err := lib.db.QueryRow("SELECT COUNT(*) FROM attachment_texts WHERE material_id = ?", item.ID).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("索引行应保留待重建: %d, %v", rows, err)
	}
}

// attachmentTarget 在重建名单里按素材找一条；不在名单里返回 nil。
func attachmentTarget(t *testing.T, lib *Library, materialID string) *AttachmentIndexTarget {
	t.Helper()
	targets, err := lib.ListAttachmentIndexTargets(t.Context())
	if err != nil {
		t.Fatalf("读附件索引重建名单: %v", err)
	}
	for i := range targets {
		if targets[i].MaterialID == materialID {
			return &targets[i]
		}
	}
	return nil
}

// attachmentRevisionAndParser 读一条素材索引行的身份：修订号与解析器。
// 同一素材的所有行必须写着同一组身份——混着不同取值说明只替换了一部分。
func attachmentRevisionAndParser(t *testing.T, db *sql.DB, materialID string) (revision int64, parser string) {
	t.Helper()
	var rows int
	if err := db.QueryRow("SELECT COUNT(*), COALESCE(MIN(content_revision), 0), COALESCE(MIN(parser), '')"+
		" FROM attachment_texts WHERE material_id = ?", materialID).Scan(&rows, &revision, &parser); err != nil {
		t.Fatalf("读索引行身份: %v", err)
	}
	if rows == 0 {
		t.Fatalf("素材 %s 没有索引行", materialID)
	}
	var identities int
	if err := db.QueryRow("SELECT COUNT(DISTINCT content_revision) + COUNT(DISTINCT parser)"+
		" FROM attachment_texts WHERE material_id = ?", materialID).Scan(&identities); err != nil {
		t.Fatalf("读索引行身份: %v", err)
	}
	if identities != 2 {
		t.Fatalf("索引行身份不一致: 修订号与解析器共 %d 种取值（应为 2 种）", identities)
	}
	return revision, parser
}

// 重建入口（P1-3.4）：导入时没有文字层的文档，重建后立刻可检索，名单随即不再要求重建。
func TestReplaceAttachmentSegmentsRebuildsUnindexedDocument(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocument(t.Context(), dir, "扫描件.pdf", "季度扫描件", "", []byte("%PDF-1.7 scanned"), 1700000030000)
	if err != nil {
		t.Fatal(err)
	}
	if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 0 || indexed != 0 {
		t.Fatalf("导入时不应有索引行: 分段 %d、索引 %d", segments, indexed)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "重建后的预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("重建前不应命中: %+v, %v", hits, err)
	}
	target := attachmentTarget(t, lib, item.ID)
	if target == nil {
		t.Fatal("没有索引行的文档原件应在重建名单里")
	}
	if !target.NeedsRebuild || target.MIME != "application/pdf" || target.Parser != "pdf-textlayer" ||
		target.Title != "季度扫描件" || target.RelativePath != *item.MediaPath {
		t.Fatalf("名单条目: %+v（原件路径 %q）", target, *item.MediaPath)
	}

	written, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID, marshalSegments(t, []AttachmentSegment{
		{Kind: "page", Index: 1, Label: "第 1 页", Text: "封面：季度经营复盘"},
		{Kind: "page", Index: 2, Label: "第 2 页", Text: "重建后的预算口径 1200 万"},
	}), 1700000031000)
	if err != nil || written != 2 {
		t.Fatalf("重建: 写入 %d 段, %v", written, err)
	}
	if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 2 || indexed != 2 {
		t.Fatalf("重建后行数: 分段 %d、索引 %d", segments, indexed)
	}
	// 新行必须带素材当前修订号（导入为 1）与当前解析器身份，否则检索的修订号过滤会挡掉它们。
	if revision, parser := attachmentRevisionAndParser(t, lib.db, item.ID); revision != 1 || parser != "pdf-textlayer" {
		t.Fatalf("重建行的身份: 修订 %d、解析器 %q", revision, parser)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "重建后的预算口径", AttachmentHitLimit)
	if err != nil || len(hits) != 1 || hits[0].MaterialID != item.ID || hits[0].PositionIndex != 2 {
		t.Fatalf("重建后应命中: %+v, %v", hits, err)
	}
	if target := attachmentTarget(t, lib, item.ID); target == nil || target.NeedsRebuild {
		t.Fatalf("重建后不应再要求重建: %+v", target)
	}
}

// 同一份分段重建两遍：行数不变，两张表都不出现重复行（FTS5 没有主键，靠「先删后插」保证一一对应）。
func TestReplaceAttachmentSegmentsIsIdempotent(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "演示.pptx", "演示", "演示正文",
		marshalSegments(t, []AttachmentSegment{
			{Kind: "slide", Index: 1, Text: "季度复盘"},
			{Kind: "slide", Index: 2, Text: "本季度预算 1200 万"},
		}), []byte("pptx-v1"), 1700000040000)
	if err != nil {
		t.Fatal(err)
	}
	payload := marshalSegments(t, []AttachmentSegment{
		{Kind: "slide", Index: 1, Text: "季度复盘（重建）"},
		{Kind: "slide", Index: 2, Text: "本季度预算 1300 万"},
	})
	for round := 1; round <= 2; round++ {
		written, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID, payload, int64(1700000041000+round))
		if err != nil || written != 2 {
			t.Fatalf("第 %d 次重建: 写入 %d 段, %v", round, written, err)
		}
		if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 2 || indexed != 2 {
			t.Fatalf("第 %d 次重建后行数: 分段 %d、索引 %d", round, segments, indexed)
		}
	}
	var indexed, distinct int
	if err := lib.db.QueryRow("SELECT COUNT(*), COUNT(DISTINCT position_index) FROM fts_attachment_texts WHERE material_id = ?", item.ID).
		Scan(&indexed, &distinct); err != nil {
		t.Fatal(err)
	}
	if indexed != 2 || distinct != 2 {
		t.Fatalf("全文索引出现重复行: 共 %d 行、%d 个不同序号", indexed, distinct)
	}
	// 被替换掉的旧正文不能再命中，新正文可以。
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算 1200 万", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("被替换的旧正文仍命中: %+v, %v", hits, err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算 1300 万", AttachmentHitLimit); err != nil || len(hits) != 1 {
		t.Fatalf("新正文应命中: %+v, %v", hits, err)
	}
}

// 扫描件重新解析后依然没有文字层：清空索引并返回 0，素材行与原件字节都必须还在。
func TestReplaceAttachmentSegmentsWithEmptySegmentsKeepsMaterialAndOriginal(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	payload := []byte("%PDF-1.7 原件字节 保留")
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "扫描件.pdf", "扫描件", "扫描件正文",
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "上一版预算口径"}}), payload, 1700000050000)
	if err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "上一版预算口径", AttachmentHitLimit); err != nil || len(hits) != 1 {
		t.Fatalf("清空前应能命中: %+v, %v", hits, err)
	}
	for _, empty := range []string{"", "null", "[]"} {
		written, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID, empty, 1700000051000)
		if err != nil || written != 0 {
			t.Fatalf("空分段 %q: 写入 %d 段, %v", empty, written, err)
		}
		if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 0 || indexed != 0 {
			t.Fatalf("空分段 %q 后仍有索引行: 分段 %d、索引 %d", empty, segments, indexed)
		}
	}
	loaded, err := lib.GetMaterial(t.Context(), item.ID)
	if err != nil || loaded == nil || loaded.MediaPath == nil || *loaded.MediaPath != *item.MediaPath {
		t.Fatalf("清空索引不应删除素材: %+v, %v", loaded, err)
	}
	stored, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(*item.MediaPath)))
	if err != nil || !bytes.Equal(stored, payload) {
		t.Fatalf("清空索引不应动原件: %d 字节, %v", len(stored), err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "上一版预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("清空后不应再命中: %+v, %v", hits, err)
	}
	// 没有文字层是扫描件的正常状态：名单里仍列着它（下次重新解析还可能抽出文字）。
	if target := attachmentTarget(t, lib, item.ID); target == nil || !target.NeedsRebuild {
		t.Fatalf("清空后仍应出现在重建名单里: %+v", target)
	}
}

// 只读库：名单能读（界面在没有写权限时也要能显示），重建被 ErrReadOnly 拒绝且不动索引。
func TestReplaceAttachmentSegmentsRejectsReadOnlyLibrary(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "只读.pdf", "只读", "只读正文",
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "只读库里的预算口径"}}), []byte("pdf-ro"), 1700000060000)
	if err != nil {
		t.Fatal(err)
	}
	ro, err := Open(t.Context(), filepath.Join(dir, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if targets, err := ro.ListAttachmentIndexTargets(t.Context()); err != nil {
		t.Fatalf("只读库读重建名单: %v", err)
	} else if len(targets) == 0 {
		t.Fatal("只读库应能列出重建名单")
	}
	if _, err := ro.ReplaceAttachmentSegments(t.Context(), item.ID,
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "只读重建"}}), 1700000061000); err != ErrReadOnly {
		t.Fatalf("只读库重建应报 ErrReadOnly，得到 %v", err)
	}
	if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 1 || indexed != 1 {
		t.Fatalf("被拒绝的重建改动了索引: 分段 %d、索引 %d", segments, indexed)
	}
}

// 回收站素材、不存在的素材、没有文档原件的素材都必须拒绝，且一条行都不写。
func TestReplaceAttachmentSegmentsRejectsDeletedAndUnsupportedMaterials(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "将删除.pdf", "将删除", "正文",
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "删除前的预算口径"}}), []byte("pdf-del"), 1700000070000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.DeleteMaterial(t.Context(), item.ID, 1700000071000); err != nil {
		t.Fatal(err)
	}
	segments := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "回收站里重建的正文"}})
	if _, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID, segments, 1700000072000); err == nil || !strings.Contains(err.Error(), "回收站") {
		t.Fatalf("回收站素材应被拒绝，得到 %v", err)
	}
	if segments, indexed := materialSegments(t, lib.db, item.ID); segments != 0 || indexed != 0 {
		t.Fatalf("为回收站素材写了索引行: 分段 %d、索引 %d", segments, indexed)
	}
	if target := attachmentTarget(t, lib, item.ID); target != nil {
		t.Fatalf("回收站素材不应出现在重建名单里: %+v", target)
	}
	if _, err := lib.ReplaceAttachmentSegments(t.Context(), "missing-material", "[]", 1700000073000); err == nil || !strings.Contains(err.Error(), "找不到") {
		t.Fatalf("不存在的素材应报找不到，得到 %v", err)
	}
	// 夹具里的图片素材：有 media_path 但不是文档原件。
	if _, err := lib.ReplaceAttachmentSegments(t.Context(), "material-active", segments, 1700000074000); err == nil || !strings.Contains(err.Error(), "没有文档原件") {
		t.Fatalf("非文档素材应被拒绝，得到 %v", err)
	}
	if _, err := lib.db.Exec("SELECT 1"); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := lib.db.QueryRow("SELECT COUNT(*) FROM attachment_texts WHERE material_id IN ('missing-material','material-active')").Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("被拒绝的重建留下了索引行: %d, %v", rows, err)
	}
}

// 解析器切换（P1-3.4）：分两半，各自守住不同的东西。
//
// **只改 parser 身份、修订号不动时，检索不会失效**——`SearchAttachmentTexts` 只比对
// `content_revision = materials.version`，不比对 parser（见 P1-READBACK-SPEC §3：那需要
// 在 SQL 里再复制一份 mime→parser 映射，成了第二个真相源）。这一半守住的是
// 「换解析器后该文档在重建名单里显示为需要重建」，不是「旧命中已消失」。
// 命中的消失靠另一半：重新解析会推进素材修订号，旧行因此不再参与检索。
// 测试名沿用 spec 的标识，但注释与断言都以实现为准，不留一句比代码强的话。
func TestParserSwitchInvalidatesOldIndex(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "季度复盘.docx", "季度复盘", "季度复盘正文",
		marshalSegments(t, []AttachmentSegment{{Kind: "section", Index: 1, Text: "旧解析器的预算口径"}}),
		[]byte("docx-v1-bytes"), 1700000080000)
	if err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "旧解析器的预算口径", AttachmentHitLimit); err != nil || len(hits) != 1 {
		t.Fatalf("换解析器前应命中: %+v, %v", hits, err)
	}
	// 模拟换解析器：库里留着旧解析器身份的行（真实切换由 attachmentParser 的映射变更带来，
	// 判定口径相同——行身份与当前身份不一致即过期）。此时修订号还没动。
	if _, err := lib.db.Exec("UPDATE attachment_texts SET parser = 'docx-legacy' WHERE material_id = ?", item.ID); err != nil {
		t.Fatal(err)
	}
	target := attachmentTarget(t, lib, item.ID)
	if target == nil || !target.NeedsRebuild {
		t.Fatalf("解析器换了就要重建: %+v", target)
	}
	if target.Parser != "docx" {
		t.Fatalf("当前解析器身份应为 docx，得到 %q", target.Parser)
	}
	// 换解析器必然重新解析，素材修订号随之前进：旧行因此不再参与检索。
	if _, err := lib.db.Exec("UPDATE materials SET version = version + 1, raw_text = '重新解析后的正文' WHERE id = ?", item.ID); err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "旧解析器的预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("旧解析器的行不应再命中: %+v, %v", hits, err)
	}
	written, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID,
		marshalSegments(t, []AttachmentSegment{{Kind: "section", Index: 1, Text: "新解析器的预算口径"}}), 1700000081000)
	if err != nil || written != 1 {
		t.Fatalf("重建: 写入 %d 段, %v", written, err)
	}
	// 旧解析器字符串必须整份消失：只剩一种身份、一个修订号。
	var identities int
	if err := lib.db.QueryRow("SELECT COUNT(DISTINCT parser) FROM attachment_texts WHERE material_id = ?", item.ID).Scan(&identities); err != nil {
		t.Fatal(err)
	}
	if identities != 1 {
		t.Fatalf("旧解析器身份残留: %d 种", identities)
	}
	if revision, parser := attachmentRevisionAndParser(t, lib.db, item.ID); revision != 2 || parser != "docx" {
		t.Fatalf("重建行的身份: 修订 %d、解析器 %q（应为 2 / docx）", revision, parser)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "新解析器的预算口径", AttachmentHitLimit); err != nil || len(hits) != 1 || hits[0].Parser != "docx" {
		t.Fatalf("重建后新解析器的行应命中: %+v, %v", hits, err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "旧解析器的预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("重建后旧文本不应命中: %+v, %v", hits, err)
	}
	if target := attachmentTarget(t, lib, item.ID); target == nil || target.NeedsRebuild {
		t.Fatalf("重建后不应再要求重建: %+v", target)
	}
}

// 修订号过期（素材被重新导入或转写）时名单必须要求重建；重建后行带当前修订号，检索立刻恢复。
func TestAttachmentIndexTargetFlagsStaleRevisionAndRebuildClears(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	item, err := lib.ImportDocumentWithSegments(t.Context(), dir, "预算说明.pdf", "预算说明", "预算说明正文",
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "上一版预算口径"}}),
		[]byte("pdf-v1"), 1700000090000)
	if err != nil {
		t.Fatal(err)
	}
	if target := attachmentTarget(t, lib, item.ID); target == nil || target.NeedsRebuild {
		t.Fatalf("刚导入的文档不应要求重建: %+v", target)
	}
	if _, err := lib.db.Exec("UPDATE materials SET version = version + 1, raw_text = '新版正文' WHERE id = ?", item.ID); err != nil {
		t.Fatal(err)
	}
	if target := attachmentTarget(t, lib, item.ID); target == nil || !target.NeedsRebuild {
		t.Fatalf("修订号过期应要求重建: %+v", target)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "上一版预算口径", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("过期修订的行不应命中: %+v, %v", hits, err)
	}
	written, err := lib.ReplaceAttachmentSegments(t.Context(), item.ID,
		marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "新版预算口径"}}), 1700000091000)
	if err != nil || written != 1 {
		t.Fatalf("重建: 写入 %d 段, %v", written, err)
	}
	if revision, parser := attachmentRevisionAndParser(t, lib.db, item.ID); revision != 2 || parser != "pdf-textlayer" {
		t.Fatalf("重建行必须带当前修订号: 修订 %d、解析器 %q（应为 2 / pdf-textlayer）", revision, parser)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "新版预算口径", AttachmentHitLimit); err != nil || len(hits) != 1 {
		t.Fatalf("重建后应恢复命中: %+v, %v", hits, err)
	}
	if target := attachmentTarget(t, lib, item.ID); target == nil || target.NeedsRebuild {
		t.Fatalf("重建后不应再要求重建: %+v", target)
	}
}

// 名单只收「未删除 + 有文档原件 + 解析器认得出」的素材，并按 created_at 倒序：
// 图片、缺 mime、mime 不是三种可解析格式、已删除的一律跳过。
func TestListAttachmentIndexTargetsFiltersNonDocumentMaterials(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	older, err := lib.ImportDocument(t.Context(), dir, "旧报告.pdf", "旧报告", "", []byte("pdf-old"), 1700000100000)
	if err != nil {
		t.Fatal(err)
	}
	newer, err := lib.ImportDocument(t.Context(), dir, "新报告.docx", "新报告", "", []byte("docx-new"), 1700000101000)
	if err != nil {
		t.Fatal(err)
	}
	deleted, err := lib.ImportDocument(t.Context(), dir, "已删除.pdf", "已删除", "", []byte("pdf-deleted"), 1700000102000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.DeleteMaterial(t.Context(), deleted.ID, 1700000103000); err != nil {
		t.Fatal(err)
	}
	// 元数据 mime 认不出的文档原件：前端同样解析不了，列出来只会让人点了没结果。
	if _, err := lib.db.Exec(`INSERT INTO materials
		(id,source_type,title,raw_text,content_hash,media_path,media_size_bytes,metadata_json,inbox_status,created_at,updated_at,version)
		VALUES ('material-unknown-doc','document','未知格式','正文','hash-unknown','media/document/unknown.bin',4,
		        '{"mime":"application/octet-stream"}','inbox',1700000104000,1700000104000,1)`); err != nil {
		t.Fatal(err)
	}
	targets, err := lib.ListAttachmentIndexTargets(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("名单条数: %d (%+v)", len(targets), targets)
	}
	if targets[0].MaterialID != newer.ID ||
		targets[0].MIME != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" ||
		targets[0].Parser != "docx" || !targets[0].NeedsRebuild {
		t.Fatalf("第一条应是未索引的新报告: %+v", targets[0])
	}
	if targets[1].MaterialID != older.ID || targets[1].Parser != "pdf-textlayer" || !targets[1].NeedsRebuild {
		t.Fatalf("第二条应是未索引的旧报告: %+v", targets[1])
	}
	for _, target := range targets {
		if target.MaterialID == "material-active" || target.MaterialID == "material-unknown-doc" || target.MaterialID == deleted.ID {
			t.Fatalf("不该进名单的素材出现了: %+v", target)
		}
	}
}
