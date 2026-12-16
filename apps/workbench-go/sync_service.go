package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/syncback"
)

// 同步服务层（P3-1 / P3-2）。只做三件事：把前端参数转成适配器、守库状态、回执落库。
// 规则（取改动、切分片、冲突处置）全在 internal/library，不在这里重写一遍。

// SyncAccount 是同步目标的配置。密码**不在**这里——与 WebDAV 备份同一口径：
// 口令默认不落盘，每次调用由用户提供。
type SyncAccount struct {
	BaseURL  string `json:"baseUrl"`
	Username string `json:"username"`
}

// syncAdapterFor 按后端类型构造适配器。
//
// 引擎不知道后端差异：适配器契约就是「列举/下载/上传/删除」四件事，
// 新增后端只在这里加一支，不改 Pull/Push。
//
// 目前两支：
//   - "" 或 "webdav"（默认）：WebDAV 双向，填地址 + 账号 + 应用密码；
//   - "s3-presigned"：S3 兼容的**降级模式**，只支持预签名 URL（不支持列举增量与删除），
//     secret 位置传「分片名=URL，分片名=URL」的登记表。
func syncAdapterFor(backend, baseURL, username, secret string) (syncback.Adapter, error) {
	switch backend {
	case "", "webdav":
		return syncback.WebDAV{BaseURL: baseURL, Username: username, Secret: secret}, nil
	case "s3-presigned":
		links, err := parsePresignedLinks(secret)
		if err != nil {
			return nil, err
		}
		return syncback.S3Presigned{Prefix: baseURL, ObjectURLs: links}, nil
	default:
		return nil, errors.New("不认识的同步后端：" + backend + "；目前支持 WebDAV 与 S3 预签名两种")
	}
}

// parsePresignedLinks 解析「分片名=URL」的登记表，一行一条，也接受逗号分隔。
func parsePresignedLinks(raw string) (map[string]string, error) {
	links := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(raw, ",", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, link, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New("预签名登记表格式不对：应为「分片名=链接」，一行一条")
		}
		name, link = strings.TrimSpace(name), strings.TrimSpace(link)
		if name == "" || link == "" {
			return nil, errors.New("预签名登记表里有空的名称或链接")
		}
		links[name] = link
	}
	if len(links) == 0 {
		return nil, errors.New("预签名登记表是空的：S3 预签名模式需要先登记每个分片的链接")
	}
	return links, nil
}

// SyncRunResult 是一次同步（先拉后推）的回执。
//
// 为什么先拉后推：先拿到远端状态，才知道本地哪些改动是「新」的。
// 反过来先推，会把本地基于旧状态的改动当成新版本推上去，制造更多冲突。
type SyncRunResult struct {
	Pulled     library.SyncPullResult `json:"pulled"`
	Pushed     library.SyncPushResult `json:"pushed"`
	Snapshot   string                 `json:"snapshot"`
	Backfilled int                    `json:"backfilled"`
	// PlainShards 是本次拉到的**旧明文**分片数（设置口令之前上传的）。
	// 非 0 时界面应提示「重新推送一次即可完成加密」——否则用户不知道加密只对新分片生效。
	PlainShards int `json:"plainShards"`
}

// RunSync 执行一次完整同步：补状态（首次）→ 拉取 → 推送。
//
// 顺序不能反：见 SyncRunResult 的注释。
// 快照在 Pull 内部写（应用远端变更之前），回执里带路径方便用户知道能回退到哪。
func (s *PreviewService) RunSync(ctx context.Context, generation int, backend, baseURL, username, secret string) (SyncRunResult, error) {
	var result SyncRunResult
	s.mu.RLock()
	lib := s.current
	gen := s.generation
	writable := s.writable
	s.mu.RUnlock()
	if lib == nil || gen != generation {
		return result, errors.New("请重新打开资料库")
	}
	if !writable {
		return result, errors.New("同步需要可写资料库，请先启用编辑")
	}
	// 地址是否必需取决于后端：WebDAV 没有地址就无从请求；
	// S3 预签名模式把链接全放在登记表里，地址只是可选的前缀。
	if baseURL == "" && backend != "s3-presigned" {
		return result, errors.New("请先填写同步服务器地址")
	}
	adapter, err := syncAdapterFor(backend, baseURL, username, secret)
	if err != nil {
		return result, err
	}
	// 同步通道加密（P3-3）：口令存在独立凭据文件里，**不落 settings.json、不进导出**。
	//
	// 读不到口令时保持明文上行（sealAdapter 对空口令原样透传）——这不是「默认不安全」，
	// 是**兼容性**：已有多设备用户的远端分片是明文，突然强制加密会让它们全部读不出来。
	// 是否加密由用户在设置页决定；引擎只认「有没有口令」。
	passphrase, credErr := creds.Read(filepath.Dir(s.path), library.SyncPassphraseCredential)
	if credErr != nil {
		// **不能静默降级为明文**：权限不足、文件损坏都会走到这里，
		// 若吞掉错误，用户以为在加密同步、实际在明文上行——最坏的一类静默失败。
		return result, errtext.Wrap("读取同步加密口令失败（不会以明文继续）", credErr)
	}
	var sealer library.ShardsSealerCounter
	if passphrase != "" {
		sealed, counter := library.SealAdapterWithCounter(adapter, passphrase)
		adapter = sealed
		sealer = counter
	}

	now := time.Now().UnixMilli()

	// 首次同步前补状态：老库的实体是直接插入的，没走过写入路径，
	// 不补就会「同步成功但另一台什么都没拿到」——最糟的一类静默失败。
	backfilled, err := lib.BackfillSyncState(ctx, now)
	if err != nil {
		return result, err
	}
	result.Backfilled = backfilled

	s.mu.Lock()
	pulled, pullErr := lib.Pull(ctx, adapter, now)
	s.mu.Unlock()
	if pullErr != nil {
		// 拉取失败就**不推送**：本地状态可能已经和远端不一致，
		// 此时推上去会把冲突扩散到另一端。让用户先处理错误。
		return result, pullErr
	}
	result.Pulled = pulled
	// 计数在 Pull 期间累加（Push 不增）：必须在 Pull 之后再读，
	// 而且**不能**放进 defer —— `return result, nil` 已经把结构体拷进隐藏返回槽，
	// defer 里改本地 result 影响不到返回值，计数会永远是 0。
	if sealer != nil {
		result.PlainShards = sealer.PlainShards()
	}
	s.mu.Lock()
	pushed, pushErr := lib.Push(ctx, adapter, pulledCursor(lib, ctx), now)
	s.mu.Unlock()
	if pushErr != nil {
		return result, pushErr
	}
	result.Pushed = pushed
	return result, nil
}

