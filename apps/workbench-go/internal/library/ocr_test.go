package library

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"

	"knowflick.local/workbench-go/internal/media"
	"knowflick.local/workbench-go/internal/ocr"
)

const (
	ocrMaterial = "material-active"
	ocrImage    = "media/image/material.png"
)

func enqueueTestOCR(t *testing.T, lib *Library, relativePath string, now int64) {
	t.Helper()
	if queued, err := lib.EnqueueOCR(t.Context(), "material", ocrMaterial, relativePath, 1, now); err != nil || !queued {
		t.Fatalf("入队 %s：queued=%v err=%v", relativePath, queued, err)
	}
}

func seedOCRText(t *testing.T, lib *Library, text string) {
	t.Helper()
	enqueueTestOCR(t, lib, ocrImage, 1)
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE ocr_texts SET status = 'running'"); err != nil {
		t.Fatal(err)
	}
	counts, err := lib.finishOCR(t.Context(), ocrPage{"material", ocrMaterial, ocrImage, 1}, 2, text, 0.8, nil)
	if err != nil || counts.Done != 1 {
		t.Fatalf("写入识别结果：%+v, %v", counts, err)
	}
}

func assertOCRMatch(t *testing.T, lib *Library, match string, want int) {
	t.Helper()
	var count int
	err := lib.db.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM fts_ocr_texts WHERE fts_ocr_texts MATCH ?", match).Scan(&count)
	if err != nil || count != want {
		t.Fatalf("FTS MATCH %q = %d, %v，期望 %d", match, count, err, want)
	}
}

func TestOcrEnqueueIdempotent(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "原始识别文本")
	ctx := t.Context()
	for _, status := range []string{"done", "queued", "running", "failed", "cancelled"} {
		t.Run(status, func(t *testing.T) {
			if _, err := lib.db.ExecContext(ctx, "UPDATE ocr_texts SET status = ?, error = '先前状态', updated_at = 2", status); err != nil {
				t.Fatal(err)
			}
			reset := status == "failed" || status == "cancelled"
			if queued, err := lib.EnqueueOCR(ctx, "material", ocrMaterial, ocrImage, 1, 3); err != nil || queued != reset {
				t.Fatalf("状态 %s 再入队：queued=%v err=%v", status, queued, err)
			}
			wantStatus, wantError, wantUpdated := status, "先前状态", int64(2)
			if reset {
				wantStatus, wantError, wantUpdated = "queued", "", 3
			}
			var gotStatus, gotError string
			var created, updated int64
			if err := lib.db.QueryRowContext(ctx, "SELECT status, COALESCE(error, ''), created_at, updated_at FROM ocr_texts").Scan(&gotStatus, &gotError, &created, &updated); err != nil {
				t.Fatal(err)
			}
			if gotStatus != wantStatus || gotError != wantError || created != 1 || updated != wantUpdated {
				t.Fatalf("状态=%s 错误=%q 创建=%d 更新=%d", gotStatus, gotError, created, updated)
			}
		})
	}
	assertOCRMatch(t, lib, "原始识别文本", 1)
}

func TestOcrEnqueueRejectsInvalidOwnerPathAndPage(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	for _, tc := range []struct {
		name, kind, id, path, message string
		page                          int
	}{
		{"空归属", "material", " ", ocrImage, "缺少文字识别", 1},
		{"未知类型", "card", ocrMaterial, ocrImage, "只支持素材或笔记", 1},
		{"素材不存在", "material", "missing", ocrImage, "找不到文字识别", 1},
		{"笔记不存在", "note", "missing", ocrImage, "找不到文字识别", 1},
		{"素材在回收站", "material", "material-deleted", ocrImage, "回收站", 1},
		{"空路径", "material", ocrMaterial, "", "附件路径无效", 1},
		{"越界路径", "material", ocrMaterial, "media/../private.png", "附件路径无效", 1},
		{"零页", "material", ocrMaterial, ocrImage, "页码从 1 开始", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queued, err := lib.EnqueueOCR(t.Context(), tc.kind, tc.id, tc.path, tc.page, 1)
			if queued || err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("期待中文错误 %q，返回 queued=%v err=%v", tc.message, queued, err)
			}
		})
	}
	if queued, err := lib.EnqueueOCR(t.Context(), "note", "note-active", ocrImage, 1, 1); err != nil || !queued {
		t.Fatalf("可访问的笔记可以入队：%v, %v", queued, err)
	}
}

