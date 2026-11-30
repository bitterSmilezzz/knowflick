package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"knowflick.local/workbench-go/internal/errtext"
)

// 附件文本索引（P1-3）的硬上限：结果条数与片段长度都在这里封顶，
// 免得一次检索把整份 PDF 的正文全塞回界面。
const (
	ocrAttachmentParser    = "ocr"
	AttachmentHitLimit     = 20
	attachmentSnippetChars = 240
	// attachmentSnippetLead 是命中词前面保留的上下文长度（按 UTF-16 码元算，
	// 与前端 slice 口径一致）；其余位置留给命中词与后文。
	attachmentSnippetLead = 60
	// attachmentSegmentTextLimit 是单段正文的 UTF-16 码元上限：切段由前端负责，
	// 库这边仍然封顶，防止一次导入把库撑爆。超过即拒绝整次导入，不静默截断。
	attachmentSegmentTextLimit = 200000
	// attachmentSegmentLimit 是单次导入的分段条数上限（PDF 页数、幻灯片数同量级）。
	attachmentSegmentLimit = 20000
	// documentMediaPrefix 是文档原件的相对路径前缀，与 media.Save(dir, "document", …) 一致。
	// 重建名单只认这个前缀：其它附件的文本索引不走这条路径。
	documentMediaPrefix = "media/document/"
)

// attachmentPositionKinds 是允许的分段口径：前端传什么就存什么，库这边只认这五个值。
var attachmentPositionKinds = map[string]struct{}{
	"page": {}, "slide": {}, "section": {}, "paragraph": {}, "sheet": {},
}

// AttachmentSegment 是前端解析文档后交来的一段正文。
//
// 后端不解析 PDF/DOCX/PPTX：解析器在 TypeScript 侧（解析质量与测试都在那边），
// Go 只负责把「第几页 / 第几张幻灯片」这段文字与素材、附件放在同一个事务里落库。
type AttachmentSegment struct {
	Kind  string `json:"kind"`
	Index int    `json:"index"`
	Label string `json:"label"`
	Text  string `json:"text"`
}

// AttachmentHit 是一处附件文本命中：带素材、附件相对路径与定位序号，
// 界面据此把原文滚到对应页 / 幻灯片。
type AttachmentHit struct {
	// OwnerKind 说明这条命中属于素材还是笔记：owner_id 两处都放在同一个列里，
	// 没有它就分不清「这条 id 是素材还是笔记」，界面也就无法决定点开哪一类。
	OwnerKind     string `json:"ownerKind"`
	MaterialID    string `json:"materialId"`
	MaterialTitle string `json:"materialTitle"`
	RelativePath  string `json:"relativePath"`
	PositionKind  string `json:"positionKind"`
	PositionIndex int    `json:"positionIndex"`
	Label         string `json:"label"`
	Parser        string `json:"parser"`
	Snippet       string `json:"snippet"`
}

// AttachmentIndexTarget 是一份**可重建**附件索引的文档原件（P1-3.4 的「重建全部」名单）。
//
// NeedsRebuild 为真有三种来源：这份原件还没有索引行（扫描件重新解析后可能就有文字层）、
// 行的修订号与素材 version 不一致、行的解析器身份与当前解析器不一致。
// 三者任一都说明旧行不可信，需要前端重新解析后经 ReplaceAttachmentSegments 回写。
type AttachmentIndexTarget struct {
	MaterialID   string `json:"materialId"`
	Title        string `json:"title"`
	RelativePath string `json:"relativePath"`
	MIME         string `json:"mime"`
	Parser       string `json:"parser"`
	NeedsRebuild bool   `json:"needsRebuild"`
}

// attachmentParser 由扩展名决定解析器身份，与前端 documentParser 的分支一一对应。
// 解析器是索引行的身份之一：换解析器要连索引一起重建，不能只换设置。
func attachmentParser(mimeType string) string {
	switch mimeType {
	case "application/pdf":
		return "pdf-textlayer"
	case "application/vnd.openxmlformats-officedocument.wordprocessingml.document":
		return "docx"
	case "application/vnd.openxmlformats-officedocument.presentationml.presentation":
		return "pptx"
	default:
		return ""
	}
}

