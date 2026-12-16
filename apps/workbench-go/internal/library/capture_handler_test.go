package library

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/taskqueue"
)

const captureSampleHTML = `<html><head>
<title>原始标题</title>
<meta property="og:title" content="页面标题">
<meta name="description" content="页面摘要">
<meta property="og:site_name" content="Example Site">
<meta name="author" content="作者甲">
</head><body>正文</body></html>`

func TestCaptureFetchHandlerEnrichesFragmentAndNote(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	q, err := taskqueue.New(ctx, lib.db, taskqueue.Options{})
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	now := time.Now().UnixMilli()
	res, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://Example.com/a#x", Intent: "参考这个页面",
	}, now)
	if err != nil {
		t.Fatalf("捕获失败：%v", err)
	}
	job, err := q.Claim(ctx, "capture-worker")
	if err != nil || job == nil || job.Kind != "capture.fetch" {
		t.Fatalf("领取任务失败：%+v %v", job, err)
	}
	var gotURL string
	handler := lib.CaptureFetchHandler(func(_ context.Context, target string) (string, string, error) {
		gotURL = target
		return captureSampleHTML, "https://example.com/a", nil
	}, func() time.Time { return time.UnixMilli(now + 5000) })
	var lastReport string
	if err := handler(ctx, *job, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("handler 失败：%v", err)
	}
	if gotURL != "https://Example.com/a#x" {
		t.Fatalf("抓取地址不符：%q", gotURL)
	}
	if !strings.Contains(lastReport, "已补全") {
		t.Fatalf("最终回执不符：%q", lastReport)
	}
	frag, err := fragments.Get(ctx, lib.db, res.NoteID)
	if err != nil || frag == nil || frag.Site != "Example Site" || frag.Author != "作者甲" || frag.Intent != "参考这个页面" || frag.SourceURL != "https://Example.com/a#x" {
		t.Fatalf("碎片补全不符：%+v %v", frag, err)
	}
	note, err := lib.get(ctx, res.NoteID)
	if err != nil || note == nil || note.Title != "页面标题" || note.Body != "页面摘要" || note.Revision != 2 {
		t.Fatalf("笔记补全不符：%+v %v", note, err)
	}
	hist, err := lib.History(ctx, res.NoteID)
	if err != nil || len(hist) != 2 {
		t.Fatalf("应产生第二版修订：%+v %v", hist, err)
	}
}

func TestCaptureFetchHandlerPreservesUserTitleAndHandlesFailures(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	q, err := taskqueue.New(ctx, lib.db, taskqueue.Options{})
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	now := time.Now().UnixMilli()

	// 用户自填标题：不被页面标题覆盖；空正文用页面摘要补全。
	custom, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://example.com/b", NoteTitle: "我的标题",
	}, now)
	if err != nil {
		t.Fatalf("捕获失败：%v", err)
	}
	handler := lib.CaptureFetchHandler(func(context.Context, string) (string, string, error) {
		return captureSampleHTML, "https://example.com/b", nil
	}, nil)
	jobPayload := `{"noteId":"` + custom.NoteID + `","url":"https://example.com/b","kind":"link"}`
	if err := handler(ctx, taskqueue.Job{Payload: jobPayload}, func(int, string) {}); err != nil {
		t.Fatalf("handler: %v", err)
	}
	note, _ := lib.get(ctx, custom.NoteID)
	if note == nil || note.Title != "我的标题" || note.Body != "页面摘要" {
		t.Fatalf("用户标题应保留且摘要补全：%+v", note)
	}

	// 抓取失败：返回错误，笔记/碎片保持不变。
	failing := lib.CaptureFetchHandler(func(context.Context, string) (string, string, error) {
		return "", "", errors.New("网络不可达")
	}, nil)
	failRes, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://example.com/fail",
	}, now+10)
	if err != nil {
		t.Fatalf("捕获失败：%v", err)
	}
	failPayload := `{"noteId":"` + failRes.NoteID + `","url":"https://example.com/fail","kind":"link"}`
	if err := failing(ctx, taskqueue.Job{Payload: failPayload}, func(int, string) {}); err == nil || !strings.Contains(err.Error(), "网络不可达") {
		t.Fatalf("抓取失败应透传：%v", err)
	}
	failNote, _ := lib.get(ctx, failRes.NoteID)
	if failNote == nil || failNote.Title != "example.com" || failNote.Body != "" || failNote.Revision != 1 {
		t.Fatalf("失败后笔记不应变化：%+v", failNote)
	}
	failFrag, _ := fragments.Get(ctx, lib.db, failRes.NoteID)
	if failFrag == nil || failFrag.Site != "" || failFrag.Author != "" {
		t.Fatalf("失败后碎片不应变化：%+v", failFrag)
	}

	// 无 URL 的灵感任务：直接成功且不调用抓取。
	called := false
	noURL := lib.CaptureFetchHandler(func(context.Context, string) (string, string, error) {
		called = true
		return "", "", nil
	}, nil)
	if err := noURL(ctx, taskqueue.Job{Payload: `{"noteId":"x","url":""}`}, func(int, string) {}); err != nil || called {
		t.Fatalf("空 URL 应跳过抓取：called=%v err=%v", called, err)
	}
	if err := handler(ctx, taskqueue.Job{Payload: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("缺 noteId 应报错")
	}
	// 片段不存在：报错。
	if err := handler(ctx, taskqueue.Job{Payload: `{"noteId":"missing","url":"https://example.com"}`}, func(int, string) {}); err == nil {
		t.Fatal("碎片不存在应报错")
	}
}
