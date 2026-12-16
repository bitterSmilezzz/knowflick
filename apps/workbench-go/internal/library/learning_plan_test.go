package library

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/learning"
)

func dateMs(year int, month time.Month, day int) int64 {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).UnixMilli()
}

func TestBuildPlanPhasesAndCoverage(t *testing.T) {
	from := dateMs(2026, 1, 1)
	exam := dateMs(2026, 1, 11) // 10 天学习日
	if _, err := learning.BuildPlan(learning.PlanInput{ExamDate: from, From: from}); err == nil {
		t.Fatal("考试日期不晚于开始日期应被拒绝")
	}
	nodes := []learning.Node{
		{ID: "n2", Subject: "财务管理", Title: "财管第一章", SortOrder: 1, Required: true, CreatedAt: 1},
		{ID: "n1", Subject: "中级会计实务", Title: "实务第一章", SortOrder: 1, Required: true, CreatedAt: 1},
		{ID: "n3", Subject: "中级会计实务", Title: "实务第二节", SortOrder: 2, Required: false, CreatedAt: 2},
	}
	draft, err := learning.BuildPlan(learning.PlanInput{ExamDate: exam, From: from, Nodes: nodes})
	if err != nil {
		t.Fatalf("build plan: %v", err)
	}
	if len(draft.Days) != 10 || draft.StartDate != "2026-01-01" || draft.ExamDate != "2026-01-11" {
		t.Fatalf("plan days/dates: %+v", draft)
	}
	if len(draft.Phases) != 3 || draft.Phases[0].Name != learning.PhaseBasic || draft.Phases[0].StartDate != "2026-01-01" ||
		draft.Phases[1].Name != learning.PhaseReinforce || draft.Phases[2].Name != learning.PhaseSprint {
		t.Fatalf("phases: %+v", draft.Phases)
	}
	if draft.Phases[0].EndDate != "2026-01-05" || draft.Phases[1].StartDate != "2026-01-06" ||
		draft.Phases[1].EndDate != "2026-01-08" || draft.Phases[2].StartDate != "2026-01-09" || draft.Phases[2].EndDate != "2026-01-10" {
		t.Fatalf("phase boundaries: %+v", draft.Phases)
	}
	learned := map[string]bool{}
	for dayIndex, day := range draft.Days {
		if len(day.Tasks) == 0 {
			t.Fatalf("day %d has no tasks", dayIndex)
		}
		if dayIndex == 0 {
			for _, task := range day.Tasks {
				if task.Kind != learning.TaskLearn {
					t.Fatalf("day 0 should only learn: %+v", day.Tasks)
				}
			}
		} else {
			kinds := map[string]bool{}
			for _, task := range day.Tasks {
				kinds[task.Kind] = true
				if task.Title == "" {
					t.Fatalf("empty task title: %+v", task)
				}
				for _, id := range task.NodeIDs {
					learned[id] = true
				}
			}
			if !kinds[learning.TaskPractice] || !kinds[learning.TaskReview] {
				t.Fatalf("day %d missing practice/review: %+v", dayIndex, day.Tasks)
			}
		}
	}
	for _, node := range nodes {
		if !learned[node.ID] {
			t.Fatalf("node %s not covered by plan", node.ID)
		}
	}
	// 节点数超过默认 LearnPerDay*天数 时自动提高每日学习量，保证覆盖。
	many := make([]learning.Node, 7)
	for i := range many {
		many[i] = learning.Node{ID: "m" + string(rune('a'+i)), Title: "知识点" + string(rune('a'+i)), Required: true, CreatedAt: int64(i + 1)}
	}
	shortDraft, err := learning.BuildPlan(learning.PlanInput{
		From: dateMs(2026, 2, 1), ExamDate: dateMs(2026, 2, 4), Nodes: many,
	})
	if err != nil || len(shortDraft.Days) != 3 {
		t.Fatalf("short plan: %+v %v", shortDraft, err)
	}
	covered := 0
	for _, day := range shortDraft.Days {
		for _, task := range day.Tasks {
			if task.Kind == learning.TaskLearn {
				covered += len(task.NodeIDs)
			}
		}
	}
	if covered != len(many) {
		t.Fatalf("short plan covered=%d, want %d", covered, len(many))
	}
}

