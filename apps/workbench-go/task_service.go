package main

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/library"
)

// TaskQueueSummary 返回任务队列诊断视图（各状态计数 + 死信失败列表）。
func (s *PreviewService) TaskQueueSummary(ctx context.Context, generation int) (library.TaskQueueSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.TaskQueueSummary{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.TaskQueueSummary{}, errors.New("当前是只读模式，任务队列诊断需要可写资料库")
	}
	return s.current.TaskQueueSummary(ctx, 50)
}

// RetryTask 重新排队一条失败到上限的任务（诊断面板的重试入口）。
func (s *PreviewService) RetryTask(ctx context.Context, generation int, id string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，不能重试任务")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("缺少任务标识")
	}
	return s.current.RetryTask(ctx, id)
}