func TestOcrPipelineOnSeededLibrary(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Vision 真机识别仅在 macOS 运行；引擎缺失由 TestOcrFailureDoesNotBlockImport 验证")
	}
	file := os.Getenv("KF_OCR_TEST_IMAGE")
	if file == "" {
		t.Skip("设置 KF_OCR_TEST_IMAGE 指向带文字的图片后运行真机识别")
	}
	lib, dir := newDocumentLibrary(t)
	id, relative := importOCRImage(t, lib, dir, file)
	enqueueTestOCR(t, lib, ocrImage, 2)
	counts, err := lib.RunOCR(t.Context(), dir, 3)
	pending, pendingErr := lib.OCRStatus(t.Context(), "material", ocrMaterial)
	if pendingErr != nil || len(pending) != 1 || pending[0].Status != "queued" {
		t.Fatalf("首个任务成功后，本次调用仍应保留其它排队项：%+v, %v", pending, pendingErr)
	}
	items, statusErr := lib.OCRStatus(t.Context(), "material", id)
	if err != nil || counts != (OCRRunCounts{Done: 1}) || statusErr != nil || len(items) != 1 {
		t.Fatalf("识别回执：%+v, %v；状态：%+v, %v", counts, err, items, statusErr)
	}
	item := items[0]
	if item.RelativePath != relative || item.Page != 1 || item.Status != "done" || item.Provider != "vision" || item.Error != "" ||
		item.Confidence == nil || *item.Confidence <= 0 || *item.Confidence > 1 || item.HasCorrection || strings.TrimSpace(item.Text) == "" {
		t.Fatalf("识别结果异常：%+v", item)
	}
	words := strings.FieldsFunc(item.Text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if len(words) == 0 {
		t.Fatalf("识别文本没有可检索的词：%q", item.Text)
	}
	assertOCRMatch(t, lib, words[0], 1)
	hits, err := lib.SearchAttachmentTexts(t.Context(), words[0], 10)
	if err != nil || len(hits) != 1 || hits[0].MaterialID != id || hits[0].RelativePath != relative || hits[0].PositionIndex != 1 {
		t.Fatalf("附件搜索结果：%+v, %v", hits, err)
	}
	const corrected = "handcorrectedocrresult"
	if ok, err := lib.SaveOCRCorrection(t.Context(), "material", id, relative, 1, corrected, 3); err != nil || !ok {
		t.Fatalf("保存真机识别的纠错：%v, %v", ok, err)
	}
	assertOCRMatch(t, lib, words[0], 0)
	assertOCRMatch(t, lib, corrected, 1)
	t.Logf("Vision 识别 %q，页置信度 %.3f，附件搜索与纠错检查通过", item.Text, *item.Confidence)
}

func TestOcrFailureDoesNotBlockImport(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	file := filepath.Join(t.TempDir(), "ocr.png")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	lib, dir := newDocumentLibrary(t)
	id, _ := importOCRImage(t, lib, dir, file)
	counts, err := lib.RunOCR(t.Context(), dir, 2)
	items, statusErr := lib.OCRStatus(t.Context(), "material", id)
	if err != nil || counts != (OCRRunCounts{Failed: 1}) || statusErr != nil || len(items) != 1 {
		t.Fatalf("识别回执：%+v, %v；状态：%+v, %v", counts, err, items, statusErr)
	}
	if item := items[0]; item.Status != "failed" || item.Error != ocr.ErrEngineMissing.Error() || item.Text != "" || item.Confidence != nil {
		t.Fatalf("应记录引擎缺失及其原文：%+v", item)
	}
	if material, err := lib.GetMaterial(t.Context(), id); err != nil || material == nil {
		t.Fatalf("识别失败后仍能读素材：%+v, %v", material, err)
	}
	t.Log(items[0].Error)
}

func importOCRImage(t *testing.T, lib *Library, dir, file string) (id, relative string) {
	t.Helper()
	id, err := lib.ImportImage(t.Context(), dir, file, 1)
	if err != nil || id == "" {
		t.Fatalf("导入图片：%q, %v", id, err)
	}
	item, err := lib.GetMaterial(t.Context(), id)
	if err != nil || item == nil || item.MediaPath == nil {
		t.Fatalf("读回图片素材：%+v, %v", item, err)
	}
	relative = *item.MediaPath
	if queued, err := lib.EnqueueOCR(t.Context(), "material", id, relative, 1, 1); err != nil || !queued {
		t.Fatalf("入队已导入的图片：%v, %v", queued, err)
	}
	return id, relative
}

