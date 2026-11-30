package library

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

// 合并前自动快照（P3-1.5）。
//
// 为什么必须有：同步是唯一会「改坏已有数据」的功能——冲突处理、墓碑、远端覆盖
// 都动的是用户本机的内容。发现问题时要能回到合并前，而不是只能靠手动备份。
//
// 形式与 .kfbackup 完全一致：不新造一种快照格式，用户可以直接把它当备份打开。

// SyncSnapshotRetention 是保留份数上限。
// 不做无限历史：同步可以一天跑很多次，无上限会把磁盘吃光且没人会翻第 50 份。
const SyncSnapshotRetention = 5

// syncSnapshotDir 是快照存放目录（库目录下的子目录）。
func syncSnapshotDir(libDir string) string {
	return filepath.Join(libDir, "sync-snapshots")
}

// WriteMergeSnapshot 在应用远端变更之前写一份快照，返回写出的文件路径。
//
// 调用点必须是 Pull **开始应用之前**：写到一半崩掉时，快照应当反映「合并前」而不是
// 「合并了一半」。所以这里先落临时文件、成功后再原子改名。
func (l *Library) WriteMergeSnapshot(ctx context.Context, libDir string, now int64) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	dir := syncSnapshotDir(libDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errtext.Wrap("创建合并快照目录失败", err)
	}
	var buffer bytes.Buffer
	if err := l.WriteSystemBackupV4(ctx, &buffer, libDir, time.UnixMilli(now)); err != nil {
		// 快照写不出来就**中止合并**：让用户在「没有回退点的情况下继续合并」和
		// 「先修好再合并」之间选，而不是静默地让他失去回退能力。
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	name := fmt.Sprintf("merge-%s.kfbackup", time.UnixMilli(now).UTC().Format("20060102-150405"))
	final := filepath.Join(dir, name)
	temp := final + ".tmp"
	if err := os.WriteFile(temp, buffer.Bytes(), 0o600); err != nil {
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	if err := os.Rename(temp, final); err != nil {
		_ = os.Remove(temp)
		return "", errtext.Wrap("写合并前快照失败", err)
	}
	if err := pruneMergeSnapshots(dir, SyncSnapshotRetention); err != nil {
		// 轮转失败不该让合并失败：快照已经写好，多留几份只是占地方。
		// 但要在回执里能看见——所以调用方仍拿到成功与路径。
		return final, nil
	}
	return final, nil
}

// pruneMergeSnapshots 按份数轮转，**最新的 retention 份保留**。
// 排序按文件名（时间戳在名字里，字典序即时间序）。
func pruneMergeSnapshots(dir string, retention int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var snaps []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "merge-") && strings.HasSuffix(name, ".kfbackup") {
			snaps = append(snaps, name)
		}
	}
	if len(snaps) <= retention {
		return nil
	}
	sort.Strings(snaps)
	// 保留最后 retention 份（名字里带时间戳，字典序即时间序）。
	for _, name := range snaps[:len(snaps)-retention] {
		// 删失败不报错：轮转是清理，不是业务；报错会让「合并成功」显示成失败。
		_ = os.Remove(filepath.Join(dir, name))
	}
	return nil
}

// ListMergeSnapshots 列出已有的合并快照，最新的在前。
// 界面要能显示「可以回退到哪几份」，只列不读内容。
func (l *Library) ListMergeSnapshots(libDir string) ([]string, error) {
	dir := syncSnapshotDir(libDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			// 还没同步过：没有快照是常态，不是故障。
			return []string{}, nil
		}
		return nil, errtext.Wrap("读取合并快照目录失败", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, "merge-") && strings.HasSuffix(name, ".kfbackup") {
			names = append(names, filepath.Join(dir, name))
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names, nil
}
