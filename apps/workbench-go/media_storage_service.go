package main

import (
	"context"
	"errors"
	"time"

	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/library"
)

// MediaStorageUsage 返回媒体容量/配额面板数据（原件与派生分开统计，给出可清理字节）。
func (s *PreviewService) MediaStorageUsage(ctx context.Context, generation int, limitBytes int64) (library.MediaUsageReport, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.MediaUsageReport{}, errors.New("请重新打开资料库")
	}
	return s.current.MediaStorageUsage(ctx, limitBytes)
}

// GenerateImageThumbnail 为指定图片 blob 生成 JPEG 缩略图（派生 blob）。
func (s *PreviewService) GenerateImageThumbnail(ctx context.Context, generation int, sourceSHA string, maxSide int) (blobstore.Blob, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return blobstore.Blob{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return blobstore.Blob{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.GenerateThumbnail(ctx, sourceSHA, maxSide, timeNowMillis())
}

// CleanupDerivedMedia 清理未引用的派生媒体（缩略图等），不触碰原件。
func (s *PreviewService) CleanupDerivedMedia(ctx context.Context, generation int) (library.MediaCleanupResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.MediaCleanupResult{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.MediaCleanupResult{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CleanupDerivedMedia(ctx, timeNowMillis())
}

func timeNowMillis() int64 { return time.Now().UnixMilli() }
