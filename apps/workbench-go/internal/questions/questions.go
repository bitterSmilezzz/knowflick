// Package questions 保存题库题目与不可变作答事件（WP-01/WP-08）。
// 作答记录只追加不改写；错题本/正确率等由查询派生。
package questions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const (
	TypeSingle = "single"
	TypeMulti  = "multi"
	TypeJudge  = "judge"
	TypeCase   = "case"

	SourcePastExam    = "past_exam"
	SourceLicensed    = "licensed"
	SourceUser        = "user"
	SourceAIGenerated = "ai_generated"
	SourceOther       = "other"

	ModeDrill  = "drill"
	ModeMock   = "mock"
	ModeReview = "review"
)

type Option struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

type Answer struct {
	Keys      []string `json:"keys,omitempty"`
	Bool      *bool    `json:"bool,omitempty"`
	Reference string   `json:"reference,omitempty"`
}

type Question struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Stem        string   `json:"stem"`
	Options     []Option `json:"options"`
	Answer      Answer   `json:"answer"`
	Explanation string   `json:"explanation"`
	Difficulty  int      `json:"difficulty"`
	NodeIDs     []string `json:"nodeIds"`
	SourceKind  string   `json:"sourceKind"`
	SourceRef   string   `json:"sourceRef"`
	Verified    bool     `json:"verified"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
}

type QuestionInput struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Stem        string   `json:"stem"`
	Options     []Option `json:"options"`
	Answer      Answer   `json:"answer"`
	Explanation string   `json:"explanation"`
	Difficulty  int      `json:"difficulty"`
	NodeIDs     []string `json:"nodeIds"`
	SourceKind  string   `json:"sourceKind"`
	SourceRef   string   `json:"sourceRef"`
	Verified    bool     `json:"verified"`
}

type Filter struct {
	Type       string `json:"type"`
	SourceKind string `json:"sourceKind"`
	Verified   *bool  `json:"verified"`
	Limit      int    `json:"limit"`
}

type Attempt struct {
	ID           string `json:"id"`
	QuestionID   string `json:"questionId"`
	Mode         string `json:"mode"`
	StartedAt    int64  `json:"startedAt"`
	DurationMs   int64  `json:"durationMs"`
	ResponseJSON string `json:"responseJson"`
	Correct      bool   `json:"correct"`
	CreatedAt    int64  `json:"createdAt"`
}

type AttemptInput struct {
	ID           string `json:"id"`
	QuestionID   string `json:"questionId"`
	Mode         string `json:"mode"`
	StartedAt    int64  `json:"startedAt"`
	DurationMs   int64  `json:"durationMs"`
	ResponseJSON string `json:"responseJson"`
	Correct      bool   `json:"correct"`
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS questions (
    id             TEXT PRIMARY KEY,
    type           TEXT NOT NULL,
    stem           TEXT NOT NULL,
    options_json   TEXT NOT NULL DEFAULT '[]',
    answer_json    TEXT NOT NULL DEFAULT '{}',
    explanation    TEXT NOT NULL DEFAULT '',
    difficulty     INTEGER NOT NULL DEFAULT 0,
    node_ids_json  TEXT NOT NULL DEFAULT '[]',
    source_kind    TEXT NOT NULL DEFAULT 'user',
    source_ref     TEXT NOT NULL DEFAULT '',
    verified       INTEGER NOT NULL DEFAULT 0,
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_questions_type ON questions(type, source_kind);
CREATE TABLE IF NOT EXISTS question_attempts (
    id            TEXT PRIMARY KEY,
    question_id   TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    mode          TEXT NOT NULL DEFAULT 'drill',
    started_at    INTEGER NOT NULL,
    duration_ms   INTEGER NOT NULL DEFAULT 0,
    response_json TEXT NOT NULL DEFAULT '{}',
    correct       INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_question_attempts_question ON question_attempts(question_id, created_at DESC, id);
` + examSchemaSQL

var (
	questionColumns = "id,type,stem,options_json,answer_json,explanation,difficulty,node_ids_json,source_kind,source_ref,verified,created_at,updated_at"
	attemptColumns  = "id,question_id,mode,started_at,duration_ms,response_json,correct,created_at"
)

func validType(t string) bool {
	return t == TypeSingle || t == TypeMulti || t == TypeJudge || t == TypeCase
}

func validSource(kind string) bool {
	switch kind {
	case SourcePastExam, SourceLicensed, SourceUser, SourceAIGenerated, SourceOther:
		return true
	}
	return false
}

func validMode(mode string) bool {
	return mode == ModeDrill || mode == ModeMock || mode == ModeReview
}

