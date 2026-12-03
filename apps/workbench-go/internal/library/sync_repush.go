package library

import (
	"context"
	"encoding/json"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
)

// 「全部重推」（P3-3 收口项）。
//
// 为什么需要：设置同步口令**不会**把远端已有的明文分片变成密文——
// 引擎 Push 见到同名对象就 Skip，而对象名按**明文内容摘要**算，
// 所以没被改动的实体会永远停留在明文。这既是隐私缺口，也让「已加密」的说法不完整。
//
// 做法：不绕过引擎的跳过逻辑（那会让「同名即幂等」这条不变量失效），
// 而是**重新生成一次分片并强制覆盖同名对象**：
//   · 只覆盖**每个实体的最新修订**：`shardPayload` 取的是当前内容，配历史 revision 会生成错配分片；
//     代价是远端历史版本的明文分片不被覆盖（清它们属另一件事，见下）；
//   · 覆盖是同名覆盖（adapter.Upload 本来就是幂等覆盖），所以重复执行安全；
//   · 覆盖**不改变**本地 sync_state（内容没变，不必标脏）。
//
// 明确不做（两条，都要如实写进界面文案）：
//   1. 删除远端旧修订分片——留着它们，降级回明文模式时还要用；
//   2. 覆盖历史修订的明文——技术上需要历史 payload，而当前只存当前内容。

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
	var result RepushResult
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
