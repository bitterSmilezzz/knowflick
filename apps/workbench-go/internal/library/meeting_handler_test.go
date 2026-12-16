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
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestMeetingMinutesHandlerGeneratesArtifact(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "meeting-note", Title: "产品周会", Body: "会议笔记正文"}, 0, 1000); err != nil {
		t.Fatalf("创建会议笔记失败：%v", err)
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "meeting-note", SourceRef: "media/audio/meeting.webm", Model: "whisper-small", Lang: "zh",
		Segments: []transcripts.SegmentInput{
			{StartMs: 0, EndMs: 3000, Text: "先同步上周进展", Speaker: "主持"},
			{StartMs: 3000, EndMs: 6000, Text: "决定周五上线"},
		},
	}, 2000); err != nil {
		t.Fatalf("保存转写失败：%v", err)
	}
	var gotUser string
	handler := meeting.MinutesHandler(lib.db, func(_ context.Context, _, user string) (string, error) {
		gotUser = user
		return "## 已做决策\n- 周五上线 [00:00:03-00:00:06]", nil
	}, func() time.Time { return time.UnixMilli(9000) })
	var lastReport string
	report := func(_ int, message string) { lastReport = message }
	err = handler(ctx, taskqueue.Job{
		Kind: meeting.JobKindMinutes,
		Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
			NoteID: "meeting-note", NoteTitle: "产品周会", TemplateID: meeting.TemplateDecisionsTodo, Model: "fake-model",
		}),
	}, report)
	if err != nil {
		t.Fatalf("handler 失败：%v", err)
	}
	if !strings.Contains(gotUser, "决定周五上线") || !strings.Contains(gotUser, "产品周会") {
		t.Fatalf("prompt 缺少转写/标题：%s", gotUser)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("产物数量不符：%+v %v", list, err)
	}
	item := list[0]
	if item.ArtifactType != "meeting_minutes" || item.Template != meeting.TemplateDecisionsTodo ||
		item.Model != "fake-model" || item.BasedOn != "note:meeting-note:transcript:1" ||
		item.GeneratedAt != 9000 || len(item.SourceNoteIDs) != 1 || item.SourceNoteIDs[0] != "meeting-note" {
		t.Fatalf("产物溯源字段不符：%+v", item)
	}
	if !strings.Contains(lastReport, "纪要已生成") {
		t.Fatalf("最终进度回执不符：%q", lastReport)
	}

	// 没有转写的笔记应报错且不落产物。
	before := countArtifacts(t, lib)
	err = handler(ctx, taskqueue.Job{Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
		NoteID: "no-transcript", TemplateID: meeting.TemplateStructured,
	})}, report)
	if err == nil || !strings.Contains(err.Error(), "转写") {
		t.Fatalf("无转写应报错：%v", err)
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败不应落产物：%d vs %d", before, after)
	}
	// 缺 noteId / 非法模板 / 空转写版本报错。
	if err := handler(ctx, taskqueue.Job{Payload: `{}`}, report); err == nil {
		t.Fatal("缺 noteId 应报错")
	}
	if err := handler(ctx, taskqueue.Job{Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
		NoteID: "meeting-note", TemplateID: "bogus",
	})}, report); err == nil {
		t.Fatal("非法模板应报错")
	}
	if err := handler(ctx, taskqueue.Job{Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
		NoteID: "meeting-note", TemplateID: meeting.TemplateStructured, TranscriptRev: 99, SourceRef: "media/audio/meeting.webm",
	})}, report); err == nil {
		t.Fatal("不存在的转写版本应报错")
	}
}
