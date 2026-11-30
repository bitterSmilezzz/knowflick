package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 内容验证与过期（P2-7）。
//
// 三条硬约束（都是「别替用户下判断」的变体）：
// 1. 过期**不自动改状态**、**不自动删内容**——到期只产生提醒，状态仍由用户决定；
// 2. 「责任人」是自由文本：本地单用户产品没有账号体系，不假装有审批流；
// 3. 复核记录**只增不改**：删了就无法回答「谁在何时确认过什么」。

var verificationStates = map[string]bool{"unverified": true, "pending": true, "verified": true}

type Verification struct {
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	State      string `json:"state"`
	Owner      string `json:"owner"`
	Note       string `json:"note"`
	DueAt      *int64 `json:"dueAt"`
	UpdatedAt  int64  `json:"updatedAt"`
	// DueForReview 是**派生**标记：到期了但状态没变。界面用它显示「该复核了」，
	// 而不是把 state 改成「已过期」——那是系统替用户下判断。
	DueForReview bool `json:"dueForReview"`
}

type VerificationLogRow struct {
	ID         string `json:"id"`
	TargetKind string `json:"targetKind"`
	TargetID   string `json:"targetId"`
	FromState  string `json:"fromState"`
	ToState    string `json:"toState"`
	Owner      string `json:"owner"`
	Note       string `json:"note"`
	ChangedAt  int64  `json:"changedAt"`
}

func validateVerificationTarget(kind, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("缺少要核实的内容标识，请刷新后重试")
	}
	switch kind {
	case "note", "material":
		return nil
	}
	return errors.New("核实只支持笔记或素材，请检查内容类型")
}

// GetVerification 读一条内容的核实状态。没有记录时返回 unverified 默认值（不报错）。
func (l *Library) GetVerification(ctx context.Context, kind, id string, now int64) (Verification, error) {
	result := Verification{TargetKind: kind, TargetID: id, State: "unverified"}
	if err := validateVerificationTarget(kind, id); err != nil {
		return result, err
	}
	if !l.hasVerification {
		return result, nil
	}
	var due sql.NullInt64
	if err := l.db.QueryRowContext(ctx, `
		SELECT state, owner, note, due_at, updated_at FROM content_verifications
		WHERE target_kind = ? AND target_id = ?`, kind, id).Scan(
		&result.State, &result.Owner, &result.Note, &due, &result.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return result, nil
		}
		return result, errtext.Wrap("读取核实状态失败", err)
	}
	if due.Valid {
		value := due.Int64
		result.DueAt = &value
		// 到期判断是**派生**的，不写回 state。
		if value > 0 && value <= now {
			result.DueForReview = true
		}
	}
	return result, nil
}

// SetVerification 设置核实状态并写一条复核记录。
//
// 重复设置**同一个状态**不写日志：那不是一次「确认」，写进去会让审计看起来
// 比实际更勤，用户也分不清哪次是真的复核过。
func (l *Library) SetVerification(ctx context.Context, v Verification, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	if err := validateVerificationTarget(v.TargetKind, v.TargetID); err != nil {
		return false, err
	}
	if !verificationStates[v.State] {
		return false, errors.New("核实状态无效：只支持未核实 / 待核实 / 已核实")
	}
	if v.DueAt != nil && *v.DueAt < 0 {
		return false, errors.New("复核时间无效，请重新选择日期")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, errtext.Wrap("无法开始保存核实状态", err)
	}
	defer tx.Rollback()
	previous := "unverified"
	var existing string
	if err := tx.QueryRowContext(ctx, `
		SELECT state FROM content_verifications WHERE target_kind = ? AND target_id = ?`,
		v.TargetKind, v.TargetID).Scan(&existing); err == nil {
		previous = existing
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, errtext.Wrap("读取已有核实状态失败", err)
	}
	var due any
	if v.DueAt != nil {
		due = *v.DueAt
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO content_verifications (target_kind,target_id,state,owner,note,due_at,updated_at)
		VALUES (?,?,?,?,?,?,?)
		ON CONFLICT(target_kind,target_id) DO UPDATE SET
		 state = excluded.state, owner = excluded.owner, note = excluded.note,
		 due_at = excluded.due_at, updated_at = excluded.updated_at`,
		v.TargetKind, v.TargetID, v.State, v.Owner, v.Note, due, now); err != nil {
		return false, errtext.Wrap("保存核实状态失败", err)
	}
	changed := previous != v.State
	if changed {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO verification_log (id,target_kind,target_id,from_state,to_state,owner,note,changed_at)
			VALUES (?,?,?,?,?,?,?,?)`,
			fmt.Sprintf("log-%s-%d", v.TargetID, now), v.TargetKind, v.TargetID,
			previous, v.State, v.Owner, v.Note, now); err != nil {
			return false, errtext.Wrap("写入复核记录失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, errtext.Wrap("保存核实状态失败", err)
	}
	return changed, nil
}

// VerificationLog 读一条内容的复核记录（时间倒序）。只读，不提供修改入口。
func (l *Library) VerificationLog(ctx context.Context, kind, id string, limit int) ([]VerificationLogRow, error) {
	items := make([]VerificationLogRow, 0)
	if err := validateVerificationTarget(kind, id); err != nil {
		return items, err
	}
	if !l.hasVerification {
		return items, nil
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT id,target_kind,target_id,from_state,to_state,owner,note,changed_at
		FROM verification_log WHERE target_kind = ? AND target_id = ?
		ORDER BY changed_at DESC, id DESC LIMIT ?`, kind, id, limit)
	if err != nil {
		return items, errtext.Wrap("读取复核记录失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item VerificationLogRow
		if err := rows.Scan(&item.ID, &item.TargetKind, &item.TargetID, &item.FromState,
			&item.ToState, &item.Owner, &item.Note, &item.ChangedAt); err != nil {
			return items, errtext.Wrap("读取复核记录失败", err)
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取复核记录失败", rows.Err())
}

// DueVerifications 列出已到期但状态未变的内容（供提醒用）。
//
// 只返回「该复核了」，**不改任何状态**——提醒与判定是两件事。
func (l *Library) DueVerifications(ctx context.Context, now int64, limit int) ([]Verification, error) {
	items := make([]Verification, 0)
	if !l.hasVerification {
		return items, nil
	}
	if limit < 1 || limit > 200 {
		limit = 50
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT c.target_kind, c.target_id, c.state, c.owner, c.note, c.due_at, c.updated_at
		FROM content_verifications c
		WHERE c.due_at IS NOT NULL AND c.due_at > 0 AND c.due_at <= ?
		  AND (
		    EXISTS (SELECT 1 FROM notes n
		            WHERE n.id = c.target_id AND c.target_kind = 'note' AND n.is_deleted = 0)
		    OR EXISTS (SELECT 1 FROM materials m
		               WHERE m.id = c.target_id AND c.target_kind = 'material' AND m.is_deleted = 0)
		  )
		ORDER BY c.due_at ASC, c.target_id ASC LIMIT ?`, now, limit)
	if err != nil {
		return items, errtext.Wrap("读取到期复核失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item Verification
		var due sql.NullInt64
		if err := rows.Scan(&item.TargetKind, &item.TargetID, &item.State, &item.Owner,
			&item.Note, &due, &item.UpdatedAt); err != nil {
			return items, errtext.Wrap("读取到期复核失败", err)
		}
		if due.Valid {
			value := due.Int64
			item.DueAt = &value
		}
		item.DueForReview = true
		items = append(items, item)
	}
	return items, errtext.Wrap("读取到期复核失败", rows.Err())
}
