package library

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"

	"knowflick.local/workbench-go/internal/errtext"
)

// 同步状态（P3-1.1）。这一层只回答三件事：
// 「这个实体的版本是几」「谁是本机」「哪些实体自某版本以来变过」。
// 冲突判定与合并放在 sync_engine.go——那是策略，这里是状态。

// SyncState 记录每个实体的同步修订和用于增量推送的本地序号。
type SyncState struct {
	EntityKind   string `json:"entityKind"`
	EntityID     string `json:"entityId"`
	Revision     int64  `json:"revision"`
	LocalSeq     int64  `json:"localSeq"`
	DeletedAt    *int64 `json:"deletedAt"`
	OriginDevice string `json:"originDevice"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// SyncDevice 是一台参与同步的设备。
type SyncDevice struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	LastSeenAt int64   `json:"lastSeenAt"`
	LastCursor *string `json:"lastCursor"`
	RevokedAt  *int64  `json:"revokedAt"`
}

// ErrDeviceRevoked 表示该设备已被撤销。
// 单独一个错误值：调用方要能区分「撤销了」与「根本没注册过」，两者的用户提示不同。
var ErrDeviceRevoked = errors.New("这台设备已被撤销，不能再同步；如需恢复请在新设备上重新登记")

// ensureSyncState 在调用方事务里给一个实体补行并按 delta 推进版本。
//
// 惰性建：实体第一次被同步关注时才建行，不预先铺满全库。
// deletedAt 非空表示这次推进是墓碑（删除）；null 是常规写。
//
// **本端写一律把 local_dirty 置 1**：这是「本端有未同步改动」的唯一凭据。
// 没有它，本端改过与对端改过在数值上分不开，拉取只能一律判冲突。
func ensureSyncState(ctx context.Context, tx *sql.Tx, kind, id, device string, now int64, tombstone TombstoneUpdate) (int64, error) {
	var revision int64
	var syncedRevision sql.NullInt64
	var base string
	var existingDeleted sql.NullInt64
	err := tx.QueryRowContext(ctx,
		"SELECT revision, synced_revision, base_fingerprint, deleted_at FROM sync_state WHERE entity_kind = ? AND entity_id = ?",
		kind, id).Scan(&revision, &syncedRevision, &base, &existingDeleted)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		revision = 1
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_state (entity_kind, entity_id, revision, synced_revision, local_dirty, deleted_at, origin_device, updated_at)
			VALUES (?,?,?,NULL,1,?,?,?)`, kind, id, revision, tombstone.resolve(sql.NullInt64{}), device, now); err != nil {
			return 0, errtext.Wrap("写入同步状态失败", err)
		}
		return revision, nil
	case err != nil:
		return 0, errtext.Wrap("读取同步状态失败", err)
	}
	revision++
	// 更新时**必须让 local_seq 前进**：它是 AUTOINCREMENT 主键，UPDATE 不会重新分配它，
	// 停着不动就等于「这次改动没有新的序号」——ChangesSince(旧游标) 收不到它，
	// 那次修改永远不会被推出去（测试里表现为「改了笔记却上传 0 条」）。
	// 做法是删旧行 + 插新行，让 SQLite 正常分配一个新序号。
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM sync_state WHERE entity_kind = ? AND entity_id = ?`, kind, id); err != nil {
		return 0, errtext.Wrap("更新同步状态失败", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sync_state (entity_kind, entity_id, revision, synced_revision, local_dirty, deleted_at, origin_device, updated_at, base_fingerprint)
		VALUES (?,?,?,?,1,?,?,?,?)`, kind, id, revision, syncedRevision, tombstone.resolve(existingDeleted), device, now, base); err != nil {
		return 0, errtext.Wrap("更新同步状态失败", err)
	}
	return revision, nil
}

// markSyncedStateTx 把「这个实体的第 revision 版已与远端对齐」记下来。
//
// tableExistsTx 检查一张表在不在（调用方已持有事务）。
func tableExistsTx(ctx context.Context, tx *sql.Tx, name string) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = ?)", name).Scan(&exists)
	return exists, err
}

