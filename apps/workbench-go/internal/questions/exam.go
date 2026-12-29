package questions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"strings"

	"github.com/google/uuid"
)

const (
	ExamInProgress = "in_progress"
	ExamSubmitted  = "submitted"
)

type MockExam struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	QuestionIDs []string `json:"questionIds"`
	LimitMs     int64    `json:"limitMs"`
	Status      string   `json:"status"`
	Score       float64  `json:"score"`
	MaxScore    float64  `json:"maxScore"`
	StartedAt   int64    `json:"startedAt"`
	SubmittedAt *int64   `json:"submittedAt"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
}

type MockExamInput struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	QuestionIDs []string `json:"questionIds"`
	LimitMs     int64    `json:"limitMs"`
	StartedAt   int64    `json:"startedAt"`
}

type MockAnswer struct {
	ExamID       string  `json:"examId"`
	QuestionID   string  `json:"questionId"`
	ResponseJSON string  `json:"responseJson"`
	Correct      bool    `json:"correct"`
	Score        float64 `json:"score"`
	AnsweredAt   int64   `json:"answeredAt"`
}

type MockAnswerInput struct {
	QuestionID   string `json:"questionId"`
	ResponseJSON string `json:"responseJson"`
	// SelfScore 仅用于主观题（0..1）；客观题由服务端判分。
	SelfScore *float64 `json:"selfScore"`
}

const examSchemaSQL = `
CREATE TABLE IF NOT EXISTS mock_exams (
    id            TEXT PRIMARY KEY,
    title         TEXT NOT NULL DEFAULT '',
    limit_ms      INTEGER NOT NULL DEFAULT 0,
    status        TEXT NOT NULL DEFAULT 'in_progress',
    score         REAL NOT NULL DEFAULT 0,
    max_score     REAL NOT NULL DEFAULT 0,
    started_at    INTEGER NOT NULL,
    submitted_at  INTEGER,
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS mock_exam_questions (
    exam_id     TEXT NOT NULL REFERENCES mock_exams(id) ON DELETE CASCADE,
    question_id TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    sort_order  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (exam_id, question_id)
);
CREATE TABLE IF NOT EXISTS mock_exam_answers (
    exam_id       TEXT NOT NULL REFERENCES mock_exams(id) ON DELETE CASCADE,
    question_id   TEXT NOT NULL REFERENCES questions(id) ON DELETE CASCADE,
    response_json TEXT NOT NULL DEFAULT '{}',
    correct       INTEGER NOT NULL DEFAULT 0,
    score         REAL NOT NULL DEFAULT 0,
    answered_at   INTEGER NOT NULL,
    PRIMARY KEY (exam_id, question_id)
);
`

func CreateMockExam(ctx context.Context, db *sql.DB, in MockExamInput, now int64) (MockExam, error) {
	if in.LimitMs < 0 {
		return MockExam{}, errors.New("考试限时不能为负")
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(in.QuestionIDs))
	for _, raw := range in.QuestionIDs {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return MockExam{}, errors.New("模拟考试至少需要一道题")
	}
	for _, id := range ids {
		var exists int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM questions WHERE id = ?", id).Scan(&exists); err != nil {
			return MockExam{}, err
		}
		if exists == 0 {
			return MockExam{}, errors.New("题目不存在：" + id)
		}
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "模拟考试"
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	startedAt := in.StartedAt
	if startedAt <= 0 {
		startedAt = now
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return MockExam{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO mock_exams (id, title, limit_ms, status, score, max_score, started_at, created_at, updated_at)
		 VALUES (?,?,?,?,0,?,?,?,?)`,
		id, title, in.LimitMs, ExamInProgress, float64(len(ids)), startedAt, now, now); err != nil {
		return MockExam{}, err
	}
	for order, qid := range ids {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO mock_exam_questions (exam_id, question_id, sort_order) VALUES (?,?,?)`,
			id, qid, order); err != nil {
			return MockExam{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return MockExam{}, err
	}
	return MockExam{
		ID: id, Title: title, QuestionIDs: ids, LimitMs: in.LimitMs, Status: ExamInProgress,
		MaxScore: float64(len(ids)), StartedAt: startedAt, CreatedAt: now, UpdatedAt: now,
	}, nil
}

func scanExam(s interface{ Scan(...any) error }, questionIDs []string) (MockExam, error) {
	var exam MockExam
	var submitted sql.NullInt64
	if err := s.Scan(&exam.ID, &exam.Title, &exam.LimitMs, &exam.Status, &exam.Score, &exam.MaxScore,
		&exam.StartedAt, &submitted, &exam.CreatedAt, &exam.UpdatedAt); err != nil {
		return MockExam{}, err
	}
	if submitted.Valid {
		value := submitted.Int64
		exam.SubmittedAt = &value
	}
	exam.QuestionIDs = questionIDs
	if exam.QuestionIDs == nil {
		exam.QuestionIDs = []string{}
	}
	return exam, nil
}

func examQuestions(ctx context.Context, db *sql.DB, examID string) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		"SELECT question_id FROM mock_exam_questions WHERE exam_id = ? ORDER BY sort_order ASC, question_id ASC", examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func GetMockExam(ctx context.Context, db *sql.DB, examID string) (*MockExam, error) {
	examID = strings.TrimSpace(examID)
	var exam MockExam
	var submitted sql.NullInt64
	err := db.QueryRowContext(ctx,
		`SELECT id, title, limit_ms, status, score, max_score, started_at, submitted_at, created_at, updated_at
		 FROM mock_exams WHERE id = ?`, examID).
		Scan(&exam.ID, &exam.Title, &exam.LimitMs, &exam.Status, &exam.Score, &exam.MaxScore,
			&exam.StartedAt, &submitted, &exam.CreatedAt, &exam.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if submitted.Valid {
		value := submitted.Int64
		exam.SubmittedAt = &value
	}
	ids, err := examQuestions(ctx, db, examID)
	if err != nil {
		return nil, err
	}
	exam.QuestionIDs = ids
	return &exam, nil
}

func ListMockExams(ctx context.Context, db *sql.DB, limit int) ([]MockExam, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := db.QueryContext(ctx,
		`SELECT id, title, limit_ms, status, score, max_score, started_at, submitted_at, created_at, updated_at
		 FROM mock_exams ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MockExam, 0)
	for rows.Next() {
		exam, err := scanExam(rows, nil)
		if err != nil {
			return nil, err
		}
		out = append(out, exam)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		ids, err := examQuestions(ctx, db, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].QuestionIDs = ids
	}
	return out, nil
}

