package library

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/media"
	"knowflick.local/workbench-go/internal/ocr"
)

const visionOCRProvider = "vision"

// 同进程用多个连接打开同一库时，打开动作不能把正在识别的页误认作崩溃残留。
var activeOCR = struct {
	sync.Mutex
	databases map[string]activeOCRPage
}{databases: make(map[string]activeOCRPage)}

type activeOCRPage struct {
	ocrPage
	cancel context.CancelFunc
}

// OCRRunCounts 统计本次写入库的完成和失败页数。
type OCRRunCounts struct {
	Done   int `json:"done"`
	Failed int `json:"failed"`
}

// OCRStatusRow 是素材详情中一页识别结果的状态与可编辑文本。
type OCRStatusRow struct {
	RelativePath  string   `json:"relativePath"`
	Page          int      `json:"page"`
	Status        string   `json:"status"`
	Error         string   `json:"error"`
	Provider      string   `json:"provider"`
	Confidence    *float64 `json:"confidence"`
	Text          string   `json:"text"`
	CorrectedText string   `json:"correctedText"`
	HasCorrection bool     `json:"hasCorrection"`
}

type ocrPage struct {
	ownerKind, ownerID, relativePath string
	page                             int
}

const liveOCROwner = `(
    (ocr_texts.owner_kind = 'material' AND EXISTS (
        SELECT 1 FROM materials WHERE id = ocr_texts.owner_id AND is_deleted = 0
    )) OR (ocr_texts.owner_kind = 'note' AND EXISTS (
        SELECT 1 FROM notes WHERE id = ocr_texts.owner_id AND is_deleted = 0
    ))
)`

func ocrOwnerTable(kind, id string) (string, error) {
	if strings.TrimSpace(id) == "" {
		return "", errors.New("缺少文字识别的素材或笔记标识，请重新打开条目")
	}
	switch kind {
	case "material":
		return "materials", nil
	case "note":
		return "notes", nil
	default:
		return "", errors.New("文字识别只支持素材或笔记，请检查附件归属")
	}
}

func validateOCRPage(relativePath string, page int) error {
	if !strings.HasPrefix(relativePath, "media/") || !fs.ValidPath(relativePath) || strings.ContainsAny(relativePath, "\\:\x00") {
		return errors.New("附件路径无效，请重新选择库内附件")
	}
	if page < 1 {
		return errors.New("文字识别页码从 1 开始，请重新选择附件页")
	}
	return nil
}

// EnqueueOCR 为一个可访问的附件页入队，或重试已经失败或取消的页。
func (l *Library) EnqueueOCR(ctx context.Context, ownerKind, ownerID, relativePath string, page int, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	ownerTable, err := ocrOwnerTable(ownerKind, ownerID)
	if err != nil {
		return false, err
	}
	if err := validateOCRPage(relativePath, page); err != nil {
		return false, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, errtext.Wrap("无法开始文字识别入队", err)
	}
	defer tx.Rollback()
	ownerQuery := "SELECT 1 FROM " + ownerTable + " WHERE id = ? AND is_deleted = 0"
	res, err := tx.ExecContext(ctx, `
        INSERT INTO ocr_texts (owner_kind, owner_id, relative_path, page, text, provider, status, created_at, updated_at)
        SELECT ?, ?, ?, ?, '', '', 'queued', ?, ? WHERE EXISTS (`+ownerQuery+`)
        ON CONFLICT (owner_kind, owner_id, relative_path, page) DO UPDATE SET
            status = 'queued', error = NULL, updated_at = excluded.updated_at
        WHERE ocr_texts.status IN ('failed', 'cancelled')`, ownerKind, ownerID, relativePath, page, now, now, ownerID)
	if err != nil {
		return false, errtext.Wrap("文字识别入队失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, errtext.Wrap("无法确认文字识别入队结果", err)
	}
	if changed == 0 {
		var reachable bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS ("+ownerQuery+")", ownerID).Scan(&reachable); err != nil {
			return false, errtext.Wrap("无法检查附件归属", err)
		}
		if !reachable {
			return false, errors.New("找不到文字识别对应的素材或笔记，请刷新或从回收站恢复后重试")
		}
		return false, nil
	}
	if err := tx.Commit(); err != nil {
		return false, errtext.Wrap("文字识别入队失败", err)
	}
	return true, nil
}

