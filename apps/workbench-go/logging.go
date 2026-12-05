package main

import (
	"bufio"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"knowflick.local/workbench-go/internal/dataroot"
)

// 日志保留 7 天（P2-1）。按天切文件比「单个文件滚到多大再切」更好用：
// 用户报障时会说「昨天下午」，按日期直接能找到。
const (
	logRetentionDays = 7
	logFilePrefix    = "knowflick-"
	logFileSuffix    = ".log"
)

// logDir 是日志目录：<data_root>/logs。放数据根目录而不是资料库目录——
// 日志是应用级诊断信息，切换资料库不该把它拆散，也不能写进只读库目录。
// 目录做成参数（而不是每次都现算）是为了让测试能指到临时目录，
// 否则用例一跑就污染用户真实的日志目录。
func logDir() string {
	return filepath.Join(dataroot.Dir(), "logs")
}

// setupLogging 把标准库 log 同时接到 stderr 与当天日志文件。
//
// 为什么还留 stderr：从终端启动时用户能直接看到；打包后的 .app 没有终端，
// 这时只有文件。两边都写，代价只是每次多一次 write。
//
// 返回关闭函数，退出时调用；关闭失败不影响退出流程。
func setupLogging(dir string, now time.Time) (func(), error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return func() {}, err
	}
	path := filepath.Join(dir, logFilePrefix+now.Format("2006-01-02")+logFileSuffix)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return func() {}, err
	}
	writer := &splitWriter{console: os.Stderr, file: file}
	log.SetOutput(writer)
	log.SetFlags(log.LstdFlags)
	pruneOldLogs(dir, now, logRetentionDays)
	return func() {
		writer.mu.Lock()
		defer writer.mu.Unlock()
		_ = file.Close()
		writer.file = nil
	}, nil
}

// splitWriter 同时写 stderr 与文件。任一端失败都不影响另一端：
// 磁盘满时日志写不进去，但不该让整个应用跟着崩。
type splitWriter struct {
	mu      sync.Mutex
	console io.Writer
	file    *os.File
}

func (w *splitWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	file := w.file
	w.mu.Unlock()
	if w.console != nil {
		_, _ = w.console.Write(p)
	}
	if file != nil {
		_, _ = file.Write(p)
	}
	return len(p), nil
}

// pruneOldLogs 删除超过保留期的日志文件。
//
// 只认本应用自己命名的 knowflick-YYYY-MM-DD.log：
// 万一 logs 目录被用户挪作他用，宁可漏删也不误删别人的文件。
func pruneOldLogs(dir string, now time.Time, keepDays int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	// 「保留 7 天」= 今天 + 前 6 天，共 7 份。按日期截断再比，
	// 否则同一天里 now 的时分秒会把边界日误判成超期。
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	cutoff := today.AddDate(0, 0, -(keepDays - 1))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, logFilePrefix) || !strings.HasSuffix(name, logFileSuffix) {
			continue
		}
		datePart := strings.TrimSuffix(strings.TrimPrefix(name, logFilePrefix), logFileSuffix)
		stamp, err := time.ParseInLocation("2006-01-02", datePart, now.Location())
		if err != nil {
			continue
		}
		if stamp.Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// OpenLogDirectory 在 Finder 里打开日志目录（P2-1 的设置页入口）。
//
// 用 open 命令而不是 Wails 的对话框：用户要的是「看到目录内容」，
// 不是「选一个目录」。目录不存在就先建，避免点一次报一次错。
func (s *PreviewService) OpenLogDirectory() (string, error) {
	dir := logDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.New("无法创建日志目录：" + err.Error())
	}
	if runtime.GOOS == "darwin" {
		if err := exec.Command("/usr/bin/open", dir).Start(); err != nil {
			return dir, errors.New("无法打开日志目录：" + err.Error())
		}
		return dir, nil
	}
	// 其它平台暂缓（ADR-0044），这里只如实告诉用户目录在哪，不假装能打开。
	return dir, nil
}

// buildWriter 是 splitWriter 的构造器，单独抽出来便于测试直接检查写入行为。
func buildWriter(console io.Writer, file *os.File) *splitWriter {
	return &splitWriter{console: console, file: file}
}

// LatestLogLine 返回当天日志的最后一行，供设置页确认「日志确实在写」。
// 没有日志文件时返回空串，不报错——新装用户还没产生日志是正常的。
func (s *PreviewService) LatestLogLine() string {
	dir := logDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, logFilePrefix) || !strings.HasSuffix(name, logFileSuffix) {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return ""
	}
	sort.Strings(names)
	newest := names[len(names)-1]
	file, err := os.Open(filepath.Join(dir, newest))
	if err != nil {
		return ""
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	last := ""
	for scanner.Scan() {
		last = scanner.Text()
	}
	return last
}
