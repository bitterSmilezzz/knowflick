package library

import (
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
