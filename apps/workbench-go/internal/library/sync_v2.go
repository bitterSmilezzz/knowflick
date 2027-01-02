package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
	"knowflick.local/workbench-go/internal/syncbatch"
)

// 同步协议 v2：把多个小分片打包成一个 zip 上传（manifest + 每个条目 SHA-256），
// 拉取时同时兼容旧客户端的散装分片与 v2 批量包。散装分片仍然可被旧客户端读取，
// 新客户端遇到未知远端对象只跳过、不报错。
const (
	syncBatchPrefix       = "batch-"
	syncBatchSuffix       = ".zip"
	SyncProtocolV2Marker  = "protocol-v2.json"
	syncProtocolV2Content = `{"version":2}`
)

// SyncPushV2Result 是批量推送的回执。
type SyncPushV2Result struct {
	Uploaded int      `json:"uploaded"`
	Skipped  int      `json:"skipped"`
	Cursor   int64    `json:"cursor"`
	Shards   []string `json:"shards"`
	Batches  []string `json:"batches"`
}

// SyncPullV2Result 是批量拉取的回执。
type SyncPullV2Result struct {
	Applied   int      `json:"applied"`
	Skipped   int      `json:"skipped"`
	Conflicts int      `json:"conflicts"`
	Shards    []string `json:"shards"`
	Batches   int      `json:"batches"`
}

func isSyncBatchName(name string) bool {
	if !strings.HasPrefix(name, syncBatchPrefix) || !strings.HasSuffix(name, syncBatchSuffix) {
		return false
	}
	digest := strings.TrimSuffix(strings.TrimPrefix(name, syncBatchPrefix), syncBatchSuffix)
	return isShardDigest(digest)
}

// batchObjectName 由分片内容集合确定：同一批分片重试时名字不变，避免产生重复对象。
func batchObjectName(entries []syncbatch.Entry) string {
	sorted := append([]syncbatch.Entry(nil), entries...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	hash := sha256.New()
	for _, entry := range sorted {
		_, _ = fmt.Fprintf(hash, "%s:%s\n", entry.Name, shardDigest(entry.Data))
	}
	return syncBatchPrefix + hex.EncodeToString(hash.Sum(nil)) + syncBatchSuffix
}

// PushV2 把自 sinceSeq 以来的改动按批打包上传：每个批量包是一个含清单与校验和的 zip。
// 远端已有同名散装分片的分片仍然跳过（兼容旧客户端已经推过的数据）。
func (l *Library) PushV2(ctx context.Context, adapter syncback.Adapter, sinceSeq int64, now int64) (SyncPushV2Result, error) {
	result := SyncPushV2Result{Shards: []string{}, Batches: []string{}}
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
	// 版本标记：让其他 v2 客户端知道远端已升级；旧客户端解析失败会直接跳过。
	if !existing[SyncProtocolV2Marker] {
		if err := adapter.Upload(ctx, syncback.ObjectRef{Name: SyncProtocolV2Marker}, []byte(syncProtocolV2Content)); err != nil {
			return result, err
		}
		existing[SyncProtocolV2Marker] = true
	}
	maxSeq := sinceSeq
	var pendingEntries []syncbatch.Entry
	var pendingMeta []struct {
		seq  int64
		name string
		body syncShardBody
	}
	pendingBytes := 0
	flush := func() error {
		if len(pendingEntries) == 0 {
			return nil
		}
		packed, _, packErr := syncbatch.Pack(pendingEntries, now)
		if packErr != nil {
			return packErr
		}
		name := batchObjectName(pendingEntries)
		uploaded := false
		if !existing[name] {
			if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, packed); err != nil {
				return err
			}
			existing[name] = true
			uploaded = true
		}
		for i, meta := range pendingMeta {
			if err := l.acknowledgePush(ctx, meta.seq, meta.name, meta.body); err != nil {
				// 已经确认过前面的分片不用回滚：重试时它们已不脏，不会重复打包。
				_ = i
				return err
			}
			result.Uploaded++
			result.Shards = append(result.Shards, meta.name)
		}
		if uploaded {
			result.Batches = append(result.Batches, name)
		}
		pendingEntries = nil
		pendingMeta = nil
		pendingBytes = 0
		return nil
	}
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
		if existing[name] {
			result.Skipped++
			if err := l.acknowledgePush(ctx, item.LocalSeq, name, *body); err != nil {
				return result, err
			}
			continue
		}
		if len(pendingEntries) >= syncbatch.MaxEntries || (pendingBytes+len(data) > syncbatch.MaxUncompressed && len(pendingEntries) > 0) {
			if err := flush(); err != nil {
				return result, err
			}
		}
		pendingEntries = append(pendingEntries, syncbatch.Entry{Name: name, Data: data})
		pendingMeta = append(pendingMeta, struct {
			seq  int64
			name string
			body syncShardBody
		}{seq: item.LocalSeq, name: name, body: *body})
		pendingBytes += len(data)
	}
	if err := flush(); err != nil {
		return result, err
	}
	result.Cursor = maxSeq
	if err := l.setDeviceCursor(ctx, device, fmt.Sprintf("%d", maxSeq), now); err != nil {
		return result, err
	}
	return result, nil
}

