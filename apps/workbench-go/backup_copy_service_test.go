package main

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyBackupToDirectoryVersionsAndSidecar(t *testing.T) {
	service := &PreviewService{}
	dir := t.TempDir()
	result, err := service.CopyBackupToDirectory(t.Context(), dir, base64.StdEncoding.EncodeToString([]byte("包内容一")))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.FileName, "knowflick-backup-") || !strings.HasSuffix(result.FileName, ".kfbackup") {
		t.Fatalf("file name: %q", result.FileName)
	}
	if result.Bytes != len("包内容一") {
		t.Fatalf("bytes: %d", result.Bytes)
	}
	data, err := os.ReadFile(filepath.Join(dir, result.FileName))
	if err != nil || string(data) != "包内容一" {
		t.Fatalf("archive bytes: %v", err)
	}
	sidecar, err := os.ReadFile(result.Sidecar)
	if err != nil || !strings.HasPrefix(string(sidecar), result.SHA256+"  ") {
		t.Fatalf("sidecar: %q %v", sidecar, err)
	}
	// 同一天第二次备份：序号递增。
	result2, err := service.CopyBackupToDirectory(t.Context(), dir, base64.StdEncoding.EncodeToString([]byte("包内容二")))
	if err != nil || result2.FileName == result.FileName {
		t.Fatalf("second backup: %+v, %v", result2, err)
	}
	if _, err := service.CopyBackupToDirectory(t.Context(), filepath.Join(dir, "不存在"), ""); err == nil {
		t.Fatal("missing directory accepted")
	}
}

// 备份写到用户目录必须是原子的：失败时不能留下「名字完整、内容残缺」的 .kfbackup。
//
// 2026-12-14：原来直接 os.WriteFile 到最终文件名，磁盘满/进程被杀/断电时会留下
// 一个叫完整名字的残缺文件，而 sidecar 还没写——用户按名字判断「这是今天的备份」，
// 实际打不开。仓里 card_export.go 早就是 CreateTemp + Sync + Rename。
//
// **制造失败的方式**：用目标目录只读（第一版用同名目录占位，但 macOS 的 rename 到
// 空目录会成功替换它，测试直接报「应当失败、实际成功」）。
//
// **这条能证明什么、不能证明什么**：它证明「失败时目录里不留残缺文件与临时残留」；
// 它**抓不住**「代码又改回 os.WriteFile」——只读目录下两者都会失败，变异实测照样绿。
// 要真正锁住原子性得注入「写到一半就失败」的写入器（把 os 调用抽成接口），属结构改动。
// 所以原子性本身靠代码与 card_export.go 的先例保证，这里只守失败后的现场。
func TestCopyBackupToDirectoryLeavesNoPartialFileOnFailure(t *testing.T) {
	service := &PreviewService{}
	target := t.TempDir()
	// **不能用「同名目录占位」来制造失败**（第一版就是这么写的，结果测试报
	// 「应当失败，实际成功」）：macOS 的 rename 到空目录会成功替换它。
	// 改用「目标目录只读」——建临时文件就会失败，比 rename 更早、也更稳定。
	if err := os.Chmod(target, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(target, 0o755) })
	if _, err := service.CopyBackupToDirectory(t.Context(), target,
		base64.StdEncoding.EncodeToString([]byte("包内容"))); err == nil {
		t.Fatal("目标目录只读时应当失败，实际成功")
	}
	if err := os.Chmod(target, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Fatalf("失败后留下了临时文件残留：%s", e.Name())
		}
	}
}