// OCRBackfillCounts 是一次补识别入队的回执。
//
// 失败按原因分开计数：读不出页数（PDF 损坏）、本机没有识别引擎、入队事务失败
// 是三种不同的处境，混成一个数字后用户看到「失败 3 页」不知道该修文件、
// 换机器还是重开库。
type OCRBackfillCounts struct {
	// Queued 是本次真正新增或重排进队列的页数。
	Queued int `json:"queued"`
	// Skipped 是已有识别结果（或已在队列）而跳过的页数。
	Skipped int `json:"skipped"`
	// Unreadable 是读不出页数的附件数（不会因此中断其余附件）。
	Unreadable int `json:"unreadable"`
	// EngineMissing 是本机没有识别引擎而跳过的附件数（与「文件坏」原因不同）。
	EngineMissing int `json:"engineMissing"`
	// EnqueueFailed 是入队本身失败的页数。
	EnqueueFailed int `json:"enqueueFailed"`
	// HasMore 表示游标之后还有没扫过的页——调用方据此决定要不要再来一批。
	HasMore bool `json:"hasMore"`
	// Cursor 是续扫位置，下一次调用原样传回。
	Cursor string `json:"cursor"`
}

// ocrBackfillCursor 是续扫位置：扫到哪一份素材的第几页为止。
type ocrBackfillCursor struct {
	createdAt int64
	id        string
	page      int
}

// 游标序列化成 `createdAt:id:page`。id 从右边切，所以 id 里出现冒号也不会串位。
func formatOCRBackfillCursor(c ocrBackfillCursor) string {
	if c.id == "" {
		return ""
	}
	return strconv.FormatInt(c.createdAt, 10) + ":" + c.id + ":" + strconv.Itoa(c.page)
}

func parseOCRBackfillCursor(text string) (ocrBackfillCursor, error) {
	if strings.TrimSpace(text) == "" {
		return ocrBackfillCursor{}, nil
	}
	last := strings.LastIndex(text, ":")
	if last < 0 {
		return ocrBackfillCursor{}, errors.New("补识别续扫位置无效，请重新开始补识别")
	}
	page, err := strconv.Atoi(text[last+1:])
	if err != nil || page < 1 {
		return ocrBackfillCursor{}, errors.New("补识别续扫位置无效，请重新开始补识别")
	}
	head := text[:last]
	sep := strings.LastIndex(head, ":")
	if sep < 0 {
		return ocrBackfillCursor{}, errors.New("补识别续扫位置无效，请重新开始补识别")
	}
	createdAt, err := strconv.ParseInt(head[:sep], 10, 64)
	if err != nil {
		return ocrBackfillCursor{}, errors.New("补识别续扫位置无效，请重新开始补识别")
	}
	cur := ocrBackfillCursor{createdAt: createdAt, id: head[sep+1:], page: page}
	if cur.id == "" {
		return ocrBackfillCursor{}, errors.New("补识别续扫位置无效，请重新开始补识别")
	}
	return cur, nil
}

