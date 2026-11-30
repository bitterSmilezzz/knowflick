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

// SyncShardName 是分片的命名规则：kind/id/revision。
//
// 为什么名字里带 revision：远端只需要「同一实体不同版本共存」，
// 引擎按名字就能判断「远端有没有这个版本」，不必先下载对比。
// 为什么扁平（不带子目录）：WebDAV 适配器用 Depth:1 列举，
// 带子目录的分片会从列举里消失（已在 syncback 测试里钉住）。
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
	i := strings.LastIndex(name, "-r")
	if i <= 0 {
		return "", "", 0, false
	}
	kindAndID := name[:i]
	var err error
	revision, err = parseInt64(name[i+2:])
	if err != nil {
		return "", "", 0, false
	}
	j := strings.Index(kindAndID, "-")
	if j <= 0 {
		return "", "", 0, false
	}
	return kindAndID[:j], kindAndID[j+1:], revision, true
}

func parseInt64(text string) (int64, error) {
	if text == "" {
		return 0, errors.New("空数字")
	}
	var n int64
	for _, ch := range text {
		if ch < '0' || ch > '9' {
			return 0, errors.New("不是数字")
		}
		n = n*10 + int64(ch-'0')
	}
	return n, nil
}

// syncShardBody 是分片的内容：一份实体的序列化 + 它的版本信息。
// 只放这些字段是有意的——分片要能独立理解，不依赖包内其它文件。
type syncShardBody struct {
	Kind         string          `json:"kind"`
	ID           string          `json:"id"`
	Revision     int64           `json:"revision"`
	DeletedAt    *int64          `json:"deletedAt"`
	OriginDevice string          `json:"originDevice"`
	Payload      json.RawMessage `json:"payload"`
}

// SyncPushResult 是一次上传的回执。
type SyncPushResult struct {
	Uploaded int   `json:"uploaded"`
	Skipped  int   `json:"skipped"`
	Cursor   int64 `json:"cursor"`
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
		{"note", "SELECT id FROM notes WHERE is_deleted = 0"},
		{"material", "SELECT id FROM materials"},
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
			// 已有行就跳过：补的是「从没登记过」的，不覆盖已有版本。
			var exists int
			if err := l.db.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM sync_state WHERE entity_kind = ? AND entity_id = ?", item.kind, id).Scan(&exists); err != nil {
				return total, errtext.Wrap("检查同步状态失败", err)
			}
			if exists > 0 {
				continue
			}
			if _, err := l.TouchSyncState(ctx, item.kind, id, now); err != nil {
				return total, err
			}
			total++
		}
	}
	return total, nil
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
		name := SyncShardName(item.EntityKind, item.EntityID, item.Revision)
		if existing[name] {
			result.Skipped++
			continue
		}
		payload, err := l.shardPayload(ctx, item)
		if err != nil {
			// 取不到内容（例如实体已被物理删除）不是整次失败：
			// 记进跳过并在最后如实报告，别让一条坏实体挡住其它所有改动。
			result.Skipped++
			continue
		}
		body := syncShardBody{
			Kind: item.EntityKind, ID: item.EntityID, Revision: item.Revision,
			DeletedAt: item.DeletedAt, OriginDevice: item.OriginDevice, Payload: payload,
		}
		data, err := json.Marshal(body)
		if err != nil {
			return result, errtext.Wrap("编码同步分片失败", err)
		}
		if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, data); err != nil {
			return result, err
		}
		result.Uploaded++
		result.Shards = append(result.Shards, name)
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

