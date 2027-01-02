package library

import (
	"context"
	"encoding/json"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
)

// **已不再是生产路径**（2026-12-03）：界面「加密远端已有分片」走的是
// `RepushRemote`（sync_reseal_remote.go）——远端就地加密。
//
// 为什么换掉「本地重新生成分片再覆盖」：分片名是 `shardDigest(json.Marshal(body))`，
// 而 body 含 `Base` 与 `OriginDevice`。本机重新生成的名字，与「别的设备上传的」、
// 「历史修订的」既有对象名必然不同——于是只能覆盖本机自己推过的那一个，
// 跨设备与历史修订天然覆盖不了，达不到「服务端只见密文」的判据。
//
// 本文件保留的理由只有两条，都别当成「迁移功能还在」：
//   1. 它守的不变量仍然有效（同名覆盖幂等、单片失败不中断、不塞错配分片），
//      用例见 sync_repush_test.go；
//   2. `SealAdapter` 仍被普通同步使用；`outgoingShard(force=true)` **只有本文件用**
//      （普通 Push 传的是 `force=false`，见 sync_engine.go）。
// 若将来确认没有别的调用者，可以连同用例一起删——但删之前先读上面这段，
// 别再把它当「重推就能加密」来接线。

// RepushResult 是一次「全部重推」的回执。
type RepushResult struct {
	Entities int      `json:"entities"`
	Uploaded int      `json:"uploaded"`
	Failed   int      `json:"failed"`
	Shards   []string `json:"shards"`
}

// RepushAll 把当前所有实体的分片重新上传一次（同名覆盖）。
//
// 调用方必须已经把 adapter 包装成加密适配器；本函数不认识口令。
func (l *Library) RepushAll(ctx context.Context, adapter syncback.Adapter) (RepushResult, error) {
	result := RepushResult{Shards: []string{}}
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

	// 每个实体只取**最新一行**（local_seq 最大）——这不是偷懒，是**语义约束**：
	// `shardPayload` 取的是实体的**当前**内容，配上历史 revision 会生成
	// 「名字写着旧修订、内容却是新内容」的分片，那不是覆盖而是往远端塞错配分片。
	//
	// 代价说清楚：历史修订的明文分片**不会**被这次重推覆盖。远端的旧版本仍是明文，
	// 彻底清掉它们需要「删除远端历史分片」这一独立动作（会影响降级回明文的能力），
	// 本轮不做，界面文案也不承诺。
	rows, err := l.db.QueryContext(ctx, `SELECT s.local_seq, s.entity_kind, s.entity_id, s.revision, s.deleted_at
		FROM sync_state s JOIN (SELECT entity_kind, entity_id, MAX(local_seq) AS mx FROM sync_state GROUP BY entity_kind, entity_id) t
		ON s.entity_kind = t.entity_kind AND s.entity_id = t.entity_id AND s.local_seq = t.mx ORDER BY s.local_seq`)
	if err != nil {
		return result, errtext.Wrap("读取同步实体失败", err)
	}
	defer rows.Close()
	var items []SyncState
	for rows.Next() {
		var item SyncState
		if err := rows.Scan(&item.LocalSeq, &item.EntityKind, &item.EntityID, &item.Revision, &item.DeletedAt); err != nil {
			return result, errtext.Wrap("读取同步实体失败", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return result, errtext.Wrap("读取同步实体失败", err)
	}
	result.Entities = len(items)

	for _, item := range items {
		body, err := l.outgoingShard(ctx, item, device, true)
		if err != nil {
			return result, err
		}
		if body == nil {
			// 并发写入换了序号，或内容未变；两者都不必重推。
			continue
		}
		data, err := json.Marshal(body)
		if err != nil {
			return result, errtext.Wrap("编码同步分片失败", err)
		}
		name := SyncShardName(body.Kind, body.ID, body.Revision) + "." + shardDigest(data)
		// **强制覆盖**：这是与普通 Push 的唯一区别（那边靠 existing 判断跳过）。
		if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, data); err != nil {
			result.Failed++
			continue // 单片失败不中断整批：能推多少推多少，回执里报失败数。
		}
		result.Uploaded++
		result.Shards = append(result.Shards, name)
	}
	return result, nil
}
