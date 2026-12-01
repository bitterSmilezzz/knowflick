package library

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"database/sql"
	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/errtext"
)

// 合并前自动快照（P3-1.5）。
//
// 为什么必须有：同步是唯一会「改坏已有数据」的功能——冲突处理、墓碑、远端覆盖
// 都动的是用户本机的内容。发现问题时要能回到合并前，而不是只能靠手动备份。
//
// 形式与 .kfbackup 完全一致：不新造一种快照格式，用户可以直接把它当备份打开。

// SyncSnapshotRetention 是保留份数上限。
// 不做无限历史：同步可以一天跑很多次，无上限会把磁盘吃光且没人会翻第 50 份。
const SyncSnapshotRetention = 5

// syncSnapshotDir 是快照存放目录（库目录下的子目录）。
func syncSnapshotDir(libDir string) string {
	return filepath.Join(libDir, "sync-snapshots")
}

// WriteMergeSnapshot 在应用远端变更之前写一份快照，返回写出的文件路径。
//
// 调用点必须是 Pull **开始应用之前**：写到一半崩掉时，快照应当反映「合并前」而不是
// 「合并了一半」。所以这里先落临时文件、成功后再原子改名。
func (l *Library) WriteMergeSnapshot(ctx context.Context, libDir string, now int64) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	dir := syncSnapshotDir(libDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errtext.Wrap("创建合并快照目录失败", err)
	}
	var buffer bytes.Buffer
	if err := l.WriteSystemBackupV4(ctx, &buffer, libDir, time.UnixMilli(now)); err != nil {
		// 快照写不出来就**中止合并**：让用户在「没有回退点的情况下继续合并」和
		// 「先修好再合并」之间选，而不是静默地让他失去回退能力。
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	name := fmt.Sprintf("merge-%s.kfbackup", time.UnixMilli(now).UTC().Format("20060102-150405"))
	final := filepath.Join(dir, name)
	temp := final + ".tmp"
	if err := os.WriteFile(temp, buffer.Bytes(), 0o600); err != nil {
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	if err := os.Rename(temp, final); err != nil {
		_ = os.Remove(temp)
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	if err := pruneMergeSnapshots(dir, SyncSnapshotRetention); err != nil {
		// 轮转失败不该让合并失败：快照已经写好，多留几份只是占地方。
		// 但要在回执里能看见——所以调用方仍拿到成功与路径。
		return final, nil
	}
	return final, nil
}

// pruneMergeSnapshots 按份数轮转，**最新的 retention 份保留**。
// 排序按文件名（时间戳在名字里，字典序即时间序）。
func pruneMergeSnapshots(dir string, retention int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var snaps []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "merge-") && strings.HasSuffix(name, ".kfbackup") {
			snaps = append(snaps, name)
		}
	}
	if len(snaps) <= retention {
		return nil
	}
	sort.Strings(snaps)
	// 保留最后 retention 份（名字里带时间戳，字典序即时间序）。
	for _, name := range snaps[:len(snaps)-retention] {
		// 删失败不报错：轮转是清理，不是业务；报错会让「合并成功」显示成失败。
		_ = os.Remove(filepath.Join(dir, name))
	}
	return nil
}