// touchSyncStateTx 在调用方事务里推进同步版本。
//
// 为什么单独一个函数：各写入路径（Upsert / Delete / SetNoteTags / 建属性…）
// 已经开着自己的事务，必须在**同一个事务**里推进版本——分两个事务写，
// 中间崩掉就会出现「内容改了但同步状态没动」，这一改动永远不会被推出去。
// 设备 id 在事务内直接读 meta，不调 CurrentDeviceID（那个可能再开事务）。
func touchSyncStateTx(ctx context.Context, tx *sql.Tx, kind, id string, now int64) error {
	// 同步表不存在时**跳过而不是报错**：老库（或只做内容写入的窄库）没有这些表，
	// 内容写入不该因为它失败——同步是附加能力，不是写入的前置条件。
	// 这与 hasOCR / hasTags 的既有口径一致。
	if exists, err := tableExistsTx(ctx, tx, "sync_state"); err != nil {
		return errtext.Wrap("检查同步表失败", err)
	} else if !exists {
		return nil
	}
	var device string
	err := tx.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", localDeviceKey).Scan(&device)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return errtext.Wrap("读取本机设备标识失败", err)
	}
	if device == "" {
		// 还没登记设备身份：用空串占位，origin_device 在同步时会被本机身份补上。
		// 这不是「没同步过」，只是「本机身份还没初始化」——同步入口会先确保它存在。
		device = ""
	}
	_, err = ensureSyncState(ctx, tx, kind, id, device, now, TombstoneKeep)
	return err
}

// TouchSyncState 把一个实体的同步版本推进一格（公开入口，供各写路径调用）。
//
// 为什么需要它：note 的写入已有 current_revision，但材料/卡片/产物/标签/属性
// 都没有统一版本。同步必须知道「哪些实体改过」，所以这里提供一条统一的推进口，
// 各写入路径在同一事务里调它——不这么做就只能靠全库对比，那不是增量。
func (l *Library) TouchSyncState(ctx context.Context, kind, id string, now int64) (int64, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始推进同步状态", err)
	}
	defer tx.Rollback()
	revision, err := ensureSyncState(ctx, tx, kind, id, device, now, TombstoneKeep)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("推进同步状态失败", err)
	}
	return revision, nil
}

// MarkSyncDeleted 把一个实体标记成墓碑（不物理删）。
// 墓碑必须留：否则另一端会把「没有」当成「新增」再传回来，删除永远不生效。
func (l *Library) MarkSyncDeleted(ctx context.Context, kind, id string, now int64) (int64, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始写墓碑", err)
	}
	defer tx.Rollback()
	revision, err := ensureSyncState(ctx, tx, kind, id, device, now, TombstoneSet(now))
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("写墓碑失败", err)
	}
	return revision, nil
}

// ClearSyncDeleted 撤销墓碑（回收站恢复时调）。版本仍要推进：
// 否则另一端看到的是「同一个版本但墓碑没了」，无法判断该不该跟着恢复。
func (l *Library) ClearSyncDeleted(ctx context.Context, kind, id string, now int64) (int64, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始撤销墓碑", err)
	}
	defer tx.Rollback()
	revision, err := ensureSyncState(ctx, tx, kind, id, device, now, TombstoneClear)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("撤销墓碑失败", err)
	}
	return revision, nil
}

