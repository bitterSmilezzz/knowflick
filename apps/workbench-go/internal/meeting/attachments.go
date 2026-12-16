package meeting

import (
	"context"
	"database/sql"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	maxMeetingAttachments  = 10
	maxAttachmentTextRunes = 4000
)

var attachmentRefPattern = regexp.MustCompile(`media/(?:audio|image|document|ink)/[A-Za-z0-9._-]+`)

// ExtractAttachmentPaths 从笔记正文提取库内附件引用（去重、保持出现顺序）。
// 只认 media/<kind>/<安全文件名> 这一种形式，外链与路径穿越不会被当成附件。
func ExtractAttachmentPaths(noteBody string) []string {
	matches := attachmentRefPattern.FindAllString(noteBody, -1)
	out := make([]string, 0, len(matches))
	seen := map[string]bool{}
	for _, match := range matches {
		base := filepath.Base(match)
		if base == "." || base == ".." || strings.Contains(match, "..") {
			continue
		}
		if seen[match] {
			continue
		}
		seen[match] = true
		out = append(out, match)
	}
	return out
}

func trimAttachmentText(text string) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= maxAttachmentTextRunes {
		return text
	}
	return string(runes[:maxAttachmentTextRunes]) + "…"
}

// collectAttachments 汇总笔记正文引用的附件文本（优先素材正文/清洗文本，其次附件索引分段）。
func collectAttachments(ctx context.Context, db *sql.DB, noteID string) ([]AttachmentDigest, error) {
	var body string
	err := db.QueryRowContext(ctx, "SELECT body_md FROM notes WHERE id = ? AND is_deleted = 0", noteID).Scan(&body)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := ExtractAttachmentPaths(body)
	out := make([]AttachmentDigest, 0, len(paths))
	for _, path := range paths {
		if len(out) >= maxMeetingAttachments {
			break
		}
		var title, text string
		err := db.QueryRowContext(ctx,
			`SELECT title, COALESCE(NULLIF(TRIM(cleaned_markdown), ''), TRIM(raw_text), '')
			 FROM materials WHERE media_path = ? AND is_deleted = 0 ORDER BY created_at DESC, id DESC LIMIT 1`, path).
			Scan(&title, &text)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if strings.TrimSpace(text) == "" {
			rows, queryErr := db.QueryContext(ctx,
				"SELECT text FROM attachment_texts WHERE relative_path = ? ORDER BY material_id ASC, position_index ASC", path)
			if queryErr != nil {
				return nil, queryErr
			}
			var parts []string
			for rows.Next() {
				var piece string
				if scanErr := rows.Scan(&piece); scanErr != nil {
					rows.Close()
					return nil, scanErr
				}
				if trimmed := strings.TrimSpace(piece); trimmed != "" {
					parts = append(parts, trimmed)
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return nil, err
			}
			text = strings.Join(parts, "\n")
		}
		text = trimAttachmentText(text)
		if text == "" {
			continue
		}
		name := strings.TrimSpace(title)
		if name == "" {
			name = filepath.Base(path)
		}
		out = append(out, AttachmentDigest{Name: name, Text: text})
	}
	return out, nil
}
