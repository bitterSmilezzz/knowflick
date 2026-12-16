package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// CaptureFragment 捕获一条碎片：新建笔记 + 碎片元数据 + 入队抓取任务（同事务）。
// 相同规范化 URL 已存在时不新建，合并保存意图并返回已有笔记。
func (s *PreviewService) CaptureFragment(ctx context.Context, generation int, input library.CaptureFragmentInput) (library.CaptureFragmentResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.CaptureFragmentResult{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.CaptureFragmentResult{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	queue, err := s.current.NewQueue(ctx)
	if err != nil {
		return library.CaptureFragmentResult{}, err
	}
	return s.current.CaptureFragment(ctx, queue, input, time.Now().UnixMilli())
}
