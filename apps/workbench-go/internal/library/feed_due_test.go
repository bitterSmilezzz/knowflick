package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/feeds"
)

func TestEnqueueDueFeedPolls(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	due, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/a.xml", IntervalMinutes: 60,
	}, 1000)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	fresh, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "已刷新", TargetURL: "https://example.com/b.xml", IntervalMinutes: 60,
	}, 1000)
	if err != nil {
		t.Fatalf("保存已刷新源失败：%v", err)
	}
	disabled := false
	if _, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "禁用", TargetURL: "https://example.com/c.xml", Enabled: &disabled,
	}, 1000); err != nil {
		t.Fatalf("保存禁用源失败：%v", err)
	}
	if err := feeds.RecordPollResult(ctx, lib.db, fresh.ID, feeds.PollResult{
		Status: feeds.StatusOK, Cursor: "c1", PolledAt: 100_000, Success: true,
	}, 100_000); err != nil {
		t.Fatalf("记录拉取失败：%v", err)
	}

	// now=100_000：due 从未拉取应入队；fresh 在间隔内；disabled 不入队。
	count, err := lib.EnqueueDueFeedPolls(ctx, 100_000)
	if err != nil || count != 1 {
		t.Fatalf("首次入队数量不符：%d %v", count, err)
	}
	// 已有 queued 任务时再次调度不重复入队。
	count, err = lib.EnqueueDueFeedPolls(ctx, 100_000)
	if err != nil || count != 0 {
		t.Fatalf("重复调度应为 0：%d %v", count, err)
	}
	// 消费掉 queued 任务后，fresh 在 60 分钟内仍不入队。
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != feeds.JobKindFeedPoll {
		t.Fatalf("领取任务不符：%+v %v", job, err)
	}
	if err := queue.Complete(ctx, job.ID, "w"); err != nil {
		t.Fatalf("完成已领取任务失败：%v", err)
	}
	// 让 due 的 last_polled_at 变新，避免干扰后续断言。
	if err := feeds.RecordPollResult(ctx, lib.db, due.ID, feeds.PollResult{
		Status: feeds.StatusOK, Cursor: "c0", PolledAt: 100_000, Success: true,
	}, 100_000); err != nil {
		t.Fatalf("记录 due 拉取失败：%v", err)
	}
	count, err = lib.EnqueueDueFeedPolls(ctx, 100_000+59*60_000)
	if err != nil || count != 0 {
		t.Fatalf("间隔内不应入队：%d %v", count, err)
	}
	// 超过 60 分钟后两个启用源都到期。
	count, err = lib.EnqueueDueFeedPolls(ctx, 100_000+60*60_000)
	if err != nil || count != 2 {
		t.Fatalf("到期应入队两个：%d %v", count, err)
	}
	// 只读库拒绝。
	path := filepath.Join(t.TempDir(), "ro.db")
	writable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读库失败：%v", err)
	}
	_ = writable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.EnqueueDueFeedPolls(ctx, 1000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
}
