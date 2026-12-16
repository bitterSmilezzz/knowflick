package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/learning"
)

func TestTutorEnqueueAndHandler(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.EnqueueTutorAnswer(ctx, learning.TutorInput{Mode: learning.TutorModeAsk}, ""); err == nil {
		t.Fatal("空问题应拒绝入队")
	}
	jobID, err := lib.EnqueueTutorAnswer(ctx, learning.TutorInput{
		Mode: learning.TutorModeAsk, Question: "什么是流动资产？",
		Sources: []learning.TutorSource{{Title: "教材", Excerpt: "一年内变现"}},
	}, "tutor-model")
	if err != nil || jobID == "" {
		t.Fatalf("入队导师任务失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != learning.JobKindTutor || job.ID != jobID {
		t.Fatalf("领取导师任务不符：%+v %v", job, err)
	}
	handler := lib.TutorHandler(func(_ context.Context, _, user string) (string, error) {
		if !strings.Contains(user, "什么是流动资产") || !strings.Contains(user, "教材") {
			t.Fatalf("导师 prompt 不符：%s", user)
		}
		return "结论：流动资产是一年内变现的资产 [来源：教材]。", nil
	}, func() time.Time { return time.UnixMilli(7000) })
	var lastReport string
	if err := handler(ctx, *job, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("导师 handler 失败：%v", err)
	}
	if !strings.Contains(lastReport, "导师回答已生成") {
		t.Fatalf("回执不符：%q", lastReport)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 || list[0].ArtifactType != "tutor_answer" || list[0].Template != "tutor.ask" || list[0].Model != "tutor-model" {
		t.Fatalf("导师产物不符：%+v %v", list, err)
	}
	// 缺失模型函数 / 空载荷报错且不落产物。
	before := countArtifacts(t, lib)
	noComplete := lib.TutorHandler(nil, nil)
	if err := noComplete(ctx, *job, func(int, string) {}); err == nil {
		t.Fatal("缺模型函数应报错")
	}
	if err := handler(ctx, taskqueue.Job{Payload: `{}`}, func(int, string) {}); err == nil {
		t.Fatal("空载荷应报错")
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败不应落产物：%d vs %d", before, after)
	}
	// 只读库拒绝入队。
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
	if _, err := ro.EnqueueTutorAnswer(ctx, learning.TutorInput{Mode: learning.TutorModeAsk, Question: "x"}, ""); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
}