// Pull 从适配器拉取远端分片并落库。
//
// 冲突判定用**每实体 revision**（不是全局序号）：远端该实体版本与本端不同、且两边都非空，
// 就是冲突，落 sync_conflicts 等人工合并——**不静默选一边**。
// 这是同步与备份策略的关键差别：备份冲突保本库值，同步两边都是活数据。
//
// 会先写一份合并前快照（P3-1.5）：快照写不出来就**中止合并**，
// 不让人在「没有回退点」的情况下继续。见 WriteMergeSnapshot。
func (l *Library) Pull(ctx context.Context, adapter syncback.Adapter, now int64) (SyncPullResult, error) {
	var result SyncPullResult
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
	// 只在**真的会应用**东西时写快照：空拉取（远端没有新分片）不该产生快照，
	// 否则同步空闲时也会一天轮转掉好几份，用户真想回退时发现有用的那份已经被挤掉了。
	if len(page.Objects) > 0 {
		if _, err := l.WriteMergeSnapshot(ctx, l.dir, now); err != nil {
			// 写不出快照就中止合并：宁可这次不同步，也不让人在没有回退点的情况下继续。
			return result, err
		}
	}
	for _, ref := range page.Objects {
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
		if body.Kind != kind || body.ID != id || body.Revision != revision {
			// 名字与内容不一致：要么被改过，要么命名规则漂移。两种都不该应用。
			return result, fmt.Errorf("同步分片 %s 的内容与文件名不一致", ref.Name)
		}
		applied, conflict, err := l.applyShard(ctx, device, body, now)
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
	return result, nil
}

// applyShard 把一份远端分片落到本库。返回 (是否应用, 是否冲突)。
//
// 三种态：
//   - 本端没有该实体 → 直接应用；
//   - 本端有且版本相同 → 跳过（已经同步过）；
//   - 本端有且版本不同 → 冲突，落 sync_conflicts，本端数据不动。
func (l *Library) applyShard(ctx context.Context, device string, body syncShardBody, now int64) (bool, bool, error) {
	var localRev int64
	var localDeleted sql.NullInt64
	err := l.db.QueryRowContext(ctx,
		"SELECT revision, deleted_at FROM sync_state WHERE entity_kind = ? AND entity_id = ?",
		body.Kind, body.ID).Scan(&localRev, &localDeleted)
	if errors.Is(err, sql.ErrNoRows) {
		// 没有同步状态行有两种可能，必须分清楚：
		//   ① 本端真的没有这个实体 → 直接应用；
		//   ② 本端有实体但从未登记同步状态（老库、或这台机器一直没同步过）
		//      → **不能当成新建**，那会把用户本机的内容覆盖掉。
		// 判据是实体本身在不在，不是同步状态行在不在。
		exists, err := l.entityExists(ctx, body.Kind, body.ID)
		if err != nil {
			return false, false, err
		}
		if !exists {
			if err := l.applyShardPayload(ctx, body); err != nil {
				return false, false, err
			}
			if _, err := l.TouchSyncState(ctx, body.Kind, body.ID, now); err != nil {
				return false, false, err
			}
			return true, false, nil
		}
		// 本端有内容却没有同步状态：按冲突处理，保留本端数据等人工决定。
		// 这种情况在老库首次收到远端数据时非常真实。
		return l.recordConflict(ctx, body, 0, "", now)
	}
	if err != nil {
		return false, false, errtext.Wrap("读取本端同步状态失败", err)
	}
	if localRev == body.Revision {
		return false, false, nil
	}
	// 版本不同 → 冲突。即使远端版本更高也不覆盖：用户可能在远端同步之后又改过本端，
	// 「谁晚谁赢」要靠不可信的时钟，而覆盖是删掉用户当前的工作。
	remoteJSON, err := json.Marshal(body)
	if err != nil {
		return false, false, errtext.Wrap("编码远端分片失败", err)
	}
	localJSON, err := l.shardPayload(ctx, SyncState{
		EntityKind: body.Kind, EntityID: body.ID, Revision: localRev,
	})
	if err != nil {
		localJSON = json.RawMessage(`null`)
	}
	conflict := SyncConflict{
		ID:         fmt.Sprintf("conflict-%s-%s-%d", body.Kind, sanitizeShardSegment(body.ID), body.Revision),
		EntityKind: body.Kind,
		EntityID:   body.ID,
		LocalJSON:  string(localJSON),
		RemoteJSON: string(remoteJSON),
		LocalRev:   localRev,
		RemoteRev:  body.Revision,
		DetectedAt: now,
	}
	if err := l.RecordSyncConflict(ctx, conflict); err != nil {
		return false, false, err
	}
	return false, true, nil
}

// entityExists 判断本库是否已经有这个实体。
// 不看 sync_state——同步状态是附加书，不是实体存在的依据。
func (l *Library) entityExists(ctx context.Context, kind, id string) (bool, error) {
	tables := map[string]string{"note": "notes", "material": "materials"}
	table, ok := tables[kind]
	if !ok {
		return false, fmt.Errorf("暂不支持同步实体类型 %s", kind)
	}
	var count int
	if err := l.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&count); err != nil {
		return false, errtext.Wrap("检查实体是否存在失败", err)
	}
	return count > 0, nil
}

