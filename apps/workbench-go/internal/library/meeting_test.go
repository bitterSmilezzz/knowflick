package library

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestMeetingGeneratePersistsArtifactWithProvenance(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	var gotSystem, gotUser string
	out, err := meeting.Generate(ctx, lib.db, meeting.GenerateInput{
		MinutesInput: meeting.MinutesInput{
			NoteID: "note-meeting-1", NoteTitle: "产品周会", TemplateID: meeting.TemplateDecisionsTodo,
			Model: "deepseek-v4.1-flash", TranscriptRev: 2,
			Segments: []transcripts.Segment{
				{StartMs: 0, EndMs: 3000, Speaker: "主持", Text: "确认发布节奏"},
				{StartMs: 3000, EndMs: 8000, Text: "决定周五上线"},
			},
			Attachments: []meeting.AttachmentDigest{{Name: "排期.png", Text: "周五上线"}},
		},
		Now: 9000,
		Complete: func(_ context.Context, system, user string) (string, error) {
			gotSystem, gotUser = system, user
			return "## 已做决策\n- 周五上线 [00:00:03-00:00:08]\n", nil
		},
	})
	if err != nil {
		t.Fatalf("生成纪要失败：%v", err)
	}
	if !strings.Contains(gotSystem, "决策与待办") || !strings.Contains(gotUser, "确认发布节奏") || !strings.Contains(gotUser, "排期.png") {
		t.Fatalf("prompt 内容不符：system=%q user=%q", gotSystem, gotUser)
	}
	if out.ArtifactType != "meeting_minutes" || out.Template != meeting.TemplateDecisionsTodo ||
		out.Model != "deepseek-v4.1-flash" || out.BasedOn != "note:note-meeting-1:transcript:2" ||
		out.Status != artifacts.StatusReady || out.GeneratedAt != 9000 || out.Title != "产品周会 · 决策与待办" {
		t.Fatalf("artifact 字段不符：%+v", out)
	}
	if len(out.SourceNoteIDs) != 1 || out.SourceNoteIDs[0] != "note-meeting-1" {
		t.Fatalf("来源笔记不符：%+v", out.SourceNoteIDs)
	}
	// 已通过 artifacts 包持久化：重新读取验证溯源字段。
	saved, err := artifacts.Get(ctx, lib.db, out.ID)
	if err != nil || saved == nil || saved.ContentMarkdown != "## 已做决策\n- 周五上线 [00:00:03-00:00:08]" ||
		saved.Template != meeting.TemplateDecisionsTodo || saved.BasedOn != "note:note-meeting-1:transcript:2" || saved.Status != artifacts.StatusReady {
		t.Fatalf("持久化产物不符：%+v %v", saved, err)
	}

	// 模型返回空内容：报错且不落产物。
	before := countArtifacts(t, lib)
	if _, err := meeting.Generate(ctx, lib.db, meeting.GenerateInput{
		MinutesInput: meeting.MinutesInput{NoteID: "n1", TemplateID: meeting.TemplateStructured, Segments: []transcripts.Segment{{StartMs: 0, EndMs: 10, Text: "x"}}},
		Complete:     func(context.Context, string, string) (string, error) { return "  ", nil },
	}); err == nil {
		t.Fatal("空输出应报错")
	}
	// 模型调用失败：错误透传且不落产物。
	if _, err := meeting.Generate(ctx, lib.db, meeting.GenerateInput{
		MinutesInput: meeting.MinutesInput{NoteID: "n1", TemplateID: meeting.TemplateStructured, Segments: []transcripts.Segment{{StartMs: 0, EndMs: 10, Text: "x"}}},
		Complete:     func(context.Context, string, string) (string, error) { return "", errors.New("模型不可用") },
	}); err == nil || !strings.Contains(err.Error(), "模型不可用") {
		t.Fatalf("模型错误应透传：%v", err)
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败调用不应落产物：before=%d after=%d", before, after)
	}
}

func countArtifacts(t *testing.T, lib *Library) int {
	t.Helper()
	var count int
	if err := lib.db.QueryRow("SELECT COUNT(*) FROM artifacts").Scan(&count); err != nil {
		t.Fatalf("count artifacts: %v", err)
	}
	return count
}