func TestOcrCorrectionRebuildsFts(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "rawtoken")
	assertOCRMatch(t, lib, "rawtoken", 1)
	for _, tc := range []struct {
		corrected, hit, miss string
	}{
		{"correctedtoken", "correctedtoken", "rawtoken"},
		{"", "rawtoken", "correctedtoken"},
	} {
		ok, err := lib.SaveOCRCorrection(t.Context(), "material", ocrMaterial, ocrImage, 1, tc.corrected, 3)
		if err != nil || !ok {
			t.Fatalf("写纠错：%v, %v", ok, err)
		}
		assertOCRMatch(t, lib, tc.hit, 1)
		assertOCRMatch(t, lib, tc.miss, 0)
		items, err := lib.OCRStatus(t.Context(), "material", ocrMaterial)
		if err != nil || len(items) != 1 || items[0].Text != "rawtoken" || items[0].CorrectedText != tc.corrected || items[0].HasCorrection != (tc.corrected != "") {
			t.Fatalf("纠错后的状态：%+v, %v", items, err)
		}
	}
	if ok, err := lib.SaveOCRCorrection(t.Context(), "material", ocrMaterial, ocrImage, 2, "不存在", 3); ok || err == nil || !strings.Contains(err.Error(), "找不到要纠错") {
		t.Fatalf("保存不存在的页：%v, %v", ok, err)
	}
}

func TestOcrChineseLikeFallback(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "本季度预算已核定")
	assertOCRMatch(t, lib, "预算", 0)
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", 10)
	if err != nil || len(hits) != 1 || hits[0].Parser != "ocr" || !strings.Contains(hits[0].Snippet, "预算") {
		t.Fatalf("连续中文的附件搜索结果：%+v，%v", hits, err)
	}
}

// 规格第 3 条：识别模块关闭后，检索必须回退到全文索引（附件文本 + 素材正文），
// 且不能报错——用户关的是「扫描仪」，不是整个搜索。
func TestOcrDisabledFallsBackToFullText(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	const documentText = "扫描件预算口径核定"
	segments := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Label: "第 1 页", Text: documentText}})
	document, err := lib.ImportDocumentWithSegments(t.Context(), dir, "扫描件.pdf", "扫描件", "扫描件正文", segments, []byte("%PDF-1.7"), 1700000020000)
	if err != nil {
		t.Fatal(err)
	}
	const ocrText = "识别得到的预算口径"
	seedOCRText(t, lib, ocrText)
	// 前提：开关开着时，OCR 命中确实会出现在结果里——否则下面的「消失」可能只是本来就没有。
	hits, err := lib.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit)
	if err != nil {
		t.Fatal(err)
	}
	var sawDocument, sawOCR bool
	for _, hit := range hits {
		sawDocument = sawDocument || (hit.Parser == "pdf-textlayer" && hit.MaterialID == document.ID)
		sawOCR = sawOCR || hit.Parser == ocrAttachmentParser
	}
	if !sawDocument || !sawOCR {
		t.Fatalf("开关开启时两类命中都应出现：附件=%v OCR=%v（%+v）", sawDocument, sawOCR, hits)
	}

	// 关闭后：同一查询不再带 OCR 命中，但全文命中照旧，且**不报错**。
	hits, err = lib.SearchAttachmentTextsWithoutOCR(t.Context(), "预算口径", AttachmentHitLimit)
	if err != nil {
		t.Fatalf("关闭识别后检索不应报错：%v", err)
	}
	if len(hits) != 1 || hits[0].Parser != "pdf-textlayer" || hits[0].MaterialID != document.ID {
		t.Fatalf("关闭识别后应只剩全文命中：%+v", hits)
	}
	// 纠错文本留在库里：关开关不是删数据，重新打开就恢复。
	if items, statusErr := lib.OCRStatus(t.Context(), "material", ocrMaterial); statusErr != nil || len(items) != 1 || items[0].Text != ocrText {
		t.Fatalf("关闭开关不应清掉识别结果：%+v, %v", items, statusErr)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算口径", AttachmentHitLimit); err != nil || len(hits) != 2 {
		t.Fatalf("重新打开后 OCR 命中应恢复：%+v, %v", hits, err)
	}
}

