package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
)

func TestQuestionsAPIServiceWrappers(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	q1, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeSingle, Stem: "单选题", Difficulty: 1,
		Options:    []questions.Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}},
		Answer:     questions.Answer{Keys: []string{"A"}},
		SourceKind: questions.SourcePastExam, Verified: true,
	}, 1000)
	if err != nil {
		t.Fatalf("保存题目失败：%v", err)
	}
	got, err := lib.GetQuestion(ctx, q1.ID)
	if err != nil || got == nil || got.Stem != "单选题" || !got.Verified {
		t.Fatalf("读取题目不符：%+v %v", got, err)
	}
	verified := true
	list, err := lib.ListQuestions(ctx, questions.Filter{Type: questions.TypeSingle, Verified: &verified, Limit: 10})
	if err != nil || len(list) != 1 || list[0].ID != q1.ID {
		t.Fatalf("题目列表不符：%+v %v", list, err)
	}
	if _, err := lib.SaveQuestionAttempt(ctx, questions.AttemptInput{
		QuestionID: q1.ID, Mode: questions.ModeDrill, ResponseJSON: `{"keys":["B"]}`, Correct: false,
	}, 2000); err != nil {
		t.Fatalf("保存作答失败：%v", err)
	}
	attempts, err := lib.ListQuestionAttempts(ctx, q1.ID, 10)
	if err != nil || len(attempts) != 1 || attempts[0].Correct {
		t.Fatalf("作答列表不符：%+v %v", attempts, err)
	}
	wrong, err := lib.WrongQuestionIDs(ctx, 10)
	if err != nil || len(wrong) != 1 || wrong[0] != q1.ID {
		t.Fatalf("错题列表不符：%+v %v", wrong, err)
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
	if _, err := ro.SaveQuestion(ctx, questions.QuestionInput{Type: questions.TypeJudge, Stem: "x", Answer: questions.Answer{}}, 3000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
	if _, err := ro.SaveQuestionAttempt(ctx, questions.AttemptInput{QuestionID: "x"}, 3000); err != ErrReadOnly {
		t.Fatalf("只读库作答应拒绝：%v", err)
	}
}
