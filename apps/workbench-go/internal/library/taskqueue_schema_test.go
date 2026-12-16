package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/taskqueue"
)

func TestLibrarySchemaIncludesTaskQueue(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	q, err := taskqueue.New(ctx, lib.db, taskqueue.Options{})
	if err != nil {
		t.Fatalf("资料库应已包含任务队列表：%v", err)
	}
	job, created, err := q.Enqueue(ctx, taskqueue.JobInput{Kind: "note.reindex", IdempotencyKey: "reindex-1"})
	if err != nil || !created {
		t.Fatalf("入队失败：created=%v err=%v", created, err)
	}
	claimed, err := q.Claim(ctx, "library-test-worker")
	if err != nil || claimed == nil || claimed.ID != job.ID {
		t.Fatalf("领取失败：%+v %v", claimed, err)
	}
	if err := q.Complete(ctx, claimed.ID, "library-test-worker"); err != nil {
		t.Fatalf("完成任务失败：%v", err)
	}
	counts, err := q.Counts(ctx)
	if err != nil || counts[taskqueue.StateSucceeded] != 1 {
		t.Fatalf("任务状态计数不符：%+v %v", counts, err)
	}
}
