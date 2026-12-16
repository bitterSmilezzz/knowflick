package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/taskqueue"
)

const (
	JobKindAuthorityCandidates = "learning.authority_candidates"

	CandidatePending   = "pending"
	CandidateConfirmed = "confirmed"
	CandidateDismissed = "dismissed"
)

const candidatesSchemaSQL = `
CREATE TABLE IF NOT EXISTS learning_authority_candidates (
    id               TEXT PRIMARY KEY,
    gap              TEXT NOT NULL,
    goal_id          TEXT NOT NULL DEFAULT '',
    title            TEXT NOT NULL,
    url              TEXT NOT NULL DEFAULT '',
    publisher        TEXT NOT NULL DEFAULT '',
    published_at     INTEGER NOT NULL DEFAULT 0,
    authority        TEXT NOT NULL DEFAULT 'unknown',
    license          TEXT NOT NULL DEFAULT '',
    note             TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'pending',
    imported_note_id TEXT NOT NULL DEFAULT '',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_learning_candidates_status ON learning_authority_candidates(status, goal_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_learning_candidates_url ON learning_authority_candidates(url);
`

type StoredCandidate struct {
	ID             string    `json:"id"`
	Gap            string    `json:"gap"`
	GoalID         string    `json:"goalId"`
	Title          string    `json:"title"`
	URL            string    `json:"url"`
	Publisher      string    `json:"publisher"`
	PublishedAt    int64     `json:"publishedAt"`
	Authority      Authority `json:"authority"`
	License        string    `json:"license"`
	Note           string    `json:"note"`
	Status         string    `json:"status"`
	ImportedNoteID string    `json:"importedNoteId"`
	CreatedAt      int64     `json:"createdAt"`
	UpdatedAt      int64     `json:"updatedAt"`
}

type CandidateFilter struct {
	GoalID string `json:"goalId"`
	Status string `json:"status"`
	Limit  int    `json:"limit"`
}

const candidateColumns = "id, gap, goal_id, title, url, publisher, published_at, authority, license, note, status, imported_note_id, created_at, updated_at"

func validCandidateStatus(status string) bool {
	return status == CandidatePending || status == CandidateConfirmed || status == CandidateDismissed
}