// 笔记内粘贴的图片：归属是该笔记，识别与检索都要能用，并带着笔记标题回来。
// 只放开识别、不改检索的话会出现「搜得到字、但不知道在哪篇笔记」——那等于搜不到。
func TestOcrNoteOwnedImageIsSearchableUnderNoteTitle(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	const notePath = "media/image/material.png" // 夹具正文已引用这张图；检索要求正文里真有这条引用
	if queued, err := lib.EnqueueOCR(t.Context(), "note", "note-active", notePath, 1, 1); err != nil || !queued {
		t.Fatalf("笔记附件入队：%v, %v", queued, err)
	}
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE ocr_texts SET status = 'running' WHERE owner_kind = 'note'"); err != nil {
		t.Fatal(err)
	}
	const noteText = "笔记图片里的季度预算口径"
	if counts, err := lib.finishOCR(t.Context(), ocrPage{"note", "note-active", notePath, 1}, 2, noteText, 0.7, nil); err != nil || counts.Done != 1 {
		t.Fatalf("写入笔记识别结果：%+v, %v", counts, err)
	}
	// 单字查询走 FTS，两字中文走 LIKE 兜底；两条路径都要能命中笔记归属。
	for _, query := range []string{"季度预算", "预算"} {
		hits, err := lib.SearchAttachmentTexts(t.Context(), query, AttachmentHitLimit)
		if err != nil || len(hits) != 1 {
			t.Fatalf("查询 %q 的命中：%+v, %v", query, hits, err)
		}
		if hit := hits[0]; hit.MaterialID != "note-active" || hit.MaterialTitle != "当前笔记" || hit.RelativePath != notePath || hit.Parser != ocrAttachmentParser {
			t.Fatalf("笔记命中应带笔记 id 与标题：%+v", hit)
		}
	}
	// 笔记进回收站后不再可检索，与素材同一口径。
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE notes SET is_deleted = 1 WHERE id = 'note-active'"); err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("回收站笔记不该被搜到：%+v, %v", hits, err)
	}
}

// 取消要落到表里：前端「停止」只停住自己的循环，排队行仍是 queued，
// 重开界面会继续跑——用户以为停了、实际没停。
// PDF 按页识别：页码由 PDFKit 给出，不按「已有解析器猜页号」——那会给出错误出处。
// 用真机生成的两页中文 PDF 验证第 2 页能识别出这一页自己的文字（不是第 1 页的）。
func TestOcrPdfPageUsesRealPageNumber(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("PDFKit 渲染只在 macOS")
	}
	pdf := os.Getenv("KF_OCR_TEST_PDF")
	if pdf == "" {
		t.Skip("设置 KF_OCR_TEST_PDF 指向一份带文字的 PDF 后运行真实分页识别")
	}
	lib, dir := newDocumentLibrary(t)
	payload, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	item, err := lib.ImportDocument(t.Context(), dir, filepath.Base(pdf), "两页中文 PDF", "封面与结论", payload, 1700000040000)
	if err != nil {
		t.Fatal(err)
	}
	if queued, err := lib.EnqueueOCR(t.Context(), "material", item.ID, *item.MediaPath, 2, 1); err != nil || !queued {
		t.Fatalf("PDF 第 2 页入队：%v, %v", queued, err)
	}
	counts, err := lib.RunOCR(t.Context(), dir, 2)
	rows, statusErr := lib.OCRStatus(t.Context(), "material", item.ID)
	if err != nil || counts != (OCRRunCounts{Done: 1}) || statusErr != nil || len(rows) != 1 || rows[0].Status != "done" {
		t.Fatalf("PDF 第 2 页识别：%+v, %v；状态：%+v, %v", counts, err, rows, statusErr)
	}
	if rows[0].Page != 2 || rows[0].Provider != "vision" || !strings.Contains(rows[0].Text, "第二页") {
		t.Fatalf("第 2 页应识别出这一页自己的文字：%+v", rows[0])
	}
	// 诊断：把渲染出的一页留在 KF_OCR_KEEP_PAGE 指定的位置，便于核对是真的空白还是识别问题。
	if keep := os.Getenv("KF_OCR_KEEP_PAGE"); keep != "" {
		t.Logf("库内 PDF：%s", *item.MediaPath)
		if data, err := media.Read(dir, *item.MediaPath); err == nil {
			t.Logf("库内 PDF 字节数：%d（原文件 %d）", len(data), len(payload))
		}
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "复购率", AttachmentHitLimit); err != nil || len(hits) != 1 || hits[0].PositionIndex != 2 || hits[0].OwnerKind != "material" {
		t.Fatalf("PDF 命中应带第 2 页出处：%+v, %v", hits, err)
	}
}

