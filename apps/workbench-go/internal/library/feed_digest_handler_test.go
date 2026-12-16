package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func TestFeedDigestHandlerAndEnqueue(t *testing.T) {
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
		t.Fatalf("保存来源失败：%v", err)
	}
	if _, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: source.ID, GUID: "g1", URL: "https://example.com/1", Title: "模型发布",
		Summary: "新模型发布", PublishedAt: 2000,
	}, 2000); err != nil {
		t.Fatalf("写入条目失败：%v", err)
	}

	// 入队校验。
	if _, err := lib.EnqueueFeedDigest(ctx, "bogus", nil, ""); err == nil {
		t.Fatal("非法周期应拒绝")
	}
	jobID, err := lib.EnqueueFeedDigest(ctx, "", []string{source.ID}, "fake-model")
	if err != nil || jobID == "" {
		t.Fatalf("入队摘要失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != feeds.JobKindDigest || job.ID != jobID {
		t.Fatalf("领取摘要任务不符：%+v %v", job, err)
	}
	var lastReport string
	handler := lib.FeedDigestHandler(func(_ context.Context, system, user string) (string, error) {
		if !strings.Contains(system, "不得编造") || !strings.Contains(user, "模型发布") || !strings.Contains(user, "AI 观察") {
			t.Fatalf("摘要 prompt 不符：system=%q user=%q", system, user)
		}
		return "## 今日要点\n- 新模型发布（AI 观察：模型发布）", nil
	}, func() time.Time { return time.UnixMilli(9000) })
	if err := handler(ctx, *job, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("摘要 handler 失败：%v", err)
	}
	if !strings.Contains(lastReport, "摘要已生成") {
		t.Fatalf("最终回执不符：%q", lastReport)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("摘要产物数量不符：%+v %v", list, err)
	}
	if list[0].ArtifactType != "feed_digest" || list[0].Template != "digest.daily" || list[0].Model != "fake-model" || list[0].BasedOn != "feed-items:1" {
		t.Fatalf("摘要产物字段不符：%+v", list[0])
	}

	// 空条目时拒绝且不落产物。
	emptySrc, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{Type: feeds.TypeRSS, TargetURL: "https://example.com/empty.xml"}, 1000)
	if err != nil {
		t.Fatalf("保存空源失败：%v", err)
	}
	emptyHandler := lib.FeedDigestHandler(func(context.Context, string, string) (string, error) {
		return "x", nil
	}, nil)
	if err := emptyHandler(ctx, taskqueue.Job{Payload: feeds.DigestPayload(feeds.DigestJobPayload{
		Period: feeds.PeriodDaily, SourceIDs: []string{emptySrc.ID},
	})}, func(int, string) {}); err == nil || !strings.Contains(err.Error(), "没有可用于摘要") {
		t.Fatalf("无条目应报错：%v", err)
	}
	if err := handler(ctx, taskqueue.Job{Payload: "{"}, func(int, string) {}); err == nil {
		t.Fatal("非法载荷应报错")
	}
}
