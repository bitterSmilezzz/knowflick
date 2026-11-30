package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// 笔记别名（P2-3）服务层：只做守卫；规则在 internal/library/note_aliases.go。

func (s *PreviewService) NoteAliases(ctx context.Context, generation int, noteID string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.NoteAliases(ctx, noteID)
}

func (s *PreviewService) AddNoteAlias(ctx context.Context, generation int, noteID, alias string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.AddNoteAlias(ctx, noteID, alias, time.Now().UnixMilli())
}

func (s *PreviewService) RemoveNoteAlias(ctx context.Context, generation int, noteID, alias string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.RemoveNoteAlias(ctx, noteID, alias)
}

// MatchNoteAliases 返回「按别名命中」的标注，供搜索界面说明命中来源。
func (s *PreviewService) MatchNoteAliases(ctx context.Context, generation int, query string) ([]library.AliasHit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.MatchNoteAliases(ctx, query)
}
