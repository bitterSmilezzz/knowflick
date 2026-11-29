package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf16"

	"knowflick.local/workbench-go/internal/errtext"
)

// 附件文本索引（P1-3）的硬上限：结果条数与片段长度都在这里封顶，
// 免得一次检索把整份 PDF 的正文全塞回界面。
const (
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
	MaterialID    string `json:"materialId"`
	MaterialTitle string `json:"materialTitle"`
	RelativePath  string `json:"relativePath"`
	PositionKind  string `json:"positionKind"`
	PositionIndex int    `json:"positionIndex"`
	Label         string `json:"label"`
	Parser        string `json:"parser"`
	Snippet       string `json:"snippet"`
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

// SearchAttachmentTexts 在附件文本索引里检索：FTS5 词查询优先，命中不到再走 LIKE 兜底。
//
// 为什么要兜底：fts5 的 unicode61 分词对连续中文几乎切不出词，两个字的词（「预算」）
// 必然落空；资料库既有检索（materials.Search、library.Search）都是同一口径的兜底。
//
// 只认 content_revision 与素材 version 一致的行：素材被改过（重新导入、转写）就不拿旧索引。
// 回收站里的素材一律跳过。
func (l *Library) SearchAttachmentTexts(ctx context.Context, query string, limit int) ([]AttachmentHit, error) {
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
	hits, err := l.queryAttachmentHits(ctx, words,
		cols+" FROM attachment_texts a JOIN materials m ON m.id = a.material_id"+
			" JOIN fts_attachment_texts f ON f.material_id = a.material_id AND f.relative_path = a.relative_path AND f.position_index = a.position_index"+
			live+" AND fts_attachment_texts MATCH ?"+
			" ORDER BY bm25(fts_attachment_texts), m.created_at DESC, a.material_id, a.relative_path, a.position_index LIMIT ?",
		strings.Join(terms, " AND "), limit)
	if err != nil || len(hits) > 0 {
		return hits, err
	}
	// 兜底分支也用原始词做片段定位：terms 里带的是给 MATCH 用的引号，拿去搜原文找不到。
	return l.queryAttachmentHits(ctx, words,
		cols+" FROM attachment_texts a JOIN materials m ON m.id = a.material_id"+live+
			" AND a.text LIKE ?"+
			" ORDER BY m.created_at DESC, a.material_id, a.relative_path, a.position_index LIMIT ?",
		"%"+clean+"%", limit)
}

func (l *Library) queryAttachmentHits(ctx context.Context, terms []string, statement string, args ...any) ([]AttachmentHit, error) {
	rows, err := l.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, errtext.Wrap("检索附件文本失败", err)
	}
	defer rows.Close()
	hits := make([]AttachmentHit, 0)
	for rows.Next() {
		var hit AttachmentHit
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
