package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
)

func TestExamAPIWrappers(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	q, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeSingle, Stem: "单选",
		Options: []questions.Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}},
		Answer:  questions.Answer{Keys: []string{"A"}},
	}, 1000)
	if err != nil {
		t.Fatalf("保存题目失败：%v", err)
	}
	exam, err := lib.CreateMockExam(ctx, questions.MockExamInput{Title: "模考", QuestionIDs: []string{q.ID}}, 1100)
	if err != nil {
		t.Fatalf("创建模考失败：%v", err)
	}
	got, err := lib.GetMockExam(ctx, exam.ID)
	if err != nil || got == nil || got.Title != "模考" || len(got.QuestionIDs) != 1 {
		t.Fatalf("读取模考不符：%+v %v", got, err)
	}
	list, err := lib.ListMockExams(ctx, 10)
	if err != nil || len(list) != 1 || list[0].ID != exam.ID {
		t.Fatalf("模考列表不符：%+v %v", list, err)
	}
	answers, err := lib.SubmitMockExam(ctx, exam.ID, []questions.MockAnswerInput{
		{QuestionID: q.ID, ResponseJSON: `{"keys":["A"]}`},
	}, 1200)
	if err != nil || len(answers) != 1 || !answers[0].Correct {
		t.Fatalf("提交模考失败：%+v %v", answers, err)
	}
	stored, err := lib.ListMockAnswers(ctx, exam.ID)
	if err != nil || len(stored) != 1 {
		t.Fatalf("模考作答列表不符：%+v %v", stored, err)
	}
	// 只读库拒绝写入。
	path := filepath.Join(t.TempDir(), "ro.db")
	writable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读库失败：%v", err)
	}
	_ = writable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.CreateMockExam(ctx, questions.MockExamInput{QuestionIDs: []string{"x"}}, 1300); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝创建模考：%v", err)
	}
	if _, err := ro.SubmitMockExam(ctx, "x", nil, 1300); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝提交模考：%v", err)
	}
}
