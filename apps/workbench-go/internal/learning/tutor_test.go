package learning

import (
	"strings"
	"testing"
)

func TestBuildTutorPrompt(t *testing.T) {
	prompt, err := BuildTutorPrompt(TutorInput{
		Mode: TutorModeWrongAnswer, GoalName: "中级会计", NodeTitle: "第一章 总论",
		Question: "单选：下列属于流动资产的是？", Reference: "答案 A：现金属于流动资产",
		UserAnswer: "我选了 B 固定资产", Sources: []TutorSource{
			{Title: "教材第一章", Excerpt: "流动资产包括现金、应收账款等"},
			{Title: "空资料", Excerpt: "  "},
		},
	})
	if err != nil {
		t.Fatalf("build tutor prompt: %v", err)
	}
	if !strings.Contains(prompt.System, "不得编造") || !strings.Contains(prompt.System, "（推断）") || !strings.Contains(prompt.System, "错题讲解") {
		t.Fatalf("system prompt guardrails missing: %s", prompt.System)
	}
	user := prompt.User
	for _, want := range []string{
		"模式：错题讲解", "学习目标：中级会计", "知识点：第一章 总论", "## 问题/题目", "下列属于流动资产",
		"## 参考答案/解析", "现金属于流动资产", "## 我的作答", "我选了 B", "[来源：教材第一章]", "流动资产包括现金",
	} {
		if !strings.Contains(user, want) {
			t.Fatalf("user prompt missing %q:\n%s", want, user)
		}
	}
	if strings.Contains(user, "空资料") {
		t.Fatalf("empty excerpt source should be skipped: %s", user)
	}
	if _, err := BuildTutorPrompt(TutorInput{Mode: "bogus", Question: "x"}); err == nil {
		t.Fatal("unsupported mode should fail")
	}
	if _, err := BuildTutorPrompt(TutorInput{Mode: TutorModeAsk, Question: "  "}); err == nil {
		t.Fatal("empty question should fail")
	}
	// 解释模式与长资料截断。
	long := strings.Repeat("长", 700)
	explain, err := BuildTutorPrompt(TutorInput{Mode: TutorModeExplain, Question: "为什么", Sources: []TutorSource{{Title: "资料", Excerpt: long}}})
	if err != nil || !strings.Contains(explain.User, "换方式解释") || !strings.Contains(explain.User, "…") || !strings.Contains(explain.System, "自测问题") {
		t.Fatalf("explain prompt: %+v %v", explain, err)
	}
}