// ChangesSince 返回 local_seq 大于 sinceSeq 的实体状态。引擎用它算增量。
//
// 为什么用 local_seq 而不是 revision：revision 是**每实体各自**的计数，
// 拿它做游标时「a 是 rev 3、b 是 rev 1」无法判断 b 是否比上次更新——
// 那需要全局单调序号。也为什么不用时间窗：时间窗会漏掉同一毫秒内的多次改动
// （本仓踩过 Linux 粗时钟约 4ms 粒度的坑），时钟本身不可信。
func (l *Library) ChangesSince(ctx context.Context, sinceSeq int64) ([]SyncState, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT entity_kind, entity_id, revision, local_seq, deleted_at, origin_device, updated_at
		FROM sync_state WHERE local_seq > ? ORDER BY local_seq`, sinceSeq)
	if err != nil {
		return nil, errtext.Wrap("读取同步变更失败", err)
	}
	defer rows.Close()
	items := make([]SyncState, 0)
	for rows.Next() {
		var item SyncState
		var deleted sql.NullInt64
		if err := rows.Scan(&item.EntityKind, &item.EntityID, &item.Revision, &item.LocalSeq, &deleted, &item.OriginDevice, &item.UpdatedAt); err != nil {
			return nil, errtext.Wrap("读取同步变更失败", err)
		}
		if deleted.Valid {
			value := deleted.Int64
			item.DeletedAt = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取同步变更失败", rows.Err())
}

// LocalDeviceID 是本机设备 id 的持久化键。
const localDeviceKey = "sync.localDevice"

// CurrentDeviceID 返回本机设备 id；首次调用时生成并登记。
//
// 为什么放在 meta 表：它必须跟库一起走——把同一个库拷到另一台机器，
// 它仍然是「同一个库、同一个设备身份」，否则每次拷库都会变成一台新设备，
// 同步状态会认不出自己的历史。
func (l *Library) CurrentDeviceID(ctx context.Context) (string, error) {
	// sync.Once 保证并发的首次调用只走一次「读 → 生成 → 登记 → 回读」，
	// 所有调用方拿到同一个结果。-race 实测：不加它会真的数据竞争。
	l.deviceOnce.Do(func() {
		l.localDevice, l.deviceErr = l.resolveDeviceID(ctx)
	})
	return l.localDevice, l.deviceErr
}

// resolveDeviceID 是 CurrentDeviceID 的实际工作体（README：只在 deviceOnce 里调用一次）。
func (l *Library) resolveDeviceID(ctx context.Context) (string, error) {
	if l.localDevice != "" {
		return l.localDevice, nil
	}
	value, err := l.readMetaValue(ctx, localDeviceKey)
	if err != nil {
		return "", err
	}
	if value != nil && *value != "" {
		l.localDevice = *value
		return l.localDevice, nil
	}
	if !l.writable {
		// 只读库没有设备身份：不生成（生成就得写库），报清原因。
		return "", errors.New("这是只读资料库，没有同步设备身份；启用编辑后才能同步")
	}
	id, err := newSyncDeviceID()
	if err != nil {
		return "", err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return "", errtext.Wrap("无法登记本机设备", err)
	}
	defer tx.Rollback()
	// DO NOTHING 而不是 DO UPDATE：并发首调时两个 goroutine 各自生成了 id，
	// DO UPDATE 会让后写的赢，前一个调用方却已经把**自己的** id 返回出去了，
	// 于是同一个库里出现两个「本机身份」。这里改成先插，再回读实际落下的那个值，
	// 保证所有调用方拿到同一个 id。
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO meta (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO NOTHING`, localDeviceKey, id); err != nil {
		return "", errtext.Wrap("登记本机设备失败", err)
	}
	var stored string
	if err := tx.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", localDeviceKey).Scan(&stored); err != nil {
		return "", errtext.Wrap("读取本机设备失败", err)
	}
	id = stored
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sync_devices (id, name, last_seen_at) VALUES (?, ?, 0)
		ON CONFLICT(id) DO NOTHING`, id, "本机"); err != nil {
		return "", errtext.Wrap("登记本机设备失败", err)
	}
	if err := tx.Commit(); err != nil {
		return "", errtext.Wrap("登记本机设备失败", err)
	}
	l.localDevice = id
	return id, nil
}

// ListSyncDevices 返回全部设备，最近活跃的在前。
func (l *Library) ListSyncDevices(ctx context.Context) ([]SyncDevice, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT id, name, last_seen_at, last_cursor, revoked_at FROM sync_devices
		ORDER BY last_seen_at DESC, id`)
	if err != nil {
		return nil, errtext.Wrap("读取设备列表失败", err)
	}
	defer rows.Close()
	items := make([]SyncDevice, 0)
	for rows.Next() {
		var item SyncDevice
		var cursor sql.NullString
		var revokedAt sql.NullInt64
		if err := rows.Scan(&item.ID, &item.Name, &item.LastSeenAt, &cursor, &revokedAt); err != nil {
			return nil, errtext.Wrap("读取设备列表失败", err)
		}
		if cursor.Valid {
			value := cursor.String
			item.LastCursor = &value
		}
		if revokedAt.Valid {
			value := revokedAt.Int64
			item.RevokedAt = &value
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, errtext.Wrap("读取设备列表失败", err)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].LastSeenAt > items[j].LastSeenAt })
	return items, nil
}

