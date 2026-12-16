package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
)

func (s *PreviewService) ListFragments(ctx context.Context, generation int, filter fragments.Filter) ([]fragments.Fragment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListFragments(ctx, filter)
}

func (s *PreviewService) SetFragmentStatus(ctx context.Context, generation int, noteID, status string) (fragments.Fragment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return fragments.Fragment{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return fragments.Fragment{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetFragmentStatus(ctx, noteID, status, time.Now().UnixMilli())
}
