package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/library"
)

// TriggerAuthorityCandidates 入队一次权威内容候选发现任务。
func (s *PreviewService) TriggerAuthorityCandidates(ctx context.Context, generation int, input learning.CandidateSearchInput, model string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueAuthorityCandidates(ctx, input, model)
}

func (s *PreviewService) ListAuthorityCandidates(ctx context.Context, generation int, filter learning.CandidateFilter) ([]learning.StoredCandidate, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListAuthorityCandidates(ctx, filter)
}

func (s *PreviewService) ConfirmAuthorityCandidate(ctx context.Context, generation int, id string) (library.CaptureFragmentResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.CaptureFragmentResult{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.CaptureFragmentResult{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.ConfirmAuthorityCandidate(ctx, id, time.Now().UnixMilli())
}

func (s *PreviewService) DismissAuthorityCandidate(ctx context.Context, generation int, id string) (learning.StoredCandidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return learning.StoredCandidate{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return learning.StoredCandidate{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.DismissAuthorityCandidate(ctx, id, time.Now().UnixMilli())
}