func validateQuestion(in QuestionInput) ([]Option, Answer, []string, error) {
	if !validType(in.Type) {
		return nil, Answer{}, nil, errors.New("题目类型无效")
	}
	if strings.TrimSpace(in.Stem) == "" {
		return nil, Answer{}, nil, errors.New("题干不能为空")
	}
	if in.Difficulty < 0 || in.Difficulty > 5 {
		return nil, Answer{}, nil, errors.New("题目难度必须在 0 到 5 之间")
	}
	source := strings.TrimSpace(in.SourceKind)
	if source == "" {
		source = SourceUser
	}
	if !validSource(source) {
		return nil, Answer{}, nil, errors.New("题目来源类型无效")
	}
	options := make([]Option, 0, len(in.Options))
	optionKeys := map[string]bool{}
	for _, opt := range in.Options {
		key := strings.TrimSpace(opt.Key)
		text := strings.TrimSpace(opt.Text)
		if key == "" || text == "" {
			return nil, Answer{}, nil, errors.New("题目选项的标识与文本不能为空")
		}
		if optionKeys[key] {
			return nil, Answer{}, nil, errors.New("题目选项标识不能重复")
		}
		optionKeys[key] = true
		options = append(options, Option{Key: key, Text: text})
	}
	answer := in.Answer
	switch in.Type {
	case TypeSingle:
		if len(options) < 2 {
			return nil, Answer{}, nil, errors.New("选择题至少需要两个选项")
		}
		if len(answer.Keys) != 1 {
			return nil, Answer{}, nil, errors.New("单选题必须且只能有一个答案选项")
		}
		if !optionKeys[strings.TrimSpace(answer.Keys[0])] {
			return nil, Answer{}, nil, errors.New("答案不是有效的题目选项")
		}
		answer.Keys = []string{strings.TrimSpace(answer.Keys[0])}
	case TypeMulti:
		if len(options) < 2 {
			return nil, Answer{}, nil, errors.New("选择题至少需要两个选项")
		}
		if len(answer.Keys) == 0 {
			return nil, Answer{}, nil, errors.New("多选题至少需要一个答案选项")
		}
		seen := map[string]bool{}
		keys := make([]string, 0, len(answer.Keys))
		for _, raw := range answer.Keys {
			key := strings.TrimSpace(raw)
			if key == "" || !optionKeys[key] {
				return nil, Answer{}, nil, errors.New("答案不是有效的题目选项")
			}
			if seen[key] {
				return nil, Answer{}, nil, errors.New("多选题答案选项不能重复")
			}
			seen[key] = true
			keys = append(keys, key)
		}
		answer.Keys = keys
	case TypeJudge:
		if answer.Bool == nil {
			return nil, Answer{}, nil, errors.New("判断题必须给出对错答案")
		}
		answer.Keys = nil
	case TypeCase:
		if strings.TrimSpace(answer.Reference) == "" {
			return nil, Answer{}, nil, errors.New("主观题需要参考答案或采分点")
		}
		answer.Reference = strings.TrimSpace(answer.Reference)
		answer.Keys = nil
	}
	nodes := make([]string, 0, len(in.NodeIDs))
	seenNodes := map[string]bool{}
	for _, raw := range in.NodeIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seenNodes[id] {
			continue
		}
		seenNodes[id] = true
		nodes = append(nodes, id)
	}
	return options, answer, nodes, nil
}

func scanQuestion(s interface{ Scan(...any) error }) (Question, error) {
	var item Question
	var optionsJSON, answerJSON, nodesJSON string
	var verified int
	if err := s.Scan(&item.ID, &item.Type, &item.Stem, &optionsJSON, &answerJSON, &item.Explanation,
		&item.Difficulty, &nodesJSON, &item.SourceKind, &item.SourceRef, &verified, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Question{}, err
	}
	item.Options = []Option{}
	if optionsJSON != "" && optionsJSON != "[]" {
		if err := json.Unmarshal([]byte(optionsJSON), &item.Options); err != nil {
			item.Options = []Option{}
		}
	}
	if item.Options == nil {
		item.Options = []Option{}
	}
	item.Answer = Answer{}
	if answerJSON != "" && answerJSON != "{}" {
		_ = json.Unmarshal([]byte(answerJSON), &item.Answer)
	}
	item.NodeIDs = []string{}
	if nodesJSON != "" && nodesJSON != "[]" {
		if err := json.Unmarshal([]byte(nodesJSON), &item.NodeIDs); err != nil {
			item.NodeIDs = []string{}
		}
	}
	if item.NodeIDs == nil {
		item.NodeIDs = []string{}
	}
	item.Verified = verified != 0
	return item, nil
}