// RevokeSyncDevice 撤销一台设备：此后它的推拉都会被拒。
//
// 必须如实说清的边界：撤销只能撤同步通道，**撤不掉已经下载过的密文**。
// 在 E2EE 场景尤其重要——界面不能暗示「撤销 = 数据已收回」。
func (l *Library) RevokeSyncDevice(ctx context.Context, id string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	self, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return err
	}
	if id == self {
		return errors.New("不能撤销本机设备——那会让本机再也同步不了；请在另一台设备上操作")
	}
	result, err := l.db.ExecContext(ctx,
		"UPDATE sync_devices SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL", now, id)
	if err != nil {
		return errtext.Wrap("撤销设备失败", err)
	}
	if rows, err := result.RowsAffected(); err == nil && rows == 0 {
		// 没改到行有两种可能：id 不存在，或早已撤销。都不算成功，要说清。
		var exists int
		if err := l.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_devices WHERE id = ?", id).Scan(&exists); err != nil {
			return errtext.Wrap("读取设备失败", err)
		}
		if exists == 0 {
			return errors.New("找不到这台设备，请刷新设备列表后重试")
		}
		return nil // 已经撤销过：幂等成功
	}
	return nil
}

// AssertSyncDeviceAllowed 在推拉入口拦截已撤销的设备。
func (l *Library) AssertSyncDeviceAllowed(ctx context.Context, id string) error {
	var revoked sql.NullInt64
	err := l.db.QueryRowContext(ctx, "SELECT revoked_at FROM sync_devices WHERE id = ?", id).Scan(&revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("这台设备没有在资料库里登记过，请先在新设备上完成同步设置")
	}
	if err != nil {
		return errtext.Wrap("读取设备状态失败", err)
	}
	if revoked.Valid {
		return ErrDeviceRevoked
	}
	return nil
}

// SyncConflict 是一条待人工合并的冲突。
type SyncConflict struct {
	ID         string  `json:"id"`
	EntityKind string  `json:"entityKind"`
	EntityID   string  `json:"entityId"`
	LocalJSON  string  `json:"localJson"`
	RemoteJSON string  `json:"remoteJson"`
	LocalRev   int64   `json:"localRev"`
	RemoteRev  int64   `json:"remoteRev"`
	DetectedAt int64   `json:"detectedAt"`
	ResolvedAt *int64  `json:"resolvedAt"`
	Resolution *string `json:"resolution"`
}

