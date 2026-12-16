package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/learning"
)

func (s *PreviewService) ListLearningGoals(ctx context.Context, generation int, includeArchived bool) ([]learning.Goal, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListLearningGoals(ctx, includeArchived)
}

func (s *PreviewService) CreateLearningGoal(ctx context.Context, generation int, input learning.GoalInput) (learning.Goal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return learning.Goal{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return learning.Goal{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CreateLearningGoal(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) ArchiveLearningGoal(ctx context.Context, generation int, id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.ArchiveLearningGoal(ctx, id, time.Now().UnixMilli())
}

func (s *PreviewService) ListSyllabusNodes(ctx context.Context, generation int, goalID string) ([]learning.Node, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListSyllabusNodes(ctx, goalID)
}

func (s *PreviewService) SaveSyllabusNode(ctx context.Context, generation int, input learning.NodeInput) (learning.Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return learning.Node{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return learning.Node{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveSyllabusNode(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) SetLearningCoverage(ctx context.Context, generation int, nodeID, refKind, refID, state string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetLearningCoverage(ctx, nodeID, refKind, refID, state, time.Now().UnixMilli())
}

func (s *PreviewService) LearningCoverage(ctx context.Context, generation int, nodeID string) ([]learning.Coverage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.LearningCoverage(ctx, nodeID)
}

func (s *PreviewService) LearningGoalCoverage(ctx context.Context, generation int, goalID string) (map[string]map[string]int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.LearningGoalCoverage(ctx, goalID)
}

func (s *PreviewService) GenerateStudyPlan(ctx context.Context, generation int, goalID string, fromMs int64, learnPerDay, practicePerDay, reviewPerDay int) (learning.Plan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return learning.Plan{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return learning.Plan{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	if fromMs <= 0 {
		fromMs = time.Now().UnixMilli()
	}
	return s.current.GenerateStudyPlan(ctx, goalID, fromMs, learnPerDay, practicePerDay, reviewPerDay, time.Now().UnixMilli())
}

func (s *PreviewService) GetStudyPlan(ctx context.Context, generation int, planID string) (*learning.Plan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.GetStudyPlan(ctx, planID)
}

func (s *PreviewService) ListStudyPlans(ctx context.Context, generation int, goalID string) ([]learning.Plan, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListStudyPlans(ctx, goalID)
}

func (s *PreviewService) SetStudyTaskStatus(ctx context.Context, generation int, taskID, status string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetStudyTaskStatus(ctx, taskID, status, time.Now().UnixMilli())
}

func (s *PreviewService) RecordStudyAdjustment(ctx context.Context, generation int, planID, reason, detailJSON string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.RecordStudyAdjustment(ctx, planID, reason, detailJSON, time.Now().UnixMilli())
}

func (s *PreviewService) ListStudyAdjustments(ctx context.Context, generation int, planID string) ([]learning.Adjustment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListStudyAdjustments(ctx, planID)
}

func (s *PreviewService) LearningReadiness(ctx context.Context, generation int, goalID string) (learning.ReadinessReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return learning.ReadinessReport{}, errors.New("请重新打开资料库")
	}
	return s.current.LearningReadiness(ctx, goalID)
}

func (s *PreviewService) StudyPlanProgress(ctx context.Context, generation int, planID string) (learning.PlanProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return learning.PlanProgress{}, errors.New("请重新打开资料库")
	}
	return s.current.StudyPlanProgress(ctx, planID)
}
