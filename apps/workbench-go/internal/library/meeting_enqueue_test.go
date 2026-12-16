package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/asr"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestMeetingEnqueueAndHandlers(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "周会", Body: ""}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", SourceRef: "media/audio/a.webm", Model: "whisper-small",
		Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 3000, Text: "决定周五上线"}},
	}, 1500); err != nil {
		t.Fatalf("保存转写失败：%v", err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}

	// 入队纪要生成任务并用包装后的 handler 执行。
	minutesJobID, err := lib.EnqueueMeetingMinutes(ctx, "n1", "", meeting.TemplateDecisionsTodo, "fake", "", 0)
	if err != nil || minutesJobID == "" {
		t.Fatalf("入队纪要失败：%q %v", minutesJobID, err)
	}
	claimed, err := queue.Claim(ctx, "w")
	if err != nil || claimed == nil || claimed.Kind != meeting.JobKindMinutes || claimed.ID != minutesJobID {
		t.Fatalf("领取纪要任务不符：%+v %v", claimed, err)
	}
	minutesHandler := lib.MeetingMinutesHandler(func(context.Context, string, string) (string, error) {
		return "## 决策\n- 周五上线", nil
	}, func() time.Time { return time.UnixMilli(5000) })
	if err := minutesHandler(ctx, *claimed, func(int, string) {}); err != nil {
		t.Fatalf("纪要 handler 失败：%v", err)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 || list[0].Template != meeting.TemplateDecisionsTodo || list[0].Model != "fake" {
		t.Fatalf("纪要产物不符：%+v %v", list, err)
	}
	if len(list[0].SourceNoteIDs) != 1 || list[0].SourceNoteIDs[0] != "n1" {
		t.Fatalf("纪要来源不符：%+v", list[0].SourceNoteIDs)
	}

	// 入队转写任务并用包装后的 handler 执行：同一来源版本递增。
	transcribeJobID, err := lib.EnqueueMeetingTranscribe(ctx, "n1", "/tmp/meeting.wav", "media/audio/a.webm", "")
	if err != nil || transcribeJobID == "" {
		t.Fatalf("入队转写失败：%q %v", transcribeJobID, err)
	}
	claimed2, err := queue.Claim(ctx, "w")
	if err != nil || claimed2 == nil || claimed2.Kind != meeting.JobKindTranscribe || claimed2.ID != transcribeJobID {
		t.Fatalf("领取转写任务不符：%+v %v", claimed2, err)
	}
	transcribeHandler := lib.MeetingTranscribeHandler(func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{Text: "新的转写全文", AudioMS: 8000, Model: "whisper-small"}, nil
	}, func() time.Time { return time.UnixMilli(6000) })
	if err := transcribeHandler(ctx, *claimed2, func(int, string) {}); err != nil {
		t.Fatalf("转写 handler 失败：%v", err)
	}
	latest, err := transcripts.LatestRun(ctx, lib.db, "n1", "media/audio/a.webm")
	if err != nil || latest == nil || latest.Rev != 2 || latest.SegmentCount != 1 {
		t.Fatalf("转写版本不符：%+v %v", latest, err)
	}

	// 入队校验。
	if _, err := lib.EnqueueMeetingTranscribe(ctx, "missing", "/tmp/a.wav", "", ""); err == nil || !strings.Contains(err.Error(), "不存在") {
		t.Fatalf("缺失笔记应拒绝转写入队：%v", err)
	}
	if _, err := lib.EnqueueMeetingTranscribe(ctx, "n1", "", "", ""); err == nil {
		t.Fatal("缺少音频路径应拒绝")
	}
	if _, err := lib.EnqueueMeetingMinutes(ctx, "n1", "", "", "m", "", 0); err == nil {
		t.Fatal("缺少模板应拒绝")
	}
	if _, err := lib.EnqueueMeetingMinutes(ctx, "missing", "", meeting.TemplateStructured, "m", "", 0); err == nil {
		t.Fatal("缺失笔记应拒绝纪要入队")
	}
}