// ListSyncConflicts 返回未解决的冲突。
func (l *Library) ListSyncConflicts(ctx context.Context) ([]SyncConflict, error) {
	rows, err := l.db.QueryContext(ctx, `
		SELECT id, entity_kind, entity_id, local_json, remote_json, local_rev, remote_rev, detected_at, resolved_at, resolution
		FROM sync_conflicts WHERE resolved_at IS NULL ORDER BY detected_at DESC, id`)
	if err != nil {
		return nil, errtext.Wrap("读取同步冲突失败", err)
	}
	defer rows.Close()
	items := make([]SyncConflict, 0)
	for rows.Next() {
		var item SyncConflict
		var resolvedAt sql.NullInt64
		var resolution sql.NullString
		if err := rows.Scan(&item.ID, &item.EntityKind, &item.EntityID, &item.LocalJSON, &item.RemoteJSON,
			&item.LocalRev, &item.RemoteRev, &item.DetectedAt, &resolvedAt, &resolution); err != nil {
			return nil, errtext.Wrap("读取同步冲突失败", err)
		}
		if resolvedAt.Valid {
			value := resolvedAt.Int64
			item.ResolvedAt = &value
		}
		if resolution.Valid {
			value := resolution.String
			item.Resolution = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取同步冲突失败", rows.Err())
}

// RecordSyncConflict 落一条冲突副本。**本端数据不被覆盖**——这是与备份冲突策略的关键差别：
// 备份是「保本库值」，同步是「两边都是活的用户数据，必须让人看见再决定」。
func (l *Library) RecordSyncConflict(ctx context.Context, item SyncConflict) error {
	if !l.writable {
		return ErrReadOnly
	}
	// 同一实体只保留**一条**待处理冲突。
	//
	// 不这样做的话，同一篇每次拉到一个新的远端版本就多一条：旧那条指向的是
	// 早就被超越的版本，既没法有意义地「采纳」，又会让用户反复处理同一件事
	// （实测：A 合并推上去之后，B 那边堆出两条，其中一条指向合并前的版本）。
	// 冲突列表本来就是按实体展示的，一个实体一条才与界面语义一致。
	if _, err := l.db.ExecContext(ctx,
		"DELETE FROM sync_conflicts WHERE entity_kind = ? AND entity_id = ? AND resolved_at IS NULL",
		item.EntityKind, item.EntityID); err != nil {
		return errtext.Wrap("清理旧的同步冲突失败", err)
	}
	_, err := l.db.ExecContext(ctx, `
		INSERT INTO sync_conflicts (id, entity_kind, entity_id, local_json, remote_json, local_rev, remote_rev, detected_at)
		VALUES (?,?,?,?,?,?,?,?) ON CONFLICT(id) DO NOTHING`,
		item.ID, item.EntityKind, item.EntityID, item.LocalJSON, item.RemoteJSON,
		item.LocalRev, item.RemoteRev, item.DetectedAt)
	if err != nil {
		return errtext.Wrap("记录同步冲突失败", err)
	}
	return nil
}

// ResolveSyncConflict 标记一条冲突已处理。resolution 只接受三个值：
// keep_local / keep_remote / merged——写别的值说明调用方没想清楚要干什么。
func (l *Library) ResolveSyncConflict(ctx context.Context, id, resolution string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	// 先校验处理方式，再去查冲突：反过来会在参数非法时报出
	// 「这条冲突已处理过」——用户改对了也没用，因为他根本不知道该改什么。
	switch resolution {
	case "keep_local", "keep_remote":
	case "merged":
		return errors.New("合并后的内容不能为空：请把两端并成一份后提交正文，而不是只标记一句「已合并」")
	default:
		return errors.New("冲突处理方式无效：只接受保留本端、采用远端或已人工合并")
	}
	return l.resolveSyncConflict(ctx, id, resolution, "", "", now)
}

// ResolveSyncConflictWithBody 处理一条冲突，并把结果**真的写进本库**。
//
// 为什么需要重载而不是只在界面上标记：此前 `ResolveSyncConflict` 只写
// `resolved_at`/`resolution`，内容一个字都没动——「保留本机」恰好符合本端
// 本来就保留的状态，所以看不出来；但 `keep_remote` 根本没有把远端内容落进本端，
// 「已人工合并」也没有地方写字。那样的「人工合并」是假动作：
// 冲突从列表里消失了，用户以为处理完了，内容其实没变。
//
// bodyMd 的用途：
//   - keep_local：留空，什么都不写（本端内容本来就是用户要的那份）；
//   - keep_remote：留空，直接用冲突里存的远端分片落库；
//   - merged：**必须是合并后的正文**，由用户/界面给出。
func (l *Library) ResolveSyncConflictWithBody(ctx context.Context, id, resolution, title, bodyMd string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	switch resolution {
	case "keep_local", "keep_remote":
	case "merged":
		if title == "" && bodyMd == "" {
			return errors.New("合并后的内容不能为空：请把两端并成一份后提交")
		}
	default:
		return errors.New("冲突处理方式无效：只接受保留本端、采用远端或已人工合并")
	}
	return l.resolveSyncConflict(ctx, id, resolution, title, bodyMd, now)
}

// resolveSyncConflict 是两条公开入口的共同实现：先落内容，再标记冲突已处理。
//
// 顺序不能反：先把冲突标成已处理、再写内容，中间崩掉就会留下一份
// 「已合并」但其实没合并的冲突——列表里再也看不到它了。
func (l *Library) resolveSyncConflict(ctx context.Context, id, resolution, mergedBodyTitle, mergedBody string, now int64) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return errtext.Wrap("处理同步冲突失败", err)
	}
	defer func() { _ = tx.Rollback() }()
	var kind, entityID, remoteJSON string
	err = tx.QueryRowContext(ctx,
		"SELECT entity_kind, entity_id, remote_json FROM sync_conflicts WHERE id = ? AND resolved_at IS NULL", id).Scan(&kind, &entityID, &remoteJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("这条冲突已处理过，或不存在；请刷新后重试")
	}
	if err != nil {
		return errtext.Wrap("读取同步冲突失败", err)
	}
	switch {
	case resolution == "keep_remote":
		var body syncShardBody
		if err := json.Unmarshal([]byte(remoteJSON), &body); err != nil {
			return errtext.Wrap("解析冲突里的远端内容失败", err)
		}
		// 走**强制**路径：用户点了「采用远端」，这是明确选择。
		// 用拉取那套保护会拒绝「同一修订号历史不同」——实测那样点完永远失败，
		// 冲突永远处理不掉（真实 WebDAV 闭环用例就是这么红的）。
		if err := applyShardPayloadForce(ctx, tx, body, true); err != nil {
			return err
		}
		// 采纳远端之后，本端就与那一版对齐了：不更新基线的话，
		// 下一次拉取会把同一份分片再当一次新改动。
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_state (entity_kind, entity_id, revision, synced_revision, base_fingerprint, deleted_at, origin_device, updated_at)
			VALUES (?,?,?,?,?,?,?,?)
			ON CONFLICT (entity_kind, entity_id) DO UPDATE SET
				revision = excluded.revision, synced_revision = excluded.synced_revision,
				base_fingerprint = excluded.base_fingerprint, local_dirty = 0,
				updated_at = excluded.updated_at`,
			kind, entityID, body.Revision, body.Revision, shardDigest(body.Payload), body.DeletedAt, body.OriginDevice, now); err != nil {
			return errtext.Wrap("采纳远端内容后更新同步基线失败", err)
		}
	case resolution == "merged":
		// 合并结果按**用户编辑**语义落库：它是本端产生的新内容。
		// 关键一步是**推进修订号**——不推进就会把合并结果写在旧版号上，
		// note_revisions 里同一版号对应两份内容，历史、备份校验与编辑 CAS 全部错位
		// （这正是本仓在别处严格防住的那类错误；用例 TestResolveConflictMergedAdvancesRevision）。
		current, err := getNoteTx(ctx, tx, entityID)
		if err != nil {
			return errtext.Wrap("读取待合并笔记失败", err)
		}
		if current == nil {
			return errors.New("这条笔记已不在本库，无法合并；请刷新后重试")
		}
		nextRevision := current.Revision + 1
		mergedTitle := current.Title
		if mergedBody != "" && mergedBodyTitle != "" {
			mergedTitle = mergedBodyTitle
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE notes SET title = ?, body_md = ?, current_revision = ?, updated_at = ? WHERE id = ?",
			mergedTitle, mergedBody, nextRevision, now, entityID); err != nil {
			return errtext.Wrap("写入合并后的笔记失败", err)
		}
		// append-only：新的那一版单独一行，旧版一行都不删。
		if _, err := tx.ExecContext(ctx, "INSERT INTO note_revisions (note_id, revision, title, body_md, saved_at) VALUES (?,?,?,?,?)",
			entityID, nextRevision, mergedTitle, mergedBody, now); err != nil {
			return errtext.Wrap("写入合并后的笔记修订失败", err)
		}
		if err := rebuildNoteChunks(ctx, tx, entityID, mergedBody, nextRevision); err != nil {
			return errtext.Wrap("重建合并后笔记分块失败", err)
		}
		if err := syncNoteFTS(ctx, tx, entityID, mergedTitle, mergedBody, current.Deleted); err != nil {
			return errtext.Wrap("更新合并后笔记索引失败", err)
		}
		if err := touchSyncStateTx(ctx, tx, "note", entityID, now); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sync_conflicts SET resolved_at = ?, resolution = ? WHERE id = ? AND resolved_at IS NULL`,
		now, resolution, id); err != nil {
		return errtext.Wrap("处理同步冲突失败", err)
	}
	if err := tx.Commit(); err != nil {
		return errtext.Wrap("处理同步冲突失败", err)
	}
	return nil
}