// 批量补识别：给库里已有的图片补入队列，已识别的页不重排。
func TestOcrBackfillEnqueuesOnlyMissingPages(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	ctx := t.Context()
	// 素材 material-active 的附件是 media/image/material.png（夹具已建）。
	// 先把它识别成 done，再补识别：done 的页不该被重排。
	seedOCRText(t, lib, "已经识别过的预算口径")
	before, err := lib.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(before) != 1 || before[0].Status != "done" {
		t.Fatalf("前置识别状态：%+v, %v", before, err)
	}
	counts, err := lib.EnqueueOCRBackfill(ctx, dir, 5, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Queued != 0 || counts.Skipped != 1 || counts.HasMore {
		t.Fatalf("已识别的页应跳过且扫到库尾：%+v", counts)
	}
	after, err := lib.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(after) != 1 || after[0].Status != "done" || after[0].Text != "已经识别过的预算口径" {
		t.Fatalf("补识别不该改动已完成的结果：%+v, %v", after, err)
	}
}

// 续扫：把游标原样传回时不该从头再扫——否则已完成页每批都被重复计数、
// 失败页每批都被重新排队，一份坏 PDF 会让补识别原地打转。
//
// 夹具只有一条未删除素材（别的用例依赖这个数字），所以这里自己插第二条：
// 只有一条时第一批就会扫到库尾、游标清空，验不出「不回头」。
func TestOcrBackfillCursorDoesNotRescanPrefix(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	ctx := t.Context()
	seedOCRText(t, lib, "已经识别过的预算口径")
	// 只有两条素材时第一批就会扫到库尾、游标清空，验不出「不回头」；
	// 插到三条，才有一条「扫到一半停下、下次接着扫」的现场。
	for _, row := range []struct {
		id    string
		day   int
		title string
	}{
		{"material-later", 1800000000000, "后导入的图片"},
		{"material-last", 1900000000000, "最后导入的图片"},
	} {
		if _, err := lib.db.ExecContext(ctx, `INSERT INTO materials
            (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,metadata_json,
             inbox_status,media_path,media_size_bytes,created_at,updated_at,version)
            VALUES (?, 'image', ?, 'https://example.com/x', ?, ?, ?, '{}', 'inbox',
                    'media/image/material.png', 4, ?, ?, 1)`, row.id, row.title, row.title, row.title,
			"hash-"+row.id, row.day, row.day); err != nil {
			t.Fatal(err)
		}
	}
	// 第一条素材的那一页已识别：limit=1 时它只能算「跳过」，名额留给下一条。
	first, err := lib.EnqueueOCRBackfill(ctx, dir, 1, "", 2)
	if err != nil {
		t.Fatalf("第一批：%+v, %v", first, err)
	}
	if first.Skipped != 1 || first.Queued != 1 || !first.HasMore {
		t.Fatalf("第一批应跳过已识别的那一页、排入下一条、并且后面还有素材：%+v", first)
	}
	second, err := lib.EnqueueOCRBackfill(ctx, dir, 1, first.Cursor, 3)
	if err != nil {
		t.Fatalf("第二批：%+v, %v", second, err)
	}
	// 关键断言：第二批不该再把第一条素材算进来（那会让「跳过」越滚越大）。
	if second.Skipped != 0 || second.Queued != 1 {
		t.Fatalf("续扫不该把已扫过的素材再数一遍：%+v", second)
	}
}

// 引擎不在 ≠ 文件坏：Windows/Linux 没有 Vision，那时报「读不出页数」
// 会让用户去修一个其实没坏的 PDF。
//
// 为什么测分类而不是测整个补识别：本机（macOS）Vision 可用，构造不出引擎缺失的现场；
// 把分类抽成 isEngineMissing 后，这条口径在任意平台都有回归。
func TestOcrBackfillSeparatesEngineMissingFromUnreadable(t *testing.T) {
	if !isEngineMissing(ocr.ErrEngineMissing) {
		t.Fatal("引擎缺失错误应被判为 engineMissing")
	}
	if !isEngineMissing(fmt.Errorf("读取 PDF 页数：%w", ocr.ErrEngineMissing)) {
		t.Fatal("包装过的引擎缺失错误也应被判为 engineMissing")
	}
	if isEngineMissing(errors.New("PDF 页数无效，可能是空白文件或已损坏")) {
		t.Fatal("文件损坏不该被当成引擎缺失")
	}
	if isEngineMissing(nil) {
		t.Fatal("没有错误当然不是引擎缺失")
	}
}

// 失败页在同一轮里只重排一次：入队把 failed 重置为 queued 是「重试」的正确语义，
// 但补识别不能靠这个语义反复重排同一页——那等于无限重试。
func TestOcrBackfillRequeuesFailedPageOnlyOnce(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	ctx := t.Context()
	seedOCRText(t, lib, "会被标成失败的页")
	if _, err := lib.db.ExecContext(ctx, "UPDATE ocr_texts SET status = 'failed', error = '引擎缺失'"); err != nil {
		t.Fatal(err)
	}
	first, err := lib.EnqueueOCRBackfill(ctx, dir, 5, "", 2)
	if err != nil {
		t.Fatalf("补识别：%+v, %v", first, err)
	}
	if first.Queued != 1 {
		t.Fatalf("失败页应被重排一次：%+v", first)
	}
	// 再点一次（游标为空 = 从头开始）：这时那一页是 queued，不该再算成「重排」。
	second, err := lib.EnqueueOCRBackfill(ctx, dir, 5, "", 3)
	if err != nil {
		t.Fatalf("再次补识别：%+v, %v", second, err)
	}
	if second.Queued != 0 || second.Skipped != 1 {
		t.Fatalf("排队中的页不该被重复重排：%+v", second)
	}
}

// limit 是**页数**上限：一份多页 PDF 不该一次把队列灌满。
func TestOcrBackfillHonoursPageLimit(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("PDF 页数依赖 PDFKit")
	}
	pdf := os.Getenv("KF_OCR_TEST_PDF")
	if pdf == "" {
		t.Skip("设置 KF_OCR_TEST_PDF 指向一份多页 PDF")
	}
	lib, dir := newDocumentLibrary(t)
	payload, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	item, err := lib.ImportDocument(t.Context(), dir, filepath.Base(pdf), "两页中文 PDF", "封面与结论", payload, 1700000050000)
	if err != nil {
		t.Fatal(err)
	}
	// 夹具里还有一张图片素材（1 页），按 created_at 排在前面。
	// 所以 limit 按**页**截断时，第一次 limit=1 只会排到那张图，PDF 一页都排不上；
	// 这正说明 limit 不是「份数」。
	first, err := lib.EnqueueOCRBackfill(t.Context(), dir, 1, "", 3)
	if err != nil || first.Queued != 1 {
		t.Fatalf("limit=1 应只入队 1 页：%+v, %v", first, err)
	}
	if rows, err := lib.OCRStatus(t.Context(), "material", item.ID); err != nil || len(rows) != 0 {
		t.Fatalf("第一页名额被图片占掉，PDF 还不该有排队页：%+v, %v", rows, err)
	}
	// 再补 2 页：PDF 两页都该排上。
	second, err := lib.EnqueueOCRBackfill(t.Context(), dir, 2, first.Cursor, 4)
	if err != nil || second.Queued != 2 {
		t.Fatalf("再补 2 页应正好排入 PDF 两页：%+v, %v", second, err)
	}
	rows, err := lib.OCRStatus(t.Context(), "material", item.ID)
	if err != nil || len(rows) != 2 {
		t.Fatalf("PDF 应有两页排队：%+v, %v", rows, err)
	}
	for _, row := range rows {
		if row.Status != "queued" {
			t.Fatalf("两页都应排队：%+v", rows)
		}
	}
}

