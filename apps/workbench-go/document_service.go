package main

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/materials"
	"knowflick.local/workbench-go/internal/media"
)

// maxDocumentB64Chars 是 32 MiB 原始字节的 base64 长度上限（含 padding 余量）。
// 先于解码拒绝，避免为了判大小先分配几十 MB；解码后再按真字节复核一次。
const maxDocumentB64Chars = int64(media.MaxDocument)/3*4 + 8

// maxDocumentSegmentsChars 是分段 JSON 的上限：分段正文总量远小于原件本身，
// 超过这个量说明前端算错了，宁可拒绝也不把库撑爆。
const maxDocumentSegmentsChars = 8 * media.MaxDocument

// ImportDocument 导入桌面端解析过的 PDF / DOCX / PPTX：正文由前端提取，
// Go 只保存原始字节，返回规范化的素材行（含 mediaPath / fileSha256）。
func (s *PreviewService) ImportDocument(ctx context.Context, generation int, fileName, title, text, segments, dataB64 string) (materials.Material, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return materials.Material{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return materials.Material{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	if int64(len(dataB64)) > maxDocumentB64Chars {
		return materials.Material{}, errors.New("文档超过 32 MiB 上限")
	}
	data, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return materials.Material{}, errors.New("文档数据无效，无法解码")
	}
	if len(strings.TrimSpace(segments)) > maxDocumentSegmentsChars {
		return materials.Material{}, errors.New("文档分段数据过大，已中止导入")
	}
	return s.current.ImportDocumentWithSegments(ctx, filepath.Dir(s.path), fileName, title, text, segments, data, time.Now().UnixMilli())
}

// SaveSnapshot 保存一条网页快照（P1-2）。快照是用户数据，不是可重建缓存。
func (s *PreviewService) SaveSnapshot(ctx context.Context, generation int, materialID, html, text string) (library.SnapshotInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.SnapshotInfo{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.SnapshotInfo{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveSnapshot(ctx, filepath.Dir(s.path), materialID, 0, html, text)
}

// ReadSnapshot 读回快照正文；capturedAt 为 0 时取最新一条。
func (s *PreviewService) ReadSnapshot(ctx context.Context, generation int, materialID string, capturedAt int64) (library.Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.Snapshot{}, errors.New("请重新打开资料库")
	}
	return s.current.ReadSnapshot(ctx, filepath.Dir(s.path), materialID, capturedAt)
}

// DeleteSnapshot 删除一条快照并释放磁盘字节。
func (s *PreviewService) DeleteSnapshot(ctx context.Context, generation int, materialID string, capturedAt int64) (library.SnapshotDeleteResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.SnapshotDeleteResult{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.SnapshotDeleteResult{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.DeleteSnapshot(ctx, filepath.Dir(s.path), materialID, capturedAt)
}

// ListSnapshots 列出快照占用，供设置 → 存储按来源查看与删除。
func (s *PreviewService) ListSnapshots(ctx context.Context, generation int) (library.SnapshotUsage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.SnapshotUsage{}, errors.New("请重新打开资料库")
	}
	return s.current.ListSnapshots(ctx, filepath.Dir(s.path))
}

// ListAttachmentIndexTargets 列出可重建索引的文档原件（P1-3.4）。
//
// 只读：界面据此告诉用户「共 N 份，其中 M 份需要重建」，不能因为看清单就写库。
func (s *PreviewService) ListAttachmentIndexTargets(ctx context.Context, generation int) ([]library.AttachmentIndexTarget, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListAttachmentIndexTargets(ctx)
}

// ReplaceAttachmentSegments 按素材重写一份文档的附件索引（重建入口）。
//
// 解析在前端：Go 不认 PDF/DOCX/PPTX 的版式，只把前端算出的分段与当前修订号写进库。
func (s *PreviewService) ReplaceAttachmentSegments(ctx context.Context, generation int, materialID, segments string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	if len(strings.TrimSpace(segments)) > maxDocumentSegmentsChars {
		return 0, errors.New("文档分段数据过大，已中止索引")
	}
	return s.current.ReplaceAttachmentSegments(ctx, materialID, segments, time.Now().UnixMilli())
}

// SearchAttachmentTexts 检索附件索引（P1-3）：命中带附件相对路径与页 / 幻灯片序号。
//
// 只读检索，与素材检索同一条融合口径；返回条数与片段长度由库层封顶。
// 识别模块关闭时改走 SearchAttachmentTextsWithoutOCR：规格要求「关掉后检索回退全文，不报错」，
// 所以这里判定开关而不是让前端各自决定要不要传参。
func (s *PreviewService) SearchAttachmentTexts(ctx context.Context, generation int, query string, limit int) ([]library.AttachmentHit, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	enabled, err := ocrEnabledIn(filepath.Dir(s.path))
	if err != nil || !enabled {
		return s.current.SearchAttachmentTextsWithoutOCR(ctx, query, limit)
	}
	return s.current.SearchAttachmentTexts(ctx, query, limit)
}