// PullV2 同时处理旧版散装分片与 v2 批量包；批量包内部条目按分片名做完整的
// 内容摘要、结构校验与冲突判定，与旧引擎的落库路径完全一致。
func (l *Library) PullV2(ctx context.Context, adapter syncback.Adapter, now int64) (SyncPullV2Result, error) {
	result := SyncPullV2Result{Shards: []string{}}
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
	type pullShard struct {
		name    string
		data    []byte
		hasData bool
		ref     syncback.ObjectRef
	}
	shards := make([]pullShard, 0, len(page.Objects))
	seenNames := map[string]bool{}
	for _, ref := range page.Objects {
		if isSyncBatchName(ref.Name) {
			packed, downloadErr := adapter.Download(ctx, ref)
			if errors.Is(downloadErr, syncback.ErrNotFound) {
				result.Skipped++
				continue
			}
			if downloadErr != nil {
				return result, downloadErr
			}
			entries, _, unpackErr := syncbatch.Unpack(packed)
			if unpackErr != nil {
				return result, errtext.Wrap("解包同步批量分片失败", unpackErr)
			}
			added := false
			for _, entry := range entries {
				if _, _, _, ok := ParseShardName(entry.Name); !ok {
					return result, fmt.Errorf("批量分片 %s 包含无效条目 %s", ref.Name, entry.Name)
				}
				if seenNames[entry.Name] {
					continue
				}
				seenNames[entry.Name] = true
				shards = append(shards, pullShard{name: entry.Name, data: entry.Data, hasData: true})
				added = true
			}
			if added {
				result.Batches++
			}
			continue
		}
		if _, _, _, ok := ParseShardName(ref.Name); !ok {
			result.Skipped++
			continue
		}
		if seenNames[ref.Name] {
			continue
		}
		seenNames[ref.Name] = true
		shards = append(shards, pullShard{name: ref.Name, ref: ref})
	}
	sort.SliceStable(shards, func(i, j int) bool { return ShardNameLess(shards[i].name, shards[j].name) })
	snapshotWritten := false
	ensureSnapshot := func() error {
		if snapshotWritten {
			return nil
		}
		if _, err := l.WriteMergeSnapshot(ctx, l.dir, now); err != nil {
			return err
		}
		snapshotWritten = true
		return nil
	}
	for _, shard := range shards {
		data := shard.data
		if !shard.hasData {
			downloaded, downloadErr := adapter.Download(ctx, shard.ref)
			if errors.Is(downloadErr, syncback.ErrNotFound) {
				result.Skipped++
				continue
			}
			if downloadErr != nil {
				return result, downloadErr
			}
			data = downloaded
		}
		kind, id, revision, ok := ParseShardName(shard.name)
		if !ok {
			result.Skipped++
			continue
		}
		var body syncShardBody
		if err := json.Unmarshal(data, &body); err != nil {
			return result, fmt.Errorf("同步分片 %s 内容无法解析", shard.name)
		}
		_, digest, hasDigest := strings.Cut(shard.name, ".")
		if body.Kind != kind || sanitizeShardSegment(body.ID) != id || body.ID == "" || body.Revision != revision ||
			(hasDigest && digest != shardDigest(data)) || (body.Base != "" && (!hasDigest || !isShardDigest(body.Base))) {
			return result, fmt.Errorf("同步分片 %s 的内容与文件名不一致", shard.name)
		}
		applied, conflict, applyErr := l.applyShard(ctx, shard.name, body, now, ensureSnapshot)
		if errors.Is(applyErr, errShardDeferred) {
			// 依赖未到齐：跳过这一份，等依赖同步过来后的下一轮再应用。
			result.Skipped++
			continue
		}
		if applyErr != nil {
			return result, applyErr
		}
		switch {
		case conflict:
			result.Conflicts++
		case applied:
			result.Applied++
			result.Shards = append(result.Shards, shard.name)
		default:
			result.Skipped++
		}
	}
	if err := l.pruneSeenShardsOnce(ctx); err != nil {
		return result, err
	}
	return result, nil
}