func gradeObjective(q Question, responseJSON string) (bool, error) {
	var resp struct {
		Keys []string `json:"keys"`
		Bool *bool    `json:"bool"`
	}
	if err := json.Unmarshal([]byte(responseJSON), &resp); err != nil {
		return false, nil
	}
	switch q.Type {
	case TypeSingle, TypeMulti:
		if len(resp.Keys) == 0 {
			return false, nil
		}
		got := make([]string, 0, len(resp.Keys))
		for _, key := range resp.Keys {
			got = append(got, strings.TrimSpace(key))
		}
		want := append([]string(nil), q.Answer.Keys...)
		sort.Strings(got)
		sort.Strings(want)
		if len(got) != len(want) {
			return false, nil
		}
		for i := range got {
			if got[i] != want[i] {
				return false, nil
			}
		}
		return true, nil
	case TypeJudge:
		if resp.Bool == nil || q.Answer.Bool == nil {
			return false, nil
		}
		return *resp.Bool == *q.Answer.Bool, nil
	default:
		return false, nil
	}
}

// SubmitMockExam 提交试卷：客观题自动判分、主观题按 selfScore（0..1）计入；
// 每道题写入不可变作答事件（mode=mock），同时更新错题本派生视图的来源数据。
func SubmitMockExam(ctx context.Context, db *sql.DB, examID string, answers []MockAnswerInput, now int64) ([]MockAnswer, error) {
	exam, err := GetMockExam(ctx, db, examID)
	if err != nil {
		return nil, err
	}
	if exam == nil {
		return nil, errors.New("模拟考试不存在")
	}
	if exam.Status == ExamSubmitted {
		return nil, errors.New("模拟考试已提交")
	}
	byQuestion := map[string]MockAnswerInput{}
	for _, ans := range answers {
		qid := strings.TrimSpace(ans.QuestionID)
		if qid != "" {
			byQuestion[qid] = ans
		}
	}
	questionSet := map[string]bool{}
	for _, id := range exam.QuestionIDs {
		questionSet[id] = true
	}
	for qid := range byQuestion {
		if !questionSet[qid] {
			return nil, errors.New("作答包含不属于本场考试的题目：" + qid)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result := make([]MockAnswer, 0, len(exam.QuestionIDs))
	total := 0.0
	for _, qid := range exam.QuestionIDs {
		q, err := getQuestionRow(ctx, tx, qid)
		if err != nil {
			return nil, err
		}
		if q == nil {
			return nil, errors.New("题目不存在：" + qid)
		}
		ans := byQuestion[qid]
		response := strings.TrimSpace(ans.ResponseJSON)
		if response == "" || !json.Valid([]byte(response)) {
			response = "{}"
		}
		correct := false
		score := 0.0
		if q.Type == TypeCase {
			if ans.SelfScore != nil {
				score = *ans.SelfScore
				if score < 0 {
					score = 0
				}
				if score > 1 {
					score = 1
				}
				correct = score >= 0.6
			}
		} else {
			ok, err := gradeObjective(*q, response)
			if err != nil {
				return nil, err
			}
			correct = ok
			if correct {
				score = 1
			}
		}
		total += score
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO mock_exam_answers (exam_id, question_id, response_json, correct, score, answered_at)
			 VALUES (?,?,?,?,?,?)`,
			exam.ID, qid, response, boolInt(correct), score, now); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO question_attempts (id, question_id, mode, started_at, duration_ms, response_json, correct, created_at)
			 VALUES (?,?,?,?,0,?,?,?)`,
			uuid.NewString(), qid, ModeMock, exam.StartedAt, response, boolInt(correct), now); err != nil {
			return nil, err
		}
		result = append(result, MockAnswer{
			ExamID: exam.ID, QuestionID: qid, ResponseJSON: response, Correct: correct, Score: score, AnsweredAt: now,
		})
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE mock_exams SET status = ?, score = ?, max_score = ?, submitted_at = ?, updated_at = ? WHERE id = ?`,
		ExamSubmitted, total, float64(len(exam.QuestionIDs)), now, now, exam.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func ListMockAnswers(ctx context.Context, db *sql.DB, examID string) ([]MockAnswer, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT exam_id, question_id, response_json, correct, score, answered_at
		 FROM mock_exam_answers WHERE exam_id = ? ORDER BY answered_at ASC, question_id ASC`, strings.TrimSpace(examID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]MockAnswer, 0)
	for rows.Next() {
		var item MockAnswer
		var correct int
		if err := rows.Scan(&item.ExamID, &item.QuestionID, &item.ResponseJSON, &correct, &item.Score, &item.AnsweredAt); err != nil {
			return nil, err
		}
		item.Correct = correct != 0
		out = append(out, item)
	}
	return out, rows.Err()
}
