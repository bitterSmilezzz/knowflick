package fragments

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// GetTx 与 Get 相同，但运行在调用方事务中。
func GetTx(ctx context.Context, tx *sql.Tx, noteID string) (*Fragment, error) {
	if tx == nil {
		return nil, errors.New("碎片事务不能为空")
	}
	item, err := scanFragment(tx.QueryRowContext(ctx,
		`SELECT `+fragmentColumns+` FROM note_fragments WHERE note_id = ?`, noteID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// FindBySourceURLTx 按规范化来源地址查未删除笔记的碎片；用于捕获事务内的去重。
func FindBySourceURLTx(ctx context.Context, tx *sql.Tx, rawURL string, limit int) ([]Fragment, error) {
	if tx == nil {
		return nil, errors.New("碎片事务不能为空")
	}
	normalized, err := NormalizeSourceURL(rawURL)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := tx.QueryContext(ctx,
		`SELECT f.note_id,f.kind,f.source_url,f.normalized_url,f.site,f.author,f.captured_at,f.intent,f.status,f.snapshot_ref,f.created_at,f.updated_at
		 FROM note_fragments f JOIN notes n ON n.id = f.note_id AND n.is_deleted = 0
		 WHERE f.normalized_url = ? ORDER BY f.captured_at DESC, f.note_id ASC LIMIT ?`, normalized, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Fragment, 0)
	for rows.Next() {
		item, err := scanFragment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// UpdateMetaTx 与 UpdateMeta 相同，但运行在调用方事务中。
func UpdateMetaTx(ctx context.Context, tx *sql.Tx, noteID string, patch MetaPatch, now int64) (Fragment, error) {
	if tx == nil {
		return Fragment{}, errors.New("碎片事务不能为空")
	}
	current, err := GetTx(ctx, tx, noteID)
	if err != nil {
		return Fragment{}, err
	}
	if current == nil {
		return Fragment{}, errors.New("碎片不存在")
	}
	sets := make([]string, 0, 7)
	args := make([]any, 0, 8)
	if patch.Status != nil {
		if !validStatus(*patch.Status) {
			return Fragment{}, errors.New("不认识的碎片状态")
		}
		sets = append(sets, "status = ?")
		args = append(args, string(*patch.Status))
	}
	if patch.Intent != nil {
		sets = append(sets, "intent = ?")
		args = append(args, strings.TrimSpace(*patch.Intent))
	}
	if patch.SnapshotRef != nil {
		sets = append(sets, "snapshot_ref = ?")
		args = append(args, strings.TrimSpace(*patch.SnapshotRef))
	}
	if patch.Site != nil {
		sets = append(sets, "site = ?")
		args = append(args, strings.TrimSpace(*patch.Site))
	}
	if patch.Author != nil {
		sets = append(sets, "author = ?")
		args = append(args, strings.TrimSpace(*patch.Author))
	}
	if patch.CapturedAt != nil {
		sets = append(sets, "captured_at = ?")
		args = append(args, *patch.CapturedAt)
	}
	if len(sets) == 0 {
		return *current, nil
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, now, noteID)
	if _, err := tx.ExecContext(ctx,
		"UPDATE note_fragments SET "+strings.Join(sets, ", ")+" WHERE note_id = ?", args...); err != nil {
		return Fragment{}, err
	}
	updated, err := GetTx(ctx, tx, noteID)
	if err != nil {
		return Fragment{}, err
	}
	if updated == nil {
		return Fragment{}, errors.New("碎片不存在")
	}
	return *updated, nil
}
