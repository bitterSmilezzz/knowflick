package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// PromoteFeedItem 把信息流条目收藏并提升为碎片笔记。
func (s *PreviewService) PromoteFeedItem(ctx context.Context, generation int, itemID string) (library.CaptureFragmentResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.CaptureFragmentResult{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.CaptureFragmentResult{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.PromoteFeedItem(ctx, itemID, time.Now().UnixMilli())
}
