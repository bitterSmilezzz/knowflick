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
	same := bytes.Equal(local, body.Payload)
	apply := !same && (local == nil || body.Base == shardDigest(local))
	conflict := !same && !apply
	switch {
	case conflict:
		if err := recordShardConflict(ctx, tx, name, body, local, now); err != nil {
			return false, false, err
		}
	case apply:
		if err := applyShardPayload(ctx, tx, body); err != nil {
			return false, false, err
		}
	}
	if !conflict {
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

func rememberShard(ctx context.Context, tx *sql.Tx, name string) error {
	_, err := tx.ExecContext(ctx, "INSERT INTO sync_seen_shards (name) VALUES (?) ON CONFLICT DO NOTHING", name)
	return errtext.Wrap("记录同步分片回执失败", err)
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
