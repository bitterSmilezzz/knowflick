package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/learning"
)

func TestLearningAPIWrappersAndStudyPlan(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	goal, err := lib.CreateLearningGoal(ctx, learning.GoalInput{
		ExamName: "中级会计", ExamDate: dateMs(2026, 4, 11), Subjects: []string{"中级会计实务", "财务管理", "经济法"},
	}, 1000)
	if err != nil {
		t.Fatalf("创建学习目标失败：%v", err)
	}
	goals, err := lib.ListLearningGoals(ctx, false)
	if err != nil || len(goals) != 1 || goals[0].ID != goal.ID {
		t.Fatalf("目标列表不符：%+v %v", goals, err)
	}
	node, err := lib.SaveSyllabusNode(ctx, learning.NodeInput{
		GoalID: goal.ID, Subject: "中级会计实务", Title: "第一章 总论", Weight: 30, SourceKind: learning.SourceUser,
	}, 1100)
	if err != nil {
		t.Fatalf("保存大纲节点失败：%v", err)
	}
	nodes, err := lib.ListSyllabusNodes(ctx, goal.ID)
	if err != nil || len(nodes) != 1 || nodes[0].ID != node.ID {
		t.Fatalf("节点列表不符：%+v %v", nodes, err)
	}
	if err := lib.SetLearningCoverage(ctx, node.ID, learning.RefNote, "note-1", learning.StateLearned, 1200); err != nil {
		t.Fatalf("设置覆盖失败：%v", err)
	}
	coverage, err := lib.LearningCoverage(ctx, node.ID)
	if err != nil || len(coverage) != 1 || coverage[0].State != learning.StateLearned {
		t.Fatalf("覆盖列表不符：%+v %v", coverage, err)
	}
	overview, err := lib.LearningGoalCoverage(ctx, goal.ID)
	if err != nil || overview[node.ID][learning.StateLearned] != 1 {
		t.Fatalf("覆盖汇总不符：%+v %v", overview, err)
	}

	// 生成计划：从 2026-03-01 到考试日 2026-04-11 = 41 天。
	plan, err := lib.GenerateStudyPlan(ctx, goal.ID, dateMs(2026, 3, 1), 0, 0, 0, 2000)
	if err != nil {
		t.Fatalf("生成学习计划失败：%v", err)
	}
	if plan.ID == "" || plan.GoalID != goal.ID || plan.ExamDate != "2026-04-11" || len(plan.Tasks) == 0 || len(plan.Phases) != 3 {
		t.Fatalf("学习计划不符：%+v", plan)
	}
	got, err := lib.GetStudyPlan(ctx, plan.ID)
	if err != nil || got == nil || len(got.Tasks) != len(plan.Tasks) {
		t.Fatalf("读取学习计划不符：%+v %v", got, err)
	}
	plans, err := lib.ListStudyPlans(ctx, goal.ID)
	if err != nil || len(plans) != 1 || plans[0].ID != plan.ID {
		t.Fatalf("计划列表不符：%+v %v", plans, err)
	}
	changed, err := lib.SetStudyTaskStatus(ctx, got.Tasks[0].ID, learning.TaskDone, 3000)
	if err != nil || !changed {
		t.Fatalf("更新任务状态失败：%v %v", changed, err)
	}
	if err := lib.RecordStudyAdjustment(ctx, plan.ID, "顺延两天", `{"delayDays":2}`, 3100); err != nil {
		t.Fatalf("记录调整失败：%v", err)
	}
	adjustments, err := lib.ListStudyAdjustments(ctx, plan.ID)
	if err != nil || len(adjustments) != 1 || adjustments[0].Reason != "顺延两天" {
		t.Fatalf("调整列表不符：%+v %v", adjustments, err)
	}
	if _, err := lib.GenerateStudyPlan(ctx, "missing", dateMs(2026, 3, 1), 0, 0, 0, 4000); err == nil {
		t.Fatal("不存在目标应报错")
	}
	if _, err := lib.GenerateStudyPlan(ctx, goal.ID, goal.ExamDate, 0, 0, 0, 4000); err == nil || !strings.Contains(err.Error(), "考试日期") {
		t.Fatalf("考试日期不晚于开始日期应报错：%v", err)
	}
	// 只读库拒绝写操作。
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
	if _, err := ro.CreateLearningGoal(ctx, learning.GoalInput{ExamName: "x"}, 5000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
}

func TestLearningReadinessAPI(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	goal, err := lib.CreateLearningGoal(ctx, learning.GoalInput{ExamName: "会计", ExamDate: dateMs(2026, 5, 1)}, 1000)
	if err != nil {
		t.Fatalf("创建目标失败：%v", err)
	}
	n1, err := lib.SaveSyllabusNode(ctx, learning.NodeInput{GoalID: goal.ID, Title: "已掌握", Weight: 60}, 1100)
	if err != nil {
		t.Fatalf("创建节点一失败：%v", err)
	}
	n2, err := lib.SaveSyllabusNode(ctx, learning.NodeInput{GoalID: goal.ID, Title: "未覆盖", Weight: 40}, 1200)
	if err != nil {
		t.Fatalf("创建节点二失败：%v", err)
	}
	if err := lib.SetLearningCoverage(ctx, n1.ID, learning.RefNote, "note-1", learning.StateMastered, 1300); err != nil {
		t.Fatalf("设置覆盖失败：%v", err)
	}
	report, err := lib.LearningReadiness(ctx, goal.ID)
	if err != nil {
		t.Fatalf("读取就绪度失败：%v", err)
	}
	if report.Score != 60 || report.RequiredCount != 2 || report.CoveredCount != 1 || report.MasteredCount != 1 || len(report.WeakNodes) != 1 || report.WeakNodes[0].NodeID != n2.ID || report.Disclaimer == "" {
		t.Fatalf("就绪度报告不符：%+v", report)
	}
	if _, err := lib.LearningReadiness(ctx, "missing"); err == nil {
		t.Fatal("不存在目标应报错")
	}
}

func TestStudyPlanProgressAPI(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	goal, err := lib.CreateLearningGoal(ctx, learning.GoalInput{ExamName: "会计", ExamDate: dateMs(2026, 6, 1)}, 1000)
	if err != nil {
		t.Fatalf("创建目标失败：%v", err)
	}
	if _, err := lib.SaveSyllabusNode(ctx, learning.NodeInput{GoalID: goal.ID, Title: "第一章"}, 1100); err != nil {
		t.Fatalf("创建节点失败：%v", err)
	}
	plan, err := lib.GenerateStudyPlan(ctx, goal.ID, dateMs(2026, 5, 1), 1, 1, 1, 2000)
	if err != nil {
		t.Fatalf("生成计划失败：%v", err)
	}
	if _, err := lib.SetStudyTaskStatus(ctx, plan.Tasks[0].ID, learning.TaskDone, 3000); err != nil {
		t.Fatalf("更新任务状态失败：%v", err)
	}
	progress, err := lib.StudyPlanProgress(ctx, plan.ID)
	if err != nil {
		t.Fatalf("读取计划进度失败：%v", err)
	}
	if progress.TotalTasks != len(plan.Tasks) || progress.Done != 1 || progress.TotalDays == 0 || progress.TotalDays != progress.TotalDays {
		t.Fatalf("计划进度不符：%+v", progress)
	}
	if _, err := lib.StudyPlanProgress(ctx, "missing"); err == nil {
		t.Fatal("不存在计划应报错")
	}
}
