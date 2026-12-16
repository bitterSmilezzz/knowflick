package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/feeds"
)

func (s *PreviewService) ListFeedSources(ctx context.Context, generation int, includeDisabled bool) ([]feeds.Source, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListFeedSources(ctx, includeDisabled)
}

func (s *PreviewService) SaveFeedSource(ctx context.Context, generation int, input feeds.SourceInput) (feeds.Source, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return feeds.Source{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return feeds.Source{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveFeedSource(ctx, input, time.Now().UnixMilli())
}

func (s *PreviewService) ListFeedItems(ctx context.Context, generation int, filter feeds.ItemFilter) ([]feeds.Item, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListFeedItems(ctx, filter)
}

func (s *PreviewService) SetFeedItemState(ctx context.Context, generation int, itemID, state string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetFeedItemState(ctx, itemID, state, time.Now().UnixMilli())
}

func (s *PreviewService) FeedItemCounts(ctx context.Context, generation int, sourceID string) (map[string]int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.FeedItemCounts(ctx, sourceID)
}
