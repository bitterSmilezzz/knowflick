package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// 对象类型（P2-5）服务层：只做守卫；规则在 internal/library/note_types.go。

func (s *PreviewService) ListNoteTypes(ctx context.Context, generation int) ([]library.NoteType, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListNoteTypes(ctx)
}

func (s *PreviewService) CreateNoteType(ctx context.Context, generation int, item library.NoteType) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CreateNoteType(ctx, item, time.Now().UnixMilli())
}

// DeleteNoteType 删类型；字段与取值都不删（类型不拥有字段）。
func (s *PreviewService) DeleteNoteType(ctx context.Context, generation int, id string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.DeleteNoteType(ctx, id)
}

// ApplyNoteType 应用或移除类型；返回本次补齐的字段数（移除时返回删除的成员关系数）。
func (s *PreviewService) ApplyNoteType(ctx context.Context, generation int, noteID, typeID string, apply bool) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.ApplyNoteType(ctx, noteID, typeID, apply, time.Now().UnixMilli())
}
