package main

import (
	"context"
	"encoding/json"
	"errors"

	"knowflick.local/workbench-go/internal/cards"
	"knowflick.local/workbench-go/internal/library"
)

// CaptureDatabaseSnapshot 采集整个资料库的备份快照（backup_capture_database）。
func (s *PreviewService) CaptureDatabaseSnapshot(ctx context.Context, generation int) (library.DatabaseBackupSnapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return library.DatabaseBackupSnapshot{}, errors.New("请重新打开资料库")
	}
	return s.current.CaptureDatabaseSnapshot(ctx)
}

// RestoreBackupMaterial 恢复一条素材（backup_restore_material）。
func (s *PreviewService) RestoreBackupMaterial(ctx context.Context, generation int, protected bool, fingerprint *string, material library.BackupMaterialDTO) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	return s.current.RestoreMaterial(ctx, protected, fingerprint, library.BackupMaterialFromDTO(material))
}

// RestoreBackupArtifact 恢复一条产物（backup_restore_artifact）。
func (s *PreviewService) RestoreBackupArtifact(ctx context.Context, generation int, artifact json.RawMessage) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	return s.current.RestoreArtifactJSON(ctx, artifact)
}

// ValidateR4Destination 校验目标库能否接收项目与画像快照。
func (s *PreviewService) ValidateR4Destination(ctx context.Context, generation int, snapshot json.RawMessage) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ValidateR4Destination(ctx, snapshot)
}

// RestoreR4Snapshot 恢复项目与画像快照（backup_restore_r4）。
func (s *PreviewService) RestoreR4Snapshot(ctx context.Context, generation int, snapshot json.RawMessage) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	return s.current.RestoreR4Snapshot(ctx, snapshot)
}

// ValidateSubscriptionDestination 校验订阅快照目标。
func (s *PreviewService) ValidateSubscriptionDestination(ctx context.Context, generation int, snapshot json.RawMessage) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ValidateSubscriptionDestination(ctx, snapshot)
}

// RestoreSubscriptionSnapshot 恢复订阅快照（backup_restore_subscriptions）。
func (s *PreviewService) RestoreSubscriptionSnapshot(ctx context.Context, generation int, snapshot json.RawMessage) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	return s.current.RestoreSubscriptionSnapshot(ctx, snapshot)
}

// RestoreBackupCard 恢复一条卡片（backup_restore_card）。
func (s *PreviewService) RestoreBackupCard(ctx context.Context, generation int, card cards.Card) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	return s.current.RestoreCard(ctx, card)
}

// ValidateMailDestination 校验邮箱快照目标。
func (s *PreviewService) ValidateMailDestination(ctx context.Context, generation int, snapshot json.RawMessage) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ValidateMailDestination(ctx, snapshot)
}

// RestoreMailSnapshot 恢复邮箱快照。
func (s *PreviewService) RestoreMailSnapshot(ctx context.Context, generation int, snapshot json.RawMessage) (library.MailRestoreCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.MailRestoreCounts{}, errors.New("请重新打开资料库")
	}
	return s.current.RestoreMailSnapshot(ctx, snapshot)
}

// ValidateReviewHistoryDestination 校验复习历史快照目标。
func (s *PreviewService) ValidateReviewHistoryDestination(ctx context.Context, generation int, snapshot json.RawMessage) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ValidateReviewHistoryDestination(ctx, snapshot)
}

// RestoreReviewHistorySnapshot 恢复复习历史快照。
func (s *PreviewService) RestoreReviewHistorySnapshot(ctx context.Context, generation int, snapshot json.RawMessage) (library.ReviewRestoreCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.ReviewRestoreCounts{}, errors.New("请重新打开资料库")
	}
	return s.current.RestoreReviewHistorySnapshot(ctx, snapshot)
}

// SnapshotMediaPaths 列出网页快照的正文文件路径（P1-2）。
//
// 快照文件不属于任何素材或笔记的引用闭包，前端无从得知它们；不列出来就没法随包迁移。
func (s *PreviewService) SnapshotMediaPaths(ctx context.Context, generation int) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.SnapshotMediaPaths(ctx)
}

// RestoreSnapshotsSnapshot 恢复网页快照行（backup_restore_snapshots）。
//
// 调用方必须先把正文文件经 backup_restore_media 落盘：本方法会校验文件真的在，
// 缺文件就拒绝——不能恢复成「行在、正文读不回」的空壳。
func (s *PreviewService) RestoreSnapshotsSnapshot(ctx context.Context, generation int, snapshot json.RawMessage) (int, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return 0, 0, errors.New("请重新打开资料库")
	}
	return s.current.RestoreSnapshotsSnapshot(ctx, snapshot)
}

// RestoreNoteMeta 恢复标签/别名/视图/类型/核实记录（backup_restore_note_meta）。
//
// 五类都是用户亲手建的东西，冲突一律保留目标库已有值——包里没有权威时间戳
// 能判断谁更新，静默覆盖等于删掉用户当前的工作。与属性取值同一策略。
func (s *PreviewService) RestoreNoteMeta(ctx context.Context, generation int, snapshot json.RawMessage) (library.NoteMetaRestoreCounts, error) {
	var counts library.NoteMetaRestoreCounts
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return counts, errors.New("请重新打开资料库")
	}
	return s.current.RestoreNoteMeta(ctx, snapshot)
}

// RestoreDeletedRecordsSnapshot 恢复回收站墓碑。
func (s *PreviewService) RestoreDeletedRecordsSnapshot(ctx context.Context, generation int, snapshot json.RawMessage) (library.DeletedRestoreCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.DeletedRestoreCounts{}, errors.New("请重新打开资料库")
	}
	return s.current.RestoreDeletedRecordsSnapshot(ctx, snapshot)
}
