package main

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/library"
)

// RestoreNoteSnapshot 恢复一篇笔记（backup_restore_note）。
func (s *PreviewService) RestoreNoteSnapshot(ctx context.Context, generation int, note library.Note, revision int64, protected bool, fingerprint *string) (library.RestoreOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.RestoreOutcome{}, errors.New("请重新打开资料库")
	}
	var binding *string
	if protected {
		binding = fingerprint
	}
	return s.current.RestoreNoteWithHistory(ctx, note, revision, binding, nil)
}

// RestoreNoteSnapshotWithHistory 恢复笔记及其历史（backup_restore_note_history）。
func (s *PreviewService) RestoreNoteSnapshotWithHistory(ctx context.Context, generation int, note library.Note, revision int64, protected bool, fingerprint *string, history []library.BackupNoteRevisionDTO) (library.RestoreOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.RestoreOutcome{}, errors.New("请重新打开资料库")
	}
	var binding *string
	if protected {
		binding = fingerprint
	}
	items := make([]library.BackupNoteRevisionDTO, 0, len(history))
	items = append(items, history...)
	return s.current.RestoreNoteWithHistoryDTO(ctx, note, revision, binding, items)
}

// ImportAndroidNotes 导入安卓「导出给桌面」产出的两份 JSON（P3-5.3 之前的回传路径）。
//
// 为什么要服务层这一层：库层有 ImportAndroidNotes，但**界面到不了**——
// 功能只有实现、没有入口，等于不存在（本仓反复踩过这一层）。
// 与 note_restore_upsert 同一口径：走专用恢复写入而不是普通编辑，
// 保留修订号与时间；逐条处置，回执给五类计数。
func (s *PreviewService) ImportAndroidNotes(ctx context.Context, generation int, notesJSON, revisionsJSON string) (library.AndroidImportReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.AndroidImportReport{}, errors.New("请重新打开资料库")
	}
	if notesJSON == "" {
		return library.AndroidImportReport{}, errors.New("没有可导入的内容：请先选择安卓导出的 notes.json")
	}
	return s.current.ImportAndroidNotes(ctx, []byte(notesJSON), []byte(revisionsJSON))
}
