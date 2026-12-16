package library

import (
	"context"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/mediapipe"
)

type MediaKindUsage struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

type MediaUsageReport struct {
	UsedBytes        int64            `json:"usedBytes"`
	LimitBytes       int64            `json:"limitBytes"`
	RemainingBytes   int64            `json:"remainingBytes"`
	Exceeded         bool             `json:"exceeded"`
	OriginalBytes    int64            `json:"originalBytes"`
	DerivedBytes     int64            `json:"derivedBytes"`
	ReclaimableBytes int64            `json:"reclaimableBytes"`
	ReclaimableCount int              `json:"reclaimableCount"`
	Kinds            []MediaKindUsage `json:"kinds"`
}

type MediaCleanupResult struct {
	Removed      int      `json:"removed"`
	FreedBytes   int64    `json:"freedBytes"`
	RemovedKinds []string `json:"removedKinds"`
}

func isDerivedMediaKind(kind string) bool {
	return kind == "thumbnail" || kind == "derived"
}

// MediaStorageUsage 汇总媒体库容量与配额：区分原件与派生（缩略图/派生件），
// 并给出可安全清理的派生字节数（仅统计未被引用的派生 blob；原件永不自动清理）。
func (l *Library) MediaStorageUsage(ctx context.Context, limitBytes int64) (MediaUsageReport, error) {
	report := MediaUsageReport{LimitBytes: limitBytes, Kinds: []MediaKindUsage{}}
	rows, err := l.db.QueryContext(ctx, "SELECT COALESCE(kind, ''), COUNT(*), COALESCE(SUM(size_bytes), 0) FROM media_blobs GROUP BY kind ORDER BY kind ASC")
	if err != nil {
		return report, errors.New("读取媒体容量失败")
	}
	defer rows.Close()
	for rows.Next() {
		var item MediaKindUsage
		if err := rows.Scan(&item.Kind, &item.Count, &item.Bytes); err != nil {
			return report, errors.New("读取媒体容量失败")
		}
		report.UsedBytes += item.Bytes
		if isDerivedMediaKind(item.Kind) {
			report.DerivedBytes += item.Bytes
		} else {
			report.OriginalBytes += item.Bytes
		}
		report.Kinds = append(report.Kinds, item)
	}
	if err := rows.Err(); err != nil {
		return report, errors.New("读取媒体容量失败")
	}
	quota := mediapipe.QuotaUsage(report.UsedBytes, limitBytes)
	report.LimitBytes = quota.LimitBytes
	report.RemainingBytes = quota.RemainingBytes
	report.Exceeded = quota.Exceeded
	row := l.db.QueryRowContext(ctx,
		"SELECT COUNT(*), COALESCE(SUM(size_bytes), 0) FROM media_blobs WHERE kind IN ('thumbnail', 'derived') AND ref_count <= 0")
	if err := row.Scan(&report.ReclaimableCount, &report.ReclaimableBytes); err != nil {
		return report, errors.New("读取可清理派生媒体失败")
	}
	return report, nil
}

// GenerateThumbnail 读取原件 blob 生成 JPEG 缩略图并作为派生 blob（kind=thumbnail）存档。
func (l *Library) GenerateThumbnail(ctx context.Context, sourceSHA string, maxSide int, now int64) (blobstore.Blob, error) {
	if !l.writable {
		return blobstore.Blob{}, ErrReadOnly
	}
	store, err := l.blobStore()
	if err != nil {
		return blobstore.Blob{}, err
	}
	data, err := store.Get(ctx, strings.TrimSpace(sourceSHA))
	if err != nil {
		return blobstore.Blob{}, err
	}
	thumb, err := mediapipe.ThumbnailJPEG(data, maxSide)
	if err != nil {
		return blobstore.Blob{}, err
	}
	blob, _, err := store.Put(ctx, "thumbnail", "image/jpeg", thumb, now)
	if err != nil {
		return blobstore.Blob{}, err
	}
	return blob, nil
}

// CleanupDerivedMedia 清理未被引用的派生 blob（缩略图/转码派生件）；原件（audio/image/document/ink）永不触碰。
func (l *Library) CleanupDerivedMedia(ctx context.Context, now int64) (MediaCleanupResult, error) {
	var result MediaCleanupResult
	if !l.writable {
		return result, ErrReadOnly
	}
	store, err := l.blobStore()
	if err != nil {
		return result, err
	}
	rows, err := l.db.QueryContext(ctx,
		"SELECT sha256, kind, size_bytes FROM media_blobs WHERE kind IN ('thumbnail', 'derived') AND ref_count <= 0 ORDER BY sha256 ASC")
	if err != nil {
		return result, errors.New("读取待清理派生媒体失败")
	}
	type target struct {
		sha  string
		kind string
		size int64
	}
	var targets []target
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.sha, &item.kind, &item.size); err != nil {
			rows.Close()
			return result, errors.New("读取待清理派生媒体失败")
		}
		targets = append(targets, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, errors.New("读取待清理派生媒体失败")
	}
	seenKinds := map[string]bool{}
	for _, item := range targets {
		removed, err := store.Release(ctx, item.sha, now)
		if err != nil {
			return result, err
		}
		if removed {
			result.Removed++
			result.FreedBytes += item.size
			if !seenKinds[item.kind] {
				seenKinds[item.kind] = true
				result.RemovedKinds = append(result.RemovedKinds, item.kind)
			}
		}
	}
	return result, nil
}
