package library

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/asr"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestMeetingTranscribeHandlerSavesTranscript(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "meeting-note", Title: "周会", Body: ""}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	var gotPath, gotModel string
	handler := meeting.TranscribeHandler(lib.db, func(_ context.Context, audioPath, model string) (asr.Result, error) {
		gotPath, gotModel = audioPath, model
		return asr.Result{Text: "  今天的会议内容是确认发布计划。 ", AudioMS: 6000, Model: "whisper-small"}, nil
	}, func() time.Time { return time.UnixMilli(7000) })
	var lastReport string
	report := func(_ int, message string) { lastReport = message }
	payload := meeting.TranscribePayload(meeting.TranscribeJobPayload{
		NoteID: "meeting-note", AudioPath: "media/audio/meeting.webm", Model: "whisper-small",
	})
	if err := handler(ctx, taskqueue.Job{Kind: meeting.JobKindTranscribe, Payload: payload}, report); err != nil {
		t.Fatalf("handler 失败：%v", err)
	}
	if gotPath != "media/audio/meeting.webm" || gotModel != "whisper-small" {
		t.Fatalf("转写入参不符：%q %q", gotPath, gotModel)
	}
	if !strings.Contains(lastReport, "转写已完成") {
		t.Fatalf("最终回执不符：%q", lastReport)
	}
	run, err := transcripts.LatestRun(ctx, lib.db, "meeting-note", "media/audio/meeting.webm")
	if err != nil || run == nil || run.Rev != 1 || run.Model != "whisper-small" || run.AudioMs != 6000 || run.SegmentCount != 1 {
		t.Fatalf("转写运行记录不符：%+v %v", run, err)
	}
	segs, err := transcripts.Segments(ctx, lib.db, "meeting-note", "media/audio/meeting.webm", 0)
	if err != nil || len(segs) != 1 || segs[0].Text != "今天的会议内容是确认发布计划。" || segs[0].StartMs != 0 || segs[0].EndMs != 6000 {
		t.Fatalf("转写分段不符：%+v %v", segs, err)
	}
	// 再次转写：同来源版本递增，旧版本保留。
	if err := handler(ctx, taskqueue.Job{Payload: payload}, report); err != nil {
		t.Fatalf("第二次转写失败：%v", err)
	}
	latest, _ := transcripts.LatestRun(ctx, lib.db, "meeting-note", "media/audio/meeting.webm")
	if latest == nil || latest.Rev != 2 {
		t.Fatalf("重转写应递增版本：%+v", latest)
	}
	oldSegs, _ := transcripts.Segments(ctx, lib.db, "meeting-note", "media/audio/meeting.webm", 1)
	if len(oldSegs) != 1 {
		t.Fatalf("旧版本应保留：%+v", oldSegs)
	}

	// 缺少参数 / 转写失败 / 空文本都报错，且不新增转写版本。
	before, _ := transcripts.LatestRun(ctx, lib.db, "meeting-note", "media/audio/meeting.webm")
	if err := handler(ctx, taskqueue.Job{Payload: `{}`}, report); err == nil {
		t.Fatal("缺参数应报错")
	}
	if err := handler(ctx, taskqueue.Job{Payload: meeting.TranscribePayload(meeting.TranscribeJobPayload{
		NoteID: "meeting-note",
	})}, report); err == nil {
		t.Fatal("缺 audioPath 应报错")
	}
	nilHandler := meeting.TranscribeHandler(lib.db, nil, nil)
	if err := nilHandler(ctx, taskqueue.Job{Payload: payload}, report); err == nil {
		t.Fatal("缺转写实现应报错")
	}
	emptyHandler := meeting.TranscribeHandler(lib.db, func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{Text: "  ", AudioMS: 1000}, nil
	}, nil)
	if err := emptyHandler(ctx, taskqueue.Job{Payload: payload}, report); err == nil || !strings.Contains(err.Error(), "没有产出文本") {
		t.Fatalf("空文本应报错：%v", err)
	}
	failHandler := meeting.TranscribeHandler(lib.db, func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{}, errors.New("模型未下载")
	}, nil)
	if err := failHandler(ctx, taskqueue.Job{Payload: payload}, report); err == nil || !strings.Contains(err.Error(), "模型未下载") {
		t.Fatalf("转写错误应透传：%v", err)
	}
	after, _ := transcripts.LatestRun(ctx, lib.db, "meeting-note", "media/audio/meeting.webm")
	if after == nil || before == nil || after.Rev != before.Rev {
		t.Fatalf("失败不应新增版本：before=%+v after=%+v", before, after)
	}
}