// attachmentSegments 把前端交来的 JSON 解成规范化分段。
//
// 空字符串、null 与空数组都表示「这份文档没有可索引文字」（扫描件、图片型 PDF）：
// 素材照常导入，只是没有索引行——绝不写空表占位。
func attachmentSegments(raw string) ([]AttachmentSegment, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var decoded []AttachmentSegment
	if err := json.Unmarshal([]byte(trimmed), &decoded); err != nil {
		return nil, errors.New("文档分段格式无效，请重新解析后再导入")
	}
	if len(decoded) > attachmentSegmentLimit {
		return nil, errors.New("文档分段超过 20000 段上限，请拆分后再导入")
	}
	segments := make([]AttachmentSegment, 0, len(decoded))
	seen := map[attachmentSegmentKey]struct{}{}
	for _, item := range decoded {
		segment := AttachmentSegment{
			Kind:  strings.ToLower(strings.TrimSpace(item.Kind)),
			Index: item.Index,
			Label: strings.TrimSpace(item.Label),
			Text:  strings.TrimSpace(item.Text),
		}
		if segment.Text == "" {
			// 空页 / 空幻灯片不占索引行：没有文字就没有可检索内容。
			continue
		}
		if _, ok := attachmentPositionKinds[segment.Kind]; !ok {
			return nil, errors.New("文档分段类型无效，只支持 page、slide、section、paragraph 或 sheet")
		}
		// 序号从 1 开始是契约（界面按「第 n 页」展示）。
		if segment.Index < 1 {
			return nil, errors.New("文档分段序号从 1 开始，请重新解析后再导入")
		}
		// 同一附件的同一序号只能有一段：重复序号会让「命中第 n 页」无法定位。
		key := attachmentSegmentKey{kind: segment.Kind, index: segment.Index}
		if _, duplicate := seen[key]; duplicate {
			return nil, errors.New("文档分段序号重复，请重新解析后再导入")
		}
		seen[key] = struct{}{}
		if len(utf16.Encode([]rune(segment.Text))) > attachmentSegmentTextLimit {
			return nil, errors.New("单个文档分段超过 20 万字符上限，请拆分后再导入")
		}
		segments = append(segments, segment)
	}
	return segments, nil
}

type attachmentSegmentKey struct {
	kind  string
	index int
}

// writeAttachmentSegments 在已有事务里重写一份附件的分段与全文索引。
//
// 先清后插：同一附件重新导入时旧行必须消失（过期分段不能与新分段并存），
// 也让「重建两遍结果一致」成为幂等事实而不是巧合。
func writeAttachmentSegments(ctx context.Context, tx *sql.Tx, materialID, relativePath string, segments []AttachmentSegment, parser string, revision, now int64) error {
	if err := removeAttachmentIndex(ctx, tx, materialID, &relativePath); err != nil {
		return err
	}
	for _, segment := range segments {
		if _, err := tx.ExecContext(ctx, "INSERT INTO attachment_texts (material_id, relative_path, position_kind, position_index, label, text, parser, content_revision, updated_at) VALUES (?,?,?,?,?,?,?,?,?)",
			materialID, relativePath, segment.Kind, segment.Index, segment.Label, segment.Text, parser, revision, now); err != nil {
			return errtext.Wrap("保存附件文本索引失败", err)
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO fts_attachment_texts (material_id, relative_path, position_index, text) VALUES (?,?,?,?)",
			materialID, relativePath, segment.Index, segment.Text); err != nil {
			return errtext.Wrap("保存附件全文索引失败", err)
		}
	}
	return nil
}

// removeAttachmentIndex 删除一份素材的索引行（relativePath 为 nil 时删整条素材）。
//
// 软删除素材必须调用：索引留着会让已删除素材继续被检索命中。
// 顺序是「先 FTS 后实体表」——与写路径一致，失败也不会留下指向不存在的实体行的 FTS 行。
func removeAttachmentIndex(ctx context.Context, tx *sql.Tx, materialID string, relativePath *string) error {
	queries := []string{
		"DELETE FROM fts_attachment_texts WHERE material_id = ?",
		"DELETE FROM attachment_texts WHERE material_id = ?",
	}
	args := []any{materialID}
	if relativePath != nil {
		queries = []string{
			"DELETE FROM fts_attachment_texts WHERE material_id = ? AND relative_path = ?",
			"DELETE FROM attachment_texts WHERE material_id = ? AND relative_path = ?",
		}
		args = []any{materialID, *relativePath}
	}
	for _, query := range queries {
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return errtext.Wrap("清理附件索引失败", err)
		}
	}
	return nil
}