// SaveQuestion 新增或更新题目（按 ID upsert；ID 为空时生成）。
func SaveQuestion(ctx context.Context, db *sql.DB, in QuestionInput, now int64) (Question, error) {
	options, answer, nodes, err := validateQuestion(in)
	if err != nil {
		return Question{}, err
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	optionsJSON, err := json.Marshal(options)
	if err != nil {
		return Question{}, errors.New("题目选项序列化失败")
	}
	answerJSON, err := json.Marshal(answer)
	if err != nil {
		return Question{}, errors.New("题目答案序列化失败")
	}
	nodesJSON, err := json.Marshal(nodes)
	if err != nil {
		return Question{}, errors.New("题目知识点序列化失败")
	}
	source := strings.TrimSpace(in.SourceKind)
	if source == "" {
		source = SourceUser
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO questions (id, type, stem, options_json, answer_json, explanation, difficulty, node_ids_json, source_kind, source_ref, verified, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET type = excluded.type, stem = excluded.stem, options_json = excluded.options_json,
		 answer_json = excluded.answer_json, explanation = excluded.explanation, difficulty = excluded.difficulty,
		 node_ids_json = excluded.node_ids_json, source_kind = excluded.source_kind, source_ref = excluded.source_ref,
		 verified = excluded.verified, updated_at = excluded.updated_at`,
		id, in.Type, strings.TrimSpace(in.Stem), string(optionsJSON), string(answerJSON), strings.TrimSpace(in.Explanation),
		in.Difficulty, string(nodesJSON), source, strings.TrimSpace(in.SourceRef), boolInt(in.Verified), now, now); err != nil {
		return Question{}, err
	}
	got, err := GetQuestion(ctx, db, id)
	if err != nil {
		return Question{}, err
	}
	if got == nil {
		return Question{}, errors.New("题目保存失败")
	}
	return *got, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func getQuestionRow(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id string) (*Question, error) {
	item, err := scanQuestion(q.QueryRowContext(ctx, "SELECT "+questionColumns+" FROM questions WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func GetQuestion(ctx context.Context, db *sql.DB, id string) (*Question, error) {
	return getQuestionRow(ctx, db, id)
}

func ListQuestions(ctx context.Context, db *sql.DB, filter Filter) ([]Question, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := "SELECT " + questionColumns + " FROM questions"
	var clauses []string
	var args []any
	if filter.Type != "" {
		if !validType(filter.Type) {
			return nil, errors.New("题目类型无效")
		}
		clauses = append(clauses, "type = ?")
		args = append(args, filter.Type)
	}
	if filter.SourceKind != "" {
		if !validSource(filter.SourceKind) {
			return nil, errors.New("题目来源类型无效")
		}
		clauses = append(clauses, "source_kind = ?")
		args = append(args, filter.SourceKind)
	}
	if filter.Verified != nil {
		clauses = append(clauses, "verified = ?")
		args = append(args, boolInt(*filter.Verified))
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at ASC, id ASC LIMIT ?"
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Question, 0)
	for rows.Next() {
		item, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// SaveAttempt 追加一次不可变作答事件；同 ID 重复写入会被拒绝（不覆盖历史）。
func SaveAttempt(ctx context.Context, db *sql.DB, in AttemptInput, now int64) (Attempt, error) {
	questionID := strings.TrimSpace(in.QuestionID)
	if questionID == "" {
		return Attempt{}, errors.New("作答必须关联题目")
	}
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions WHERE id = ?", questionID).Scan(&exists); err != nil {
		return Attempt{}, err
	}
	if exists == 0 {
		return Attempt{}, errors.New("题目不存在")
	}
	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = ModeDrill
	}
	if !validMode(mode) {
		return Attempt{}, errors.New("作答模式无效")
	}
	if in.DurationMs < 0 {
		return Attempt{}, errors.New("作答用时不能为负")
	}
	startedAt := in.StartedAt
	if startedAt <= 0 {
		startedAt = now
	}
	response := strings.TrimSpace(in.ResponseJSON)
	if response == "" {
		response = "{}"
	}
	if !json.Valid([]byte(response)) {
		return Attempt{}, errors.New("作答内容不是合法 JSON")
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO question_attempts (id, question_id, mode, started_at, duration_ms, response_json, correct, created_at)
		 VALUES (?,?,?,?,?,?,?,?)`,
		id, questionID, mode, startedAt, in.DurationMs, response, boolInt(in.Correct), now); err != nil {
		return Attempt{}, err
	}
	return Attempt{
		ID: id, QuestionID: questionID, Mode: mode, StartedAt: startedAt,
		DurationMs: in.DurationMs, ResponseJSON: response, Correct: in.Correct, CreatedAt: now,
	}, nil
}

func scanAttempt(s interface{ Scan(...any) error }) (Attempt, error) {
	var item Attempt
	var correct int
	if err := s.Scan(&item.ID, &item.QuestionID, &item.Mode, &item.StartedAt, &item.DurationMs,
		&item.ResponseJSON, &correct, &item.CreatedAt); err != nil {
		return Attempt{}, err
	}
	item.Correct = correct != 0
	return item, nil
}

func ListAttempts(ctx context.Context, db *sql.DB, questionID string, limit int) ([]Attempt, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx,
		"SELECT "+attemptColumns+" FROM question_attempts WHERE question_id = ? ORDER BY created_at DESC, id DESC LIMIT ?",
		strings.TrimSpace(questionID), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Attempt, 0)
	for rows.Next() {
		item, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// WrongQuestionIDs 返回最新一次作答为错误的题目（错题本派生视图），按最近作答时间倒序。
func WrongQuestionIDs(ctx context.Context, db *sql.DB, limit int) ([]string, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx,
		`SELECT a.question_id FROM question_attempts a
		 WHERE a.correct = 0 AND NOT EXISTS (
		     SELECT 1 FROM question_attempts b
		     WHERE b.question_id = a.question_id
		       AND (b.created_at > a.created_at OR (b.created_at = a.created_at AND b.id > a.id))
		 )
		 ORDER BY a.created_at DESC, a.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
