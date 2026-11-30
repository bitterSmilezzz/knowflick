package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/libfiles"
	"knowflick.local/workbench-go/internal/library"
)

// OCR 服务层：只做守卫与路径换算；识别在 internal/ocr（外部进程），
// 状态与纠错在 internal/library（库层）。

// ocrPluginID 对应前端官方插件清单中的图片识别项。
const ocrPluginID = "official-image-ocr"

var errOCRDisabled = errors.New("识别模块已关闭（设置 →「功能模块与官方插件」→「本地图片文字识别」），开启后才能识别")

// ocrEnabledIn 按前端 pluginEnabledIn 的口径读取当前库的设置。
func ocrEnabledIn(dir string) (bool, error) {
	text, err := libfiles.ReadOptional(filepath.Join(dir, "settings.json"))
	if err != nil {
		return false, errtext.Wrap("无法读取识别模块开关", err)
	}
	var root map[string]any
	if text == nil || json.Unmarshal([]byte(*text), &root) != nil {
		return true, nil
	}
	entry, ok := settingsObject(root["plugins"])[ocrPluginID].(map[string]any)
	if !ok || entry == nil {
		return true, nil
	}
	enabled, _ := entry["enabled"].(bool)
	return enabled, nil
}

// EnqueueOCR 让一页附件进入识别队列。
func (s *PreviewService) EnqueueOCR(ctx context.Context, generation int, ownerKind, ownerID, relativePath string, page int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	// 关闭时拒绝入队：开关必须改变执行，不能只在界面上把按钮藏起来。
	enabled, err := ocrEnabledIn(filepath.Dir(s.path))
	if err != nil {
		return false, err
	}
	if !enabled {
		return false, errOCRDisabled
	}
	return s.current.EnqueueOCR(ctx, ownerKind, ownerID, relativePath, page, time.Now().UnixMilli())
}

// RunOCR 处理库里最早入队的一页。
func (s *PreviewService) RunOCR(ctx context.Context, generation int) (library.OCRRunCounts, error) {
	var counts library.OCRRunCounts
	// 保持库连接有效，同时允许读取进度与取消。
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return counts, errors.New("请重新打开资料库")
	}
	// 关闭时同样直接返回：队列里残留的行不清空，重新开启后接着跑。
	enabled, err := ocrEnabledIn(filepath.Dir(s.path))
	if err != nil {
		return counts, err
	}
	if !enabled {
		return counts, errOCRDisabled
	}
	return s.current.RunOCR(ctx, filepath.Dir(s.path), time.Now().UnixMilli())
}

// CancelOCR 取消一条内容下排队中与识别中的页，状态落成 cancelled。
//
// 关闭模块时也允许取消：取消是「停下来」，与开不开识别无关；
// 用户关掉模块后更需要把队列停掉。
func (s *PreviewService) CancelOCR(ctx context.Context, generation int, ownerKind, ownerID string) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CancelOCR(ctx, ownerKind, ownerID, time.Now().UnixMilli())
}

// EnqueueOCRBackfill 给库里已有的图片与 PDF 逐页补入识别队列。
//
// cursor 是上一批返回的续扫位置；空串等于从头开始。关闭模块时同样拒绝：
// 补识别就是「执行识别」，与入队/执行同一口径。
func (s *PreviewService) EnqueueOCRBackfill(ctx context.Context, generation int, limit int, cursor string) (library.OCRBackfillCounts, error) {
	var counts library.OCRBackfillCounts
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return counts, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return counts, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	enabled, err := ocrEnabledIn(filepath.Dir(s.path))
	if err != nil {
		return counts, err
	}
	if !enabled {
		return counts, errOCRDisabled
	}
	return s.current.EnqueueOCRBackfill(ctx, filepath.Dir(s.path), limit, cursor, time.Now().UnixMilli())
}

// CancelOCRAll 停掉全库排队中与识别中的页（补识别的「停止」用）。
//
// 与 CancelOCR 同一口径：关闭模块时也允许取消——取消是「停下来」，
// 关掉模块后更需要把队列停住。
func (s *PreviewService) CancelOCRAll(ctx context.Context, generation int) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return 0, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return 0, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.CancelOCRAll(ctx, time.Now().UnixMilli())
}

// OCRStatus 查一条内容下各附件页的识别状态。
func (s *PreviewService) OCRStatus(ctx context.Context, generation int, ownerKind, ownerID string) ([]library.OCRStatusRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.OCRStatus(ctx, ownerKind, ownerID)
}

// OCRCorrections 采集所有人工纠错行（备份用；不含附件字节）。
func (s *PreviewService) OCRCorrections(ctx context.Context, generation int) ([]library.OCRCorrection, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.current == nil || s.generation != generation {
		return nil, errors.New("请重新打开资料库")
	}
	return s.current.OCRCorrections(ctx)
}

// RestoreOCRCorrections 恢复人工纠错，并在同一事务里重建该页全文索引。
func (s *PreviewService) RestoreOCRCorrections(ctx context.Context, generation int, snapshot json.RawMessage) (library.OCRCorrectionCounts, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return library.OCRCorrectionCounts{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return library.OCRCorrectionCounts{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.RestoreOCRCorrections(ctx, snapshot)
}

// SaveOCRCorrection 保存人工纠错，并在同一事务里重建该页的全文索引。
func (s *PreviewService) SaveOCRCorrection(ctx context.Context, generation int, ownerKind, ownerID, relativePath string, page int, corrected string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return false, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return false, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.SaveOCRCorrection(ctx, ownerKind, ownerID, relativePath, page, corrected, time.Now().UnixMilli())
}