// pulledCursor 取本机设备当前游标作为推送起点。
//
// 为什么读游标而不是用 Pull 的返回：Pull 不推进游标（它只应用远端变更），
// 推送该从「上次推到的位置」继续。读不到就从头算，重复上传会被适配器的同名跳过挡掉。
func pulledCursor(lib *library.Library, ctx context.Context) int64 {
	device, err := lib.CurrentDeviceID(ctx)
	if err != nil {
		return 0
	}
	return lib.DeviceCursor(ctx, device)
}

// ListSyncDevices 返回设备列表（P3-4.1）。
func (s *PreviewService) ListSyncDevices(ctx context.Context, generation int) ([]library.SyncDevice, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListSyncDevices(ctx)
}

// RevokeSyncDevice 撤销一台设备（P3-4.2）。
//
// 必须如实说清边界：撤销只能撤同步通道，**撤不掉已经下载过的密文**。
func (s *PreviewService) RevokeSyncDevice(ctx context.Context, generation int, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.RevokeSyncDevice(ctx, id, time.Now().UnixMilli())
}

// ListSyncConflicts 返回待人工合并的冲突。
func (s *PreviewService) ListSyncConflicts(ctx context.Context, generation int) ([]library.SyncConflict, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListSyncConflicts(ctx)
}

// ResolveSyncConflict 处理一条冲突。
func (s *PreviewService) ResolveSyncConflict(ctx context.Context, generation int, id, resolution string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ResolveSyncConflict(ctx, id, resolution, time.Now().UnixMilli())
}

// ResolveSyncConflictWithBody 处理一条冲突并把结果写进本库（P3-1.3）。
//
// 与 ResolveSyncConflict 的差别就是最后那一步：后者只标记，
// 前者真的把「采纳远端」或「合并后的正文」落库。界面要真的合并时走这一条，
// 否则「已人工合并」只是一个消失了的条目，内容没变。
func (s *PreviewService) ResolveSyncConflictWithBody(ctx context.Context, generation int, id, resolution, title, bodyMd string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return errors.New("请重新打开资料库")
	}
	return s.current.ResolveSyncConflictWithBody(ctx, id, resolution, title, bodyMd, time.Now().UnixMilli())
}

// ListDisplacedRevisions 返回被「采用远端」覆盖掉的本地历史。
//
// 必须如实说明边界：这些内容**不在备份包里**，只是还能从库里取回。
func (s *PreviewService) ListDisplacedRevisions(ctx context.Context, generation int, before, limit int64) ([]library.DisplacedRevision, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListDisplacedRevisions(ctx, before, limit)
}

// ListMergeSnapshots 返回可回退的合并前快照（最新在前）。
func (s *PreviewService) ListMergeSnapshots(ctx context.Context, generation int) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.ListMergeSnapshots(filepath.Dir(s.path))
}

// RestoreMergeSnapshot 用列表里的合并快照强制覆盖本库笔记与素材。
func (s *PreviewService) RestoreMergeSnapshot(ctx context.Context, generation int, snapshotPath string) (library.MergeSnapshotRestoreCounts, error) {
	var counts library.MergeSnapshotRestoreCounts
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation || !s.writable {
		return counts, errors.New("请先启用编辑再回退合并快照")
	}
	return s.current.RestoreMergeSnapshot(ctx, filepath.Dir(s.path), snapshotPath)
}