// DisplacedRevision 是用户采用远端时保留的本地版本。
type DisplacedRevision struct {
	ID       int64  `json:"id"`
	NoteID   string `json:"noteId"`
	Revision int64  `json:"revision"`
	Title    string `json:"title"`
	BodyMD   string `json:"bodyMd"`
	SavedAt  int64  `json:"savedAt"`
}

// ListDisplacedRevisions 按保留次序倒序分页。before 为 0 时读取第一页。
func (l *Library) ListDisplacedRevisions(ctx context.Context, before, limit int64) ([]DisplacedRevision, error) {
	if limit <= 0 || limit > 100 {
		limit = 21
	}
	items := make([]DisplacedRevision, 0)
	if !l.writable {
		var exists bool
		err := l.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'sync_displaced_revisions')").Scan(&exists)
		if err != nil || !exists {
			return items, errtext.Wrap("检查被覆盖的笔记修订表失败", err)
		}
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT rowid, note_id, revision, title, body_md, saved_at FROM sync_displaced_revisions
		WHERE (?1 = 0 OR rowid < ?1) ORDER BY rowid DESC LIMIT ?2`, before, limit)
	if err != nil {
		return nil, errtext.Wrap("读取被覆盖的笔记修订失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item DisplacedRevision
		if err := rows.Scan(&item.ID, &item.NoteID, &item.Revision, &item.Title, &item.BodyMD, &item.SavedAt); err != nil {
			return nil, errtext.Wrap("读取被覆盖的笔记修订失败", err)
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取被覆盖的笔记修订失败", rows.Err())
}

// syncConflictPayload 是冲突里两份内容的形状：引擎只比较、不解释字段语义。
type syncConflictPayload struct {
	Kind string          `json:"kind"`
	ID   string          `json:"id"`
	Body json.RawMessage `json:"body"`
}

// readMetaValue 读一条 meta 键；不存在返回 nil 而不是错误
// ——「没配过」是常态，不是故障。
func (l *Library) readMetaValue(ctx context.Context, key string) (*string, error) {
	var value string
	err := l.db.QueryRowContext(ctx, "SELECT value FROM meta WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, errtext.Wrap("读取资料库设置失败", err)
	}
	return &value, nil
}

// newSyncDeviceID 生成设备 id：前缀加 16 位十六进制随机数。
// 不用时间戳做 id——两台机器同一秒初始化会撞。
func newSyncDeviceID() (string, error) {
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", errtext.Wrap("生成设备标识失败", err)
	}
	return "device-" + hex.EncodeToString(raw), nil
}
