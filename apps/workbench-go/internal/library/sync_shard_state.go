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

// noteContentInLocalHistory 判断这份远端笔记内容是否本端写过。
// 非笔记一律 false：素材没有历史表，走后面的内容比对即可。
func noteContentInLocalHistory(ctx context.Context, tx *sql.Tx, body syncShardBody) (bool, error) {
	if body.Kind != "note" {
		return false, nil
	}
	var incoming backupNote
	if err := json.Unmarshal(body.Payload, &incoming); err != nil {
		return false, errtext.Wrap("解析远端笔记失败", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM note_revisions WHERE note_id = ? AND title = ? AND body_md = ?",
		body.ID, incoming.Title, incoming.BodyMD).Scan(&count); err != nil {
		return false, errtext.Wrap("检查本地笔记历史失败", err)
	}
	return count > 0, nil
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
	// 与「上次共同内容」精确匹配 → 是本端已越过的那一版，跳过。
	// 这条对素材尤其重要：素材没有历史表，回执一丢就只能靠它认旧版
	// （用例 TestSyncMaterialShardStaysQuietAfterReceiptLoss）。
	//
	// 修订号在这里帮不上忙：两台设备可各自独立推进，数值不可比。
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
	// 远端这一版若**本端写过**（内容在本端历史里出现过），说明已经越过它，跳过。
	//
	// 为什么必须有这一支：内容寻址之后远端永久保留历史版本，本端推 r2 之后
	// 再拉仍会看到 r1；而 r1 是共同祖先，不是对端的改动（实测：
	// A 推完 r2 再拉，会与 r1 判冲突）。回执帮不上忙——A 从没处理过 r1，
	// 它只是「A 推送 r2 时已经包含的内容」。
	//
	// 判据必须是内容、且**墓碑优先**：
	//   · 用修订号会吞掉独立分支的低版本改动（它可能是一份本端没见过的新内容）；
	//   · 删除只改 is_deleted、正文不变，不先挡墓碑就会把删除当成「写过」而吞掉。
	// 删除**与恢复**都要先看状态，不能只看内容：两者都只改 is_deleted，
	// 正文与历史里某一版完全相同。先看内容会把它们当成「写过」而吞掉
	// （实测：A 恢复后同步，B 拉取仍停在删除态）。
	// 判据：远端这一版比本端已对齐的版本新、且删除态与本端不同 → 一定是状态变更，必须应用。
	var localDeleted bool
	var localVersion sql.NullInt64
	if err := tx.QueryRowContext(ctx,
		"SELECT deleted_at IS NOT NULL, synced_revision FROM sync_state WHERE entity_kind = ? AND entity_id = ?",
		body.Kind, body.ID).Scan(&localDeleted, &localVersion); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, err
	}
	remoteDeleted := body.DeletedAt != nil
	if remoteDeleted != localDeleted && (!localVersion.Valid || body.Revision > localVersion.Int64) {
		// 状态变更优先：落到下面正常应用。
	} else if body.DeletedAt == nil {
		if known, err := noteContentInLocalHistory(ctx, tx, body); err != nil {
			return false, false, err
		} else if known {
			if err := rememberShard(ctx, tx, name); err != nil {
				return false, false, err
			}
			return false, false, tx.Commit()
		}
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

// rememberShard 记下「这份分片本端处理过」。
//
// 这张表就是「旧副本」的唯一可信来源：内容寻址之后远端永久保留历史版本，
// 本端再次看到同一份分片时，靠名字就能认出「我处理过」，不必再猜内容或修订号。
// 试过用内容（会吞掉墓碑，因为删除不改正文）和修订号（会吞掉独立分支的低版本改动）
// 来代替它，两种都会误伤——回执是唯一不依赖猜测的判据。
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
	// 同一实体只保留一条待处理冲突：旧那条指向的是已被超越的版本，
	// 既没法有意义地「采纳」，又会让用户反复处理同一件事。
	// 这段与 RecordSyncConflict 里的同款清理是必须的**两处**：
	// 冲突有两条写入路径（拉取的 applyShard 与历史遗留的 recordConflict），
	// 只在其中一处清理，另一处照样会堆（实测就是这么漏的）。
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM sync_conflicts WHERE entity_kind = ? AND entity_id = ? AND resolved_at IS NULL",
		body.Kind, body.ID); err != nil {
		return errtext.Wrap("清理旧的同步冲突失败", err)
	}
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
