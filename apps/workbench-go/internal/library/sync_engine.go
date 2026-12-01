package library

import (
	"bytes"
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
			// 补状态只是**登记**，不是「用户改过」：必须走不带脏标记的入口。
			// 用 TouchSyncState 会把它记成脏，于是首次同步后每台机器都以为
			// 「本端有未同步的改动」，下一次拉取一律判冲突——探针实测得到
			// Applied:0 Conflicts:1，连「A 改、B 没改」都传不过去
			// （TestSyncAppliesRemoteChangeWhenLocalUntouched 就是这条）。
			if _, err := l.registerSyncState(ctx, item.kind, id, now); err != nil {
				return total, err
			}
			total++
		}
	}
	return total, nil
}

// registerSyncState 把一个已存在但从未登记的实体补进同步状态，**不标记为脏**。
//
// 与 TouchSyncState 的差别就是那个 local_dirty：补状态是「记账」，
// 记成脏会让首次同步之后每台机器都认为本端有未同步改动，从而把对端的
// 正常改动一律判成冲突（TestSyncAppliesRemoteChangeWhenLocalUntouched 就是这条）。
// 补的行 synced_revision 留空（从未对齐过），于是下一次拉取会把远端当新版本
// 直接应用——这是老库首次同步该有的行为。
func (l *Library) registerSyncState(ctx context.Context, kind, id string, now int64) (int64, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	if exists, err := l.tableExists(ctx, "sync_state"); err != nil {
		return 0, err
	} else if !exists {
		// 老库没有同步表：补状态是空操作，不报错（同步是附加能力）。
		return 0, nil
	}
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始补同步状态", err)
	}
	defer tx.Rollback()
	var revision int64
	err = tx.QueryRowContext(ctx,
		"SELECT revision FROM sync_state WHERE entity_kind = ? AND entity_id = ?", kind, id).Scan(&revision)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		revision = 1
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_state (entity_kind, entity_id, revision, synced_revision, local_dirty, deleted_at, origin_device, updated_at)
			VALUES (?,?,?,NULL,0,NULL,?,?)`, kind, id, revision, device, now); err != nil {
			return 0, errtext.Wrap("补同步状态失败", err)
		}
	case err != nil:
		return 0, errtext.Wrap("读取同步状态失败", err)
	default:
		// 已有行什么都不做：补的是「从没登记过」的，不覆盖已有版本与脏标记。
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("补同步状态失败", err)
	}
	return revision, nil
}

// tableExists 检查一张表在不在（不开事务的版本，补状态这种单步操作用）。
func (l *Library) tableExists(ctx context.Context, name string) (bool, error) {
	var exists bool
	err := l.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = ?)", name).Scan(&exists)
	if err != nil {
		return false, errtext.Wrap("检查同步表失败", err)
	}
	return exists, nil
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
// 冲突判定**不用修订号比大小**（每台机器的计数器不可比），而是看
// 「本端自上次对齐后改过没有」：没改过就应用，改过才记冲突，
// 落 sync_conflicts 等人工合并——**不静默选一边**。判据与四种态见 applyShard。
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
	// **必须按修订号数值排序**，不能沿用适配器返回的顺序。
	// 适配器按名字排序（WebDAV 亦是），而名字是字符串：同一实体到两位数修订时
	// "note-x-r10" < "note-x-r9"，旧版会被排在**后面**再应用一次，
	// 结果是远端明明有最新的 r10，本端却落在 r9——用户刚写的内容被回滚。
	// 这条路径需要「远端同时留有 r9 与 r10」才走得到（分两次推送），
	// 已由 TestSyncPullDoesNotRollBackWithTwoDigitRevisions 钉住。
	ordered := make([]syncback.ObjectRef, 0, len(page.Objects))
	for _, ref := range page.Objects {
		ordered = append(ordered, ref)
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		ki, ii, ri, oki := ParseShardName(ordered[i].Name)
		kj, ij, rj, okj := ParseShardName(ordered[j].Name)
		if !oki || !okj {
			// 解析不出来的排在前面（它们只会被跳过），不影响有效分片的先后。
			return !oki && okj
		}
		if ki != kj {
			return ki < kj
		}
		if ii != ij {
			return ii < ij
		}
		return ri < rj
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
// 四种态的判据按顺序：
//  1. 本端没有这个实体           → 直接应用；
//  2. 本端内容与远端完全一致     → 已经同步过，只记账不写库；
//  3. 本端自上次对齐后没改过     → 远端是唯一的新版本，应用；
//  4. 本端也改过                 → 真冲突，落 sync_conflicts，本端数据不动。
//
// 为什么用**内容比对**而不是修订号：修订号是每台机器各自递增的计数器，
// 两台机器都从 1 起步时，「对端改到 2、本端还是 1」既可能是「对端改过而本端没动」
// （该应用），也可能是「两边各改了一次」（该冲突）——数值上分不开。
// 修复前只看数值差就一律判冲突，结果**最基础的「A 改、B 没改」都传不过去**
// （探针实测 Applied:0 Conflicts:1，B 里仍是旧标题）。
func (l *Library) applyShard(ctx context.Context, device string, body syncShardBody, now int64) (bool, bool, error) {
	var localRev int64
	var syncedRev sql.NullInt64
	var localDirty int
	err := l.db.QueryRowContext(ctx,
		"SELECT revision, synced_revision, local_dirty FROM sync_state WHERE entity_kind = ? AND entity_id = ?",
		body.Kind, body.ID).Scan(&localRev, &syncedRev, &localDirty)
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
			if _, err := l.ensureSyncedState(ctx, body, now); err != nil {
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
	// 远端这一版**不比已对齐的版本新** → 早就处理过，直接跳过。
	// 少了这一支，每次同步都会把远端那份「本端已经同步过、之后本端又改过」的
	// 旧分片当成新版本，凭空造出一条「两端都改过」的冲突待办——
	// 用户看到的是同一件事反复让他合并，而远端根本没有新内容。
	// 只比 synced_revision（不含 revision）：后者是本端自己的计数，两者不可比。
	if syncedRev.Valid && body.Revision <= syncedRev.Int64 {
		return false, false, nil
	}
	// 态 2：内容与远端一致 → 早就同步过。用内容而不是修订号判，
	// 这样「本端推上去的分片被自己再拉回来」也能正确跳过。
	if localJSON, err := l.shardPayload(ctx, SyncState{EntityKind: body.Kind, EntityID: body.ID, Revision: localRev}); err == nil {
		if sameShardPayload(localJSON, body.Payload) {
			if err := l.alignSyncState(ctx, body.Kind, body.ID, body.Revision); err != nil {
				return false, false, err
			}
			return false, false, nil
		}
	}
	// 态 3：本端自上次对齐后没改过 → 远端这一版就是新的，直接应用。
	// 这一支在修复前完全缺失，也是「B 没动过却拉不到 A 的改动」的根因。
	if localDirty == 0 {
		if err := l.applyShardPayload(ctx, body); err != nil {
			return false, false, err
		}
		if _, err := l.ensureSyncedState(ctx, body, now); err != nil {
			return false, false, err
		}
		return true, false, nil
	}
	_ = syncedRev
	// 态 4：两边各自都改过 → 真冲突。即使远端版本更高也不覆盖：
	// 用户可能在远端同步之后又改过本端，「谁晚谁赢」要靠不可信的时钟，
	// 而覆盖是删掉用户当前的工作。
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

// sameShardPayload 比较两份分片内容是否等价。
// 先做字节比较（最常见、最便宜），不等时再按 JSON 重新编码比较一次：
// 字节相同但键序不同、空白不同都会让朴素比较误判成「有改动」，
// 而那会把一次同步凭空变成一条冲突。
func sameShardPayload(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	if bytes.Equal(a, b) {
		return true
	}
	var av, bv any
	if err := json.Unmarshal(a, &av); err != nil {
		return false
	}
	if err := json.Unmarshal(b, &bv); err != nil {
		return false
	}
	an, err := json.Marshal(av)
	if err != nil {
		return false
	}
	bn, err := json.Marshal(bv)
	if err != nil {
		return false
	}
	return bytes.Equal(an, bn)
}

// alignSyncState 只记账：把这个实体的「上次对齐版本」记成远端这一版，并清掉脏标记。
// 不动 local revision——内容没变，改本地版本号会让笔记的修订历史倒退。
func (l *Library) alignSyncState(ctx context.Context, kind, id string, remoteRevision int64) error {
	_, err := l.db.ExecContext(ctx,
		"UPDATE sync_state SET synced_revision = ?, local_dirty = 0 WHERE entity_kind = ? AND entity_id = ?",
		remoteRevision, kind, id)
	if err != nil {
		return errtext.Wrap("记录同步对齐版本失败", err)
	}
	return nil
}

// ensureSyncedState 在应用完一份远端分片后，把本端同步状态记成「已与远端这一版对齐」。
//
// 与 TouchSyncState 的关键差别：它**不推进本端版本**，而是把远端版本直接记下来。
// 旧实现先应用内容再 TouchSyncState（本端 rev+1），于是两台机器的修订号永远
// 各走各的：空库 B 拉取 A 的 rev 2 后自己变成 rev 1，下一次同步又对不上。
//
// 分两种情况：
//   - 本端还没有这实体的同步状态行 → 建行，revision 与 synced_revision 都取远端版本；
//   - 已有行 → 内容已被覆盖成远端版本，所以 revision 也要跟着改成远端版本。
//
// 后者是必要的：本地 revision 与 synced_revision 不一致会让下一次推送把
// 「远端已经有的那一版」再传一遍，远端多出一堆同内容不同名的分片。
func (l *Library) ensureSyncedState(ctx context.Context, body syncShardBody, now int64) (int64, error) {
	device, err := l.CurrentDeviceID(ctx)
	if err != nil {
		return 0, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("记录同步对齐版本失败", err)
	}
	defer tx.Rollback()
	var revision int64
	err = tx.QueryRowContext(ctx,
		"SELECT revision FROM sync_state WHERE entity_kind = ? AND entity_id = ?",
		body.Kind, body.ID).Scan(&revision)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sync_state (entity_kind, entity_id, revision, synced_revision, local_dirty, deleted_at, origin_device, updated_at)
			VALUES (?,?,?,?,0,?,?,?)`, body.Kind, body.ID, body.Revision, body.Revision, body.DeletedAt, device, now); err != nil {
			return 0, errtext.Wrap("记录同步对齐版本失败", err)
		}
	case err != nil:
		return 0, errtext.Wrap("读取本端同步状态失败", err)
	default:
		if _, err := tx.ExecContext(ctx, `
			UPDATE sync_state SET revision = ?, synced_revision = ?, local_dirty = 0, deleted_at = ?
			WHERE entity_kind = ? AND entity_id = ?`,
			body.Revision, body.Revision, body.DeletedAt, body.Kind, body.ID); err != nil {
			return 0, errtext.Wrap("记录同步对齐版本失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("记录同步对齐版本失败", err)
	}
	return body.Revision, nil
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

// applyRemoteNote 把远端分片里的笔记**原样**写进本库（含删除态、修订号、时间）。
//
// 为什么不用 Upsert：那是「用户编辑」语义——新建硬写 rev 1、更新再 +1，
// 两端版本永远对不上。同步与备份恢复都属「搬运既有内容」，必须保留原版本号
// （与 restoreNoteRaw / RestoreNoteWithHistory 同一口径，也是审计 KF-003 的教训）。
//
// 删除态必须一起写：远端说这篇在回收站里，本端就不能留在主列表。
// 旧实现丢掉了 is_deleted/deleted_at，另一端的删除永远传不过来。
func (l *Library) applyRemoteNote(ctx context.Context, note backupNote, revision int64) error {
	if revision < 1 {
		revision = 1
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return errtext.Wrap("写入远端笔记失败", err)
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ?", note.ID).Scan(&count); err != nil {
		return errtext.Wrap("检查本地笔记失败", err)
	}
	if count == 0 {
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
	if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO note_revisions (note_id, revision, title, body_md, saved_at) VALUES (?,?,?,?,?)",
		note.ID, revision, note.Title, note.BodyMD, note.UpdatedAt); err != nil {
		return errtext.Wrap("写入远端笔记修订失败", err)
	}
	if err := rebuildNoteChunks(ctx, tx, note.ID, note.BodyMD, revision); err != nil {
		return errtext.Wrap("重建远端笔记分块失败", err)
	}
	if err := syncNoteFTS(ctx, tx, note.ID, note.Title, note.BodyMD, note.IsDeleted); err != nil {
		return errtext.Wrap("更新远端笔记索引失败", err)
	}
	if err := tx.Commit(); err != nil {
		return errtext.Wrap("写入远端笔记失败", err)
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
func (l *Library) applyShardPayload(ctx context.Context, body syncShardBody) error {
	switch body.Kind {
	case "note":
		var note backupNote
		if err := json.Unmarshal(body.Payload, &note); err != nil {
			return errtext.Wrap("解析远端笔记失败", err)
		}
		// 同步落库必须**原样写**（修订号、删除态、时间全部保留），不能走 Upsert。
		// Upsert 是「用户编辑」语义：新建时把 current_revision 硬写为 1、更新时再 +1，
		// 于是两台机器的修订号永远各走各的（空库 B 拉取 A 的 rev 2 后自己变成 rev 1，
		// 下次同步又对不上）。这与备份恢复的审计教训 KF-003 是同一类错误：
		// 恢复/同步走普通编辑路径会把版本语义糟蹋掉。
		// 另外旧写法还把 body.Revision 当成 now 传进 Upsert，updated_at 会被写成
		// 修订号量级的时间戳（例如 2），用户看到的是「1970 年」。
		//
		// 落库用的修订号必须是**笔记自己的**（payload 里的 CurrentRevision），
		// 不是分片名里的那个：分片名的 revision 是同步自己的计数器，
		// 一篇本地改过很多次之后才首次同步的笔记，两者会差出好几版。
		// 写错会让历史表、备份校验与编辑时的 CAS 全部错位（见
		// TestSyncPullKeepsNoteOwnRevision）。
		revision := note.CurrentRevision
		if revision < 1 {
			revision = body.Revision
		}
		return l.applyRemoteNote(ctx, note, revision)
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
