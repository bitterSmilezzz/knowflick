package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
)

// 同步引擎（P3-1.2 / P3-1.4）。这一层只做**编排**：
// 从哪取改动、切成什么分片、上传/下载顺序、遇到冲突怎么处置。
// 状态在 sync_state.go，传输在 syncback，内容在这里按实体取材。
//
// 刻意的边界：
//   - 不做加密（P3-3 在上传前做，本层只搬明文）；
//   - 不做自动合并（冲突一律落 sync_conflicts 等人工）；
//   - 不新建序列化格式：分片体直接复用备份的 backupXxx 结构。

// SyncShardName 返回旧版分片名，也是新版内容寻址分片名的前缀。
func SyncShardName(kind, id string, revision int64) string {
	return fmt.Sprintf("%s-%s-r%d", kind, sanitizeShardSegment(id), revision)
}

// sanitizeShardSegment 把 id 里不适合进文件名的字符换掉。
// 用确定性替换而不是哈希：出问题时人能一眼看出是哪个实体。
func sanitizeShardSegment(id string) string {
	const max = 48
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := b.String()
	if len(out) > max {
		// 截断会撞名：补一段短哈希保证唯一。
		sum := sha256.Sum256([]byte(id))
		out = out[:max] + "-" + hex.EncodeToString(sum[:4])
	}
	return out
}

// ParseShardName 从分片名反解出实体与版本。解析不出来就返回 false
// ——远端的杂项文件（如其它工具放的）不该让同步整体失败。
func ParseShardName(name string) (kind, id string, revision int64, ok bool) {
	stem, digest, hasDigest := strings.Cut(name, ".")
	if hasDigest && !isShardDigest(digest) {
		return "", "", 0, false
	}
	name = stem
	i := strings.LastIndex(name, "-r")
	if i <= 0 {
		return "", "", 0, false
	}
	kindAndID := name[:i]
	var err error
	revision, err = parseInt64(name[i+2:])
	if err != nil || revision <= 0 {
		return "", "", 0, false
	}
	j := strings.Index(kindAndID, "-")
	if j <= 0 {
		return "", "", 0, false
	}
	return kindAndID[:j], kindAndID[j+1:], revision, true
}

// ShardNameLess 是拉取顺序的比较规则（**纯函数**，两端必须一致）。
//
// 顺序：kind 升序 → 实体 id 升序 → 修订号**数值**升序；
// 解析不出来的名字排在前面（它们只会被跳过，不影响有效分片的先后）。
//
// 为什么单独抽出来并配黄金向量：桌面原先在 Pull 里内联这段排序，安卓照抄时
// 写成了「先按分片名、再按修订号」——而同一实体的分片名必然各不相同
// （`…-r9.<摘要>` 与 `…-r10.<摘要>`），二级排序永远轮不到，
// 字典序把 r10 排到 r9 前面，旧版被当成与本端分叉的旧版，白记一条假冲突。
// 这条规则只写一份在这里，安卓回放 `sync-shard-order-vectors.json`。
func ShardNameLess(a, b string) bool {
	ka, ia, ra, oka := ParseShardName(a)
	kb, ib, rb, okb := ParseShardName(b)
	if !oka || !okb {
		return !oka && okb
	}
	if ka != kb {
		return ka < kb
	}
	if ia != ib {
		return ia < ib
	}
	return ra < rb
}

// OrderShardNamesForPull 按拉取顺序排列分片名（向量导出与测试用）。
func OrderShardNamesForPull(names []string) []string {
	ordered := append([]string(nil), names...)
	sort.SliceStable(ordered, func(i, j int) bool { return ShardNameLess(ordered[i], ordered[j]) })
	return ordered
}

func parseInt64(text string) (int64, error) {
	return strconv.ParseInt(text, 10, 64)
}

func isShardDigest(text string) bool {
	if len(text) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(text)
	return err == nil
}

func shardDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// 两种「这份分片不该直接写进本库」的情形。它们不是故障，
// 而是内容寻址之后必然会出现的正常态：远端堆着历史版本。
// 用错误值而不是 bool：写入路径在事务里，返回值只有 error 一个通道。
var (
	errStaleShard           = errors.New("远端分片版本低于本端")
	errShardHistoryDiverged = errors.New("远端分片与本地同一修订号的历史不同")
	// errShardDeferred 表示这份分片**暂时**不能应用（它依赖的实体还没同步过来）。
	// 既不能吞掉（会丢数据），也不能让整次拉取失败（会把这一批都卡住）：
	// 不写本库、不记回执，留到依赖到齐后的下一轮再试。
	errShardDeferred = errors.New("远端分片依赖的实体尚未同步")
)

// syncShardBody 是分片的内容：一份实体的序列化 + 它的版本信息。
// 只放这些字段是有意的——分片要能独立理解，不依赖包内其它文件。
type syncShardBody struct {
	Kind         string          `json:"kind"`
	ID           string          `json:"id"`
	Revision     int64           `json:"revision"`
	DeletedAt    *int64          `json:"deletedAt"`
	OriginDevice string          `json:"originDevice"`
	Base         string          `json:"base,omitempty"`
	Payload      json.RawMessage `json:"payload"`
}

// SyncPushResult 是一次上传的回执。
type SyncPushResult struct {
	Uploaded int      `json:"uploaded"`
	Skipped  int      `json:"skipped"`
	Cursor   int64    `json:"cursor"`
	Shards   []string `json:"shards"`
}

// BackfillSyncState 把库里**已经存在但从未登记过**的实体补进同步状态。
//
// 为什么需要它：同步状态是惰性建的（只在写入路径推进）。一个用了半年的老库，
// 所有实体都没有 sync_state 行——首次同步如果不补，Push 会推出 0 条，
// 用户看到「同步成功」而另一台机器什么也没拿到，这是最糟的一种静默失败。
//
// 只在首次同步时调（或显式由用户触发）：每次同步都全库扫一遍会把大库拖慢。
// 返回补了多少条，回执要能说清「这次同步包含了多少既有内容」。
func (l *Library) BackfillSyncState(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	// 只补笔记与素材：它们是目前纳入同步的实体类型（见 shardPayload 的 switch）。
	// 其它类型将来接入时，这里要同步加一行——否则那条类型永远不会被补。
	queries := []struct {
		kind  string
		query string
	}{
		// 回收站里的笔记也要补：**墓碑是同步的一部分**（P3-1.4）。
		// 只补 is_deleted = 0 的话，从备份恢复（或清过 sync_state）后首次同步，
		// 本端已删的笔记永远不会被推成删除，另一端会一直留着它——删除还魂。
		{"note", "SELECT id FROM notes"},
		{"material", "SELECT id FROM materials"},
		{SyncKindNoteFragment, "SELECT note_id FROM note_fragments"},
		{SyncKindLearningGoal, "SELECT id FROM learning_goals"},
		{SyncKindQuestion, "SELECT id FROM questions"},
		{SyncKindFeedSaved, "SELECT id FROM feed_items WHERE state IN ('saved', 'archived')"},
		{SyncKindArtifact, "SELECT id FROM artifacts"},
		{SyncKindTranscript, "SELECT DISTINCT note_id FROM transcript_runs"},
		{SyncKindAttempt, "SELECT id FROM question_attempts"},
	}
	total := 0
	for _, item := range queries {
		rows, err := l.db.QueryContext(ctx, item.query)
		if err != nil {
			return total, errtext.Wrap("读取待补同步状态的实体失败", err)
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return total, errtext.Wrap("读取待补同步状态的实体失败", err)
			}
			ids = append(ids, id)
		}
		rows.Close()
		for _, id := range ids {
			registered, err := l.registerSyncState(ctx, item.kind, id, now)
			if err != nil {
				return total, err
			}
			if registered {
				total++
			}
		}
	}
	return total, nil
}

