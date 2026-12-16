package main

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/learning"
)

// TriggerTutorAnswer 入队一次 AI 导师回答生成任务。
func (s *PreviewService) TriggerTutorAnswer(ctx context.Context, generation int, input learning.TutorInput, model string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueTutorAnswer(ctx, input, model)
}
