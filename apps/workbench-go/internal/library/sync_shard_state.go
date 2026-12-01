package library

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"knowflick.local/workbench-go/internal/errtext"
)

// outgoingShard reads the state and payload from the same SQLite snapshot.
func (l *Library) outgoingShard(ctx context.Context, item SyncState, device string) (*syncShardBody, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var base string
	var dirty bool
	var synced sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT base_fingerprint, local_dirty, synced_revision
        FROM sync_state WHERE local_seq = ?`, item.LocalSeq).Scan(&base, &dirty, &synced)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil // A concurrent write allocated a new sequence for the next push.
	}
	if err != nil {
		return nil, errtext.Wrap("读取待推送版本失败", err)
	}
	payload, err := shardPayload(ctx, tx, item.EntityKind, item.EntityID)
	if err != nil || payload == nil {
		return nil, err
	}
	if !dirty && synced.Valid && base == shardDigest(payload) {
		return nil, nil
	}
	return &syncShardBody{
		Kind: item.EntityKind, ID: item.EntityID, Revision: item.Revision,
		DeletedAt: item.DeletedAt, OriginDevice: device, Base: base, Payload: payload,
	}, nil
}

// acknowledgePush only clears a dirty flag for the exact row read before upload.
func (l *Library) acknowledgePush(ctx context.Context, seq int64, name string, body syncShardBody) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := rememberShard(ctx, tx, name); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE sync_state SET
        synced_revision = ?, local_dirty = 0, base_fingerprint = ?
        WHERE local_seq = ? AND base_fingerprint = ?`, body.Revision, shardDigest(body.Payload), seq, body.Base); err != nil {
		return errtext.Wrap("确认已上传的同步分片失败", err)
	}
	return tx.Commit()
}

// applyShard compares the incoming edit's base with the current local content.
// Two edits starting from the same revision number can still have different payloads.
func (l *Library) applyShard(ctx context.Context, name string, body syncShardBody, now int64) (bool, bool, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	var seen bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_seen_shards WHERE name = ?)", name).Scan(&seen); err != nil || seen {
		return false, false, err
	}
	local, err := shardPayload(ctx, tx, body.Kind, body.ID)
	if err != nil {
		return false, false, err
	}
	// 仅凭修订号无法认出旧版：两台设备可独立推进。精确匹配
	// 本端保存的上次共同内容，才能把未登记过的分片视为旧版重放。
	var baseline string
	err = tx.QueryRowContext(ctx, "SELECT base_fingerprint FROM sync_state WHERE entity_kind = ? AND entity_id = ?", body.Kind, body.ID).Scan(&baseline)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, errtext.Wrap("读取笔记同步基线失败", err)
	}
	if baseline == shardDigest(body.Payload) && !bytes.Equal(local, body.Payload) && local != nil {
		if err := rememberShard(ctx, tx, name); err != nil {
			return false, false, err
		}
		return false, false, tx.Commit()
	}
	same := bytes.Equal(local, body.Payload)
	apply := !same && (local == nil || body.Base == shardDigest(local))
	conflict := !same && !apply
	if apply {
		err = applyShardPayload(ctx, tx, body)
		switch {
		case err == nil:
		case errors.Is(err, errStaleShard), errors.Is(err, errShardHistoryDiverged):
			apply, conflict = false, true
		default:
			return false, false, err
		}
	}
	if conflict {
		if err := recordShardConflict(ctx, tx, name, body, local, now); err != nil {
			return false, false, err
		}
	} else {
		// Content, its sync baseline, and the replay receipt commit together.
		_, err := tx.ExecContext(ctx, `INSERT INTO sync_state
            (entity_kind, entity_id, revision, synced_revision, base_fingerprint, deleted_at, origin_device, updated_at)
            VALUES (?,?,?,?,?,?,?,?)
            ON CONFLICT (entity_kind, entity_id) DO UPDATE SET
                revision = MAX(sync_state.revision, excluded.revision),
                synced_revision = excluded.synced_revision,
                base_fingerprint = excluded.base_fingerprint,
                local_dirty = 0, deleted_at = excluded.deleted_at,
                origin_device = excluded.origin_device, updated_at = excluded.updated_at`,
			body.Kind, body.ID, body.Revision, body.Revision, shardDigest(body.Payload), body.DeletedAt, body.OriginDevice, now)
		if err != nil {
			return false, false, errtext.Wrap("写入同步基线失败", err)
		}
	}
	if err := rememberShard(ctx, tx, name); err != nil {
		return false, false, err
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	return apply, conflict, nil
}

// pruneSeenShards 把回执表裁到 SeenShardsRetention 条，留下最新的。
//
// 与写入分开：每写一条就 DELETE 一次的话，一次同步要跑几十上百条大表 DELETE，
// 而重放保护只需要「表别无限长大」。改成一次拉取只裁一次。
func pruneSeenShards(ctx context.Context, tx *sql.Tx) error {
	// 先数：远没到上限时不做 DELETE，常态下这是零成本。
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_seen_shards").Scan(&count); err != nil {
		return errtext.Wrap("统计同步分片回执失败", err)
	}
	if count <= SeenShardsRetention {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sync_seen_shards WHERE rowid IN (
			SELECT rowid FROM sync_seen_shards ORDER BY rowid DESC LIMIT -1 OFFSET ?
		)`, SeenShardsRetention); err != nil {
		return errtext.Wrap("裁剪同步分片回执失败", err)
	}
	return nil
}

// SeenShardsRetention 是分片回执表保留的条数上限。
//
// 回执只用来「别把同一份分片重复判一次」，属于可重建的加速信息：
// 真丢了也能靠 base_fingerprint 认出旧副本（见 applyShard），
// 所以按条数裁剪是安全的。不裁剪的话，表会随远端历史分片无限增长——
// 内容寻址之后每个版本都各有一个分片，长期同步下来这张表只会越来越大。
const SeenShardsRetention = 20000

func rememberShard(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO sync_seen_shards (name) VALUES (?) ON CONFLICT DO NOTHING", name)
	if err != nil {
		return errtext.Wrap("记录同步分片回执失败", err)
	}
	// 按写入顺序裁剪：rowid 是自增的，最老是 rowid 最小的一批。
	// 用 LIMIT 子查询而不是 OFFSET——大表上 OFFSET 要扫过前 N 行。
	_, err = tx.ExecContext(ctx, `
		DELETE FROM sync_seen_shards WHERE rowid IN (
			SELECT rowid FROM sync_seen_shards
			ORDER BY rowid DESC LIMIT -1 OFFSET ?
		)`, SeenShardsRetention)
	return errtext.Wrap("裁剪同步分片回执失败", err)
}

func recordShardConflict(ctx context.Context, tx *sql.Tx, name string, body syncShardBody, local []byte, now int64) error {
	remote, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sync_conflicts
        (id, entity_kind, entity_id, local_json, remote_json, local_rev, remote_rev, detected_at)
        VALUES (?, ?, ?, ?, ?, COALESCE((SELECT revision FROM sync_state WHERE entity_kind = ? AND entity_id = ?), 0), ?, ?)
        ON CONFLICT DO NOTHING`, "conflict-"+name, body.Kind, body.ID, string(local), string(remote),
		body.Kind, body.ID, body.Revision, now)
	return errtext.Wrap("记录同步冲突失败", err)
}