func TestOcrCancelMarksQueuedAndRunningButKeepsDone(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	seedOCRText(t, lib, "已识别的预算口径")
	if _, err := lib.db.ExecContext(ctx, "UPDATE ocr_texts SET status = 'done'"); err != nil {
		t.Fatal(err)
	}
	enqueueTestOCR(t, lib, "media/image/queued.png", 2)
	enqueueTestOCR(t, lib, "media/image/running.png", 3)
	if _, err := lib.db.ExecContext(ctx, "UPDATE ocr_texts SET status = 'running' WHERE relative_path = 'media/image/running.png'"); err != nil {
		t.Fatal(err)
	}
	count, err := lib.CancelOCR(ctx, "material", ocrMaterial, 4)
	if err != nil || count != 2 {
		t.Fatalf("取消页数 = %d, %v；期望 2（排队与识别中各一页）", count, err)
	}
	items, err := lib.OCRStatus(ctx, "material", ocrMaterial)
	if err != nil || len(items) != 3 {
		t.Fatalf("取消后状态：%+v, %v", items, err)
	}
	byStatus := map[string]string{}
	for _, item := range items {
		byStatus[item.RelativePath] = item.Status
	}
	if byStatus[ocrImage] != "done" || byStatus["media/image/queued.png"] != "cancelled" || byStatus["media/image/running.png"] != "cancelled" {
		t.Fatalf("取消应只动排队与识别中：%+v", byStatus)
	}
	// 重复取消没有可取消的页：计数为 0，不报错。
	if again, err := lib.CancelOCR(ctx, "material", ocrMaterial, 5); err != nil || again != 0 {
		t.Fatalf("再次取消：%d, %v", again, err)
	}
	// 已取消的页可以重试（EnqueueOCR 允许 failed/cancelled 回到 queued）。
	if queued, err := lib.EnqueueOCR(ctx, "material", ocrMaterial, "media/image/queued.png", 1, 6); err != nil || !queued {
		t.Fatalf("取消后重试：%v, %v", queued, err)
	}
}

