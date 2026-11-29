package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/library"
)

// OCR 服务层：只做守卫与路径换算；识别在 internal/ocr（外部进程），
// 状态与纠错在 internal/library（库层）。

// EnqueueOCR 让一页附件进入识别队列。
func (s *PreviewService) EnqueueOCR(ctx context.Context, generation int, ownerKind, ownerID, relativePath string, page int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueOCR(ctx, ownerKind, ownerID, relativePath, page, time.Now().UnixMilli())
}

// RunOCR 跑一批排队中的识别；引擎不可用时如实记为失败，不假装成功。
func (s *PreviewService) RunOCR(ctx context.Context, generation int, repoRoot string) (library.OCRRunCounts, error) {
	var counts library.OCRRunCounts
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return counts, errors.New("请重新打开资料库")
	}
	// repoRoot 为空时识别会因缺引擎而如实失败（failed + 中文原因），不会静默跳过。
	return s.current.RunOCR(ctx, filepath.Dir(s.path), strings.TrimSpace(repoRoot), time.Now().UnixMilli())
}

// OCRStatus 查一条内容下各附件页的识别状态。
func (s *PreviewService) OCRStatus(ctx context.Context, generation int, ownerKind, ownerID string) ([]library.OCRStatusRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.OCRStatus(ctx, ownerKind, ownerID)
}

// OCRCorrections 采集所有人工纠错行（备份用；不含附件字节）。
func (s *PreviewService) OCRCorrections(ctx context.Context, generation int) ([]library.OCRCorrection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.OCRCorrections(ctx)
}

// RestoreOCRCorrections 恢复人工纠错，并在同一事务里重建该页全文索引。
func (s *PreviewService) RestoreOCRCorrections(ctx context.Context, generation int, snapshot json.RawMessage) (library.OCRCorrectionCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.OCRCorrectionCounts{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.OCRCorrectionCounts{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.RestoreOCRCorrections(ctx, snapshot)
}

// SaveOCRCorrection 保存人工纠错，并在同一事务里重建该页的全文索引。
func (s *PreviewService) SaveOCRCorrection(ctx context.Context, generation int, ownerKind, ownerID, relativePath string, page int, corrected string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveOCRCorrection(ctx, ownerKind, ownerID, relativePath, page, corrected, time.Now().UnixMilli())
}
