package main

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/library"
)

// 局部图谱（P2-6）服务层：只做守卫；查询在 internal/library/local_graph.go。

// GraphNeighbors 只查当前笔记的一跳邻居——不遍历全库（B09 硬约束）。
func (s *PreviewService) GraphNeighbors(ctx context.Context, generation int, noteID string, limit int) (library.GraphNeighbors, error) {
	var result library.GraphNeighbors
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return result, errors.New("请重新打开资料库")
	}
	return s.current.GraphNeighbors(ctx, noteID, limit, library.GraphFilter{})
}
