package library

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/learning"
)

// StudyPlanProgress 汇总学习计划的任务完成情况。
func (l *Library) StudyPlanProgress(ctx context.Context, planID string) (learning.PlanProgress, error) {
	plan, err := learning.GetPlan(ctx, l.db, strings.TrimSpace(planID))
	if err != nil {
		return learning.PlanProgress{}, err
	}
	if plan == nil {
		return learning.PlanProgress{}, errors.New("学习计划不存在")
	}
	return learning.SummarizePlan(*plan), nil
}
