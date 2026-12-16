package library

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/learning"
)

func (l *Library) ListLearningGoals(ctx context.Context, includeArchived bool) ([]learning.Goal, error) {
	return learning.ListGoals(ctx, l.db, includeArchived)
}

func (l *Library) CreateLearningGoal(ctx context.Context, in learning.GoalInput, now int64) (learning.Goal, error) {
	if !l.writable {
		return learning.Goal{}, ErrReadOnly
	}
	goal, err := learning.CreateGoal(ctx, l.db, in, now)
	if err != nil {
		return goal, err
	}
	if _, syncErr := l.TouchSyncState(ctx, SyncKindLearningGoal, goal.ID, now); syncErr != nil {
		return goal, syncErr
	}
	return goal, nil
}

func (l *Library) ArchiveLearningGoal(ctx context.Context, id string, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	archived, err := learning.ArchiveGoal(ctx, l.db, strings.TrimSpace(id), now)
	if err != nil || !archived {
		return archived, err
	}
	if _, syncErr := l.TouchSyncState(ctx, SyncKindLearningGoal, strings.TrimSpace(id), now); syncErr != nil {
		return archived, syncErr
	}
	return archived, nil
}

func (l *Library) ListSyllabusNodes(ctx context.Context, goalID string) ([]learning.Node, error) {
	return learning.ListNodes(ctx, l.db, strings.TrimSpace(goalID))
}

func (l *Library) SaveSyllabusNode(ctx context.Context, in learning.NodeInput, now int64) (learning.Node, error) {
	if !l.writable {
		return learning.Node{}, ErrReadOnly
	}
	return learning.SaveNode(ctx, l.db, in, now)
}

func (l *Library) SetLearningCoverage(ctx context.Context, nodeID, refKind, refID, state string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	return learning.SetCoverage(ctx, l.db, nodeID, refKind, refID, state, now)
}

func (l *Library) LearningCoverage(ctx context.Context, nodeID string) ([]learning.Coverage, error) {
	return learning.ListCoverage(ctx, l.db, nodeID)
}

func (l *Library) LearningGoalCoverage(ctx context.Context, goalID string) (map[string]map[string]int, error) {
	return learning.GoalCoverage(ctx, l.db, goalID)
}

// LearningReadiness 根据大纲节点与覆盖状态估算就绪度（只读估计值，不构成通过保证）。
func (l *Library) LearningReadiness(ctx context.Context, goalID string) (learning.ReadinessReport, error) {
	goalID = strings.TrimSpace(goalID)
	goal, err := learning.GetGoal(ctx, l.db, goalID)
	if err != nil {
		return learning.ReadinessReport{}, err
	}
	if goal == nil {
		return learning.ReadinessReport{}, errors.New("学习目标不存在")
	}
	nodes, err := learning.ListNodes(ctx, l.db, goalID)
	if err != nil {
		return learning.ReadinessReport{}, err
	}
	coverage, err := learning.GoalCoverage(ctx, l.db, goalID)
	if err != nil {
		return learning.ReadinessReport{}, err
	}
	return learning.EstimateReadiness(nodes, coverage), nil
}

// GenerateStudyPlan 为学习目标按当前节点与考试日期生成并保存一份倒排计划。
func (l *Library) GenerateStudyPlan(ctx context.Context, goalID string, from int64, learnPerDay, practicePerDay, reviewPerDay int, now int64) (learning.Plan, error) {
	if !l.writable {
		return learning.Plan{}, ErrReadOnly
	}
	goalID = strings.TrimSpace(goalID)
	if goalID == "" {
		return learning.Plan{}, errors.New("需要学习目标")
	}
	goal, err := learning.GetGoal(ctx, l.db, goalID)
	if err != nil {
		return learning.Plan{}, err
	}
	if goal == nil {
		return learning.Plan{}, errors.New("学习目标不存在")
	}
	nodes, err := learning.ListNodes(ctx, l.db, goalID)
	if err != nil {
		return learning.Plan{}, err
	}
	draft, err := learning.BuildPlan(learning.PlanInput{
		ExamDate: goal.ExamDate, From: from, Nodes: nodes,
		LearnPerDay: learnPerDay, PracticePerDay: practicePerDay, ReviewPerDay: reviewPerDay,
	})
	if err != nil {
		return learning.Plan{}, err
	}
	return learning.SavePlan(ctx, l.db, goalID, draft, now)
}

func (l *Library) GetStudyPlan(ctx context.Context, planID string) (*learning.Plan, error) {
	return learning.GetPlan(ctx, l.db, strings.TrimSpace(planID))
}

func (l *Library) ListStudyPlans(ctx context.Context, goalID string) ([]learning.Plan, error) {
	return learning.ListPlansForGoal(ctx, l.db, strings.TrimSpace(goalID))
}

func (l *Library) SetStudyTaskStatus(ctx context.Context, taskID, status string, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	return learning.SetTaskStatus(ctx, l.db, strings.TrimSpace(taskID), status, now)
}

func (l *Library) RecordStudyAdjustment(ctx context.Context, planID, reason, detailJSON string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	return learning.RecordAdjustment(ctx, l.db, strings.TrimSpace(planID), reason, detailJSON, now)
}

func (l *Library) ListStudyAdjustments(ctx context.Context, planID string) ([]learning.Adjustment, error) {
	return learning.ListAdjustments(ctx, l.db, strings.TrimSpace(planID))
}
