package main

import (
	"context"
	"errors"
	"path/filepath"
	"time"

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

// SyncRunResult 是一次同步（先拉后推）的回执。
//
// 为什么先拉后推：先拿到远端状态，才知道本地哪些改动是「新」的。
// 反过来先推，会把本地基于旧状态的改动当成新版本推上去，制造更多冲突。
type SyncRunResult struct {
	Pulled     library.SyncPullResult `json:"pulled"`
	Pushed     library.SyncPushResult `json:"pushed"`
	Snapshot   string                 `json:"snapshot"`
	Backfilled int                    `json:"backfilled"`
}

// RunSync 执行一次完整同步：补状态（首次）→ 拉取 → 推送。
//
// 顺序不能反：见 SyncRunResult 的注释。
// 快照在 Pull 内部写（应用远端变更之前），回执里带路径方便用户知道能回退到哪。
func (s *PreviewService) RunSync(ctx context.Context, generation int, baseURL, username, secret string) (SyncRunResult, error) {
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
	if baseURL == "" {
		return result, errors.New("请先填写同步服务器地址")
	}
	adapter := syncback.WebDAV{BaseURL: baseURL, Username: username, Secret: secret}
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