// EnqueueOCRBackfill 给库里已有的图片与 PDF 逐页补入识别队列。
//
// 为什么需要它：自动入队只覆盖「新导入」；老库、当初关着模块导入的、以及
// 修复了引擎之后想重跑的那批，没有入口就永远补不上。
//
// limit 是**本次最多入队多少页**（不是份数）：一份 200 页的 PDF 不该一次把队列灌满。
//
// **游标而不是每次都从库头扫**：每次从库头开始时，前面那批已完成（或已失败）的页
// 会被再数一遍——已完成页每批都算进「跳过」，永远失败的那一页每批都被重新排队，
// 于是一份坏 PDF 会让整个补识别原地打转，界面上永远是「补识别中」。
// 所以这里返回 HasMore + Cursor，调用方原样传回即可接着往下扫。
//
// **同一轮里失败页只重排一次**：EnqueueOCR 的 ON CONFLICT 会把 failed/cancelled
// 重置为 queued（这是「重试」的正确语义），所以同一页在游标推进前不能被第二次扫到，
// 否则失败一次就等于被无限重试。游标按页推进正好保证这一点。
func (l *Library) EnqueueOCRBackfill(ctx context.Context, dir string, limit int, cursor string, now int64) (OCRBackfillCounts, error) {
	var counts OCRBackfillCounts
	if !l.writable {
		return counts, ErrReadOnly
	}
	if limit < 1 {
		return counts, errors.New("补识别需要指定本次最多入队多少页")
	}
	start, err := parseOCRBackfillCursor(cursor)
	if err != nil {
		return counts, err
	}
	counts.Cursor = cursor
	// 从游标位置往后查：同一 createdAt 下按 id 排，再由 Go 侧按页跳过已扫过的页。
	rows, err := l.db.QueryContext(ctx, `
        SELECT id, media_path, created_at FROM materials
        WHERE is_deleted = 0 AND media_path IS NOT NULL
          AND (media_path LIKE 'media/image/%' OR media_path LIKE '%.pdf')
          AND (created_at > ? OR (created_at = ? AND id >= ?))
        ORDER BY created_at, id`, start.createdAt, start.createdAt, start.id)
	if err != nil {
		return counts, errtext.Wrap("读取待补识别的素材失败", err)
	}
	type target struct {
		id        string
		path      string
		createdAt int64
	}
	targets := make([]target, 0)
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.id, &item.path, &item.createdAt); err != nil {
			rows.Close()
			return counts, errtext.Wrap("读取待补识别的素材失败", err)
		}
		targets = append(targets, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return counts, errtext.Wrap("读取待补识别的素材失败", err)
	}

	for _, item := range targets {
		if counts.Queued >= limit {
			// 这一份还没扫完，游标停在这一份的这一页，下次接着扫。
			counts.HasMore = true
			return counts, nil
		}
		if err := ctx.Err(); err != nil {
			return counts, err
		}
		firstPage := 1
		if start.id == item.id {
			firstPage = start.page
		}
		pages := 1
		if strings.HasSuffix(strings.ToLower(item.path), ".pdf") {
			count, err := l.pdfPageCount(ctx, dir, item.path)
			if err != nil {
				// 引擎不在 ≠ 文件读不出页数：前者是「这台机器不能识别」，
				// 该让用户去看引擎说明，而不是以为 PDF 坏了。
				if isEngineMissing(err) {
					counts.EngineMissing++
				} else {
					// 一份读不出页数不影响其余：计入失败，游标跳过它继续下一份。
					counts.Unreadable++
				}
				counts.Cursor = formatOCRBackfillCursor(ocrBackfillCursor{item.createdAt, item.id, 1})
				continue
			}
			pages = count
		}
		for page := firstPage; page <= pages; page++ {
			if counts.Queued >= limit {
				counts.HasMore = true
				counts.Cursor = formatOCRBackfillCursor(ocrBackfillCursor{item.createdAt, item.id, page})
				return counts, nil
			}
			queued, err := l.EnqueueOCR(ctx, "material", item.id, item.path, page, now)
			if err != nil {
				// 入队失败与「读不出页数」分开计：前者多半是库状态问题，后者是文件问题。
				counts.EnqueueFailed++
				counts.Cursor = formatOCRBackfillCursor(ocrBackfillCursor{item.createdAt, item.id, page})
				continue
			}
			if queued {
				counts.Queued++
			} else {
				counts.Skipped++
			}
			counts.Cursor = formatOCRBackfillCursor(ocrBackfillCursor{item.createdAt, item.id, page})
		}
		// 这一份扫完了：游标落到「这份之后的第一页」，下次跳过整份。
		counts.Cursor = formatOCRBackfillCursor(ocrBackfillCursor{item.createdAt, item.id, pages + 1})
		counts.HasMore = true
	}
	// 扫到库尾：游标清空，再点一次就是从头重新开始。
	counts.HasMore = false
	counts.Cursor = ""
	return counts, nil
}