// recordConflict 落一条冲突并返回 (未应用, 是冲突)。
func (l *Library) recordConflict(ctx context.Context, body syncShardBody, localRev int64, localJSON string, now int64) (bool, bool, error) {
	remoteJSON, err := json.Marshal(body)
	if err != nil {
		return false, false, errtext.Wrap("编码远端分片失败", err)
	}
	conflict := SyncConflict{
		ID:         fmt.Sprintf("conflict-%s-%s-%d", body.Kind, sanitizeShardSegment(body.ID), body.Revision),
		EntityKind: body.Kind,
		EntityID:   body.ID,
		LocalJSON:  localJSON,
		RemoteJSON: string(remoteJSON),
		LocalRev:   localRev,
		RemoteRev:  body.Revision,
		DetectedAt: now,
	}
	if err := l.RecordSyncConflict(ctx, conflict); err != nil {
		return false, false, err
	}
	return false, true, nil
}

// shardPayload 取一个实体的可同步内容。
func (l *Library) shardPayload(ctx context.Context, item SyncState) (json.RawMessage, error) {
	switch item.EntityKind {
	case "note":
		note, err := l.get(ctx, item.EntityID)
		if err != nil {
			return nil, err
		}
		if note == nil {
			return nil, errors.New("实体不存在")
		}
		var fields []string
		if decoded := json.Unmarshal([]byte(tagsOf(*note)), &fields); decoded == nil {
			_ = decoded
		}
		return json.Marshal(backupNote{
			ID: note.ID, Title: note.Title, BodyMD: note.Body, Notebook: note.Notebook,
			Tags: fields, IsPinned: note.Pinned, IsFavorite: note.Favorite,
			ArchivedAt: note.ArchivedAt, SourceMaterialID: note.SourceMaterialID,
			CurrentRevision: note.Revision, CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt,
			IsDeleted: note.Deleted, DeletedAt: note.DeletedAt, ExcludeFromProfile: note.ExcludeFromProfile,
		})
	case "material":
		rows, err := l.db.QueryContext(ctx,
			"SELECT id, source_type, title, source_url, raw_text, cleaned_markdown, content_hash, media_path, media_size_bytes, metadata_json, inbox_status, created_at, updated_at FROM materials WHERE id = ?", item.EntityID)
		if err != nil {
			return nil, errtext.Wrap("读取素材失败", err)
		}
		defer rows.Close()
		if !rows.Next() {
			return nil, errors.New("实体不存在")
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
		// 尚未纳入同步的实体类型：不猜它的形状，如实报出来。
		// 静默返回空体会让远端存一堆无法解释的分片。
		return nil, fmt.Errorf("暂不支持同步实体类型 %s", item.EntityKind)
	}
}

// applyShardPayload 把远端分片写进本库。
func (l *Library) applyShardPayload(ctx context.Context, body syncShardBody) error {
	switch body.Kind {
	case "note":
		var note backupNote
		if err := json.Unmarshal(body.Payload, &note); err != nil {
			return errtext.Wrap("解析远端笔记失败", err)
		}
		existing, err := l.get(ctx, note.ID)
		if err != nil {
			return err
		}
		// TagsJSON 由 tagsOf 的逆操作构造：把 []string 编回 JSON 字符串。
		tagsJSON, err := json.Marshal(note.Tags)
		if err != nil {
			return errtext.Wrap("编码远端笔记标签失败", err)
		}
		base := int64(0)
		if existing != nil {
			// 本端有同实体但版本不同：交给冲突流程（走到这里说明调用方已判过）。
			base = existing.Revision
		}
		_, err = l.Upsert(ctx, Note{
			ID: note.ID, Title: note.Title, Body: note.BodyMD, Notebook: note.Notebook,
			TagsJSON: string(tagsJSON), Pinned: note.IsPinned, Favorite: note.IsFavorite,
			ArchivedAt: note.ArchivedAt, SourceMaterialID: note.SourceMaterialID,
			ExcludeFromProfile: note.ExcludeFromProfile,
		}, base, body.Revision)
		return err
	case "material":
		var item backupMaterial
		if err := json.Unmarshal(body.Payload, &item); err != nil {
			return errtext.Wrap("解析远端素材失败", err)
		}
		// 素材用 INSERT OR REPLACE 而不是走素材业务的写入路径：
		// 业务路径会重建索引、写事件，那是「用户新建素材」的语义；
		// 同步是「把远端已有的行原样搬过来」，多出来的副作用会污染本机。
		_, err := l.db.ExecContext(ctx, `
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

// SyncSortShards 把分片名按 kind、id、版本排序——
// 下载端按这个顺序应用，同一实体的多个版本会先旧后新，便于冲突判定只对最新一次生效。
func SyncSortShards(names []string) {
	sort.SliceStable(names, func(i, j int) bool { return names[i] < names[j] })
}