// ListAttachmentIndexTargets 列出可重建附件索引的文档原件（P1-3.4「重建全部」的名单）。
//
// 只认 media_path 指向 media/document/ 的**未删除**素材；metadata_json 里没有 mime、
// 或 mime 不属于三种可解析格式的（attachmentParser 为空）一律跳过——前端也解析不了，
// 列进名单只会让人点了没有结果。
//
// 只读方法：不写库，只读库（Open）同样可用。
func (l *Library) ListAttachmentIndexTargets(ctx context.Context) ([]AttachmentIndexTarget, error) {
	// 一条查询里按「素材 + 行的解析器 + 行的修订号」分组：同一素材可能同时有
	// 过期修订号与过期解析器的行，分组后逐组折叠成一条名单。
	rows, err := l.db.QueryContext(ctx,
		"SELECT m.id, m.title, m.media_path, m.version,"+
			" CASE WHEN json_valid(m.metadata_json) THEN json_extract(m.metadata_json, '$.mime') END,"+
			" a.parser, a.content_revision, COUNT(a.position_index)"+
			" FROM materials m"+
			" LEFT JOIN attachment_texts a ON a.material_id = m.id AND a.relative_path = m.media_path"+
			" WHERE m.is_deleted = 0 AND m.media_path IS NOT NULL AND m.media_path LIKE ?"+
			" GROUP BY m.id, a.parser, a.content_revision"+
			" ORDER BY MAX(m.created_at) DESC, m.id",
		documentMediaPrefix+"%")
	if err != nil {
		return nil, errtext.Wrap("读取附件索引重建名单失败", err)
	}
	defer rows.Close()
	targets := make([]AttachmentIndexTarget, 0)
	positions := make(map[string]int)
	for rows.Next() {
		var (
			target   AttachmentIndexTarget
			version  int64
			mime     sql.NullString
			parser   sql.NullString
			revision sql.NullInt64
			count    int
		)
		if err := rows.Scan(&target.MaterialID, &target.Title, &target.RelativePath, &version, &mime, &parser, &revision, &count); err != nil {
			return nil, errtext.Wrap("读取附件索引重建名单失败", err)
		}
		position, known := positions[target.MaterialID]
		if !known {
			target.MIME = mime.String
			target.Parser = attachmentParser(target.MIME)
			if target.Parser == "" {
				continue
			}
			// 一行都没有也要重建：扫描件重新解析后可能就有了文字层。
			target.NeedsRebuild = count == 0
			position = len(targets)
			positions[target.MaterialID] = position
			targets = append(targets, target)
		}
		if count > 0 && (revision.Int64 != version || parser.String != targets[position].Parser) {
			targets[position].NeedsRebuild = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, errtext.Wrap("读取附件索引重建名单失败", err)
	}
	return targets, nil
}

// ReplaceAttachmentSegments 重建一份文档原件的附件文本索引（P1-3.4 的写入口）。
//
// 分段先按导入同一套规则校验（attachmentSegments：条数上限、单段长度、口径、序号从 1 起、
// 同口径序号不重复），校验在建事务之前——坏分段不该先锁库再回滚。
//
// 替换在**一个事务**里完成：新行带上素材**当前** version 与当前解析器身份，
// 所以紧接着的 SearchAttachmentTexts（按 content_revision = 素材 version 过滤）就能命中。
// 空数组合法：重新解析后依然没有文字层（扫描件）就清空索引并返回 0，素材与原件不动。
func (l *Library) ReplaceAttachmentSegments(ctx context.Context, materialID, segmentsJSON string, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	id := strings.TrimSpace(materialID)
	if id == "" {
		return 0, errors.New("素材标识无效，无法重建附件索引")
	}
	segments, err := attachmentSegments(segmentsJSON)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始重建附件索引", err)
	}
	defer tx.Rollback()
	// 素材行与索引行必须在同一个事务里读：读到的 version 就是新行要写的修订号，
	// 事务外读会让并发改写后的素材立刻带着过期修订号落库。
	var (
		relative string
		version  int64
		deleted  int
		mime     sql.NullString
	)
	err = tx.QueryRowContext(ctx,
		"SELECT COALESCE(media_path, ''), version, is_deleted,"+
			" CASE WHEN json_valid(metadata_json) THEN json_extract(metadata_json, '$.mime') END"+
			" FROM materials WHERE id = ?", id).Scan(&relative, &version, &deleted, &mime)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errors.New("找不到要重建索引的素材，请刷新后重试")
	}
	if err != nil {
		return 0, errtext.Wrap("读取素材失败", err)
	}
	// 回收站里的素材重建没有意义：写出行就会被检索命中，而用户已经删掉它了。
	if deleted != 0 {
		return 0, errors.New("素材在回收站中，恢复后才能重建附件索引")
	}
	if !strings.HasPrefix(relative, documentMediaPrefix) {
		return 0, errors.New("这条素材没有文档原件，无法重建附件索引")
	}
	parser := attachmentParser(mime.String)
	if parser == "" {
		return 0, errors.New("这份文档的类型或元数据无效，无法确定解析器，请重新导入原件")
	}
	// 先清整条素材的行：media_path 被换过的素材可能留着旧路径下的行，
	// 只按当前路径删会让这些行继续被检索命中（命中指向已被替换的原件）。
	if err := removeAttachmentIndex(ctx, tx, id, nil); err != nil {
		return 0, err
	}
	if err := writeAttachmentSegments(ctx, tx, id, relative, segments, parser, version, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("重建附件索引失败", err)
	}
	return len(segments), nil
}

