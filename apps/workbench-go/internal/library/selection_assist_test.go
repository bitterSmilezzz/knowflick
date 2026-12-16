package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func TestSelectionAssistEnqueueAndHandler(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "sel-note", Title: "产品评审", Body: "长上下文"}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	if _, err := lib.EnqueueSelectionAssist(ctx, meeting.SelectionInput{Selection: " "}); err == nil {
		t.Fatal("空选区应拒绝入队")
	}
	jobID, err := lib.EnqueueSelectionAssist(ctx, meeting.SelectionInput{
		NoteID: "sel-note", NoteTitle: "产品评审", Selection: "下周一发布 v2", Mode: meeting.SelectionModeAnalyze, Context: "上下文内容", Model: "fake-model",
	})
	if err != nil || jobID == "" {
		t.Fatalf("入队失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != meeting.JobKindSelectionAssist || job.ID != jobID {
		t.Fatalf("领取任务不符：%+v %v", job, err)
	}
	var gotUser string
	handler := lib.SelectionAssistHandler(func(_ context.Context, system, user string) (string, error) {
		gotUser = user
		if !strings.Contains(system, "选区助手") || !strings.Contains(system, "分析") {
			t.Fatalf("system prompt: %s", system)
		}
		return "## 分析\n- 发布计划明确（推断：风险在测试排期）", nil
	}, func() time.Time { return time.UnixMilli(7000) })
	var lastReport string
	if err := handler(ctx, *job, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("handler 失败：%v", err)
	}
	if !strings.Contains(gotUser, "下周一发布 v2") || !strings.Contains(gotUser, "上下文内容") || !strings.Contains(gotUser, "笔记标题：产品评审") {
		t.Fatalf("prompt 缺少内容：%s", gotUser)
	}
	if !strings.Contains(lastReport, "选区结果已生成") {
		t.Fatalf("回执不符：%q", lastReport)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("产物列表：%+v %v", list, err)
	}
	item := list[0]
	if item.ArtifactType != "selection_assist" || item.Template != "selection.analyze" || item.Model != "fake-model" ||
		!strings.HasPrefix(item.BasedOn, "note:sel-note:selection:") || item.GeneratedAt != 7000 ||
		len(item.SourceNoteIDs) != 1 || item.SourceNoteIDs[0] != "sel-note" || !strings.Contains(item.Title, "分析") {
		t.Fatalf("选区产物不符：%+v", item)
	}
	// 缺模型函数 / 非法模式 / 空选区 / 空回答都不落产物。
	before := countArtifacts(t, lib)
	for name, run := range map[string]func() error{
		"缺模型": func() error {
			return lib.SelectionAssistHandler(nil, nil)(ctx, *job, func(int, string) {})
		},
		"非法模式": func() error {
			return lib.SelectionAssistHandler(func(context.Context, string, string) (string, error) { return "x", nil }, nil)(ctx, taskqueue.Job{
				Payload: meeting.SelectionPayload(meeting.SelectionInput{Selection: "内容", Mode: "bogus"}),
			}, func(int, string) {})
		},
		"空选区": func() error {
			return lib.SelectionAssistHandler(func(context.Context, string, string) (string, error) { return "x", nil }, nil)(ctx, taskqueue.Job{
				Payload: meeting.SelectionPayload(meeting.SelectionInput{Selection: " ", Mode: meeting.SelectionModeExplain}),
			}, func(int, string) {})
		},
		"空回答": func() error {
			return lib.SelectionAssistHandler(func(context.Context, string, string) (string, error) { return "   ", nil }, nil)(ctx, taskqueue.Job{
				Payload: meeting.SelectionPayload(meeting.SelectionInput{Selection: "内容", Mode: meeting.SelectionModeExplain}),
			}, func(int, string) {})
		},
		"坏载荷": func() error {
			return lib.SelectionAssistHandler(func(context.Context, string, string) (string, error) { return "x", nil }, nil)(ctx, taskqueue.Job{Payload: "{bad"}, func(int, string) {})
		},
	} {
		if err := run(); err == nil {
			t.Fatalf("%s 应报错", name)
		}
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败不应落产物：%d vs %d", before, after)
	}
}
