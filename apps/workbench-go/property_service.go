package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// NotePropertyBackup 采集属性定义与取值（备份用）。
func (s *PreviewService) NotePropertyBackup(ctx context.Context, generation int) (*library.PropertyBackup, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.NotePropertyBackup(ctx)
}

// RestorePropertyBackup 恢复属性定义与取值（backup_restore_properties）。
func (s *PreviewService) RestorePropertyBackup(ctx context.Context, generation int, snapshot json.RawMessage) (library.PropertyRestoreCounts, error) {
	var counts library.PropertyRestoreCounts
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return counts, errors.New("请重新打开资料库")
	}
	return s.current.RestorePropertyBackup(ctx, snapshot)
}

// 笔记属性（P2-1）的服务层：只做生成 id、守卫库状态与参数；规则在 internal/library。

func (s *PreviewService) checkPropertyGeneration(generation int) error {
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return nil
}

// ListNoteProperties 列出全部字段定义。
func (s *PreviewService) ListNoteProperties(ctx context.Context, generation int) ([]library.NoteProperty, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return nil, err
	}
	return s.current.ListNoteProperties(ctx)
}

// CreateNoteProperty 新建字段；id 由调用方给（前端生成），服务端不偷偷改。
func (s *PreviewService) CreateNoteProperty(ctx context.Context, generation int, id, name, kind, optionsJSON, formulaJSON string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return err
	}
	return s.current.CreateNoteProperty(ctx, id, name, kind, optionsJSON, formulaJSON, time.Now().UnixMilli())
}

// UpdateNoteProperty 改名/选项/顺序/表达式；**没有 kind 参数**，类型不可改。
func (s *PreviewService) UpdateNoteProperty(ctx context.Context, generation int, id, name, optionsJSON, formulaJSON string, sortOrder int) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return err
	}
	return s.current.UpdateNoteProperty(ctx, id, name, optionsJSON, formulaJSON, sortOrder, time.Now().UnixMilli())
}

// DeleteNoteProperty 删除字段（删除前须在界面确认）。
func (s *PreviewService) DeleteNoteProperty(ctx context.Context, generation int, id string) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return err
	}
	return s.current.DeleteNoteProperty(ctx, id)
}

// SetNotePropertyValue 设置取值；空值删除行。
func (s *PreviewService) SetNotePropertyValue(ctx context.Context, generation int, noteID, propertyID string, value json.RawMessage) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return false, err
	}
	return s.current.SetNotePropertyValue(ctx, noteID, propertyID, value, time.Now().UnixMilli())
}

// ListNotePropertyValues 读一条笔记的全部取值。
func (s *PreviewService) ListNotePropertyValues(ctx context.Context, generation int, noteID string) ([]library.NotePropertyValue, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.checkPropertyGeneration(generation); err != nil {
		return nil, err
	}
	return s.current.ListNotePropertyValues(ctx, noteID)
}