func TestOcrStaleRunningResetOnOpen(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	enqueueTestOCR(t, lib, ocrImage, 1)
	markRunning := func() {
		t.Helper()
		if _, err := lib.db.ExecContext(t.Context(), "UPDATE ocr_texts SET status = 'running'"); err != nil {
			t.Fatal(err)
		}
	}
	markRunning()
	for _, want := range []int{1, 0} {
		if count, err := lib.ResetStaleOCR(t.Context(), 2); err != nil || count != want {
			t.Fatalf("重置识别页数量应为 %d，返回 %d, %v", want, count, err)
		}
	}
	markRunning()
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenForWrite(t.Context(), lib.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	items, err := reopened.OCRStatus(t.Context(), "material", ocrMaterial)
	if err != nil || len(items) != 1 || items[0].Status != "queued" {
		t.Fatalf("重开后的识别状态：%+v, %v", items, err)
	}
	if count, err := reopened.ResetStaleOCR(t.Context(), 3); err != nil || count != 0 {
		t.Fatalf("重开后再次重置：%d, %v", count, err)
	}
}

func TestOcrTablesAppearOnOldLibrary(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.db.ExecContext(ctx, "DROP TRIGGER sync_ocr_material_visibility; DROP TABLE fts_ocr_texts; DROP TABLE ocr_texts"); err != nil {
		t.Fatal(err)
	}
	path := lib.dbPath
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if items, err := ro.OCRStatus(ctx, "material", ocrMaterial); err != nil || len(items) != 0 {
		t.Fatalf("只读旧库的识别状态应为空：%+v, %v", items, err)
	}
	if ro.hasOCR {
		t.Fatal("只读旧库不应建表")
	}
	if err := ro.Close(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		reopened, err := OpenForWrite(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		var tables int
		if err := reopened.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE type = 'table' AND name IN ('ocr_texts', 'fts_ocr_texts')").Scan(&tables); err != nil || tables != 2 {
			t.Fatalf("第 %d 次打开，OCR 表数量为 %d：%v", i+1, tables, err)
		}
		material, err := reopened.GetMaterial(ctx, ocrMaterial)
		if err != nil || material == nil || material.RawText != "素材正文 zebra" {
			t.Fatalf("迁移须保留旧素材：%+v, %v", material, err)
		}
		if i == 0 {
			seedOCRText(t, reopened, "migrationtoken")
		}
		assertOCRMatch(t, reopened, "migrationtoken", 1)
	}
}

func TestOcrMaterialSoftDeleteRemovesSearchAndKeepsCorrection(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedOCRText(t, lib, "rawtoken")
	ctx := t.Context()
	if ok, err := lib.SaveOCRCorrection(ctx, "material", ocrMaterial, ocrImage, 1, "restorabletoken", 3); err != nil || !ok {
		t.Fatalf("保存纠错：%v, %v", ok, err)
	}
	assertOCRMatch(t, lib, "restorabletoken", 1)
	if ok, err := lib.DeleteMaterial(ctx, ocrMaterial, 4); err != nil || !ok {
		t.Fatalf("软删除素材：%v, %v", ok, err)
	}
	assertOCRMatch(t, lib, "restorabletoken", 0)
	if hits, err := lib.SearchAttachmentTexts(ctx, "restorabletoken", 10); err != nil || len(hits) != 0 {
		t.Fatalf("回收站素材不能被搜到：%+v, %v", hits, err)
	}
	if ok, err := lib.UndeleteMaterial(ctx, ocrMaterial, 5); err != nil || !ok {
		t.Fatalf("恢复素材：%v, %v", ok, err)
	}
	assertOCRMatch(t, lib, "restorabletoken", 1)
	assertOCRMatch(t, lib, "rawtoken", 0)
}

func TestOcrRunCapsAtOnePageAndClaimsOldest(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	enqueueTestOCR(t, lib, "media/image/a.png", 10)
	enqueueTestOCR(t, lib, "media/image/z.png", 1)
	enqueueTestOCR(t, lib, "media/image/m.png", 5)
	counts, err := lib.RunOCR(t.Context(), dir, 11)
	items, statusErr := lib.OCRStatus(t.Context(), "material", ocrMaterial)
	if err != nil || counts != (OCRRunCounts{Failed: 1}) || statusErr != nil || len(items) != 3 {
		t.Fatalf("识别回执：%+v, %v；状态：%+v, %v", counts, err, items, statusErr)
	}
	if items[0].Status != "queued" || items[1].Status != "queued" || items[2].Status != "failed" {
		t.Fatalf("一次只处理最早入队的 z.png：%+v", items)
	}
}

// 同一个词既在素材图片里、也在笔记图片里：两条支路都要返回。
// 命中素材就提前返回会让笔记结果永远不出现——而「图里的字搜得到、但不知道在哪篇笔记」
// 正是笔记归属要解决的问题。
func TestOcrMixedOwnersBothSurface(t *testing.T) {
	lib, dir := newDocumentLibrary(t)
	typed := marshalSegments(t, []AttachmentSegment{{Kind: "page", Index: 1, Text: "扫描件里的复购率口径"}})
	if _, err := lib.ImportDocumentWithSegments(t.Context(), dir, "扫描件.pdf", "扫描件", "扫描件正文", typed, []byte("%PDF-1.7"), 1700000030000); err != nil {
		t.Fatal(err)
	}
	// 素材图片与笔记图片各写一条同词识别结果。
	seedOCRText(t, lib, "素材图片里的复购率口径")
	if queued, err := lib.EnqueueOCR(t.Context(), "note", "note-active", ocrImage, 1, 2); err != nil || !queued {
		t.Fatalf("笔记附件入队：%v, %v", queued, err)
	}
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE ocr_texts SET status = 'running' WHERE owner_kind = 'note'"); err != nil {
		t.Fatal(err)
	}
	if counts, err := lib.finishOCR(t.Context(), ocrPage{"note", "note-active", ocrImage, 1}, 3, "笔记图片里的复购率口径", 0.6, nil); err != nil || counts.Done != 1 {
		t.Fatalf("写入笔记识别结果：%+v, %v", counts, err)
	}
	hits, err := lib.SearchAttachmentTexts(t.Context(), "复购率", AttachmentHitLimit)
	if err != nil {
		t.Fatal(err)
	}
	var owners []string
	for _, hit := range hits {
		owners = append(owners, hit.OwnerKind+":"+hit.MaterialID)
	}
	if len(owners) != 3 || owners[1] != "material:"+ocrMaterial || owners[2] != "note:note-active" {
		t.Fatalf("素材与笔记命中都应返回：%+v", owners)
	}
}

