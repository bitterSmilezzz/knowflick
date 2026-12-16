package library

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/feeds"
)

const feedHandlerRSS = `<?xml version="1.0"?><rss version="2.0"><channel><title>AI 观察</title><link>https://example.com/</link>
<item><title>第一篇</title><link>https://example.com/p/1</link><guid>g-1</guid><pubDate>Wed, 16 Dec 2026 08:00:00 +0800</pubDate></item>
</channel></rss>`

func TestFeedEnqueueAndHandler(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	source, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1000)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	jobID, err := lib.EnqueueFeedPoll(ctx, source.ID)
	if err != nil || jobID == "" {
		t.Fatalf("入队 feed.poll 失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "feed-worker")
	if err != nil || job == nil || job.ID != jobID || job.Kind != feeds.JobKindFeedPoll {
		t.Fatalf("领取任务不符：%+v %v", job, err)
	}
	handler := lib.FeedPollHandler(func(_ context.Context, target string) ([]byte, string, error) {
		if target != source.TargetURL {
			t.Fatalf("抓取地址不符：%q", target)
		}
		return []byte(feedHandlerRSS), "https://example.com/feed.xml", nil
	}, func() time.Time { return time.UnixMilli(5000) })
	if err := handler(ctx, *job, func(int, string) {}); err != nil {
		t.Fatalf("handler 失败：%v", err)
	}
	after, _ := feeds.GetSource(ctx, lib.db, source.ID)
	if after == nil || after.LastStatus != feeds.StatusOK || after.LastSuccessAt != 5000 || after.LastCursor != "g-1" {
		t.Fatalf("来源状态不符：%+v", after)
	}
	items, err := feeds.ListItems(ctx, lib.db, feeds.ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 || items[0].Title != "第一篇" {
		t.Fatalf("条目不符：%+v %v", items, err)
	}

	// 校验：不存在/已禁用的源拒绝入队。
	if _, err := lib.EnqueueFeedPoll(ctx, "missing"); err == nil {
		t.Fatal("不存在的订阅源应报错")
	}
	disabled := false
	off, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{
		Type: feeds.TypeRSS, TargetURL: "https://example.com/off.xml", Enabled: &disabled,
	}, 1100)
	if err != nil {
		t.Fatalf("保存禁用源失败：%v", err)
	}
	if _, err := lib.EnqueueFeedPoll(ctx, off.ID); err == nil {
		t.Fatal("已禁用订阅源应报错")
	}
	// 只读库拒绝。
	path := filepath.Join(t.TempDir(), "ro.db")
	writable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读测试库失败：%v", err)
	}
	_ = writable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.EnqueueFeedPoll(ctx, source.ID); err != ErrReadOnly {
		t.Fatalf("只读库应返回 ErrReadOnly：%v", err)
	}
}
