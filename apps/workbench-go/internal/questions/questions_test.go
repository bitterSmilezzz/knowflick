package questions

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func openTestDB(t *testing.T, maxOpen int) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "questions.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if maxOpen > 0 {
		db.SetMaxOpenConns(maxOpen)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("pragma foreign_keys: %v", err)
	}
	if _, err := db.Exec(SchemaSQL); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func boolPtr(v bool) *bool { return &v }
func f64Ptr(v float64) *float64 {
	return &v
}

func TestSaveQuestionValidation(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t, 0)

	cases := []struct {
		name string
		in   QuestionInput
	}{
		{"invalid type", QuestionInput{Type: "essay", Stem: "q"}},
		{"empty stem", QuestionInput{Type: TypeCase, Stem: "   ", Answer: Answer{Reference: "ref"}}},
		{"negative difficulty", QuestionInput{Type: TypeCase, Stem: "q", Difficulty: -1, Answer: Answer{Reference: "ref"}}},
		{"difficulty too high", QuestionInput{Type: TypeCase, Stem: "q", Difficulty: 6, Answer: Answer{Reference: "ref"}}},
		{"invalid source kind", QuestionInput{Type: TypeCase, Stem: "q", SourceKind: "blog", Answer: Answer{Reference: "ref"}}},
		{"empty option key", QuestionInput{Type: TypeSingle, Stem: "q", Options: []Option{{Key: " ", Text: "a"}, {Key: "B", Text: "b"}}, Answer: Answer{Keys: []string{"B"}}}},
		{"duplicate option key", QuestionInput{Type: TypeSingle, Stem: "q", Options: []Option{{Key: "A", Text: "a"}, {Key: "A", Text: "b"}}, Answer: Answer{Keys: []string{"A"}}}},
		{"single too few options", QuestionInput{Type: TypeSingle, Stem: "q", Options: []Option{{Key: "A", Text: "a"}}, Answer: Answer{Keys: []string{"A"}}}},
		{"single wrong key count", QuestionInput{Type: TypeSingle, Stem: "q", Options: []Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: Answer{Keys: []string{"A", "B"}}}},
		{"single unknown answer", QuestionInput{Type: TypeSingle, Stem: "q", Options: []Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: Answer{Keys: []string{"C"}}}},
		{"multi empty answer", QuestionInput{Type: TypeMulti, Stem: "q", Options: []Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}}},
		{"multi duplicate answer", QuestionInput{Type: TypeMulti, Stem: "q", Options: []Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: Answer{Keys: []string{"A", "A"}}}},
		{"judge missing bool", QuestionInput{Type: TypeJudge, Stem: "q"}},
		{"case missing reference", QuestionInput{Type: TypeCase, Stem: "q", Answer: Answer{Reference: "  "}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SaveQuestion(ctx, db, tc.in, 100); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestQuestionCRUDAndFilter(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t, 0)

	q1, err := SaveQuestion(ctx, db, QuestionInput{
		ID:          "q1",
		Type:        TypeSingle,
		Stem:        "  资本结构核心问题？ ",
		Options:     []Option{{Key: "A", Text: "债务比例"}, {Key: "B", Text: "库存周转"}},
		Answer:      Answer{Keys: []string{" A "}},
		Explanation: " 关注风险收益平衡 ",
		Difficulty:  3,
		NodeIDs:     []string{" n1 ", "n1", "", "n2"},
		SourceKind:  SourcePastExam,
		SourceRef:   "2024",
		Verified:    true,
	}, 1000)
	if err != nil {
		t.Fatalf("save q1: %v", err)
	}
	if q1.Stem != "资本结构核心问题？" || q1.Answer.Keys[0] != "A" || len(q1.NodeIDs) != 2 || q1.CreatedAt != 1000 {
		t.Fatalf("unexpected q1: %+v", q1)
	}

	// Upsert keeps CreatedAt and bumps UpdatedAt.
	q1b, err := SaveQuestion(ctx, db, QuestionInput{
		ID:      "q1",
		Type:    TypeSingle,
		Stem:    "修订后题干",
		Options: []Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}},
		Answer:  Answer{Keys: []string{"B"}},
	}, 2000)
	if err != nil {
		t.Fatalf("upsert q1: %v", err)
	}
	if q1b.CreatedAt != 1000 || q1b.UpdatedAt != 2000 || q1b.SourceKind != SourceUser || q1b.Verified {
		t.Fatalf("unexpected upserted q1: %+v", q1b)
	}

	if _, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "q2", Type: TypeJudge, Stem: "判断题", Answer: Answer{Bool: boolPtr(false)}, Verified: true, SourceKind: SourceLicensed,
	}, 1500); err != nil {
		t.Fatalf("save q2: %v", err)
	}

	list, err := ListQuestions(ctx, db, Filter{Type: TypeJudge, SourceKind: SourceLicensed, Verified: boolPtr(true)})
	if err != nil || len(list) != 1 || list[0].ID != "q2" {
		t.Fatalf("filter mismatch: %+v err=%v", list, err)
	}
	if _, err := ListQuestions(ctx, db, Filter{Type: "bad"}); err == nil {
		t.Fatal("expected error for invalid filter type")
	}
	if _, err := ListQuestions(ctx, db, Filter{SourceKind: "bad"}); err == nil {
		t.Fatal("expected error for invalid filter source")
	}
}

