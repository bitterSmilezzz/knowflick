package main

import (
	"context"
	"errors"
)

// TriggerFeedDigest 手动触发一次信息流摘要生成任务（每日/每周）。
func (s *PreviewService) TriggerFeedDigest(ctx context.Context, generation int, period string, sourceIDs []string, model string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueFeedDigest(ctx, period, sourceIDs, model)
}
