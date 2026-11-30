package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// 保存的视图（P2-2）服务层：只做守卫；求值与规则在 internal/library/note_views.go。

func (s *PreviewService) ListNoteViews(ctx context.Context, generation int) ([]library.NoteView, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListNoteViews(ctx)
}

func (s *PreviewService) CreateNoteView(ctx context.Context, generation int, view library.NoteView) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CreateNoteView(ctx, view, time.Now().UnixMilli())
}

func (s *PreviewService) UpdateNoteView(ctx context.Context, generation int, view library.NoteView) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.UpdateNoteView(ctx, view, time.Now().UnixMilli())
}

// RenameNoteView 只改名字：视图类型与筛选不动（改名不该意外改变显示方式）。
func (s *PreviewService) RenameNoteView(ctx context.Context, generation int, id, name string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	views, err := s.current.ListNoteViews(ctx)
	if err != nil {
		return err
	}
	for _, item := range views {
		if item.ID == id {
			updated := item
			updated.Name = name
			return s.current.UpdateNoteView(ctx, updated, time.Now().UnixMilli())
		}
	}
	return errors.New("找不到要改名的视图，请刷新后重试")
}

func (s *PreviewService) DeleteNoteView(ctx context.Context, generation int, id string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.DeleteNoteView(ctx, id)
}

func (s *PreviewService) QueryNoteView(ctx context.Context, generation int, id string) (library.ViewResult, error) {
	var result library.ViewResult
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return result, errors.New("请重新打开资料库")
	}
	return s.current.QueryNoteView(ctx, id)
}

// FilterNotes 临时筛选：不依赖已有视图，复用同一套求值与排序。
func (s *PreviewService) FilterNotes(ctx context.Context, generation int, filterJSON, sortJSON string) (library.ViewResult, error) {
	var result library.ViewResult
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return result, errors.New("请重新打开资料库")
	}
	return s.current.FilterNotes(ctx, filterJSON, sortJSON)
}