// 正文里删掉图片引用后，这条识别结果不该再被搜到：搜到了却打不开、看不到那张图，
// 就是「来源不可复核」的假命中。
func TestOcrNoteImageRemovedFromBodyIsNotSearchable(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	// 用一张正文**没有**引用的图：夹具正文引用的正是 media/image/material.png。
	const notReferenced = "media/image/unreferenced.png"
	if queued, err := lib.EnqueueOCR(t.Context(), "note", "note-active", notReferenced, 1, 1); err != nil || !queued {
		t.Fatalf("笔记附件入队：%v, %v", queued, err)
	}
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE ocr_texts SET status = 'running' WHERE owner_kind = 'note'"); err != nil {
		t.Fatal(err)
	}
	if counts, err := lib.finishOCR(t.Context(), ocrPage{"note", "note-active", notReferenced, 1}, 2, "笔记图片里的预算口径", 0.7, nil); err != nil || counts.Done != 1 {
		t.Fatalf("写入笔记识别结果：%+v, %v", counts, err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit); err != nil || len(hits) != 0 {
		t.Fatalf("正文未引用这张图时不该有笔记命中：%+v, %v", hits, err)
	}
	if _, err := lib.db.ExecContext(t.Context(), "UPDATE notes SET body_md = body_md || '\n\n![图](' || ? || ')' WHERE id = 'note-active'", notReferenced); err != nil {
		t.Fatal(err)
	}
	if hits, err := lib.SearchAttachmentTexts(t.Context(), "预算", AttachmentHitLimit); err != nil || len(hits) != 1 || hits[0].OwnerKind != "note" {
		t.Fatalf("正文引用这张图后应恢复命中：%+v, %v", hits, err)
	}
}
