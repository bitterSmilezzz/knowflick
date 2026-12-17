package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/learning"
)

func TestGenerateTutorAnswerBlocksFabricatedCitations(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	before := countArtifacts(t, lib)
	_, err = learning.GenerateTutorAnswer(ctx, lib.db, learning.TutorGenerateInput{
		TutorInput: learning.TutorInput{
			Mode: learning.TutorModeAsk, Question: "什么是流动资产？",
			Sources: []learning.TutorSource{{Title: "教材", Excerpt: "流动资产是一年内变现的资产"}},
		},
		Complete: func(context.Context, string, string) (string, error) {
			return "结论：见 [来源：编造的参考书]。", nil
		},
	})
	if err == nil || !strings.Contains(err.Error(), "引用了未提供的资料") {
		t.Fatalf("编造引用应被阻断：%v", err)
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("被阻断的回答不应落产物：%d vs %d", after, before)
	}
	// 合法引用仍可保存。
	artifact, err := learning.GenerateTutorAnswer(ctx, lib.db, learning.TutorGenerateInput{
		TutorInput: learning.TutorInput{
			Mode: learning.TutorModeAsk, Question: "什么是流动资产？",
			Sources: []learning.TutorSource{{Title: "教材", Excerpt: "流动资产是一年内变现的资产"}},
		},
		Model: "tutor-model", Now: 1000,
		Complete: func(context.Context, string, string) (string, error) {
			return "结论：流动资产是一年内变现的资产 [来源：教材]。", nil
		},
	})
	if err != nil || artifact.ContentMarkdown == "" {
		t.Fatalf("合法引用应生成产物：%+v err=%v", artifact, err)
	}
}
