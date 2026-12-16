package meeting

import (
	"context"
	"errors"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/transcripts"
)

func TestTemplatesAndPrompt(t *testing.T) {
	if got := len(Templates()); got != 3 {
		t.Fatalf("expected 3 templates, got %d", got)
	}
	prompt, err := BuildPrompt(MinutesInput{
		NoteTitle:  "周会",
		TemplateID: TemplateDecisionsTodo,
		Segments: []transcripts.Segment{
			{StartMs: 0, EndMs: 5200, Speaker: "主持人", Text: "  先确认发布计划。  "},
			{StartMs: 3661000, EndMs: 3665000, Text: "决定周五上线，负责人待定。"},
			{StartMs: 4000, EndMs: 5000, Text: "   "},
		},
		Attachments:  []AttachmentDigest{{Name: "排期.png", Text: "周五上线"}},
		ExtraContext: " 注意保留负责人未定的信息 ",
	})
	if err != nil {
		t.Fatalf("build prompt: %v", err)
	}
	if !strings.Contains(prompt.System, "不得编造") || !strings.Contains(prompt.System, "决策与待办") {
		t.Fatalf("system prompt missing guardrails/template: %s", prompt.System)
	}
	user := prompt.User
	for _, want := range []string{
		"会议标题：周会", "纪要模板：决策与待办", "[00:00:00-00:00:05] 主持人：先确认发布计划。",
		"[01:01:01-01:01:05] 决定周五上线", "附件：排期.png", "周五上线", "补充说明", "负责人未定",
	} {
		if !strings.Contains(user, want) {
			t.Fatalf("user prompt missing %q:\n%s", want, user)
		}
	}
	if strings.Contains(user, "   ") || strings.Contains(user, "[00:00:04-00:00:05]") {
		t.Fatalf("prompt should trim/omit blank segments: %s", user)
	}

	if _, err := BuildPrompt(MinutesInput{TemplateID: "bogus", Segments: []transcripts.Segment{{Text: "x"}}}); err == nil {
		t.Fatal("unknown template should fail")
	}
	if _, err := BuildPrompt(MinutesInput{TemplateID: TemplateStructured}); err == nil {
		t.Fatal("empty input should fail")
	}
	// 只有附件没有转写也可以生成。
	if p, err := BuildPrompt(MinutesInput{TemplateID: TemplateStructured, Attachments: []AttachmentDigest{{Name: "a.pdf", Text: "内容"}}}); err != nil || !strings.Contains(p.User, "无转写内容") {
		t.Fatalf("attachment-only prompt: %+v %v", p, err)
	}
}

func TestGeneratePromptAndErrors(t *testing.T) {
	// Generate 的错误分支不需要数据库即可命中。
	if _, err := Generate(context.Background(), nil, GenerateInput{}); err == nil {
		t.Fatal("nil db should fail")
	}
	if _, err := Generate(context.Background(), nil, GenerateInput{Complete: func(context.Context, string, string) (string, error) { return "x", nil }}); err == nil {
		t.Fatal("nil db should fail before complete")
	}
	_ = errors.New
}
