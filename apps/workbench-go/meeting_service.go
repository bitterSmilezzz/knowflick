package main

import (
	"context"
	"errors"
)

func (s *PreviewService) TriggerMeetingTranscribe(ctx context.Context, generation int, noteID, audioPath, sourceRef, model string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueMeetingTranscribe(ctx, noteID, audioPath, sourceRef, model)
}

func (s *PreviewService) TriggerMeetingMinutes(ctx context.Context, generation int, noteID, noteTitle, templateID, model, sourceRef string, transcriptRev int64) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueMeetingMinutes(ctx, noteID, noteTitle, templateID, model, sourceRef, transcriptRev)
}