// registerSyncState 记录既有实体的初始内容，使从同一备份启动的设备能认出共同基线。
func (l *Library) registerSyncState(ctx context.Context, kind, id string, now int64) (bool, error) {
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return false, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var exists bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sync_state WHERE entity_kind = ? AND entity_id = ?)", kind, id).Scan(&exists); err != nil || exists {
		return false, err
	}
	payload, err := shardPayload(ctx, tx, kind, id)
	if err != nil || payload == nil {
		return false, err
	}
	// 已删除的实体必须以墓碑登记：sync_state 的 deleted_at 是「这次改动是删除」的唯一凭据，
	// 分片里的 DeletedAt 也取自它（sync_shard_state.go 的 outgoingShard）。
	// 补登记时漏掉墓碑，远端会把回收站里的实体当成正常内容——同样是删除还魂。
	tombstone, err := entityTombstoneAt(ctx, tx, kind, id)
	if err != nil {
		return false, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO sync_state
		(entity_kind, entity_id, revision, origin_device, updated_at, base_fingerprint, deleted_at)
		VALUES (?,?,1,?,?,?,?)`, kind, id, device, now, shardDigest(payload), tombstone)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

// entityTombstoneAt 读内容表里实体自己的删除时间，供回填同步状态时写墓碑。
//
// 为什么从内容表读而不是从 sync_state 读：这条路径正是给「还没有 sync_state 行」的
// 实体补登记，墓碑只能来自实体自身（notes.is_deleted/deleted_at、
// materials.is_deleted/deleted_at）。没有删除时间的旧库用 updated_at 兜底——
// 宁可把墓碑时间记早一点，也不能记成空：空的墓碑等于「没删」。
func entityTombstoneAt(ctx context.Context, tx *sql.Tx, kind, id string) (*int64, error) {
	switch kind {
	case "note":
		note, err := getNoteTx(ctx, tx, id)
		if err != nil || note == nil {
			return nil, err
		}
		if !note.Deleted {
			return nil, nil
		}
		if note.DeletedAt != nil {
			return note.DeletedAt, nil
		}
		at := note.UpdatedAt
		return &at, nil
	case "material":
		var isDeleted int
		var deletedAt sql.NullInt64
		var updatedAt int64
		err := tx.QueryRowContext(ctx,
			"SELECT is_deleted, deleted_at, updated_at FROM materials WHERE id = ?", id).
			Scan(&isDeleted, &deletedAt, &updatedAt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, errtext.Wrap("读取素材删除态失败", err)
		}
		if isDeleted == 0 {
			return nil, nil
		}
		if deletedAt.Valid {
			at := deletedAt.Int64
			return &at, nil
		}
		return &updatedAt, nil
	default:
		return nil, nil
	}
}

// Push 把自 sinceSeq 以来的改动推到适配器。
//
// 「跳过」的判定：远端已经有同名的分片（同实体同版本）。不重复上传是同步而不是备份的
// 关键差别——备份每次都传全量，同步只传变化。
func (l *Library) Push(ctx context.Context, adapter syncback.Adapter, sinceSeq int64, now int64) (SyncPushResult, error) {
	var result SyncPushResult
	if !l.writable {
		return result, ErrReadOnly
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return result, err
	}
	if err := l.AssertSyncDeviceAllowed(ctx, device); err != nil {
		return result, err
	}
	changes, err := l.ChangesSince(ctx, sinceSeq)
	if err != nil {
		return result, err
	}
	remote, err := adapter.List(ctx, "")
	if err != nil {
		return result, errtext.Wrap("列举远端分片失败", err)
	}
	existing := map[string]bool{}
	for _, ref := range remote.Objects {
		existing[ref.Name] = true
	}
	maxSeq := sinceSeq
	for _, item := range changes {
		if item.LocalSeq > maxSeq {
			maxSeq = item.LocalSeq
		}
		body, err := l.outgoingShard(ctx, item, device, false)
		if err != nil {
			return result, err
		}
		if body == nil {
			result.Skipped++
			continue
		}
		data, err := json.Marshal(body)
		if err != nil {
			return result, errtext.Wrap("编码同步分片失败", err)
		}
		name := SyncShardName(body.Kind, body.ID, body.Revision) + "." + shardDigest(data)
		if !existing[name] {
			if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, data); err != nil {
				return result, err
			}
			result.Uploaded++
			result.Shards = append(result.Shards, name)
		} else {
			result.Skipped++
		}
		if err := l.acknowledgePush(ctx, item.LocalSeq, name, *body); err != nil {
			return result, err
		}
	}
	result.Cursor = maxSeq
	// 更新本机游标：下次不必重新列举已推过的分片。
	if err := l.setDeviceCursor(ctx, device, fmt.Sprintf("%d", maxSeq), now); err != nil {
		return result, err
	}
	return result, nil
}

// SyncPullResult 是一次拉取的回执。
type SyncPullResult struct {
	Applied   int      `json:"applied"`
	Skipped   int      `json:"skipped"`
	Conflicts int      `json:"conflicts"`
	Shards    []string `json:"shards"`
}

// Pull 先保存回退快照，再按同步修订顺序处理分片。同一修订的不同内容保留为独立分片。
func (l *Library) Pull(ctx context.Context, adapter syncback.Adapter, now int64) (SyncPullResult, error) {
	result := SyncPullResult{Shards: []string{}}
	if !l.writable {
		return result, ErrReadOnly
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return result, err
	}
	if err := l.AssertSyncDeviceAllowed(ctx, device); err != nil {
		return result, err
	}
	page, err := adapter.List(ctx, "")
	if err != nil {
		return result, errtext.Wrap("列举远端分片失败", err)
	}
	// WebDAV 的字典序会把 r10 排在 r9 前面。同一实体按数值从旧到新处理。
	// 规则本体在 ShardNameLess（纯函数），安卓靠黄金向量回放同一套。
	// 快照**懒写**：只有真的会改本地库（应用或记冲突）时才写。
	//
	// 早先的条件是 `len(page.Objects) > 0`，但分片是内容寻址的、远端永不删除，
	// 这个条件恒真——每次同步（甚至每次打开应用触发的拉取）都会写一份，
	// 5 份轮转几分钟就被空闲同步耗尽；等真需要回退时，有用的那几份早被挤掉了，
	// 正好废掉这个功能存在的理由。
	snapshotWritten := false
	ensureSnapshot := func() error {
		if snapshotWritten {
			return nil
		}
		if _, err := l.WriteMergeSnapshot(ctx, l.dir, now); err != nil {
			// 写不出快照就中止合并：宁可这次不同步，也不让人在没有回退点的情况下继续。
			return err
		}
		snapshotWritten = true
		return nil
	}
	ordered := append([]syncback.ObjectRef(nil), page.Objects...)
	sort.SliceStable(ordered, func(i, j int) bool {
		return ShardNameLess(ordered[i].Name, ordered[j].Name)
	})
	for _, ref := range ordered {
		kind, id, revision, ok := ParseShardName(ref.Name)
		if !ok {
			result.Skipped++
			continue
		}
		data, err := adapter.Download(ctx, ref)
		if errors.Is(err, syncback.ErrNotFound) {
			// 列举与下载之间被删掉了：正常竞态，跳过。
			result.Skipped++
			continue
		}
		if err != nil {
			return result, err
		}
		var body syncShardBody
		if err := json.Unmarshal(data, &body); err != nil {
			return result, fmt.Errorf("同步分片 %s 内容无法解析", ref.Name)
		}
		_, digest, hasDigest := strings.Cut(ref.Name, ".")
		if body.Kind != kind || sanitizeShardSegment(body.ID) != id || body.ID == "" || body.Revision != revision ||
			(hasDigest && digest != shardDigest(data)) || (body.Base != "" && (!hasDigest || !isShardDigest(body.Base))) {
			return result, fmt.Errorf("同步分片 %s 的内容与文件名不一致", ref.Name)
		}
		applied, conflict, err := l.applyShard(ctx, ref.Name, body, now, ensureSnapshot)
		if errors.Is(err, errShardDeferred) {
			result.Skipped++
			continue
		}
		if err != nil {
			return result, err
		}
		switch {
		case conflict:
			result.Conflicts++
		case applied:
			result.Applied++
			result.Shards = append(result.Shards, ref.Name)
		default:
			result.Skipped++
		}
	}
	// 一次拉取裁一次，而不是每写一条回执就 DELETE：
	// 重放保护只需要「表别无限长大」，常态下这里连 DELETE 都不会发（未超上限）。
	if err := l.pruneSeenShardsOnce(ctx); err != nil {
		return result, err
	}
	return result, nil
}

// pruneSeenShardsOnce 在独立事务里裁剪回执表。
// 裁剪失败不该让整次同步失败：回执只是加速信息，多留几条不影响正确性。
func (l *Library) pruneSeenShardsOnce(ctx context.Context) error {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil
	}
	if err := pruneSeenShards(ctx, tx); err != nil {
		_ = tx.Rollback()
		return nil
	}
	if err := tx.Commit(); err != nil {
		return nil
	}
	return nil
}

// shardPayload 取一个实体的可同步内容。
func shardPayload(ctx context.Context, tx *sql.Tx, kind, id string) (json.RawMessage, error) {
	switch kind {
	case "note":
		note, err := getNoteTx(ctx, tx, id)
		if err != nil || note == nil {
			return nil, err
		}
		fields := []string{}
		if err := json.Unmarshal([]byte(tagsOf(*note)), &fields); err != nil {
			return nil, errtext.Wrap("读取笔记标签失败", err)
		}
		if fields == nil {
			fields = []string{}
		}
		return json.Marshal(backupNote{
			ID: note.ID, Title: note.Title, BodyMD: note.Body, Notebook: note.Notebook,
			Tags: fields, IsPinned: note.Pinned, IsFavorite: note.Favorite,
			ArchivedAt: note.ArchivedAt, SourceMaterialID: note.SourceMaterialID,
			CurrentRevision: note.Revision, CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
			IsDeleted: note.Deleted, DeletedAt: note.DeletedAt, ExcludeFromProfile: note.ExcludeFromProfile,
		})
	case "material":
		rows, err := tx.QueryContext(ctx,
			"SELECT id, source_type, title, source_url, raw_text, cleaned_markdown, content_hash, media_path, media_size_bytes, metadata_json, inbox_status, created_at, updated_at FROM materials WHERE id = ?", id)
		if err != nil {
			return nil, errtext.Wrap("读取素材失败", err)
		}
		defer rows.Close()
		if !rows.Next() {
			return nil, rows.Err()
		}
		var out backupMaterial
		err = rows.Scan(&out.ID, &out.SourceType, &out.Title, &out.SourceURL, &out.RawText,
			&out.CleanedMarkdown, &out.ContentHash, &out.MediaPath, &out.MediaSizeBytes,
			&out.MetadataJSON, &out.InboxStatus, &out.CreatedAt, &out.UpdatedAt)
		if err != nil {
			return nil, errtext.Wrap("读取素材失败", err)
		}
		return json.Marshal(out)
	default:
		if payload, handled, err := syncedShardPayload(ctx, tx, kind, id); handled {
			return payload, err
		}
		// 尚未纳入同步的实体类型：不猜它的形状，如实报出来。
		// 静默返回空体会让远端存一堆无法解释的分片。
		return nil, fmt.Errorf("暂不支持同步实体类型 %s", kind)
	}
}

// applyRemoteNote 把远端分片里的笔记**原样**写进本库（含删除态、修订号、时间）。
//
// 为什么不用 Upsert：那是「用户编辑」语义——新建硬写 rev 1、更新再 +1，
// 两端版本永远对不上。同步与备份恢复都属「搬运既有内容」，必须保留原版本号
// （与 restoreNoteRaw / RestoreNoteWithHistory 同一口径，也是审计 KF-003 的教训）。
//
// 删除态必须一起写：远端说这篇在回收站里，本端就不能留在主列表。
// 旧实现丢掉了 is_deleted/deleted_at，另一端的删除永远传不过来。
func applyRemoteNote(ctx context.Context, tx *sql.Tx, note backupNote, revision int64) error {
	return applyRemoteNoteForce(ctx, tx, note, revision, false)
}

// applyRemoteNoteForce 是 applyRemoteNote 的显式选择版本。
//
// 为什么要这个开关：拉取是**自动**应用远端分片，遇到「同一修订号历史不同」
// 必须停下并记为冲突——那是对的。但用户在冲突面板点了「采用远端」，
// 那是**他明确的选择**，此时仍按拉取的保护拒绝，用户会永远处理不掉这条冲突
// （实测就是这样：点「采用远端」报「远端分片与本地同一修订号的历史不同」）。
//
// 强制模式下仍然保留**一条**底线：不能把笔记修订号改小。改小会让历史表、
// 备份校验与编辑 CAS 全部错位，而用户点「采用远端」要的是内容，不是版本倒退。
func applyRemoteNoteForce(ctx context.Context, tx *sql.Tx, note backupNote, revision int64, force bool) error {
	if revision < 1 {
		revision = 1
	}
	// 拉取（自动应用）要挡住两类会破坏本地语义的写入；
	// 用户显式「采用远端」时由 force 放行，但仍不许把修订号改小——
	// 改小会让历史表、备份校验与编辑 CAS 全部错位。
	var current sql.NullInt64
	err := tx.QueryRowContext(ctx, "SELECT current_revision FROM notes WHERE id = ?", note.ID).Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return errtext.Wrap("检查本地笔记失败", err)
	}
	if current.Valid && revision < current.Int64 {
		if !force {
			// 修订号倒退会破坏历史，将该分片交给拉取流程保留为冲突。
			return errStaleShard
		}
		revision = current.Int64
	}
	if !force {
		var title, markdown string
		err = tx.QueryRowContext(ctx, "SELECT title, body_md FROM note_revisions WHERE note_id = ? AND revision = ?", note.ID, revision).Scan(&title, &markdown)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return errtext.Wrap("检查笔记历史失败", err)
		}
		if err == nil && (title != note.Title || markdown != note.BodyMD) {
			// 同一修订号在库里已有不同内容：写进去会让 note_revisions 出现
			// 「同一版号两份内容」，历史、备份校验与编辑 CAS 全部错位。
			// 交给调用方记为冲突（而不是让整次同步失败）。
			return errShardHistoryDiverged
		}
	}
	// 显式选择「采用远端」时，本端那一版的历史行**不删**：note_revisions 是 append-only。
	//
	// 但这里有个必须解决的冲突：备份校验要求「当前修订那一版的历史行与当前态一致」
	// （backup.go validateRevisions），而同版号保留原行会让它不一致——
	// 实测表现是「采用远端」当场看不出问题，下一次导出备份直接失败。
	//
	// 解法：把被覆盖的那一版历史行先原样挪进 sync_displaced_revisions，
	// 再把这一版写成远端内容。历史一行都没丢（挪走而不是删掉），
	// 当前态与当前修订那一版也就一致了。
	// 被挪走的行仍未纳入备份/导出：这是已知缺口，记在 P3 规格里，不要假设它已覆盖。

	// 删历史违反契约（NOTES_MODEL「修订历史 append-only」），而且用户点「采用远端」
	// 想要的是内容，不是抹掉自己的历史。
	// 同版号已有不同内容时，下面那条 INSERT OR IGNORE 会保留**原来那一行**——
	// 这是有意的：历史记的是「当时写下的内容」，不该被后来的取舍改写。
	// 代价要如实说清：此时 current_revision 那一版的历史行与当前内容不一致。
	// 这是「采纳远端」这个动作本身的语义（把对端的内容覆盖过来），
	// 而不是可以消除的 bug；要两边都留就该走「已人工合并」。
	if !current.Valid {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO notes (id, title, body_md, notebook, tags_json, is_pinned, is_favorite,
				archived_at, source_material_id, current_revision, created_at, updated_at,
				is_deleted, deleted_at, exclude_from_profile)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			note.ID, note.Title, note.BodyMD, note.Notebook, tagsJSONOf(note.Tags),
			note.IsPinned, note.IsFavorite, note.ArchivedAt, note.SourceMaterialID, revision,
			note.CreatedAt, note.UpdatedAt, boolInt(note.IsDeleted), note.DeletedAt, note.ExcludeFromProfile); err != nil {
			return errtext.Wrap("写入远端笔记失败", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE notes SET title=?2, body_md=?3, notebook=?4, tags_json=?5, is_pinned=?6,
				is_favorite=?7, archived_at=?8, source_material_id=?9, current_revision=?10,
				updated_at=?11, is_deleted=?12, deleted_at=?13, exclude_from_profile=?14
			WHERE id=?1`,
			note.ID, note.Title, note.BodyMD, note.Notebook, tagsJSONOf(note.Tags),
			note.IsPinned, note.IsFavorite, note.ArchivedAt, note.SourceMaterialID, revision,
			note.UpdatedAt, boolInt(note.IsDeleted), note.DeletedAt, note.ExcludeFromProfile); err != nil {
			return errtext.Wrap("写入远端笔记失败", err)
		}
	}
	// 修订历史照备份的规矩补一行：同步搬来的版本也该能从历史里找回来。
	if force {
		// 挪走同版号的旧历史行（不是删掉：见上面那段注释）。只在强制模式做，
		// 拉取路径本来就会被 errShardHistoryDiverged 挡住，到不了这里。
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_displaced_revisions (note_id, revision, title, body_md, saved_at)
			SELECT h.note_id, h.revision, h.title, h.body_md, h.saved_at FROM note_revisions h
			WHERE h.note_id = ? AND h.revision = ? AND (h.title <> ? OR h.body_md <> ?)
			AND NOT EXISTS (SELECT 1 FROM sync_displaced_revisions d WHERE d.note_id = h.note_id AND d.revision = h.revision)`,
			note.ID, revision, note.Title, note.BodyMD); err != nil {
			return errtext.Wrap("移出被覆盖的笔记修订失败", err)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM note_revisions WHERE note_id = ? AND revision = ? AND (title <> ? OR body_md <> ?)",
			note.ID, revision, note.Title, note.BodyMD); err != nil {
			return errtext.Wrap("移出被覆盖的笔记修订失败", err)
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO note_revisions (note_id, revision, title, body_md, saved_at) VALUES (?,?,?,?,?)",
		note.ID, revision, note.Title, note.BodyMD, note.UpdatedAt); err != nil {
		return errtext.Wrap("写入远端笔记修订失败", err)
	}
	if err := rebuildNoteChunks(ctx, tx, note.ID, note.BodyMD, revision); err != nil {
		return errtext.Wrap("重建远端笔记分块失败", err)
	}
	if note.IsDeleted {
		if _, err := tx.ExecContext(ctx, "DELETE FROM fts_note_chunks WHERE note_id = ?", note.ID); err != nil {
			return errtext.Wrap("移除已删除笔记的索引失败", err)
		}
	}
	if err := syncNoteFTS(ctx, tx, note.ID, note.Title, note.BodyMD, note.IsDeleted); err != nil {
		return errtext.Wrap("更新远端笔记索引失败", err)
	}
	return nil
}

// tagsJSONOf 把 ["a","b"] 编成 notes.tags_json 需要的字符串数组。
// 编码失败时返回空数组：标签是附加信息，不该让整篇笔记写不进去。
func tagsJSONOf(tags []string) string {
	if tags == nil {
		return "[]"
	}
	encoded, err := json.Marshal(tags)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

// applyShardPayload 把远端分片写进本库。
func applyShardPayload(ctx context.Context, tx *sql.Tx, body syncShardBody) error {
	return applyShardPayloadForce(ctx, tx, body, false)
}

// applyShardPayloadForce 的 force 只影响笔记：素材是整行覆盖，本来就没有历史语义。
func applyShardPayloadForce(ctx context.Context, tx *sql.Tx, body syncShardBody, force bool) error {
	switch body.Kind {
	case "note":
		var note backupNote
		if err := json.Unmarshal(body.Payload, &note); err != nil {
			return errtext.Wrap("解析远端笔记失败", err)
		}
		if note.ID != body.ID {
			return errors.New("远端笔记标识与分片不一致")
		}
		revision := note.CurrentRevision
		if revision < 1 {
			revision = body.Revision
		}
		return applyRemoteNoteForce(ctx, tx, note, revision, force)
	case "material":
		var item backupMaterial
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return errtext.Wrap("解析远端素材失败", err)
		}
		// 素材用 INSERT OR REPLACE 而不是走素材业务的写入路径：
		// 业务路径会重建索引、写事件，那是「用户新建素材」的语义；
		// 同步是「把远端已有的行原样搬过来」，多出来的副作用会污染本机。
		if item.ID != body.ID {
			return errors.New("远端素材标识与分片不一致")
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO materials (id, source_type, title, source_url, raw_text, cleaned_markdown,
				content_hash, media_path, media_size_bytes, metadata_json, inbox_status, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET
				title = excluded.title, source_url = excluded.source_url, raw_text = excluded.raw_text,
				cleaned_markdown = excluded.cleaned_markdown, content_hash = excluded.content_hash,
				media_path = excluded.media_path, media_size_bytes = excluded.media_size_bytes,
				metadata_json = excluded.metadata_json, inbox_status = excluded.inbox_status,
				updated_at = excluded.updated_at`,
			item.ID, item.SourceType, item.Title, item.SourceURL, item.RawText, item.CleanedMarkdown,
			item.ContentHash, item.MediaPath, item.MediaSizeBytes, item.MetadataJSON, item.InboxStatus,
			item.CreatedAt, item.UpdatedAt)
		if err != nil {
			return errtext.Wrap("写入远端素材失败", err)
		}
		return nil
	default:
		if handled, err := applySyncedShardPayload(ctx, tx, body); handled {
			return err
		}
		return fmt.Errorf("暂不支持应用同步实体类型 %s", body.Kind)
	}
}

// DeviceCursor 返回该设备上次推到的全局序号。
//
// 游标存在 sync_devices.last_cursor（不透明字符串），这里只解析成本地序号；
// 解析失败按 0 处理：从头推是安全的——远端同名分片会被跳过，最多多列一次。
func (l *Library) DeviceCursor(ctx context.Context, device string) int64 {
	var cursor sql.NullString
	err := l.db.QueryRowContext(ctx, "SELECT last_cursor FROM sync_devices WHERE id = ?", device).Scan(&cursor)
	if err != nil || !cursor.Valid || cursor.String == "" {
		return 0
	}
	value, err := parseInt64(cursor.String)
	if err != nil {
		return 0
	}
	return value
}

// setDeviceCursor 记下本机推到的序号。
func (l *Library) setDeviceCursor(ctx context.Context, device, cursor string, now int64) error {
	_, err := l.db.ExecContext(ctx,
		"UPDATE sync_devices SET last_cursor = ?, last_seen_at = ? WHERE id = ?", cursor, now, device)
	if err != nil {
		return errtext.Wrap("更新同步游标失败", err)
	}
	return nil
}
