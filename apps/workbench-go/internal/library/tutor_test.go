package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/learning"
)

func TestGenerateTutorAnswerPersistsArtifact(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	var gotSystem, gotUser string
	artifact, err := learning.GenerateTutorAnswer(ctx, lib.db, learning.TutorGenerateInput{
		TutorInput: learning.TutorInput{
			Mode: learning.TutorModeAsk, Question: "什么是流动资产？", Sources: []learning.TutorSource{{Title: "教材", Excerpt: "流动资产是一年内变现的资产"}},
		},
		Model: "tutor-model", Now: 5000,
		Complete: func(_ context.Context, system, user string) (string, error) {
			gotSystem, gotUser = system, user
			return "结论：流动资产是一年内可变现的资产 [来源：教材]。", nil
		},
	})
	if err != nil {
		t.Fatalf("生成导师回答失败：%v", err)
	}
	if !strings.Contains(gotSystem, "学习导师") || !strings.Contains(gotUser, "什么是流动资产") {
		t.Fatalf("导师 prompt 不符：%s / %s", gotSystem, gotUser)
	}
	if artifact.ArtifactType != "tutor_answer" || artifact.Template != "tutor.ask" || artifact.Model != "tutor-model" ||
		artifact.BasedOn != "tutor:ask:sources:1" || artifact.Status != artifacts.StatusReady || artifact.GeneratedAt != 5000 ||
		artifact.Title != "导师回答 · 什么是流动资产？" {
		t.Fatalf("导师产物字段不符：%+v", artifact)
	}
	saved, err := artifacts.Get(ctx, lib.db, artifact.ID)
	if err != nil || saved == nil || saved.Template != "tutor.ask" || saved.ContentMarkdown == "" {
		t.Fatalf("导师产物未落库：%+v %v", saved, err)
	}
	before := countArtifacts(t, lib)
	if _, err := learning.GenerateTutorAnswer(ctx, lib.db, learning.TutorGenerateInput{
		TutorInput: learning.TutorInput{Mode: learning.TutorModeAsk, Question: "问"},
		Complete:   func(context.Context, string, string) (string, error) { return "  ", nil },
	}); err == nil {
		t.Fatal("空回答应报错")
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败不应落产物：%d vs %d", before, after)
	}
}
