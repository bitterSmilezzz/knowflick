//go:build !windows

package singleinstance

import (
	"errors"
	"os"
	"syscall"
)

// lockFile 用 flock 取排他锁。
//
// 选 flock 而不是 fcntl：flock 的锁跟着**打开的文件描述符**走，
// 进程崩溃时由内核自动释放，不会留下需要手动清理的僵尸锁；
// fcntl 的记录锁在同一进程内多次 open 时语义微妙（本仓不需要那种复杂度）。
//
// LOCK_NB 是必须的：阻塞式取锁会让第二个实例静默卡住，
// 用户看到的是「双击图标没反应」。
func lockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// unlockFile 释放锁。
func unlockFile(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}

// isLocked 判断错误是不是「锁已被占用」。
//
// 只有 EWOULDBLOCK（macOS/Linux 上等价于 EAGAIN）才算「已有实例」，
// 其它错误（磁盘满、权限不足、文件系统不支持 flock）都是真故障，
// 不能一起报成「已经在运行」——那会把用户引到错误的方向。
func isLocked(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN)
}