// isEngineMissing 判断一次读页数失败是不是因为「本机没有识别引擎」。
//
// 单独抽成函数是为了能在 macOS 上也测到这条分类：这台机器 Vision 可用，
// 构造不出引擎缺失的现场；直接测分类本身，Windows/Linux 上的口径才有回归。
func isEngineMissing(err error) bool {
	return errors.Is(err, ocr.ErrEngineMissing)
}

// pdfPageCount 把库内 PDF 读到临时文件再问页数：PDFKit 要文件路径，库内原件不动。
func (l *Library) pdfPageCount(ctx context.Context, dir, relativePath string) (int, error) {
	data, err := media.Read(dir, relativePath)
	if err != nil {
		return 0, err
	}
	pdf, err := os.CreateTemp("", "knowflick-pdf-*.pdf")
	if err != nil {
		return 0, err
	}
	defer os.Remove(pdf.Name())
	_, writeErr := pdf.Write(data)
	if err := errors.Join(writeErr, pdf.Close()); err != nil {
		return 0, err
	}
	return ocr.PDFPageCount(ctx, pdf.Name())
}

// RunOCR 同步处理最早入队的一页。单次最多启动一次识别，引擎有 90 秒时限。
func (l *Library) RunOCR(ctx context.Context, dir string, now int64) (OCRRunCounts, error) {
	if !l.writable {
		return OCRRunCounts{}, ErrReadOnly
	}
	item, runCtx, err := l.claimOCRPage(ctx, now)
	if errors.Is(err, sql.ErrNoRows) {
		return OCRRunCounts{}, nil
	}
	if err != nil {
		return OCRRunCounts{}, errtext.Wrap("无法领取待识别附件", err)
	}
	defer func() {
		activeOCR.Lock()
		// 只有还在表里才取消：另一条取消路径可能已经清掉这一项，
		// 直接调 map 里取出的空函数会 panic。
		if task, ok := activeOCR.databases[l.dbPath]; ok {
			task.cancel()
			delete(activeOCR.databases, l.dbPath)
		}
		activeOCR.Unlock()
	}()

	text, confidence, reason := recognizeOCRPage(runCtx, dir, item)
	// 上层请求退出时仍须收尾，免得留下只能通过重开库恢复的 running 行。
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return l.finishOCR(writeCtx, item, now, text, confidence, reason)
}

