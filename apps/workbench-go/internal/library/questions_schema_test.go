package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
)

func TestLibrarySchemaIncludesQuestions(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	q1, err := questions.SaveQuestion(ctx, lib.db, questions.QuestionInput{
		Type: questions.TypeSingle, Stem: "  下列属于流动资产的是？  ",
		Options:     []questions.Option{{Key: "A", Text: "现金"}, {Key: "B", Text: "固定资产"}},
		Answer:      questions.Answer{Keys: []string{"A"}},
		Explanation: "现金属于流动资产。", Difficulty: 2,
		NodeIDs:    []string{" node-1 ", "node-1", ""},
		SourceKind: questions.SourcePastExam, SourceRef: "2025 真题", Verified: true,
	}, 1000)
	if err != nil {
		t.Fatalf("保存单选题失败：%v", err)
	}
	if q1.Stem != "下列属于流动资产的是？" || q1.Difficulty != 2 || len(q1.NodeIDs) != 1 || q1.NodeIDs[0] != "node-1" ||
		q1.SourceKind != questions.SourcePastExam || !q1.Verified || len(q1.Options) != 2 || len(q1.Answer.Keys) != 1 {
		t.Fatalf("单选题字段不符：%+v", q1)
	}

	multi, err := questions.SaveQuestion(ctx, lib.db, questions.QuestionInput{
		ID: "q-multi", Type: questions.TypeMulti, Stem: "多选题",
		Options: []questions.Option{{Key: "A", Text: "甲"}, {Key: "B", Text: "乙"}, {Key: "C", Text: "丙"}},
		Answer:  questions.Answer{Keys: []string{"A", "C"}},
	}, 1100)
	if err != nil || multi.SourceKind != questions.SourceUser || multi.Verified {
		t.Fatalf("默认来源/核验状态不符：%+v %v", multi, err)
	}
	truth := true
	judge, err := questions.SaveQuestion(ctx, lib.db, questions.QuestionInput{
		Type: questions.TypeJudge, Stem: "判断题", Answer: questions.Answer{Bool: &truth},
	}, 1200)
	if err != nil || judge.Answer.Bool == nil || !*judge.Answer.Bool {
		t.Fatalf("判断题保存不符：%+v %v", judge, err)
	}
	caseQ, err := questions.SaveQuestion(ctx, lib.db, questions.QuestionInput{
		Type: questions.TypeCase, Stem: "计算分析题", Answer: questions.Answer{Reference: "借：银行存款 100；贷：主营业务收入 100"},
	}, 1300)
	if err != nil || caseQ.Answer.Reference == "" {
		t.Fatalf("主观题保存不符：%+v %v", caseQ, err)
	}

	// 更新保持 CreatedAt，更新 UpdatedAt。
	updated, err := questions.SaveQuestion(ctx, lib.db, questions.QuestionInput{
		ID: q1.ID, Type: questions.TypeSingle, Stem: "改过的题干",
		Options: []questions.Option{{Key: "A", Text: "现金"}, {Key: "B", Text: "固定资产"}},
		Answer:  questions.Answer{Keys: []string{"B"}}, Difficulty: 3, Verified: true,
	}, 2000)
	if err != nil || updated.Stem != "改过的题干" || updated.CreatedAt != 1000 || updated.UpdatedAt != 2000 || updated.Answer.Keys[0] != "B" {
		t.Fatalf("更新题目不符：%+v %v", updated, err)
	}

	// 题目校验。
	for i, bad := range []questions.QuestionInput{
		{Type: "bogus", Stem: "x"},
		{Type: questions.TypeSingle, Stem: "  "},
		{Type: questions.TypeSingle, Stem: "x", Difficulty: 6, Options: []questions.Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: questions.Answer{Keys: []string{"A"}}},
		{Type: questions.TypeSingle, Stem: "x", Options: []questions.Option{{Key: "A", Text: "a"}}, Answer: questions.Answer{Keys: []string{"A"}}},
		{Type: questions.TypeSingle, Stem: "x", Options: []questions.Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: questions.Answer{Keys: []string{"A", "B"}}},
		{Type: questions.TypeSingle, Stem: "x", Options: []questions.Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}, Answer: questions.Answer{Keys: []string{"C"}}},
		{Type: questions.TypeSingle, Stem: "x", Options: []questions.Option{{Key: "A", Text: "a"}, {Key: "A", Text: "b"}}, Answer: questions.Answer{Keys: []string{"A"}}},
		{Type: questions.TypeMulti, Stem: "x", Options: []questions.Option{{Key: "A", Text: "a"}, {Key: "B", Text: "b"}}},
		{Type: questions.TypeJudge, Stem: "x"},
		{Type: questions.TypeCase, Stem: "x"},
		{Type: questions.TypeJudge, Stem: "x", SourceKind: "bogus", Answer: questions.Answer{Bool: &truth}},
	} {
		if _, err := questions.SaveQuestion(ctx, lib.db, bad, 3000); err == nil {
			t.Fatalf("无效题目 %d 应被拒绝", i)
		}
	}

	verified := true
	listed, err := questions.ListQuestions(ctx, lib.db, questions.Filter{Type: questions.TypeSingle, Verified: &verified, Limit: 10})
	if err != nil || len(listed) != 1 || listed[0].ID != q1.ID {
		t.Fatalf("按类型/核验筛选不符：%+v %v", listed, err)
	}
	all, err := questions.ListQuestions(ctx, lib.db, questions.Filter{Limit: 10})
	if err != nil || len(all) != 4 {
		t.Fatalf("题目列表数量不符：%d %v", len(all), err)
	}

	// 作答事件：不可变追加；错题本取最新一次作答。
	a1, err := questions.SaveAttempt(ctx, lib.db, questions.AttemptInput{
		QuestionID: q1.ID, Mode: questions.ModeDrill, DurationMs: 5000, ResponseJSON: `{"keys":["B"]}`, Correct: false,
	}, 4000)
	if err != nil || a1.QuestionID != q1.ID || a1.Correct {
		t.Fatalf("保存错误作答不符：%+v %v", a1, err)
	}
	if _, err := questions.SaveAttempt(ctx, lib.db, questions.AttemptInput{
		ID: a1.ID, QuestionID: q1.ID, Mode: questions.ModeDrill, Correct: true,
	}, 4100); err == nil {
		t.Fatal("同 ID 重复作答应被拒绝（不可变）")
	}
	if _, err := questions.SaveAttempt(ctx, lib.db, questions.AttemptInput{
		QuestionID: multi.ID, Mode: questions.ModeMock, DurationMs: 3000, ResponseJSON: `{"keys":["A"]}`, Correct: false,
	}, 4200); err != nil {
		t.Fatalf("保存多选作答失败：%v", err)
	}
	wrong, err := questions.WrongQuestionIDs(ctx, lib.db, 10)
	if err != nil || len(wrong) != 2 || wrong[0] != multi.ID || wrong[1] != q1.ID {
		t.Fatalf("错题列表不符：%+v %v", wrong, err)
	}
	// q1 最新一次作答改为正确后应从错题本消失。
	if _, err := questions.SaveAttempt(ctx, lib.db, questions.AttemptInput{
		QuestionID: q1.ID, Mode: questions.ModeReview, DurationMs: 2000, ResponseJSON: `{"keys":["A"]}`, Correct: true,
	}, 4300); err != nil {
		t.Fatalf("保存正确作答失败：%v", err)
	}
	wrong, err = questions.WrongQuestionIDs(ctx, lib.db, 10)
	if err != nil || len(wrong) != 1 || wrong[0] != multi.ID {
		t.Fatalf("错题列表应只剩 multi：%+v %v", wrong, err)
	}
	attempts, err := questions.ListAttempts(ctx, lib.db, q1.ID, 10)
	if err != nil || len(attempts) != 2 || !attempts[0].Correct || attempts[1].Correct {
		t.Fatalf("作答历史不符：%+v %v", attempts, err)
	}

	// 作答校验。
	for i, bad := range []questions.AttemptInput{
		{QuestionID: "missing"},
		{QuestionID: q1.ID, Mode: "bogus"},
		{QuestionID: q1.ID, DurationMs: -1},
		{QuestionID: q1.ID, ResponseJSON: "{not-json"},
	} {
		if _, err := questions.SaveAttempt(ctx, lib.db, bad, 5000); err == nil {
			t.Fatalf("无效作答 %d 应被拒绝", i)
		}
	}

	// 删除题目级联清理作答。
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM questions WHERE id = ?", q1.ID); err != nil {
		t.Fatalf("删除题目失败：%v", err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM question_attempts WHERE question_id = ?", q1.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("删除题目后作答应级联清理：count=%d err=%v", count, err)
	}
}
