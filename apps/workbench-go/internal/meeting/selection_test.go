package meeting

import (
	"strings"
	"testing"
)

func TestBuildSelectionPrompt(t *testing.T) {
	if len(SelectionModes()) != 4 {
		t.Fatalf("selection modes: %+v", SelectionModes())
	}
	long := strings.Repeat("选", maxSelectionRunes+50)
	prompt, err := BuildSelectionPrompt(SelectionInput{
		NoteTitle: "项目周会", Selection: long, Mode: SelectionModeExplain, Context: strings.Repeat("上下文", 1000),
	})
	if err != nil {
		t.Fatalf("build selection prompt: %v", err)
	}
	if !strings.Contains(prompt.System, "不得编造") || !strings.Contains(prompt.System, "（推断）") || !strings.Contains(prompt.System, "任务类型：解释") {
		t.Fatalf("system guardrails: %s", prompt.System)
	}
	if !strings.Contains(prompt.User, "笔记标题：项目周会") || !strings.Contains(prompt.User, "…") || !strings.Contains(prompt.User, "## 笔记上下文") {
		t.Fatalf("user prompt: %s", prompt.User)
	}
	if _, err := BuildSelectionPrompt(SelectionInput{Selection: " ", Mode: SelectionModeExplain}); err == nil {
		t.Fatal("empty selection should fail")
	}
	if _, err := BuildSelectionPrompt(SelectionInput{Selection: "x", Mode: "bogus"}); err == nil {
		t.Fatal("unknown mode should fail")
	}
	// 每种模式都能构造提示词。
	for _, mode := range SelectionModes() {
		if _, err := BuildSelectionPrompt(SelectionInput{Selection: "内容", Mode: mode.ID}); err != nil {
			t.Fatalf("mode %s: %v", mode.ID, err)
		}
	}
}
