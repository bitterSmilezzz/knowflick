package main

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 日志按天落一个文件，超过保留期要删掉（P2-1）。
// 这里直接调纯函数 pruneOldLogs：不用启动 GUI，也不依赖真实时钟。
func TestPruneOldLogs(t *testing.T) {
	dir := t.TempDir()
	// 固定 UTC，边界日与截止日午夜重合，能稳定检出误删。
	now := time.Date(2026, 12, 2, 20, 0, 0, 0, time.UTC)

	// 保留期内的今天/昨天、刚好在边界上的一天、超期的两天。
	// 保留 7 天 = 12-02 往前数 7 个日期（含今天），即 12-02…11-26。
	keep := []string{
		"knowflick-2026-12-02.log",
		"knowflick-2026-12-01.log",
		"knowflick-2026-11-26.log", // 边界日也算保留
	}
	drop := []string{
		"knowflick-2026-11-25.log",
		"knowflick-2026-11-20.log",
	}
	// 不是本应用命名的文件：宁可漏删也不误删。
	untouched := []string{
		"notes.log",
		"knowflick-broken.log",
		"knowflick-2026-11-01.txt",
		"readme.md",
	}
	for _, name := range append(append(append([]string{}, keep...), drop...), untouched...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	pruneOldLogs(dir, now, logRetentionDays)

	for _, name := range keep {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("保留期内的 %s 被删了: %v", name, err)
		}
	}
	for _, name := range drop {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("超期的 %s 应该被删掉", name)
		}
	}
	for _, name := range untouched {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("非本应用命名的 %s 不该被删: %v", name, err)
		}
	}
}

// setupLogging 要真的建出当天的文件，并且写得进去。
// 断言文件名而不是「有没有某个目录」，否则「日志没在写」也会通过。
func TestSetupLoggingWritesDatedFile(t *testing.T) {
	root := t.TempDir()
	t.Setenv("KNOWFLICK_DEBUG_DATA_ROOT", root)
	now := time.Date(2026, 12, 2, 20, 30, 0, 0, time.Local)

	closeLog, err := setupLogging(filepath.Join(root, "logs"), now)
	if err != nil {
		t.Fatalf("初始化日志: %v", err)
	}
	// 用例改了全局 log 输出，跑完要还原，免得影响同包其它用例。
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	defer closeLog()

	// 必须走标准库 log：t.Log 只进测试日志，不经过 log.SetOutput。
	log.Printf("这一行应该落进日志文件")
	closeLog()

	path := filepath.Join(root, "logs", "knowflick-2026-12-02.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("当天日志文件不存在: %v", err)
	}
	if !strings.Contains(string(data), "这一行应该落进日志文件") {
		t.Fatalf("日志内容没写进文件: %q", string(data))
	}
	if info, err := os.Stat(filepath.Join(root, "logs")); err == nil {
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("日志目录权限 = %v，期望 0700", info.Mode().Perm())
		}
	}
}