func TestAttemptsAndWrongQuestions(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t, 0)

	q1, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "q1", Type: TypeJudge, Stem: "1+1=2", Answer: Answer{Bool: boolPtr(true)},
	}, 100)
	if err != nil {
		t.Fatalf("save q1: %v", err)
	}
	q2, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "q2", Type: TypeJudge, Stem: "地球是平的", Answer: Answer{Bool: boolPtr(false)},
	}, 100)
	if err != nil {
		t.Fatalf("save q2: %v", err)
	}

	// Reject invalid attempts.
	badInputs := []AttemptInput{
		{QuestionID: ""},
		{QuestionID: "missing"},
		{QuestionID: q1.ID, Mode: "unknown"},
		{QuestionID: q1.ID, DurationMs: -5},
		{QuestionID: q1.ID, ResponseJSON: "{bad"},
	}
	for _, in := range badInputs {
		if _, err := SaveAttempt(ctx, db, in, 200); err == nil {
			t.Fatalf("expected error for attempt %+v", in)
		}
	}

	// Immutable ID: second write with same ID must fail.
	if _, err := SaveAttempt(ctx, db, AttemptInput{ID: "a1", QuestionID: q1.ID, Correct: false}, 200); err != nil {
		t.Fatalf("save a1: %v", err)
	}
	if _, err := SaveAttempt(ctx, db, AttemptInput{ID: "a1", QuestionID: q1.ID, Correct: true}, 201); err == nil {
		t.Fatal("expected duplicate attempt id rejection")
	}

	// q1 becomes correct on latest attempt -> removed from wrong list.
	if _, err := SaveAttempt(ctx, db, AttemptInput{ID: "a2", QuestionID: q1.ID, Correct: true, Mode: ModeReview}, 300); err != nil {
		t.Fatalf("save a2: %v", err)
	}
	// q2 becomes wrong with same timestamp tie-break by id.
	if _, err := SaveAttempt(ctx, db, AttemptInput{ID: "b1", QuestionID: q2.ID, Correct: true}, 400); err != nil {
		t.Fatalf("save b1: %v", err)
	}
	if _, err := SaveAttempt(ctx, db, AttemptInput{ID: "b2", QuestionID: q2.ID, Correct: false}, 400); err != nil {
		t.Fatalf("save b2: %v", err)
	}

	wrong, err := WrongQuestionIDs(ctx, db, 10)
	if err != nil {
		t.Fatalf("wrong ids: %v", err)
	}
	if len(wrong) != 1 || wrong[0] != q2.ID {
		t.Fatalf("unexpected wrong list: %v", wrong)
	}

	attempts, err := ListAttempts(ctx, db, q1.ID, 10)
	if err != nil || len(attempts) != 2 || attempts[0].ID != "a2" {
		t.Fatalf("unexpected attempts: %+v err=%v", attempts, err)
	}
}