func (l *Library) claimOCRPage(ctx context.Context, now int64) (ocrPage, context.Context, error) {
	activeOCR.Lock()
	defer activeOCR.Unlock()
	if _, running := activeOCR.databases[l.dbPath]; running {
		return ocrPage{}, nil, sql.ErrNoRows
	}

	var item ocrPage
	err := l.db.QueryRowContext(ctx, `UPDATE ocr_texts SET status = 'running', updated_at = ?
        WHERE rowid = (
            SELECT rowid FROM ocr_texts WHERE status = 'queued' AND `+liveOCROwner+`
            ORDER BY created_at, owner_kind, owner_id, relative_path, page LIMIT 1
        ) RETURNING owner_kind, owner_id, relative_path, page`, now).
		Scan(&item.ownerKind, &item.ownerID, &item.relativePath, &item.page)
	if err != nil {
		return ocrPage{}, nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	activeOCR.databases[l.dbPath] = activeOCRPage{ocrPage: item, cancel: cancel}
	return item, runCtx, nil
}

func recognizeOCRPage(ctx context.Context, dir string, item ocrPage) (string, float64, error) {
	if runtime.GOOS != "darwin" {
		return "", 0, ocr.ErrEngineMissing
	}
	// 笔记内粘贴的图片存在 media/image/ 下，与素材附件同一套字节写入；
	// 归属只决定「这条识别结果算谁的」，不决定能不能识别。
	ext := filepath.Ext(item.relativePath)
	isPDF := strings.ToLower(ext) == ".pdf"
	if imageMIME(ext) == "" && !isPDF {
		return "", 0, errors.New("当前只能识别图片或 PDF 的文字，请检查附件类型后重试")
	}
	// 图片固定单页；PDF 的页码由 PDFKit 直接给出，不按解析器猜。
	if !isPDF && item.page != 1 {
		return "", 0, errors.New("单张图片只有第 1 页，请检查页码后重试")
	}
	if isPDF {
		return recognizePDFPage(ctx, dir, item)
	}
	data, err := media.Read(dir, item.relativePath)
	if err != nil {
		return "", 0, errtext.Wrap("无法读取要识别的图片，请检查原件后重试", err)
	}
	if len(data) == 0 || len(data) > media.MaxImage {
		return "", 0, errors.New("图片必须有内容且不超过 16 MB，请检查原件后重试")
	}

	// Vision 接收路径。把 media.Read 校验过的字节交给它，避免外部进程再次解析库内路径。
	image, err := os.CreateTemp("", "knowflick-ocr-*"+ext)
	if err != nil {
		return "", 0, errtext.Wrap("无法准备文字识别文件", err)
	}
	defer os.Remove(image.Name())
	_, writeErr := image.Write(data)
	if err := errors.Join(writeErr, image.Close()); err != nil {
		return "", 0, errtext.Wrap("无法写入文字识别文件", err)
	}
	result, err := ocr.Recognize(ctx, image.Name())
	if errors.Is(err, ocr.ErrEngineMissing) {
		return "", 0, ocr.ErrEngineMissing
	}
	if err != nil {
		return "", 0, errtext.Wrap("文字识别失败，请检查图片后重试", err)
	}
	var confidence float64
	for _, line := range result.Lines {
		if line.Page != item.page || math.IsNaN(line.Confidence) {
			return "", 0, errors.New("文字识别引擎返回了无效的页码或置信度，请重试")
		}
		confidence += line.Confidence
	}
	return result.Text, confidence / float64(len(result.Lines)), nil
}

// recognizePDFPage 渲染 PDF 的指定页再识别。原件在库里，渲染脚本要文件路径，
// 所以先写到临时文件；临时文件用完即删，库内原件不动。
func recognizePDFPage(ctx context.Context, dir string, item ocrPage) (string, float64, error) {
	data, err := media.Read(dir, item.relativePath)
	if err != nil {
		return "", 0, errtext.Wrap("无法读取要识别的 PDF，请检查原件后重试", err)
	}
	if len(data) == 0 {
		return "", 0, errors.New("PDF 原件是空文件，请重新导入后重试")
	}
	pdf, err := os.CreateTemp("", "knowflick-ocr-*.pdf")
	if err != nil {
		return "", 0, errtext.Wrap("无法准备 PDF 识别文件", err)
	}
	defer os.Remove(pdf.Name())
	_, writeErr := pdf.Write(data)
	if err := errors.Join(writeErr, pdf.Close()); err != nil {
		return "", 0, errtext.Wrap("无法写入 PDF 识别文件", err)
	}
	output := pdf.Name() + ".png"
	if keep := os.Getenv("KF_OCR_KEEP_PAGE"); keep != "" && keep != "1" {
		output = keep
	} else {
		defer os.Remove(output)
	}
	if err := ocr.RenderPDFPage(ctx, pdf.Name(), item.page, output); err != nil {
		if errors.Is(err, ocr.ErrEngineMissing) {
			return "", 0, ocr.ErrEngineMissing
		}
		return "", 0, err
	}
	result, err := ocr.Recognize(ctx, output)
	if errors.Is(err, ocr.ErrEngineMissing) {
		return "", 0, ocr.ErrEngineMissing
	}
	if err != nil {
		return "", 0, errtext.Wrap("PDF 页面识别失败，请检查该页后重试", err)
	}
	// PDFKit 给出的页码就是这份 PDF 的第几页，与 item.page 必须一致。
	var confidence float64
	for _, line := range result.Lines {
		if math.IsNaN(line.Confidence) {
			return "", 0, errors.New("文字识别引擎返回了无效的置信度，请重试")
		}
		confidence += line.Confidence
	}
	if len(result.Lines) == 0 {
		return "", 0, errors.New("这一页没有识别到文字，可能是空白页或图形页")
	}
	return result.Text, confidence / float64(len(result.Lines)), nil
}

func (l *Library) finishOCR(ctx context.Context, item ocrPage, now int64, text string, confidence float64, reason error) (OCRRunCounts, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return OCRRunCounts{}, errtext.Wrap("无法开始保存文字识别结果", err)
	}
	defer tx.Rollback()
	status, provider := "done", visionOCRProvider
	var confidenceValue, errorValue any = confidence, nil
	counts := OCRRunCounts{Done: 1}
	if reason != nil {
		status, provider, text = "failed", "", ""
		confidenceValue, errorValue = nil, reason.Error()
		counts = OCRRunCounts{Failed: 1}
	}
	res, err := tx.ExecContext(ctx, `
        UPDATE ocr_texts SET status = ?, provider = ?, text = ?, confidence = ?, error = ?, updated_at = ?
        WHERE owner_kind = ? AND owner_id = ? AND relative_path = ? AND page = ? AND status = 'running'`,
		status, provider, text, confidenceValue, errorValue, now, item.ownerKind, item.ownerID, item.relativePath, item.page)
	if err != nil {
		return OCRRunCounts{}, errtext.Wrap("保存文字识别结果失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return OCRRunCounts{}, errtext.Wrap("无法确认文字识别结果", err)
	}
	if changed == 0 {
		return OCRRunCounts{}, nil
	}
	if err := rebuildOCRIndex(ctx, tx, item); err != nil {
		return OCRRunCounts{}, err
	}
	if err := tx.Commit(); err != nil {
		return OCRRunCounts{}, errtext.Wrap("保存文字识别结果失败", err)
	}
	return counts, nil
}

// OCRStatus 读取未删除素材或笔记的逐页识别状态。
func (l *Library) OCRStatus(ctx context.Context, ownerKind, ownerID string) ([]OCRStatusRow, error) {
	if _, err := ocrOwnerTable(ownerKind, ownerID); err != nil {
		return nil, err
	}
	items := make([]OCRStatusRow, 0)
	if !l.hasOCR {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT relative_path, page, status, COALESCE(error, ''), provider, confidence, text, COALESCE(corrected_text, '')
        FROM ocr_texts WHERE owner_kind = ? AND owner_id = ? AND `+liveOCROwner+`
        ORDER BY relative_path, page`, ownerKind, ownerID)
	if err != nil {
		return nil, errtext.Wrap("读取文字识别状态失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item OCRStatusRow
		if err := rows.Scan(&item.RelativePath, &item.Page, &item.Status, &item.Error, &item.Provider, &item.Confidence, &item.Text, &item.CorrectedText); err != nil {
			return nil, errtext.Wrap("读取文字识别状态失败", err)
		}
		item.HasCorrection = item.CorrectedText != ""
		items = append(items, item)
	}
	return items, errtext.Wrap("读取文字识别状态失败", rows.Err())
}

// CancelOCR 持久化取消状态，并通知该归属正在执行的识别进程退出。
func (l *Library) CancelOCR(ctx context.Context, ownerKind, ownerID string, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	if _, err := ocrOwnerTable(ownerKind, ownerID); err != nil {
		return 0, err
	}
	// 与认领共用这把锁，确保取消能看到刚进入 running 状态的进程。
	activeOCR.Lock()
	defer activeOCR.Unlock()
	res, err := l.db.ExecContext(ctx, `UPDATE ocr_texts SET status = 'cancelled', updated_at = ?
        WHERE owner_kind = ? AND owner_id = ? AND status IN ('queued', 'running') AND `+liveOCROwner,
		now, ownerKind, ownerID)
	if err != nil {
		return 0, errtext.Wrap("取消文字识别失败", err)
	}
	count, err := res.RowsAffected()
	if count > 0 {
		if task, ok := activeOCR.databases[l.dbPath]; ok && task.ownerKind == ownerKind && task.ownerID == ownerID {
			task.cancel()
		}
	}
	return int(count), errtext.Wrap("无法确认取消的文字识别页数", err)
}

// CancelOCRAll 把全库排队中与识别中的页落成 cancelled，并通知正在跑的识别进程退出。
//
// 为什么需要库级取消：补识别是**跨所有素材**批量跑的，用户点「停止」时手边没有
// 「某一条内容」这个单位可传；只停住前端循环的话，排队行仍是 queued，
// 重开界面会接着跑——那正是之前修过一次的老毛病。
func (l *Library) CancelOCRAll(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	activeOCR.Lock()
	defer activeOCR.Unlock()
	res, err := l.db.ExecContext(ctx, `UPDATE ocr_texts SET status = 'cancelled', updated_at = ?
        WHERE status IN ('queued', 'running') AND `+liveOCROwner, now)
	if err != nil {
		return 0, errtext.Wrap("取消文字识别失败", err)
	}
	count, err := res.RowsAffected()
	if count > 0 {
		// 补识别跨归属，这里不看 owner 是不是「当前这条」：只要在跑就停。
		if task, ok := activeOCR.databases[l.dbPath]; ok {
			task.cancel()
		}
	}
	return int(count), errtext.Wrap("无法确认取消的文字识别页数", err)
}

// SaveOCRCorrection 保存人工纠错并在同一事务内重建该页索引。空字符串清除纠错。
func (l *Library) SaveOCRCorrection(ctx context.Context, ownerKind, ownerID, relativePath string, page int, corrected string, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	if _, err := ocrOwnerTable(ownerKind, ownerID); err != nil {
		return false, err
	}
	if err := validateOCRPage(relativePath, page); err != nil {
		return false, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, errtext.Wrap("无法开始保存文字识别纠错", err)
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `UPDATE ocr_texts SET corrected_text = NULLIF(?, ''), updated_at = ?
        WHERE owner_kind = ? AND owner_id = ? AND relative_path = ? AND page = ? AND `+liveOCROwner,
		corrected, now, ownerKind, ownerID, relativePath, page)
	if err != nil {
		return false, errtext.Wrap("保存文字识别纠错失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return false, errtext.Wrap("无法确认文字识别纠错结果", err)
	}
	if changed == 0 {
		return false, errors.New("找不到要纠错的文字识别页，请刷新后重试")
	}
	if err := rebuildOCRIndex(ctx, tx, ocrPage{ownerKind, ownerID, relativePath, page}); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, errtext.Wrap("保存文字识别纠错失败", err)
	}
	return true, nil
}

func rebuildOCRIndex(ctx context.Context, tx *sql.Tx, item ocrPage) error {
	args := []any{item.ownerKind, item.ownerID, item.relativePath, item.page}
	const key = "owner_kind = ? AND owner_id = ? AND relative_path = ? AND page = ?"
	if _, err := tx.ExecContext(ctx, "DELETE FROM fts_ocr_texts WHERE "+key, args...); err != nil {
		return errtext.Wrap("清理旧的文字识别索引失败", err)
	}
	_, err := tx.ExecContext(ctx, `
        INSERT INTO fts_ocr_texts (owner_kind, owner_id, relative_path, page, text)
        SELECT owner_kind, owner_id, relative_path, page, COALESCE(NULLIF(corrected_text, ''), text)
        FROM ocr_texts WHERE `+key+` AND COALESCE(NULLIF(corrected_text, ''), text) <> '' AND `+liveOCROwner, args...)
	return errtext.Wrap("重建文字识别索引失败", err)
}

// ResetStaleOCR 把异常退出后遗留的识别页放回队列。
func (l *Library) ResetStaleOCR(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	activeOCR.Lock()
	defer activeOCR.Unlock()
	if _, running := activeOCR.databases[l.dbPath]; running {
		return 0, nil
	}
	res, err := l.db.ExecContext(ctx, "UPDATE ocr_texts SET status = 'queued', updated_at = ? WHERE status = 'running'", now)
	if err != nil {
		return 0, errtext.Wrap("恢复待识别附件失败", err)
	}
	count, err := res.RowsAffected()
	return int(count), errtext.Wrap("无法确认恢复的待识别附件数量", err)
}
