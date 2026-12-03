package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

// 崩溃取证的用例（P0）。三条一起验：前端异常进日志、服务边界兜住 panic、
// 启动完整性检查能分出「通过」与「损坏」。

// 把日志临时指到测试目录，避免污染用户真实的 logs/。
func withTempLogging(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	close, err := setupLogging(dir, timeForTest())
	if err != nil {
		t.Fatalf("临时日志目录不可用：%v", err)
	}
	t.Cleanup(close)
	return dir
}

// TestReportFrontendCrashWritesLog 验「前端抛异常真的进了日志文件」。
// 退化验证：去掉函授里的 log.Printf，该用例必须变红。
func TestReportFrontendCrashWritesLog(t *testing.T) {
	dir := withTempLogging(t)
	s := &PreviewService{}
	if err := s.ReportFrontendCrash("unhandledrejection", "组件渲染失败", "at Workspace.tsx:120"); err != nil {
		t.Fatalf("上报前端崩溃不该失败：%v", err)
	}
	content := readOnlyLog(t, dir)
	if !strings.Contains(content, "前端崩溃取证") {
		t.Fatalf("日志里没有崩溃记录，实际内容：%s", content)
	}
	if !strings.Contains(content, "组件渲染失败") {
		t.Fatalf("日志里没有异常消息：%s", content)
	}
	if !strings.Contains(content, "Workspace.tsx:120") {
		t.Fatalf("日志里没有栈帧：%s", content)
	}
}

// TestReportFrontendCrashTruncatesStack 验超长栈被截断而不是让日志爆掉。
func TestReportFrontendCrashTruncatesStack(t *testing.T) {
	dir := withTempLogging(t)
	s := &PreviewService{}
	stack := strings.Repeat("x", maxFrontendStack+500)
	if err := s.ReportFrontendCrash("error", "长栈", stack); err != nil {
		t.Fatalf("上报失败：%v", err)
	}
	content := readOnlyLog(t, dir)
	if strings.Contains(content, stack) {
		t.Fatalf("超长栈没有被截断，日志会被撑爆")
	}
	if !strings.Contains(content, "已截断") {
		t.Fatalf("截断没有留下说明，读日志的人会以为栈就这么短：%s", content)
	}
}

// TestRunGuardedRecoversPanic 验服务边界的 panic 被兜住且写进日志。
// 退化验证：把 runGuarded 换成直接 fn()，该用例会因 panic 崩掉。
func TestRunGuardedRecoversPanic(t *testing.T) {
	dir := withTempLogging(t)
	err := runGuarded("保存笔记", func() error { panic("人为制造的 panic") })
	if err == nil {
		t.Fatalf("panic 应该被转成错误，实际返回 nil")
	}
	if !strings.Contains(err.Error(), "保存笔记") {
		t.Fatalf("错误里要说明是哪一步出的问题，实际：%v", err)
	}
	content := readOnlyLog(t, dir)
	if !strings.Contains(content, "捕获到 panic") {
		t.Fatalf("panic 没有被写进日志：%s", content)
	}
	if !strings.Contains(content, "人为制造的 panic") {
		t.Fatalf("日志里没有 panic 内容：%s", content)
	}
}

// TestRunGuardedPassesThrough 验正常路径不被改写。
func TestRunGuardedPassesThrough(t *testing.T) {
	want := os.ErrNotExist
	got := runGuarded("读取", func() error { return want })
	if got != want {
		t.Fatalf("正常错误应原样返回，实际：%v", got)
	}
}

// TestCheckLibraryIntegrityHealthy 验健康库报「通过」且写进日志。
func TestCheckLibraryIntegrityHealthy(t *testing.T) {
	dir := withTempLogging(t)
	libDir := t.TempDir()
	path := filepath.Join(libDir, "knowflick.db")
	created, err := library.Create(contextForTest(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = created.Close()
	if err := CheckLibraryIntegrity(path); err != nil {
		t.Fatalf("健康库不该报错：%v", err)
	}
	content := readOnlyLog(t, dir)
	if !strings.Contains(content, "完整性检查通过") {
		t.Fatalf("日志里没有通过记录：%s", content)
	}
}

// TestCheckLibraryIntegrityMissingFile 验「还没有库」不报错（首启是常态）。
func TestCheckLibraryIntegrityMissingFile(t *testing.T) {
	if err := CheckLibraryIntegrity(filepath.Join(t.TempDir(), "nope.db")); err != nil {
		t.Fatalf("库不存在不该报错：%v", err)
	}
}

// TestIntegrityVerdict 覆盖判定逻辑：ok 通过，其余一律不通过。
//
// 为什么不用「真把库写坏」来测：2026-12-03 实测，写坏 sqlite_schema 的 rootpage 之后
// library.Open 会直接失败（它探测 notes 表结构），根本走不到 quick_check 这一层。
// 硬要造「打得开但不 ok」的库，在不同 SQLite 版本上不可移植——
// 所以把判定抽成纯函数，在这里逐条钉住。
func TestIntegrityVerdict(t *testing.T) {
	tests := []struct {
		name   string
		result string
		ok     bool
	}{
		{"正常", "ok", true},
		{"带空白仍是 ok", "  ok  ", true},
		{"索引损坏", "*** in database main ***\nPage 5: btree initPage() returns error code 11", false},
		{"空结果", "", false},
		{"只有空白", "   ", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, detail := integrityVerdict(tc.result)
			if got != tc.ok {
				t.Fatalf("判定错误：result=%q 期望 ok=%v，实际 %v", tc.result, tc.ok, got)
			}
			if !tc.ok && detail == "" {
				t.Fatalf("未通过时必须给出原因，否则用户只看到「打不开」")
			}
		})
	}
}

// TestCheckLibraryIntegrityCorruptedFile 验真损坏的库不会被判成「通过」。
// 写坏文件后库多半直接打不开——那也是可接受的后果，关键是不能报「通过」。
func TestCheckLibraryIntegrityCorruptedFile(t *testing.T) {
	dir := withTempLogging(t)
	path := filepath.Join(t.TempDir(), "knowflick.db")
	created, err := library.Create(contextForTest(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = created.Close()
	if err := os.WriteFile(path, []byte(strings.Repeat("Z", 512)), 0o600); err != nil {
		t.Fatalf("写入损坏数据失败：%v", err)
	}
	_ = CheckLibraryIntegrity(path)
	content := readOnlyLog(t, dir)
	if strings.Contains(content, "完整性检查通过") {
		t.Fatalf("损坏的库被判成通过，这是最坏的静默失败：%s", content)
	}
}

func readOnlyLog(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读日志目录失败：%v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), logFilePrefix) {
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatalf("读日志失败：%v", err)
			}
			return string(data)
		}
	}
	t.Fatalf("没有找到日志文件")
	return ""
}
