package main

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/taskqueue"
)

// TestTaskQueueSummaryAndRetry 验 WP-02 的「失败记录 + 重试入口」：
// 死信任务能在诊断视图里看到，重试后回到队列并清空失败计数与错误摘要。
func TestTaskQueueSummaryAndRetry(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("建队列失败：%v", err)
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind: "capture.fetch", Payload: `{"url":"https://example.com"}`, MaxAttempts: 1,
	})
	if err != nil {
		t.Fatalf("入队失败：%v", err)
	}
	claimed, err := queue.Claim(ctx, "worker-test")
	if err != nil || claimed == nil {
		t.Fatalf("认领失败：%v %v", claimed, err)
	}
	if _, err := queue.Fail(ctx, job.ID, "worker-test", "抓取超时：例子站点没有响应"); err != nil {
		t.Fatalf("标记失败失败：%v", err)
	}

	svc := &PreviewService{current: lib, generation: 7, writable: true}
	summary, err := svc.TaskQueueSummary(ctx, 7)
	if err != nil {
		t.Fatalf("读取诊断视图失败：%v", err)
	}
	if summary.Counts[string(taskqueue.StateDead)] != 1 {
		t.Fatalf("失败计数不符：%+v", summary.Counts)
	}
	if len(summary.Failures) != 1 || summary.Failures[0].ID != job.ID || summary.Failures[0].LastError == "" {
		t.Fatalf("失败列表不符：%+v", summary.Failures)
	}

	// 代际不符 / 只读库都拒绝。
	if _, err := svc.TaskQueueSummary(ctx, 8); err == nil {
		t.Fatal("代际不符应拒绝")
	}
	if ok, err := svc.RetryTask(ctx, 7, " "); err == nil || ok {
		t.Fatalf("空任务标识应拒绝：%v %v", ok, err)
	}
	ok, err := svc.RetryTask(ctx, 7, job.ID)
	if err != nil || !ok {
		t.Fatalf("重试失败：%v %v", ok, err)
	}
	again, err := queue.Get(ctx, job.ID)
	if err != nil || again == nil {
		t.Fatalf("重读任务失败：%v", err)
	}
	if again.State != taskqueue.StateQueued || again.Attempts != 0 || again.LastError != "" {
		t.Fatalf("重试后状态不符：%+v", again)
	}
	// 已在队列里的任务再点重试不产生变化。
	if ok, err := svc.RetryTask(ctx, 7, job.ID); err != nil || ok {
		t.Fatalf("重复重试不该有变化：%v %v", ok, err)
	}
}

func TestTaskQueueSummaryRejectsReadOnly(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = lib.Close()
	readonly, err := library.Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = readonly.Close() }()
	svc := &PreviewService{current: readonly, generation: 1, writable: false}
	if _, err := svc.TaskQueueSummary(ctx, 1); err == nil {
		t.Fatal("只读库应拒绝任务队列诊断")
	}
	if ok, err := svc.RetryTask(ctx, 1, "any"); err == nil || ok {
		t.Fatalf("只读库应拒绝重试：%v %v", ok, err)
	}
}

func TestTaskQueuePauseKindViaService(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	svc := &PreviewService{current: lib, generation: 3, writable: true}
	if err := svc.PauseTaskKind(ctx, 3, "feed.poll"); err != nil {
		t.Fatalf("暂停失败：%v", err)
	}
	summary, err := svc.TaskQueueSummary(ctx, 3)
	if err != nil {
		t.Fatalf("读诊断失败：%v", err)
	}
	if len(summary.Paused) != 1 || summary.Paused[0] != "feed.poll" {
		t.Fatalf("暂停列表不符：%+v", summary.Paused)
	}
	if err := svc.PauseTaskKind(ctx, 3, " "); err == nil {
		t.Fatal("空类型应拒绝")
	}
	if ok, err := svc.ResumeTaskKind(ctx, 3, "feed.poll"); err != nil || !ok {
		t.Fatalf("恢复失败：%v %v", ok, err)
	}
	if ok, err := svc.ResumeTaskKind(ctx, 3, "feed.poll"); err != nil || ok {
		t.Fatalf("重复恢复不该有变化：%v %v", ok, err)
	}
	summary, _ = svc.TaskQueueSummary(ctx, 3)
	if len(summary.Paused) != 0 {
		t.Fatalf("恢复后暂停列表应为空：%+v", summary.Paused)
	}
}
