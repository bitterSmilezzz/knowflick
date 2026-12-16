package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/learning"
)

func TestLibrarySchemaIncludesLearning(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	goal, err := learning.CreateGoal(ctx, lib.db, learning.GoalInput{
		ExamName: " 中级会计 ", ExamDate: 1800000000000, Target: " 一次通过 ",
		Subjects:       []string{"中级会计实务", "财务管理", "经济法", "财务管理"},
		SyllabusSource: "2026 官方大纲", SyllabusVersion: "2026",
	}, 1000)
	if err != nil {
		t.Fatalf("创建学习目标失败：%v", err)
	}
	if goal.ExamName != "中级会计" || goal.Target != "一次通过" || len(goal.Subjects) != 3 || goal.CreatedAt != 1000 {
		t.Fatalf("学习目标字段不符：%+v", goal)
	}
	if _, err := learning.CreateGoal(ctx, lib.db, learning.GoalInput{ExamName: "  "}, 1000); err == nil {
		t.Fatal("空目标名称应被拒绝")
	}
	if _, err := learning.CreateGoal(ctx, lib.db, learning.GoalInput{ExamName: "x", ExamDate: -1}, 1000); err == nil {
		t.Fatal("负考试日期应被拒绝")
	}
	got, err := learning.GetGoal(ctx, lib.db, goal.ID)
	if err != nil || got == nil || got.ExamName != "中级会计" || got.SyllabusVersion != "2026" {
		t.Fatalf("读取学习目标不符：%+v %v", got, err)
	}
	goals, err := learning.ListGoals(ctx, lib.db, false)
	if err != nil || len(goals) != 1 {
		t.Fatalf("目标列表不符：%+v %v", goals, err)
	}

	// 大纲节点：树结构、排序、来源与父级校验。
	required := true
	root1, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, Subject: "中级会计实务", Title: "第一章 总论", Weight: 20,
		SourceRef: "2026 大纲", SourceKind: learning.SourceOfficial, Required: &required,
	}, 2000)
	if err != nil {
		t.Fatalf("创建根节点失败：%v", err)
	}
	child, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, ParentID: root1.ID, Subject: "中级会计实务", Title: "第一节 会计概述",
		Weight: 50, SortOrder: 2,
	}, 2100)
	if err != nil {
		t.Fatalf("创建子节点失败：%v", err)
	}
	if child.ParentID == nil || *child.ParentID != root1.ID || !child.Required || child.SourceKind != learning.SourceModelDraft {
		t.Fatalf("子节点字段不符：%+v", child)
	}
	root2, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, Subject: "财务管理", Title: "第一章 财务管理总论", Weight: 15, SortOrder: 1,
	}, 2200)
	if err != nil {
		t.Fatalf("创建第二科根节点失败：%v", err)
	}
	if _, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, ParentID: "missing", Title: "孤儿",
	}, 2300); err == nil {
		t.Fatal("父节点不存在应被拒绝")
	}
	// 把 root1 的父级设成 child 会成环。
	root1WithParent, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		ID: root1.ID, GoalID: goal.ID, ParentID: child.ID, Subject: "中级会计实务", Title: "第一章 总论", Weight: 20,
	}, 2400)
	if err == nil || root1WithParent.ID != "" {
		t.Fatal("父子成环应被拒绝")
	}
	if _, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, Title: "x", Weight: -1,
	}, 2500); err == nil {
		t.Fatal("负权重应被拒绝")
	}
	if _, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: goal.ID, Title: "x", SourceKind: "bogus",
	}, 2500); err == nil {
		t.Fatal("无效来源类型应被拒绝")
	}
	if _, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		GoalID: "missing", Title: "x",
	}, 2500); err == nil {
		t.Fatal("学习目标不存在应被拒绝")
	}

	nodes, err := learning.ListNodes(ctx, lib.db, goal.ID)
	if err != nil || len(nodes) != 3 {
		t.Fatalf("节点列表数量不符：%d %+v %v", len(nodes), nodes, err)
	}
	if nodes[0].ID != root1.ID || nodes[1].ID != child.ID || nodes[2].ID != root2.ID {
		t.Fatalf("节点顺序不符（应按科目/序号）：%+v", nodes)
	}
	// 更新节点保留 CreatedAt。
	updated, err := learning.SaveNode(ctx, lib.db, learning.NodeInput{
		ID: child.ID, GoalID: goal.ID, ParentID: root1.ID, Subject: "中级会计实务",
		Title: "第一节 会计概述（更新）", Weight: 60, SortOrder: 2,
	}, 3000)
	if err != nil || updated.Title != "第一节 会计概述（更新）" || updated.Weight != 60 || updated.CreatedAt != 2100 || updated.UpdatedAt != 3000 {
		t.Fatalf("更新节点不符：%+v %v", updated, err)
	}

	// 覆盖映射：upsert 状态、列表与目标汇总。
	if err := learning.SetCoverage(ctx, lib.db, child.ID, learning.RefNote, "note-1", learning.StateSaved, 4000); err != nil {
		t.Fatalf("设置覆盖失败：%v", err)
	}
	if err := learning.SetCoverage(ctx, lib.db, child.ID, learning.RefNote, "note-1", learning.StateLearned, 4100); err != nil {
		t.Fatalf("更新覆盖失败：%v", err)
	}
	if err := learning.SetCoverage(ctx, lib.db, child.ID, learning.RefCard, "card-1", learning.StateMastered, 4200); err != nil {
		t.Fatalf("设置卡片覆盖失败：%v", err)
	}
	for _, bad := range []struct{ node, refKind, refID, state string }{
		{"missing", learning.RefNote, "n", learning.StateSaved},
		{child.ID, "bogus", "n", learning.StateSaved},
		{child.ID, learning.RefNote, "  ", learning.StateSaved},
		{child.ID, learning.RefNote, "n", "bogus"},
	} {
		if err := learning.SetCoverage(ctx, lib.db, bad.node, bad.refKind, bad.refID, bad.state, 4300); err == nil {
			t.Fatalf("非法覆盖输入应被拒绝：%+v", bad)
		}
	}
	coverage, err := learning.ListCoverage(ctx, lib.db, child.ID)
	if err != nil || len(coverage) != 2 {
		t.Fatalf("覆盖列表不符：%+v %v", coverage, err)
	}
	if coverage[0].RefKind != learning.RefCard || coverage[0].State != learning.StateMastered || coverage[0].UpdatedAt != 4200 {
		t.Fatalf("覆盖记录不符：%+v", coverage[0])
	}
	overview, err := learning.GoalCoverage(ctx, lib.db, goal.ID)
	if err != nil || overview[child.ID][learning.StateLearned] != 1 || overview[child.ID][learning.StateMastered] != 1 {
		t.Fatalf("覆盖汇总不符：%+v %v", overview, err)
	}

	if changed, err := learning.ArchiveGoal(ctx, lib.db, goal.ID, 5000); err != nil || !changed {
		t.Fatalf("归档目标失败：%v %v", changed, err)
	}
	if again, err := learning.ArchiveGoal(ctx, lib.db, goal.ID, 5100); err != nil || again {
		t.Fatalf("重复归档应为 no-op：%v %v", again, err)
	}
	active, err := learning.ListGoals(ctx, lib.db, false)
	if err != nil || len(active) != 0 {
		t.Fatalf("归档后默认列表应为空：%+v %v", active, err)
	}
	all, err := learning.ListGoals(ctx, lib.db, true)
	if err != nil || len(all) != 1 || all[0].ArchivedAt == nil {
		t.Fatalf("含归档列表不符：%+v %v", all, err)
	}

	// 删除目标级联清理节点与覆盖。
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM learning_goals WHERE id = ?", goal.ID); err != nil {
		t.Fatalf("删除目标失败：%v", err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT (SELECT COUNT(*) FROM syllabus_nodes) + (SELECT COUNT(*) FROM learning_coverage)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("删除目标后应级联清理：count=%d err=%v", count, err)
	}
}