func scanCandidate(s interface{ Scan(...any) error }) (StoredCandidate, error) {
	var item StoredCandidate
	err := s.Scan(&item.ID, &item.Gap, &item.GoalID, &item.Title, &item.URL, &item.Publisher, &item.PublishedAt,
		&item.Authority, &item.License, &item.Note, &item.Status, &item.ImportedNoteID, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

// SaveCandidates 保存一组经过校验的权威候选（默认 pending，等待用户逐条或批量确认）。
func SaveCandidates(ctx context.Context, db *sql.DB, gap, goalID string, candidates []Candidate, now int64) ([]StoredCandidate, error) {
	gap = strings.TrimSpace(gap)
	if gap == "" {
		return nil, errors.New("需要指定学习缺口")
	}
	if len(candidates) == 0 {
		return []StoredCandidate{}, nil
	}
	if len(candidates) > 8 {
		return nil, errors.New("候选数量超过 8 条上限")
	}
	goalID = strings.TrimSpace(goalID)
	normalized := make([]Candidate, 0, len(candidates))
	for _, item := range candidates {
		value, err := NormalizeCandidate(item)
		if err != nil {
			return nil, err
		}
		value.Confirmed = false
		normalized = append(normalized, value)
	}
	sorted := SortCandidates(normalized)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	out := make([]StoredCandidate, 0, len(sorted))
	for _, item := range sorted {
		id := uuid.NewString()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO learning_authority_candidates
			 (id, gap, goal_id, title, url, publisher, published_at, authority, license, note, status, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, gap, goalID, item.Title, item.URL, item.Publisher, item.PublishedAt, string(item.Authority),
			item.License, item.Note, CandidatePending, now, now); err != nil {
			return nil, err
		}
		stored, err := scanCandidate(tx.QueryRowContext(ctx, "SELECT "+candidateColumns+" FROM learning_authority_candidates WHERE id = ?", id))
		if err != nil {
			return nil, err
		}
		out = append(out, stored)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func GetCandidate(ctx context.Context, db *sql.DB, id string) (*StoredCandidate, error) {
	item, err := scanCandidate(db.QueryRowContext(ctx, "SELECT "+candidateColumns+" FROM learning_authority_candidates WHERE id = ?", strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func ListCandidates(ctx context.Context, db *sql.DB, filter CandidateFilter) ([]StoredCandidate, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := "SELECT " + candidateColumns + " FROM learning_authority_candidates"
	var clauses []string
	var args []any
	if goal := strings.TrimSpace(filter.GoalID); goal != "" {
		clauses = append(clauses, "goal_id = ?")
		args = append(args, goal)
	}
	if status := strings.TrimSpace(filter.Status); status != "" {
		if !validCandidateStatus(status) {
			return nil, errors.New("候选状态无效")
		}
		clauses = append(clauses, "status = ?")
		args = append(args, status)
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at DESC, CASE authority " +
		"WHEN 'official_syllabus' THEN 1 WHEN 'official_textbook' THEN 2 WHEN 'authority_publisher' THEN 3 " +
		"WHEN 'university_public' THEN 4 WHEN 'community' THEN 5 WHEN 'ai_generated' THEN 6 ELSE 99 END ASC, " +
		"published_at DESC, title ASC, id ASC LIMIT ?"
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]StoredCandidate, 0)
	for rows.Next() {
		item, err := scanCandidate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SetCandidateStatus 更新候选处理状态（确认导入后记录导入的笔记 ID）。
func SetCandidateStatus(ctx context.Context, db *sql.DB, id, status, importedNoteID string, now int64) (StoredCandidate, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return StoredCandidate{}, errors.New("需要指定候选")
	}
	if !validCandidateStatus(status) {
		return StoredCandidate{}, errors.New("候选状态无效")
	}
	result, err := db.ExecContext(ctx,
		"UPDATE learning_authority_candidates SET status = ?, imported_note_id = CASE WHEN ? <> '' THEN ? ELSE imported_note_id END, updated_at = ? WHERE id = ?",
		status, importedNoteID, importedNoteID, now, id)
	if err != nil {
		return StoredCandidate{}, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return StoredCandidate{}, err
	}
	if n == 0 {
		return StoredCandidate{}, errors.New("候选不存在")
	}
	item, err := GetCandidate(ctx, db, id)
	if err != nil {
		return StoredCandidate{}, err
	}
	if item == nil {
		return StoredCandidate{}, errors.New("候选不存在")
	}
	return *item, nil
}

type CandidateSearchInput struct {
	Gap            string   `json:"gap"`
	GoalID         string   `json:"goalId"`
	GoalName       string   `json:"goalName"`
	SyllabusSource string   `json:"syllabusSource"`
	AllowedDomains []string `json:"allowedDomains"`
}

type candidateJobPayload struct {
	CandidateSearchInput
	Model string `json:"model"`
}

func AuthorityCandidatePayload(in CandidateSearchInput, model string) string {
	encoded, _ := json.Marshal(candidateJobPayload{CandidateSearchInput: in, Model: strings.TrimSpace(model)})
	return string(encoded)
}

func renderCandidateMarkdown(candidates []StoredCandidate) string {
	var builder strings.Builder
	builder.WriteString("## 权威内容候选（待确认）\n\n")
	for i, item := range candidates {
		builder.WriteString(strings.TrimSpace(strings.Join([]string{
			"### " + strconv.Itoa(i+1) + ". " + item.Title,
			"- 来源等级：" + AuthorityLabel(item.Authority),
			"- 机构：" + item.Publisher,
			"- 链接：" + item.URL,
			"- 许可：" + item.License,
			"- 备注：" + item.Note,
		}, "\n")))
		builder.WriteString("\n\n")
	}
	builder.WriteString("> 候选默认未确认；请核对来源、日期与许可后，在备考计划中确认导入。\n")
	return builder.String()
}

// AuthorityCandidatesHandler 返回 learning.authority_candidates 任务处理器：
// 构建候选提示词 → 调模型 → 解析并入库（pending）→ 保存候选/原文产物。
// 解析失败时把模型原文保存为草稿产物（不丢原件），不静默丢弃。
func AuthorityCandidatesHandler(db *sql.DB, complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if db == nil {
			return errors.New("候选发现任务需要数据库连接")
		}
		if complete == nil {
			return errors.New("缺少模型调用函数")
		}
		var payload candidateJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("learning.authority_candidates 载荷无效")
		}
		system, user, err := BuildCandidatePrompt(payload.Gap, payload.GoalName, payload.SyllabusSource, payload.AllowedDomains)
		if err != nil {
			return err
		}
		report(20, "生成候选检索提示词")
		raw, err := complete(ctx, system, user)
		if err != nil {
			return err
		}
		at := now().UnixMilli()
		artifactID := uuid.NewString()
		title := "权威内容候选：" + truncateRunes(payload.Gap, 60)
		candidates, parseErr := ParseCandidates(raw)
		if parseErr != nil {
			// 降级：保留原文为草稿产物，标记未结构化。
			if err := artifacts.Save(ctx, db, artifacts.Artifact{
				ID: artifactID, ArtifactType: "authority_candidates", Title: title,
				ContentMarkdown: "模型输出未能解析为结构化候选（" + parseErr.Error() + "），以下为原文：\n\n" + raw,
				SourceCardIDs:   []string{}, SourceNoteIDs: []string{},
				Template: "authority_candidates", Model: payload.Model, BasedOn: "learning_authority",
				Status: artifacts.StatusDraft, GeneratedAt: at, CreatedAt: at, UpdatedAt: at,
			}); err != nil {
				return err
			}
			report(100, "模型输出未结构化，已保存原文草稿"+artifactID)
			return nil
		}
		report(60, "保存候选列表")
		stored, err := SaveCandidates(ctx, db, payload.Gap, payload.GoalID, candidates, at)
		if err != nil {
			return err
		}
		content := renderCandidateMarkdown(stored)
		if len(stored) == 0 {
			content = "## 权威内容候选\n\n本次未找到符合条件的公开来源；请调整缺口或来源白名单后重试。\n"
		}
		if err := artifacts.Save(ctx, db, artifacts.Artifact{
			ID: artifactID, ArtifactType: "authority_candidates", Title: title,
			ContentMarkdown: content, SourceCardIDs: []string{}, SourceNoteIDs: []string{},
			Template: "authority_candidates", Model: payload.Model, BasedOn: "learning_authority",
			Status: artifacts.StatusReady, GeneratedAt: at, CreatedAt: at, UpdatedAt: at,
		}); err != nil {
			return err
		}
		report(100, "已生成 "+strconv.Itoa(len(stored))+" 条待确认候选")
		return nil
	}
}