func TestMockExamSingleConnNoDeadlockAndGrading(t *testing.T) {
	ctx := context.Background()
	// Single connection catches queries executed on db while a tx is held.
	db := openTestDB(t, 1)

	if _, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "s1", Type: TypeSingle, Stem: "单选",
		Options: []Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}},
		Answer:  Answer{Keys: []string{"B"}},
	}, 100); err != nil {
		t.Fatalf("save s1: %v", err)
	}
	if _, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "m1", Type: TypeMulti, Stem: "多选",
		Options: []Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}, {Key: "C", Text: "丙"}},
		Answer:  Answer{Keys: []string{"A", "C"}},
	}, 100); err != nil {
		t.Fatalf("save m1: %v", err)
	}
	if _, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "j1", Type: TypeJudge, Stem: "判断", Answer: Answer{Bool: boolPtr(true)},
	}, 100); err != nil {
		t.Fatalf("save j1: %v", err)
	}
	if _, err := SaveQuestion(ctx, db, QuestionInput{
		ID: "c1", Type: TypeCase, Stem: "主观", Answer: Answer{Reference: "采分点"},
	}, 100); err != nil {
		t.Fatalf("save c1: %v", err)
	}

	// Create validation errors.
	if _, err := CreateMockExam(ctx, db, MockExamInput{QuestionIDs: []string{}}, 200); err == nil {
		t.Fatal("expected empty question list error")
	}
	if _, err := CreateMockExam(ctx, db, MockExamInput{QuestionIDs: []string{"s1"}, LimitMs: -1}, 200); err == nil {
		t.Fatal("expected negative limit error")
	}
	if _, err := CreateMockExam(ctx, db, MockExamInput{QuestionIDs: []string{"missing"}}, 200); err == nil {
		t.Fatal("expected missing question error")
	}

	exam, err := CreateMockExam(ctx, db, MockExamInput{
		ID:          "exam-1",
		QuestionIDs: []string{"s1", "m1", "m1", "j1", "c1"},
		LimitMs:     60000,
	}, 200)
	if err != nil {
		t.Fatalf("create exam: %v", err)
	}
	if exam.Title != "模拟考试" || len(exam.QuestionIDs) != 4 || exam.MaxScore != 4 {
		t.Fatalf("unexpected exam: %+v", exam)
	}

	// Foreign question rejected.
	if _, err := SubmitMockExam(ctx, db, exam.ID, []MockAnswerInput{{QuestionID: "alien"}}, 300); err == nil {
		t.Fatal("expected foreign question rejection")
	}

	answers, err := SubmitMockExam(ctx, db, exam.ID, []MockAnswerInput{
		{QuestionID: "s1", ResponseJSON: `{"keys":["B"]}`},
		{QuestionID: "m1", ResponseJSON: `{"keys":["C","A"]}`},
		{QuestionID: "j1", ResponseJSON: `{"bool":false}`},
		{QuestionID: "c1", ResponseJSON: `{"text":"回答"}`, SelfScore: f64Ptr(1.5)}, // clamped to 1.0
	}, 300)
	if err != nil {
		t.Fatalf("submit exam: %v", err)
	}
	if len(answers) != 4 {
		t.Fatalf("expected 4 answers, got %d", len(answers))
	}

	got, err := GetMockExam(ctx, db, exam.ID)
	if err != nil || got == nil || got.Status != ExamSubmitted || got.Score != 3.0 || got.SubmittedAt == nil {
		t.Fatalf("unexpected submitted exam: %+v err=%v", got, err)
	}
	if _, err := SubmitMockExam(ctx, db, exam.ID, nil, 301); err == nil {
		t.Fatal("expected double submit rejection")
	}

	exams, err := ListMockExams(ctx, db, 10)
	if err != nil || len(exams) != 1 {
		t.Fatalf("unexpected exam list: %+v err=%v", exams, err)
	}
	savedAnswers, err := ListMockAnswers(ctx, db, exam.ID)
	if err != nil || len(savedAnswers) != 4 {
		t.Fatalf("unexpected saved answers: %+v err=%v", savedAnswers, err)
	}
	wrong, err := WrongQuestionIDs(ctx, db, 10)
	if err != nil || len(wrong) != 1 || wrong[0] != "j1" {
		t.Fatalf("expected j1 as wrong after mock exam, got %v err=%v", wrong, err)
	}
}