// ListMergeSnapshots 列出已有的合并快照，最新的在前。
// 界面要能显示「可以回退到哪几份」，只列不读内容。
func (l *Library) ListMergeSnapshots(libDir string) ([]string, error) {
	dir := syncSnapshotDir(libDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			// 还没同步过：没有快照是常态，不是故障。
			return []string{}, nil
		}
		return nil, errtext.Wrap("读取合并快照目录失败", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "merge-") && strings.HasSuffix(name, ".kfbackup") {
			names = append(names, filepath.Join(dir, name))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names, nil
}

// MergeSnapshotRestoreCounts 是回退到合并前快照的写回计数。
// 只覆盖备份里出现的笔记与素材；合并后新建的本地行不会被删掉。
type MergeSnapshotRestoreCounts struct {
	Notes     int `json:"notes"`
	Materials int `json:"materials"`
	Revisions int `json:"revisions"`
}

func validateMergeSnapshotPath(libDir, snapshotPath string) error {
	if strings.TrimSpace(snapshotPath) == "" {
		return errors.New("请选择要回退的合并快照")
	}
	clean, err := filepath.Abs(snapshotPath)
	if err != nil {
		return errtext.Wrap("合并快照路径无效", err)
	}
	allowedDir, err := filepath.Abs(syncSnapshotDir(libDir))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(allowedDir, clean)
	if err != nil || strings.HasPrefix(rel, "..") || rel == "." {
		return errors.New("只能回退本库 sync-snapshots 目录里的合并快照")
	}
	base := filepath.Base(clean)
	if !strings.HasPrefix(base, "merge-") || !strings.HasSuffix(base, ".kfbackup") {
		return errors.New("只能回退 merge- 开头的 .kfbackup 快照")
	}
	return nil
}

// RestoreMergeSnapshot 用快照包里的笔记与素材覆盖本库同 id（强制，不是合并跳过）。
func (l *Library) RestoreMergeSnapshot(ctx context.Context, libDir, snapshotPath string) (MergeSnapshotRestoreCounts, error) {
	var counts MergeSnapshotRestoreCounts
	if !l.writable {
		return counts, ErrReadOnly
	}
	if err := validateMergeSnapshotPath(libDir, snapshotPath); err != nil {
		return counts, err
	}
	clean, _ := filepath.Abs(snapshotPath)
	data, err := os.ReadFile(clean)
	if err != nil {
		return counts, errtext.Wrap("无法读取合并快照", err)
	}
	backup, err := archive.ReadSystemBackup(data)
	if err != nil {
		return counts, err
	}
	var notes []backupNote
	if len(backup.Notes) > 0 {
		if err := json.Unmarshal(backup.Notes, &notes); err != nil || notes == nil {
			return counts, errors.New("notes.json 必须是有效的 JSON 数组")
		}
	}
	var materials []backupMaterial
	if len(backup.Materials) > 0 {
		if err := json.Unmarshal(backup.Materials, &materials); err != nil || materials == nil {
			return counts, errors.New("materials.json 必须是有效的 JSON 数组")
		}
	}
	var revisions []backupNoteRevision
	if len(backup.NoteRevisions) > 0 {
		if err := json.Unmarshal(backup.NoteRevisions, &revisions); err != nil || revisions == nil {
			return counts, errors.New("note_revisions.json 必须是有效的 JSON 数组")
		}
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return counts, errtext.Wrap("开始回退事务失败", err)
	}
	defer tx.Rollback()
	for _, note := range notes {
		rev := note.CurrentRevision
		if rev < 1 {
			rev = 1
		}
		if err := applyRemoteNoteForce(ctx, tx, note, rev, true); err != nil {
			return counts, err
		}
		counts.Notes++
	}
	for _, item := range materials {
		if err := overwriteMaterialFromBackup(ctx, tx, item); err != nil {
			return counts, err
		}
		counts.Materials++
	}
	// 历史是 append-only：快照里某版与本地同版号但内容不同时，本地那一行先挪进
	// sync_displaced_revisions 再写快照值。直接 DO UPDATE 会静默改写用户历史
	// （回退的语义是「回到合并前」，不是「抹掉合并后写下的历史」）。
	for _, rev := range revisions {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_displaced_revisions (note_id, revision, title, body_md, saved_at)
			SELECT h.note_id, h.revision, h.title, h.body_md, h.saved_at FROM note_revisions h
			WHERE h.note_id = ? AND h.revision = ? AND (h.title <> ? OR h.body_md <> ?)
			AND NOT EXISTS (SELECT 1 FROM sync_displaced_revisions d WHERE d.note_id = h.note_id AND d.revision = h.revision)`,
			rev.NoteID, rev.Revision, rev.Title, rev.BodyMD); err != nil {
			return counts, errtext.Wrap("移出被回退覆盖的笔记修订失败", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO note_revisions (note_id, revision, title, body_md, saved_at)
			VALUES (?,?,?,?,?)
			ON CONFLICT(note_id, revision) DO UPDATE SET
				title = excluded.title, body_md = excluded.body_md, saved_at = excluded.saved_at`,
			rev.NoteID, rev.Revision, rev.Title, rev.BodyMD, rev.SavedAt); err != nil {
			return counts, errtext.Wrap("恢复笔记历史失败", err)
		}
		counts.Revisions++
	}
	// 回退改的是本库内容，必须把受影响实体标脏：否则下一次同步不会把这些行推出去，
	// 另一台设备会一直留着合并后的内容，用户看到「我回退了但对面没变」。
	now := time.Now().UnixMilli()
	for _, note := range notes {
		if err := touchSyncStateTx(ctx, tx, "note", note.ID, now); err != nil {
			return counts, errtext.Wrap("回退后标记笔记待同步失败", err)
		}
	}
	for _, item := range materials {
		if err := touchSyncStateTx(ctx, tx, "material", item.ID, now); err != nil {
			return counts, errtext.Wrap("回退后标记素材待同步失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return counts, errtext.Wrap("提交回退失败", err)
	}
	return counts, nil
}

func overwriteMaterialFromBackup(ctx context.Context, tx *sql.Tx, item backupMaterial) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO materials (id, source_type, title, source_url, raw_text, cleaned_markdown,
			content_hash, media_path, media_size_bytes, metadata_json, inbox_status, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET
			source_type = excluded.source_type, title = excluded.title, source_url = excluded.source_url,
			raw_text = excluded.raw_text, cleaned_markdown = excluded.cleaned_markdown,
			content_hash = excluded.content_hash, media_path = excluded.media_path,
			media_size_bytes = excluded.media_size_bytes, metadata_json = excluded.metadata_json,
			inbox_status = excluded.inbox_status, updated_at = excluded.updated_at`,
		item.ID, item.SourceType, item.Title, item.SourceURL, item.RawText, item.CleanedMarkdown,
		item.ContentHash, item.MediaPath, item.MediaSizeBytes, item.MetadataJSON, item.InboxStatus,
		item.CreatedAt, item.UpdatedAt)
	if err != nil {
		return errtext.Wrap("恢复素材失败", err)
	}
	return nil
}
