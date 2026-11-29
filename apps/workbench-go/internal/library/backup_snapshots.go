package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/media"
)

func snapshotTableExists(ctx context.Context, tx *sql.Tx) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'source_snapshots')").Scan(&exists)
	return exists, err
}

func readBackupSnapshots(ctx context.Context, tx *sql.Tx) ([]backupSnapshot, error) {
	exists, err := snapshotTableExists(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return []backupSnapshot{}, nil
	}
	// 素材进回收站后，快照行与正文仍需一起备份。
	return readBackupRows(ctx, tx, `SELECT source_id,captured_at,content_hash,html_path,text_path
		FROM source_snapshots ORDER BY source_id,captured_at DESC`,
		func(rows *sql.Rows, item *backupSnapshot) error {
			return rows.Scan(&item.SourceID, &item.CapturedAt, &item.ContentHash, &item.HTMLPath, &item.TextPath)
		})
}

// SnapshotMediaPaths 列出所有网页快照的库内相对路径，含回收站素材的快照。
func (l *Library) SnapshotMediaPaths(ctx context.Context) ([]string, error) {
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errtext.Wrap("读取网页快照文件路径失败", err)
	}
	defer tx.Rollback()
	exists, err := snapshotTableExists(ctx, tx)
	if err != nil {
		return nil, errtext.Wrap("读取网页快照文件路径失败", err)
	}
	if !exists {
		return []string{}, nil
	}
	paths, err := readBackupRows(ctx, tx, `SELECT html_path AS path FROM source_snapshots WHERE html_path <> ''
		UNION SELECT text_path FROM source_snapshots WHERE text_path <> '' ORDER BY path`,
		func(rows *sql.Rows, path *string) error { return rows.Scan(path) })
	if err != nil {
		return nil, errtext.Wrap("读取网页快照文件路径失败", err)
	}
	return paths, nil
}

func parseBackupSnapshots(data json.RawMessage) ([]backupSnapshot, error) {
	var items []backupSnapshot
	if err := json.Unmarshal(data, &items); err != nil || items == nil {
		return nil, errors.New("snapshots.json 必须是有效的 JSON 数组")
	}
	for _, item := range items {
		if item.SourceID == "" || item.CapturedAt <= 0 || item.ContentHash == "" || !archive.IsSystemMediaPath(item.HTMLPath) ||
			(item.TextPath != nil && *item.TextPath != "" && !archive.IsSystemMediaPath(*item.TextPath)) {
			return nil, errors.New("备份里的网页快照记录格式无效，无法恢复")
		}
	}
	return items, nil
}

// RestoreSnapshotsSnapshot 在媒体文件落盘后恢复网页快照，返回新增与已存在跳过的行数。
func (l *Library) RestoreSnapshotsSnapshot(ctx context.Context, snapshotJSON json.RawMessage) (int, int, error) {
	if !l.writable {
		return 0, 0, ErrReadOnly
	}
	items, err := parseBackupSnapshots(snapshotJSON)
	if err != nil {
		return 0, 0, err
	}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return 0, 0, errtext.Wrap("恢复网页快照失败", err)
		}
		if err := checkRestoredSnapshotFile(l.dir, item.HTMLPath, "正文"); err != nil {
			return 0, 0, err
		}
		if item.TextPath != nil && *item.TextPath != "" {
			if err := checkRestoredSnapshotFile(l.dir, *item.TextPath, "提取文本"); err != nil {
				return 0, 0, err
			}
		}
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, errtext.Wrap("无法开始恢复网页快照", err)
	}
	defer tx.Rollback()
	inserted, skipped, err := insertBackupSnapshots(ctx, tx, items)
	if err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, errtext.Wrap("提交网页快照恢复失败", err)
	}
	return inserted, skipped, nil
}

func checkRestoredSnapshotFile(dir, path, kind string) error {
	_, found, err := media.Stat(dir, path)
	if err != nil {
		return errtext.Wrap(fmt.Sprintf("网页快照%s文件不存在或无法访问（%s），已拒绝恢复", kind, path), err)
	}
	if !found {
		return fmt.Errorf("网页快照%s文件不存在（%s），已拒绝恢复", kind, path)
	}
	return nil
}