// RepushAllEncrypted 把远端**已存在的明文分片就地加密**（同名覆盖），用于「设置口令后彻底迁移」。
//
// 名字沿用旧名（命令表 sync_repush_all 已在前端与桥接层钉住），**语义已变**：
// 不再是「本机重新生成分片再覆盖」，而是「列举远端、逐个同名加密」。
// 差别不在实现细节，而在能否兑现判据：分片名由内容与来源设备共同决定，
// 本地重新生成只能覆盖本机推过的那一个，跨设备与历史修订天然覆盖不了。
//
// 前置：必须先设置同步口令。没有口令就无法加密，更关键的是——加完自己也读不回来，
// 所以这里明确拒绝，而不是做一个空操作让人以为迁移过了。
func (s *PreviewService) RepushAllEncrypted(ctx context.Context, generation int, backend, baseURL, username, secret string) (library.RemoteResealResult, error) {
	var result library.RemoteResealResult
	s.mu.RLock()
	lib := s.current
	gen := s.generation
	writable := s.writable
	s.mu.RUnlock()
	if lib == nil || gen != generation {
		return result, errors.New("请重新打开资料库")
	}
	if !writable {
		return result, errors.New("重推需要可写资料库，请先启用编辑")
	}
	passphrase, credErr := creds.Read(filepath.Dir(s.path), library.SyncPassphraseCredential)
	if credErr != nil {
		return result, errtext.Wrap("读取同步加密口令失败", credErr)
	}
	if passphrase == "" {
		return result, errors.New("尚未设置同步加密口令——重推会把明文原样上传，没有任何作用；请先在设置里设置口令")
	}
	if baseURL == "" && backend != "s3-presigned" {
		return result, errors.New("请先填写同步服务器地址")
	}
	adapter, err := syncAdapterFor(backend, baseURL, username, secret)
	if err != nil {
		return result, err
	}
	// 与 RunSync 同一口径：重推会连续写远端，期间不能与另一次同步并发操作同一个库。
	s.mu.Lock()
	defer s.mu.Unlock()
	// **不包装 adapter**：远端侧加密需要看到**原始字节**才能判断哪些还是明文；
	// 包了 ShardSealer 后 Download 会自动解密，永远看不出未加密的对象。
	return library.RepushRemote(ctx, adapter, passphrase)
}

// SyncRunV2Result 是同步协议 v2（批量打包分片 + 媒体 blob 分块通道）的回执。
type SyncRunV2Result struct {
	Pulled      library.SyncPullV2Result `json:"pulled"`
	Pushed      library.SyncPushV2Result `json:"pushed"`
	BlobsPulled library.BlobPullResult   `json:"blobsPulled"`
	BlobsPushed library.BlobPushResult   `json:"blobsPushed"`
	Backfilled  int                      `json:"backfilled"`
	PlainShards int                      `json:"plainShards"`
}

// RunSyncV2 与 RunSync 同样的顺序与安全约束（只读拒绝、先拉后推、加密口令绝不静默降级），
// 区别是分片按批量 zip 上传/合并拉取，并额外同步内容寻址的媒体 blob 分块。
func (s *PreviewService) RunSyncV2(ctx context.Context, generation int, backend, baseURL, username, secret string) (SyncRunV2Result, error) {
	var result SyncRunV2Result
	s.mu.RLock()
	lib := s.current
	gen := s.generation
	writable := s.writable
	s.mu.RUnlock()
	if lib == nil || gen != generation {
		return result, errors.New("请重新打开资料库")
	}
	if !writable {
		return result, errors.New("同步需要可写资料库，请先启用编辑")
	}
	if baseURL == "" && backend != "s3-presigned" {
		return result, errors.New("请先填写同步服务器地址")
	}
	adapter, err := syncAdapterFor(backend, baseURL, username, secret)
	if err != nil {
		return result, err
	}
	passphrase, credErr := creds.Read(filepath.Dir(s.path), library.SyncPassphraseCredential)
	if credErr != nil {
		return result, errtext.Wrap("读取同步加密口令失败（不会以明文继续）", credErr)
	}
	var sealer library.ShardsSealerCounter
	if passphrase != "" {
		sealed, counter := library.SealAdapterWithCounter(adapter, passphrase)
		adapter = sealed
		sealer = counter
	}
	now := time.Now().UnixMilli()
	backfilled, err := lib.BackfillSyncState(ctx, now)
	if err != nil {
		return result, err
	}
	result.Backfilled = backfilled
	s.mu.Lock()
	pulled, pullErr := lib.PullV2(ctx, adapter, now)
	if pullErr == nil {
		result.BlobsPulled, pullErr = lib.PullMediaBlobs(ctx, adapter, now)
	}
	s.mu.Unlock()
	if pullErr != nil {
		return result, pullErr
	}
	result.Pulled = pulled
	if sealer != nil {
		result.PlainShards = sealer.PlainShards()
	}
	s.mu.Lock()
	pushed, pushErr := lib.PushV2(ctx, adapter, pulledCursor(lib, ctx), now)
	if pushErr == nil {
		result.BlobsPushed, pushErr = lib.PushMediaBlobs(ctx, adapter, 0, now)
	}
	s.mu.Unlock()
	if pushErr != nil {
		return result, pushErr
	}
	result.Pushed = pushed
	return result, nil
}
