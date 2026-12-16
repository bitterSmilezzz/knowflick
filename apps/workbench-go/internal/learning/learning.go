// Package learning 保存考试/学习目标、大纲知识点树与资料覆盖映射（WP-01/WP-08）。
// 目标与节点可编辑；覆盖映射记录某条已有内容（笔记/素材/卡片）对某个知识点的掌握状态。
package learning

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const (
	SourceOfficial   = "official"
	SourceUser       = "user"
	SourceModelDraft = "model_draft"

	StateSaved     = "saved"
	StateExtracted = "extracted"
	StateLearned   = "learned"
	StatePracticed = "practiced"
	StateMastered  = "mastered"
	StateDue       = "due"

	RefNote     = "note"
	RefMaterial = "material"
	RefCard     = "card"
)

type Goal struct {
	ID              string   `json:"id"`
	ExamName        string   `json:"examName"`
	ExamDate        int64    `json:"examDate"`
	Target          string   `json:"target"`
	Subjects        []string `json:"subjects"`
	SyllabusSource  string   `json:"syllabusSource"`
	SyllabusVersion string   `json:"syllabusVersion"`
	ArchivedAt      *int64   `json:"archivedAt"`
	CreatedAt       int64    `json:"createdAt"`
	UpdatedAt       int64    `json:"updatedAt"`
}

type GoalInput struct {
	ID              string   `json:"id"`
	ExamName        string   `json:"examName"`
	ExamDate        int64    `json:"examDate"`
	Target          string   `json:"target"`
	Subjects        []string `json:"subjects"`
	SyllabusSource  string   `json:"syllabusSource"`
	SyllabusVersion string   `json:"syllabusVersion"`
}

type Node struct {
	ID         string  `json:"id"`
	GoalID     string  `json:"goalId"`
	ParentID   *string `json:"parentId"`
	Subject    string  `json:"subject"`
	Title      string  `json:"title"`
	Weight     int     `json:"weight"`
	Required   bool    `json:"required"`
	SourceRef  string  `json:"sourceRef"`
	SourceKind string  `json:"sourceKind"`
	SortOrder  int     `json:"sortOrder"`
	CreatedAt  int64   `json:"createdAt"`
	UpdatedAt  int64   `json:"updatedAt"`
}

type NodeInput struct {
	ID         string `json:"id"`
	GoalID     string `json:"goalId"`
	ParentID   string `json:"parentId"`
	Subject    string `json:"subject"`
	Title      string `json:"title"`
	Weight     int    `json:"weight"`
	Required   *bool  `json:"required"`
	SourceRef  string `json:"sourceRef"`
	SourceKind string `json:"sourceKind"`
	SortOrder  int    `json:"sortOrder"`
}