// SearchAttachmentTexts 在附件文本索引里检索：FTS5 词查询优先，命中不到再走 LIKE 兜底。
//
// 为什么要兜底：fts5 的 unicode61 分词对连续中文几乎切不出词，两个字的词（「预算」）
// 必然落空；资料库既有检索（materials.Search、library.Search）都是同一口径的兜底。
//
// 只认 content_revision 与素材 version 一致的行：素材被改过（重新导入、转写）就不拿旧索引。
// 回收站里的素材一律跳过。
func (l *Library) SearchAttachmentTexts(ctx context.Context, query string, limit int) ([]AttachmentHit, error) {
	return l.searchAttachmentTexts(ctx, query, limit, true)
}

// SearchAttachmentTextsWithoutOCR 仅检索文档解析生成的附件索引。
func (l *Library) SearchAttachmentTextsWithoutOCR(ctx context.Context, query string, limit int) ([]AttachmentHit, error) {
	return l.searchAttachmentTexts(ctx, query, limit, false)
}

func (l *Library) searchAttachmentTexts(ctx context.Context, query string, limit int, withOCR bool) ([]AttachmentHit, error) {
	clean := strings.TrimSpace(query)
	if clean == "" {
		// 空查询不返回任何命中：附件检索没有「列出全部」的语义（那是素材列表的事）。
		return []AttachmentHit{}, nil
	}
	if limit < 1 {
		limit = AttachmentHitLimit
	}
	if limit > AttachmentHitLimit {
		limit = AttachmentHitLimit
	}
	words := strings.Fields(clean)
	terms := make([]string, len(words))
	for i, word := range words {
		terms[i] = "\"" + strings.ReplaceAll(word, "\"", "\"\"") + "\""
	}
	const cols = "SELECT a.material_id, m.title, a.relative_path, a.position_kind, a.position_index, a.label, a.parser, a.text"
	const live = " WHERE m.is_deleted = 0 AND a.content_revision = m.version"
	// 片段定位要用**原始词**：terms 里带的是给 MATCH 用的引号，拿去在原文里 Index 永远找不到，
	// 片段就会从头截、把真正的命中点挤出去。所以这里把 words 传进去。
	hits, err := l.queryAttachmentHits(ctx, words,
		cols+" FROM attachment_texts a JOIN materials m ON m.id = a.material_id"+
			" JOIN fts_attachment_texts f ON f.material_id = a.material_id AND f.relative_path = a.relative_path AND f.position_index = a.position_index"+
			live+" AND fts_attachment_texts MATCH ?"+
			" ORDER BY bm25(fts_attachment_texts), m.created_at DESC, a.material_id, a.relative_path, a.position_index LIMIT ?",
		strings.Join(terms, " AND "), limit)
	if err == nil && len(hits) == 0 {
		// 兜底分支同样用原始词做片段定位（见上）。
		hits, err = l.queryAttachmentHits(ctx, words,
			cols+" FROM attachment_texts a JOIN materials m ON m.id = a.material_id"+live+
				" AND a.text LIKE ?"+
				" ORDER BY m.created_at DESC, a.material_id, a.relative_path, a.position_index LIMIT ?",
			"%"+clean+"%", limit)
	}
	if err != nil || !withOCR || !l.hasOCR || len(hits) >= limit {
		return hits, err
	}
	ocrHits, err := l.searchOCRAttachments(ctx, words, strings.Join(terms, " AND "), clean, limit-len(hits))
	if err != nil {
		return nil, err
	}
	return append(hits, ocrHits...), nil
}

