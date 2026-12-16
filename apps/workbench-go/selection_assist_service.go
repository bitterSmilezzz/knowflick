package main

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/meeting"
)

// TriggerSelectionAssist 入队一次选区 AI（解释/补充/总结/分析）任务。
func (s *PreviewService) TriggerSelectionAssist(ctx context.Context, generation int, input meeting.SelectionInput) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueSelectionAssist(ctx, input)
}
