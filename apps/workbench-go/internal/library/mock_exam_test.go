package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
)

func TestMockExamCreateSubmitAndGrade(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	single, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeSingle, Stem: "单选", Options: []questions.Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}},
		Answer: questions.Answer{Keys: []string{"A"}},
	}, 1000)
	if err != nil {
		t.Fatalf("保存单选题失败：%v", err)
	}
	multi, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeMulti, Stem: "多选",
		Options: []questions.Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}, {Key: "C", Text: "丙"}},
		Answer:  questions.Answer{Keys: []string{"A", "C"}},
	}, 1100)
	if err != nil {
		t.Fatalf("保存多选题失败：%v", err)
	}
	truth := true
	judge, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeJudge, Stem: "判断", Answer: questions.Answer{Bool: &truth},
	}, 1200)
	if err != nil {
		t.Fatalf("保存判断题失败：%v", err)
	}
	caseQ, err := lib.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeCase, Stem: "主观题", Answer: questions.Answer{Reference: "参考要点"},
	}, 1300)
	if err != nil {
		t.Fatalf("保存主观题失败：%v", err)
	}

	exam, err := questions.CreateMockExam(ctx, lib.db, questions.MockExamInput{
		Title: "周测", QuestionIDs: []string{single.ID, multi.ID, judge.ID, caseQ.ID, single.ID}, LimitMs: 30 * 60 * 1000,
	}, 2000)
	if err != nil {
		t.Fatalf("创建模考失败：%v", err)
	}
	if exam.Status != questions.ExamInProgress || len(exam.QuestionIDs) != 4 || exam.MaxScore != 4 || exam.Title != "周测" {
		t.Fatalf("模考字段不符：%+v", exam)
	}
	got, err := questions.GetMockExam(ctx, lib.db, exam.ID)
	if err != nil || got == nil || len(got.QuestionIDs) != 4 || got.QuestionIDs[0] != single.ID || got.QuestionIDs[3] != caseQ.ID {
		t.Fatalf("读取模考不符：%+v %v", got, err)
	}
	list, err := questions.ListMockExams(ctx, lib.db, 10)
	if err != nil || len(list) != 1 || list[0].ID != exam.ID {
		t.Fatalf("模考列表不符：%+v %v", list, err)
	}

	self := 0.8
	answers, err := questions.SubmitMockExam(ctx, lib.db, exam.ID, []questions.MockAnswerInput{
		{QuestionID: single.ID, ResponseJSON: `{"keys":["A"]}`},
		{QuestionID: multi.ID, ResponseJSON: `{"keys":["C","A"]}`},
		{QuestionID: judge.ID, ResponseJSON: `{"bool":false}`},
		{QuestionID: caseQ.ID, ResponseJSON: `{"text":"我的作答"}`, SelfScore: &self},
	}, 3000)
	if err != nil {
		t.Fatalf("提交模考失败：%v", err)
	}
	if len(answers) != 4 {
		t.Fatalf("作答结果数量不符：%d", len(answers))
	}
	byID := map[string]questions.MockAnswer{}
	for _, a := range answers {
		byID[a.QuestionID] = a
	}
	if !byID[single.ID].Correct || byID[single.ID].Score != 1 {
		t.Fatalf("单选题判分不符：%+v", byID[single.ID])
	}
	if !byID[multi.ID].Correct {
		t.Fatalf("多选题顺序无关应判对：%+v", byID[multi.ID])
	}
	if byID[judge.ID].Correct {
		t.Fatalf("判断题答错应判错：%+v", byID[judge.ID])
	}
	if !byID[caseQ.ID].Correct || byID[caseQ.ID].Score != 0.8 {
		t.Fatalf("主观题自评计分不符：%+v", byID[caseQ.ID])
	}
	after, _ := questions.GetMockExam(ctx, lib.db, exam.ID)
	if after.Status != questions.ExamSubmitted || after.SubmittedAt == nil || after.Score != 2.8 || after.UpdatedAt != 3000 {
		t.Fatalf("提交后模考状态不符：%+v", after)
	}
	stored, err := questions.ListMockAnswers(ctx, lib.db, exam.ID)
	if err != nil || len(stored) != 4 {
		t.Fatalf("模考作答记录不符：%+v %v", stored, err)
	}
	// 模考错题进入错题本（判断题最新作答为错）。
	wrong, err := questions.WrongQuestionIDs(ctx, lib.db, 10)
	if err != nil || len(wrong) != 1 || wrong[0] != judge.ID {
		t.Fatalf("错题本应包含模考错题：%+v %v", wrong, err)
	}
	// 重复提交与非法输入拒绝。
	if _, err := questions.SubmitMockExam(ctx, lib.db, exam.ID, nil, 3100); err == nil {
		t.Fatal("重复提交应拒绝")
	}
	if _, err := questions.CreateMockExam(ctx, lib.db, questions.MockExamInput{QuestionIDs: []string{"missing"}}, 3200); err == nil {
		t.Fatal("不存在题目应拒绝")
	}
	if _, err := questions.CreateMockExam(ctx, lib.db, questions.MockExamInput{QuestionIDs: []string{single.ID}, LimitMs: -1}, 3200); err == nil {
		t.Fatal("负限时应拒绝")
	}
	if _, err := questions.CreateMockExam(ctx, lib.db, questions.MockExamInput{}, 3200); err == nil {
		t.Fatal("空试卷应拒绝")
	}
	// 作答包含不属于试卷的题目拒绝。
	exam2, err := questions.CreateMockExam(ctx, lib.db, questions.MockExamInput{QuestionIDs: []string{single.ID}}, 3300)
	if err != nil {
		t.Fatalf("创建第二场模考失败：%v", err)
	}
	if _, err := questions.SubmitMockExam(ctx, lib.db, exam2.ID, []questions.MockAnswerInput{{QuestionID: multi.ID, ResponseJSON: `{"keys":["A","C"]}`}}, 3400); err == nil {
		t.Fatal("越界题目作答应拒绝")
	}
	// 未作答的客观题判错、空响应按 {} 记录。
	partial, err := questions.SubmitMockExam(ctx, lib.db, exam2.ID, nil, 3500)
	if err != nil || len(partial) != 1 || partial[0].Correct || partial[0].ResponseJSON != "{}" {
		t.Fatalf("未作答判分不符：%+v %v", partial, err)
	}
}