type Coverage struct {
	NodeID    string `json:"nodeId"`
	RefKind   string `json:"refKind"`
	RefID     string `json:"refId"`
	State     string `json:"state"`
	UpdatedAt int64  `json:"updatedAt"`
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS learning_goals (
    id               TEXT PRIMARY KEY,
    exam_name        TEXT NOT NULL,
    exam_date        INTEGER NOT NULL DEFAULT 0,
    target           TEXT NOT NULL DEFAULT '',
    subjects_json    TEXT NOT NULL DEFAULT '[]',
    syllabus_source  TEXT NOT NULL DEFAULT '',
    syllabus_version TEXT NOT NULL DEFAULT '',
    archived_at      INTEGER,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS syllabus_nodes (
    id          TEXT PRIMARY KEY,
    goal_id     TEXT NOT NULL REFERENCES learning_goals(id) ON DELETE CASCADE,
    parent_id   TEXT REFERENCES syllabus_nodes(id) ON DELETE CASCADE,
    subject     TEXT NOT NULL DEFAULT '',
    title       TEXT NOT NULL,
    weight      INTEGER NOT NULL DEFAULT 0,
    required    INTEGER NOT NULL DEFAULT 1,
    source_ref  TEXT NOT NULL DEFAULT '',
    source_kind TEXT NOT NULL DEFAULT 'model_draft',
    sort_order  INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_syllabus_nodes_goal ON syllabus_nodes(goal_id, parent_id, sort_order, id);
CREATE TABLE IF NOT EXISTS learning_coverage (
    node_id    TEXT NOT NULL REFERENCES syllabus_nodes(id) ON DELETE CASCADE,
    ref_kind   TEXT NOT NULL,
    ref_id     TEXT NOT NULL,
    state      TEXT NOT NULL DEFAULT 'saved',
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (node_id, ref_kind, ref_id)
);
CREATE INDEX IF NOT EXISTS idx_learning_coverage_ref ON learning_coverage(ref_kind, ref_id);
` + planSchemaSQL + candidatesSchemaSQL

func validSourceKind(kind string) bool {
	switch kind {
	case SourceOfficial, SourceUser, SourceModelDraft:
		return true
	}
	return false
}

func validState(state string) bool {
	switch state {
	case StateSaved, StateExtracted, StateLearned, StatePracticed, StateMastered, StateDue:
		return true
	}
	return false
}

func validRefKind(kind string) bool {
	return kind == RefNote || kind == RefMaterial || kind == RefCard
}

func CreateGoal(ctx context.Context, db *sql.DB, in GoalInput, now int64) (Goal, error) {
	examName := strings.TrimSpace(in.ExamName)
	if examName == "" {
		return Goal{}, errors.New("考试/学习目标名称不能为空")
	}
	if in.ExamDate < 0 {
		return Goal{}, errors.New("考试日期无效")
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	subjects := make([]string, 0, len(in.Subjects))
	seen := map[string]bool{}
	for _, subject := range in.Subjects {
		value := strings.TrimSpace(subject)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		subjects = append(subjects, value)
	}
	encoded, err := json.Marshal(subjects)
	if err != nil {
		return Goal{}, errors.New("科目列表序列化失败")
	}
	target := strings.TrimSpace(in.Target)
	source := strings.TrimSpace(in.SyllabusSource)
	version := strings.TrimSpace(in.SyllabusVersion)
	if _, err := db.ExecContext(ctx,
		`INSERT INTO learning_goals (id, exam_name, exam_date, target, subjects_json, syllabus_source, syllabus_version, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		id, examName, in.ExamDate, target, string(encoded), source, version, now, now); err != nil {
		return Goal{}, err
	}
	return Goal{
		ID: id, ExamName: examName, ExamDate: in.ExamDate, Target: target, Subjects: subjects,
		SyllabusSource: source, SyllabusVersion: version, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func scanGoal(s interface{ Scan(...any) error }) (Goal, error) {
	var goal Goal
	var subjects string
	var archived sql.NullInt64
	if err := s.Scan(&goal.ID, &goal.ExamName, &goal.ExamDate, &goal.Target, &subjects,
		&goal.SyllabusSource, &goal.SyllabusVersion, &archived, &goal.CreatedAt, &goal.UpdatedAt); err != nil {
		return Goal{}, err
	}
	if archived.Valid {
		value := archived.Int64
		goal.ArchivedAt = &value
	}
	goal.Subjects = []string{}
	if subjects != "" && subjects != "[]" {
		if err := json.Unmarshal([]byte(subjects), &goal.Subjects); err != nil {
			goal.Subjects = []string{}
		}
	}
	return goal, nil
}

const goalColumns = "id,exam_name,exam_date,target,subjects_json,syllabus_source,syllabus_version,archived_at,created_at,updated_at"

func GetGoal(ctx context.Context, db *sql.DB, id string) (*Goal, error) {
	goal, err := scanGoal(db.QueryRowContext(ctx, "SELECT "+goalColumns+" FROM learning_goals WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &goal, nil
}

func ListGoals(ctx context.Context, db *sql.DB, includeArchived bool) ([]Goal, error) {
	query := "SELECT " + goalColumns + " FROM learning_goals"
	if !includeArchived {
		query += " WHERE archived_at IS NULL"
	}
	query += " ORDER BY created_at ASC, id ASC"
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Goal, 0)
	for rows.Next() {
		goal, err := scanGoal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, goal)
	}
	return out, rows.Err()
}

func ArchiveGoal(ctx context.Context, db *sql.DB, id string, now int64) (bool, error) {
	result, err := db.ExecContext(ctx,
		"UPDATE learning_goals SET archived_at = ?, updated_at = ? WHERE id = ? AND archived_at IS NULL", now, now, id)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// SaveNode 新增或更新一个大纲节点（按 ID upsert；ID 为空时生成）。
func SaveNode(ctx context.Context, db *sql.DB, in NodeInput, now int64) (Node, error) {
	goalID := strings.TrimSpace(in.GoalID)
	if goalID == "" {
		return Node{}, errors.New("大纲节点必须属于一个学习目标")
	}
	var goalExists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM learning_goals WHERE id = ?", goalID).Scan(&goalExists); err != nil {
		return Node{}, err
	}
	if goalExists == 0 {
		return Node{}, errors.New("学习目标不存在")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Node{}, errors.New("大纲节点标题不能为空")
	}
	if in.Weight < 0 {
		return Node{}, errors.New("大纲节点权重不能为负")
	}
	kind := strings.TrimSpace(in.SourceKind)
	if kind == "" {
		kind = SourceModelDraft
	}
	if !validSourceKind(kind) {
		return Node{}, errors.New("大纲节点来源类型无效")
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	var parent any
	parentID := strings.TrimSpace(in.ParentID)
	if parentID != "" {
		if parentID == id {
			return Node{}, errors.New("大纲节点不能以自己为父节点")
		}
		var parentGoal string
		err := db.QueryRowContext(ctx, "SELECT goal_id FROM syllabus_nodes WHERE id = ?", parentID).Scan(&parentGoal)
		if errors.Is(err, sql.ErrNoRows) {
			return Node{}, errors.New("父级大纲节点不存在")
		}
		if err != nil {
			return Node{}, err
		}
		if parentGoal != goalID {
			return Node{}, errors.New("父级大纲节点不属于同一学习目标")
		}
		if err := ensureAcyclic(ctx, db, id, parentID, goalID); err != nil {
			return Node{}, err
		}
		parent = parentID
	}
	required := true
	if in.Required != nil {
		required = *in.Required
	}
	var existingGoal string
	err := db.QueryRowContext(ctx, "SELECT goal_id FROM syllabus_nodes WHERE id = ?", id).Scan(&existingGoal)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := db.ExecContext(ctx,
			`INSERT INTO syllabus_nodes (id, goal_id, parent_id, subject, title, weight, required, source_ref, source_kind, sort_order, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			id, goalID, parent, strings.TrimSpace(in.Subject), title, in.Weight, boolInt(required),
			strings.TrimSpace(in.SourceRef), kind, in.SortOrder, now, now); err != nil {
			return Node{}, err
		}
	case err != nil:
		return Node{}, err
	case existingGoal != goalID:
		return Node{}, errors.New("大纲节点已属于其他学习目标")
	default:
		if _, err := db.ExecContext(ctx,
			`UPDATE syllabus_nodes SET parent_id = ?, subject = ?, title = ?, weight = ?, required = ?,
			 source_ref = ?, source_kind = ?, sort_order = ?, updated_at = ? WHERE id = ?`,
			parent, strings.TrimSpace(in.Subject), title, in.Weight, boolInt(required),
			strings.TrimSpace(in.SourceRef), kind, in.SortOrder, now, id); err != nil {
			return Node{}, err
		}
	}
	got, err := GetNode(ctx, db, id)
	if err != nil {
		return Node{}, err
	}
	if got == nil {
		return Node{}, errors.New("大纲节点保存失败")
	}
	return *got, nil
}

func ensureAcyclic(ctx context.Context, db *sql.DB, nodeID, parentID, goalID string) error {
	current := parentID
	for current != "" {
		if current == nodeID {
			return errors.New("大纲节点父子关系不能成环")
		}
		var next sql.NullString
		err := db.QueryRowContext(ctx, "SELECT parent_id FROM syllabus_nodes WHERE id = ? AND goal_id = ?", current, goalID).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !next.Valid {
			return nil
		}
		current = next.String
	}
	return nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

const nodeColumns = "id,goal_id,parent_id,subject,title,weight,required,source_ref,source_kind,sort_order,created_at,updated_at"

func scanNode(s interface{ Scan(...any) error }) (Node, error) {
	var node Node
	var parent sql.NullString
	var required int
	if err := s.Scan(&node.ID, &node.GoalID, &parent, &node.Subject, &node.Title, &node.Weight,
		&required, &node.SourceRef, &node.SourceKind, &node.SortOrder, &node.CreatedAt, &node.UpdatedAt); err != nil {
		return Node{}, err
	}
	if parent.Valid {
		value := parent.String
		node.ParentID = &value
	}
	node.Required = required != 0
	return node, nil
}

func GetNode(ctx context.Context, db *sql.DB, id string) (*Node, error) {
	node, err := scanNode(db.QueryRowContext(ctx, "SELECT "+nodeColumns+" FROM syllabus_nodes WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &node, nil
}

func ListNodes(ctx context.Context, db *sql.DB, goalID string) ([]Node, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT "+nodeColumns+" FROM syllabus_nodes WHERE goal_id = ? ORDER BY subject ASC, sort_order ASC, created_at ASC, id ASC", goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Node, 0)
	for rows.Next() {
		node, err := scanNode(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, node)
	}
	return out, rows.Err()
}

func SetCoverage(ctx context.Context, db *sql.DB, nodeID, refKind, refID, state string, now int64) error {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" {
		return errors.New("覆盖映射需要大纲节点")
	}
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM syllabus_nodes WHERE id = ?", nodeID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return errors.New("大纲节点不存在")
	}
	if !validRefKind(refKind) {
		return errors.New("覆盖来源类型无效")
	}
	refID = strings.TrimSpace(refID)
	if refID == "" {
		return errors.New("覆盖来源标识不能为空")
	}
	if !validState(state) {
		return errors.New("覆盖状态无效")
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO learning_coverage (node_id, ref_kind, ref_id, state, updated_at) VALUES (?,?,?,?,?)
		 ON CONFLICT(node_id, ref_kind, ref_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		nodeID, refKind, refID, state, now)
	return err
}

func ListCoverage(ctx context.Context, db *sql.DB, nodeID string) ([]Coverage, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT node_id, ref_kind, ref_id, state, updated_at FROM learning_coverage WHERE node_id = ? ORDER BY ref_kind ASC, ref_id ASC", nodeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Coverage, 0)
	for rows.Next() {
		var item Coverage
		if err := rows.Scan(&item.NodeID, &item.RefKind, &item.RefID, &item.State, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GoalCoverage 汇总一个学习目标下每个节点的覆盖状态计数：node_id -> 状态 -> 数量。
func GoalCoverage(ctx context.Context, db *sql.DB, goalID string) (map[string]map[string]int, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT c.node_id, c.state, COUNT(*) FROM learning_coverage c
		 JOIN syllabus_nodes n ON n.id = c.node_id WHERE n.goal_id = ? GROUP BY c.node_id, c.state`, goalID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]int{}
	for rows.Next() {
		var nodeID, state string
		var count int
		if err := rows.Scan(&nodeID, &state, &count); err != nil {
			return nil, err
		}
		if out[nodeID] == nil {
			out[nodeID] = map[string]int{}
		}
		out[nodeID][state] = count
	}
	return out, rows.Err()
}