// OCR 复用附件命中协议，索引的 text 已经是该页的生效文本。
//
// 素材与笔记各一条支路。**两支路都要累计**：同一句话可能既在素材图片里、也在笔记图片里，
// 命中素材就提前返回会让笔记结果永远不出现。每条支路内先 FTS 后 LIKE
// （连续中文在 fts5 里切不出词），但没有命中时才回落，避免把同一条按两种方式重复计数。
func (l *Library) searchOCRAttachments(ctx context.Context, words []string, match, clean string, limit int) ([]AttachmentHit, error) {
	const cols = "SELECT f.owner_id, %s, f.relative_path, 'page', f.page, '第 ' || f.page || ' 页', '" + ocrAttachmentParser + "', f.text"
	// 归档笔记与前端同口径排除：前端列表不显示归档笔记，留下命中会「排在最前却打不开」。
	branches := []struct{ titleCol, from, kind string }{
		{"m.title", " FROM fts_ocr_texts f JOIN materials m ON m.id = f.owner_id WHERE f.owner_kind = 'material' AND m.is_deleted = 0", "material"},
		{"n.title", " FROM fts_ocr_texts f JOIN notes n ON n.id = f.owner_id WHERE f.owner_kind = 'note' AND n.is_deleted = 0 AND n.archived_at IS NULL AND instr(n.body_md, '](' || f.relative_path || ')') > 0", "note"},
	}
	out := make([]AttachmentHit, 0, limit)
	const tail = " ORDER BY f.owner_id, f.relative_path, f.page LIMIT ?"
	for _, branch := range branches {
		remaining := limit - len(out)
		if remaining <= 0 {
			break
		}
		base := fmt.Sprintf(cols, branch.titleCol) + branch.from
		hits, err := l.queryAttachmentHits(ctx, words, base+" AND fts_ocr_texts MATCH ?"+tail, match, remaining)
		if err != nil {
			return nil, err
		}
		if len(hits) == 0 {
			if hits, err = l.queryAttachmentHits(ctx, words, base+" AND f.text LIKE ?"+tail, "%"+clean+"%", remaining); err != nil {
				return nil, err
			}
		}
		for i := range hits {
			hits[i].OwnerKind = branch.kind
		}
		out = append(out, hits...)
	}
	return out, nil
}

// queryAttachmentHits 执行一次命中查询。terms 只用于**取片段**的定位（必须是原文里
// 真实出现的词），给 MATCH 用的引号版本由调用方拼进 statement。
func (l *Library) queryAttachmentHits(ctx context.Context, terms []string, statement string, args ...any) ([]AttachmentHit, error) {
	rows, err := l.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, errtext.Wrap("检索附件文本失败", err)
	}
	defer rows.Close()
	hits := make([]AttachmentHit, 0)
	for rows.Next() {
		hit := AttachmentHit{OwnerKind: "material"}
		var text string
		if err := rows.Scan(&hit.MaterialID, &hit.MaterialTitle, &hit.RelativePath, &hit.PositionKind, &hit.PositionIndex, &hit.Label, &hit.Parser, &text); err != nil {
			return nil, errtext.Wrap("读取附件检索结果失败", err)
		}
		hit.Snippet = attachmentSnippet(text, terms)
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

// attachmentSnippet 取命中位置附近的一段文字，返回长度不超过 attachmentSnippetChars。
// 高亮由界面自己在 snippet 里找词，Go 不插标记（避免索引文本被标注污染）。
//
// 按 UTF-16 码元截断：前端用 String.slice 展示，按 rune 切会在含 emoji 时错位。
func attachmentSnippet(text string, terms []string) string {
	trimmed := strings.TrimSpace(text)
	units := utf16.Encode([]rune(trimmed))
	if len(units) <= attachmentSnippetChars {
		return trimmed
	}
	start := 0
	lower := strings.ToLower(trimmed)
	for _, term := range terms {
		if term == "" {
			continue
		}
		if index := strings.Index(lower, strings.ToLower(term)); index >= 0 {
			start = len(utf16.Encode([]rune(trimmed[:index]))) - attachmentSnippetLead
			if start < 0 {
				start = 0
			}
			break
		}
	}
	end := start + attachmentSnippetChars
	if end > len(units) {
		end = len(units)
	}
	snippet := strings.TrimSpace(string(utf16.Decode(units[start:end])))
	prefix, suffix := "", ""
	if start > 0 {
		prefix = "…"
	}
	if end < len(units) {
		suffix = "…"
	}
	return prefix + snippet + suffix
}
