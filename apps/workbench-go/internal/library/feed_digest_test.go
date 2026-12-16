package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/feeds"
)

func TestBuildDigestPromptAndGenerateArtifact(t *testing.T) {
	if _, _, err := feeds.BuildDigestPrompt("monthly", nil); err == nil {
		t.Fatal("未知周期应报错")
	}
	if _, _, err := feeds.BuildDigestPrompt(feeds.PeriodDaily, nil); err == nil {
		t.Fatal("空条目应报错")
	}
	items := []feeds.DigestItem{
		{Title: "模型发布", Source: "AI 观察", URL: "https://example.com/1", Summary: "新模型发布", PublishedAt: 5000},
		{Title: "  ", Source: ""},
	}
	system, user, err := feeds.BuildDigestPrompt(feeds.PeriodWeekly, items)
	if err != nil {
		t.Fatalf("构建摘要提示词失败：%v", err)
	}
	if !strings.Contains(system, "不得编造") || !strings.Contains(user, "每周摘要") ||
		!strings.Contains(user, "[AI 观察] 模型发布") || !strings.Contains(user, "https://example.com/1") ||
		!strings.Contains(user, "新模型发布") || !strings.Contains(user, "未命名条目") || !strings.Contains(user, "未知来源") {
		t.Fatalf("摘要提示词内容不符：system=%q user=%q", system, user)
	}
	// 超过 80 条截断并提示。
	many := make([]feeds.DigestItem, 85)
	for i := range many {
		many[i] = feeds.DigestItem{Title: "条目"}
	}
	_, longUser, err := feeds.BuildDigestPrompt(feeds.PeriodDaily, many)
	if err != nil || !strings.Contains(longUser, "仅包含前 80 条") {
		t.Fatalf("截断提示不符：%v", err)
	}

	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	var gotSystem, gotUser string
	artifact, err := feeds.GenerateDigest(ctx, lib.db, feeds.DigestInput{
		Period: feeds.PeriodDaily, Items: items, Model: "sync-model", Now: 9000,
		Complete: func(_ context.Context, system, user string) (string, error) {
			gotSystem, gotUser = system, user
			return "## 今日要点\n- 新模型发布（AI 观察：模型发布）", nil
		},
	})
	if err != nil {
		t.Fatalf("生成摘要失败：%v", err)
	}
	if gotSystem == "" || !strings.Contains(gotUser, "模型发布") {
		t.Fatalf("模型输入不符：%q %q", gotSystem, gotUser)
	}
	if artifact.ArtifactType != "feed_digest" || artifact.Template != "digest.daily" || artifact.Model != "sync-model" ||
		artifact.BasedOn != "feed-items:2" || artifact.Status != artifacts.StatusReady || artifact.GeneratedAt != 9000 ||
		artifact.Title != "每日摘要 · 1970-01-01" {
		t.Fatalf("摘要产物元数据不符：%+v", artifact)
	}
	saved, err := artifacts.Get(ctx, lib.db, artifact.ID)
	if err != nil || saved == nil || saved.ContentMarkdown != "## 今日要点\n- 新模型发布（AI 观察：模型发布）" || saved.Template != "digest.daily" {
		t.Fatalf("摘要产物未正确落库：%+v %v", saved, err)
	}
	// 空输出 / 模型错误不落产物。
	before := countArtifacts(t, lib)
	if _, err := feeds.GenerateDigest(ctx, lib.db, feeds.DigestInput{
		Period: feeds.PeriodDaily, Items: items,
		Complete: func(context.Context, string, string) (string, error) { return "  ", nil },
	}); err == nil {
		t.Fatal("空输出应报错")
	}
	if _, err := feeds.GenerateDigest(ctx, lib.db, feeds.DigestInput{
		Period: feeds.PeriodDaily, Items: items,
		Complete: func(context.Context, string, string) (string, error) { return "", errTestDigest },
	}); err == nil || !strings.Contains(err.Error(), "模型不可用") {
		t.Fatalf("模型错误应透传：%v", err)
	}
	if after := countArtifacts(t, lib); after != before {
		t.Fatalf("失败不应落产物：%d vs %d", before, after)
	}
}

var errTestDigest = &digestTestError{}

type digestTestError struct{}

func (*digestTestError) Error() string { return "模型不可用" }