func TestSavePlanTasksAndAdjustments(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	goal, err := learning.CreateGoal(ctx, lib.db, learning.GoalInput{
		ExamName: "中级会计", ExamDate: dateMs(2026, 3, 11), Subjects: []string{"中级会计实务", "财务管理", "经济法"},
	}, 1000)
	if err != nil {
		t.Fatalf("创建目标失败：%v", err)
	}
	root, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, Subject: "中级会计实务", Title: "第一章 总论", Weight: 20,
	}, 1100)
	if err != nil {
		t.Fatalf("创建节点失败：%v", err)
	}
	draft, err := learning.BuildPlan(learning.PlanInput{
		From: dateMs(2026, 3, 1), ExamDate: goal.ExamDate, Nodes: []learning.Node{root},
	})
	if err != nil {
		t.Fatalf("生成计划失败：%v", err)
	}
	plan, err := learning.SavePlan(ctx, lib.db, goal.ID, draft, 2000)
	if err != nil {
		t.Fatalf("保存计划失败：%v", err)
	}
	if plan.ID == "" || plan.GoalID != goal.ID || len(plan.Tasks) == 0 {
		t.Fatalf("plan fields: %+v", plan)
	}
	got, err := learning.GetPlan(ctx, lib.db, plan.ID)
	if err != nil || got == nil || len(got.Tasks) != len(plan.Tasks) || len(got.Phases) != len(plan.Phases) {
		t.Fatalf("get plan: %+v %v", got, err)
	}
	if got.Tasks[0].Kind != learning.TaskLearn || got.Tasks[0].Status != learning.TaskPending || got.Tasks[0].NodeIDs[0] != root.ID {
		t.Fatalf("first task: %+v", got.Tasks[0])
	}
	plans, err := learning.ListPlansForGoal(ctx, lib.db, goal.ID)
	if err != nil || len(plans) != 1 || plans[0].ID != plan.ID {
		t.Fatalf("list plans: %+v %v", plans, err)
	}
	// 任务状态更新；非法状态拒绝。
	if changed, err := learning.SetTaskStatus(ctx, lib.db, got.Tasks[0].ID, learning.TaskDone, 3000); err != nil || !changed {
		t.Fatalf("set task status: %v %v", changed, err)
	}
	if _, err := learning.SetTaskStatus(ctx, lib.db, got.Tasks[0].ID, "bogus", 3100); err == nil {
		t.Fatal("invalid task status should fail")
	}
	if changed, err := learning.SetTaskStatus(ctx, lib.db, "missing", learning.TaskDone, 3100); err != nil || changed {
		t.Fatalf("missing task should return false: %v %v", changed, err)
	}
	// 调整记录只追加、不改历史任务。
	if err := learning.RecordAdjustment(ctx, lib.db, plan.ID, "本周加班，延长强化阶段", `{"delayDays":2}`, 4000); err != nil {
		t.Fatalf("record adjustment: %v", err)
	}
	if err := learning.RecordAdjustment(ctx, lib.db, plan.ID, "bad", "[]", 4100); err == nil {
		t.Fatal("non-object detail should be rejected")
	}
	if err := learning.RecordAdjustment(ctx, lib.db, "missing", "x", "{}", 4100); err == nil {
		t.Fatal("missing plan adjustment should be rejected")
	}
	adjustments, err := learning.ListAdjustments(ctx, lib.db, plan.ID)
	if err != nil || len(adjustments) != 1 || adjustments[0].Reason != "本周加班，延长强化阶段" || adjustments[0].DetailJSON != `{"delayDays":2}` {
		t.Fatalf("adjustments: %+v %v", adjustments, err)
	}
	after, _ := learning.GetPlan(ctx, lib.db, plan.ID)
	if after.Tasks[0].Status != learning.TaskDone || len(after.Tasks) != len(got.Tasks) {
		t.Fatalf("adjustment should not rewrite history: %+v", after.Tasks[0])
	}
	if _, err := learning.SavePlan(ctx, lib.db, "missing", draft, 5000); err == nil {
		t.Fatal("missing goal should reject plan")
	}

	// 删除目标级联清理计划/任务/调整记录。
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM learning_goals WHERE id = ?", goal.ID); err != nil {
		t.Fatalf("删除目标失败：%v", err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT (SELECT COUNT(*) FROM study_plans) + (SELECT COUNT(*) FROM study_plan_tasks) + (SELECT COUNT(*) FROM study_plan_adjustments)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("cascade cleanup failed: count=%d err=%v", count, err)
	}
}
