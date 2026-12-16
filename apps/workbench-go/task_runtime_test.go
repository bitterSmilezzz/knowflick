package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/library"
)

func TestLibraryTaskRuntimeRunsCaptureFetch(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := library.Create(ctx, dir)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	now := time.Now().UnixMilli()
	captured, err := lib.CaptureFragment(ctx, queue, library.CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://example.com/post", Intent: "参考风格",
	}, now)
	if err != nil {
		t.Fatalf("捕获失败：%v", err)
	}
	var gotURL string
	runtime := &libraryTaskRuntime{}
	if err := runtime.start(lib, libraryTaskOptions{
		PollInterval: 2 * time.Millisecond,
		Fetch: func(_ context.Context, targetURL string) (string, string, error) {
			gotURL = targetURL
			return `<html><head><title>页面标题</title><meta name="description" content="页面摘要"><meta property="og:site_name" content="Example"></head></html>`,
				"https://example.com/post", nil
		},
	}); err != nil {
		t.Fatalf("启动运行时失败：%v", err)
	}
	defer runtime.stop()

	findNote := func() *library.Note {
		page, err := lib.List(ctx, 0)
		if err != nil {
			t.Fatalf("读取笔记列表失败：%v", err)
		}
		for i := range page.Notes {
			if page.Notes[i].ID == captured.NoteID {
				return &page.Notes[i]
			}
		}
		return nil
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		note := findNote()
		if note != nil && note.Title == "页面标题" {
			if note.Body != "页面摘要" {
				t.Fatalf("摘要未补全：%+v", note)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("capture.fetch 未被运行器处理：note=%+v", note)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if gotURL != "https://example.com/post" {
		t.Fatalf("抓取地址不符：%q", gotURL)
	}
}
