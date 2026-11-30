package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// 嵌套标签（P2-4）服务层：只做守卫；规则在 internal/library/tags.go。

func (s *PreviewService) ListTags(ctx context.Context, generation int) ([]library.Tag, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListTags(ctx)
}

func (s *PreviewService) CreateTag(ctx context.Context, generation int, path string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CreateTag(ctx, path, time.Now().UnixMilli())
}

func (s *PreviewService) RenameTag(ctx context.Context, generation int, id, path string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.RenameTag(ctx, id, path, time.Now().UnixMilli())
}

func (s *PreviewService) DeleteTag(ctx context.Context, generation int, id string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	if !s.writable {
		return errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.DeleteTag(ctx, id, time.Now().UnixMilli())
}

func (s *PreviewService) SetNoteTags(ctx context.Context, generation int, noteID string, paths []string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SetNoteTags(ctx, noteID, paths, time.Now().UnixMilli())
}

func (s *PreviewService) NoteTags(ctx context.Context, generation int, noteID string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.NativeNoteTags(ctx, noteID)
}

// MigrateLegacyTags 把旧 notes.tags_json 迁到标签表（无损、幂等）。
func (s *PreviewService) MigrateLegacyTags(ctx context.Context, generation int) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.MigrateLegacyTags(ctx, time.Now().UnixMilli())
}
