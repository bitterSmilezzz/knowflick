package library

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/asr"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestMeetingTranscribeHandlerSavesTimestampSegments(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "meeting-segs", Title: "分段周会", Body: ""}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	handler := meeting.TranscribeHandler(lib.db, func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{
			Text: "全文", AudioMS: 6000, Model: "whisper-small",
			Segments: []asr.Segment{
				{StartMs: 0, EndMs: 2500, Text: " 开场 "},
				{StartMs: 2500, EndMs: 6000, Text: "结论"},
				{StartMs: 100, EndMs: 200, Text: "   "},
			},
		}, nil
	}, func() time.Time { return time.UnixMilli(7000) })
	payload := meeting.TranscribePayload(meeting.TranscribeJobPayload{NoteID: "meeting-segs", AudioPath: "media/audio/a.ogg"})
	if err := handler(ctx, taskqueue.Job{Payload: payload}, func(int, string) {}); err != nil {
		t.Fatalf("handler: %v", err)
	}
	run, err := transcripts.LatestRun(ctx, lib.db, "meeting-segs", "media/audio/a.ogg")
	if err != nil || run == nil || run.SegmentCount != 2 {
		t.Fatalf("run: %+v err=%v", run, err)
	}
	segments, err := transcripts.Segments(ctx, lib.db, "meeting-segs", "media/audio/a.ogg", run.Rev)
	if err != nil || len(segments) != 2 {
		t.Fatalf("segments: %+v err=%v", segments, err)
	}
	if segments[0].Text != "开场" || segments[0].StartMs != 0 || segments[0].EndMs != 2500 {
		t.Fatalf("segment 0: %+v", segments[0])
	}
	if segments[1].Text != "结论" || segments[1].StartMs != 2500 || segments[1].EndMs != 6000 {
		t.Fatalf("segment 1: %+v", segments[1])
	}

	// 负起点被钳制为 0；分段全部为空时回退单段（0..audioMs，全文）。
	clamp := meeting.TranscribeHandler(lib.db, func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{Text: " 只有全文 ", AudioMS: 4000, Segments: []asr.Segment{{StartMs: -5, EndMs: 100, Text: "负起点钳制"}}}, nil
	}, func() time.Time { return time.UnixMilli(8000) })
	if err := clamp(ctx, taskqueue.Job{Payload: payload}, func(int, string) {}); err != nil {
		t.Fatalf("clamp handler: %v", err)
	}
	latest, _ := transcripts.LatestRun(ctx, lib.db, "meeting-segs", "media/audio/a.ogg")
	segs, _ := transcripts.Segments(ctx, lib.db, "meeting-segs", "media/audio/a.ogg", latest.Rev)
	if latest.Rev != 2 || len(segs) != 1 || segs[0].StartMs != 0 || segs[0].EndMs != 100 || segs[0].Text != "负起点钳制" {
		t.Fatalf("clamp segments: run=%+v segs=%+v", latest, segs)
	}
	fallback := meeting.TranscribeHandler(lib.db, func(context.Context, string, string) (asr.Result, error) {
		return asr.Result{Text: " 只有全文 ", AudioMS: 4000, Segments: []asr.Segment{{StartMs: 0, EndMs: 10, Text: " "}}}, nil
	}, func() time.Time { return time.UnixMilli(9000) })
	if err := fallback(ctx, taskqueue.Job{Payload: payload}, func(int, string) {}); err != nil {
		t.Fatalf("fallback handler: %v", err)
	}
	latest, _ = transcripts.LatestRun(ctx, lib.db, "meeting-segs", "media/audio/a.ogg")
	segs, _ = transcripts.Segments(ctx, lib.db, "meeting-segs", "media/audio/a.ogg", latest.Rev)
	if latest.Rev != 3 || len(segs) != 1 || segs[0].StartMs != 0 || segs[0].EndMs != 4000 || segs[0].Text != "只有全文" {
		t.Fatalf("fallback segments: run=%+v segs=%+v", latest, segs)
	}
}
