// Package singleinstance 保证同一时间只有一个 GUI 实例在跑。
//
// 为什么需要：一个库被两个实例同时写会互相覆盖——这不是理论风险，
// 用户在 macOS 上双击两次图标、或用 Spotlight 再开一次就能触发。
// 目前只是「碰巧没撞上」：SQLite 的 WAL 能让两个写者不至于立刻损坏，
// 但两个实例各自持有一个内存态（当前页、未提交草稿、订阅调度），
// 后写的那个会把前一个的改动整段盖掉，而且用户完全看不出发生了什么。
//
// 做法：对**数据目录**下一个锁文件取**排他锁**。锁由内核持有，
// 进程退出（包括被 SIGKILL）时自动释放，不会留下「上次没释放」的死锁——
// 这是它比「写一个 pid 文件再检查进程是否存在」更可靠的地方（pid 会被复用）。
//
// 平台差异只在「怎么取锁」：unix 用 flock，windows 用 LockFileEx；
// 这里按文件头区分，两边共用同一份语义。
package singleinstance

import (
	"fmt"
	"os"
	"path/filepath"
)

// ErrAlreadyRunning 表示已有实例持有锁。
var ErrAlreadyRunning = fmt.Errorf("KnowFlick 已经在运行；请切换到已打开的窗口，或先退出那个实例")

// Guard 是一个已持有的实例锁。
//
// 持有者必须保持它存活到进程结束：Close 前锁一直有效。
type Guard struct {
	file *os.File
	path string
}

// Acquire 在 dir 下取实例锁。
//
// 成功返回 Guard（调用方负责 Close，通常 defer）；
// 已有实例在跑时返回 ErrAlreadyRunning；其它错误原样带出（不要让「取不到锁」
// 被误报成「已在运行」——那会让用户以为程序没问题而实际是权限/磁盘问题）。
func Acquire(dir, name string) (*Guard, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("无法创建实例锁目录 %s：%w", dir, err)
	}
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("无法打开实例锁文件 %s：%w", path, err)
	}
	if err := lockFile(file); err != nil {
		_ = file.Close()
		// 这里要区分「锁被占用」与「取锁本身失败」：
		// 前者是正常的单实例保护，后者是真故障。
		if isLocked(err) {
			return nil, ErrAlreadyRunning
		}
		return nil, fmt.Errorf("无法获取实例锁 %s：%w", path, err)
	}
	// 锁到手后写 pid：**只用于诊断**（「哪个进程占着」），判断依据始终是锁本身。
	// 写不进去不影响正确性，所以忽略错误。
	_ = file.Truncate(0)
	_, _ = file.WriteAt([]byte(fmt.Sprintf("%d\n", os.Getpid())), 0)
	return &Guard{file: file, path: path}, nil
}

// Close 释放锁。可以安全地重复调用。
func (g *Guard) Close() error {
	if g == nil || g.file == nil {
		return nil
	}
	unlockErr := unlockFile(g.file)
	closeErr := g.file.Close()
	g.file = nil
	if unlockErr != nil {
		return unlockErr
	}
	return closeErr
}

// Path 返回锁文件路径（诊断用）。
func (g *Guard) Path() string {
	if g == nil {
		return ""
	}
	return g.path
}
