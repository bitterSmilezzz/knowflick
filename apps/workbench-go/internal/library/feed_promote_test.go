package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/feeds"
)

func TestPromoteFeedItemToFragment(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	source, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1000)
	if err != nil {
		t.Fatalf("保存来源失败：%v", err)
	}
	item, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: source.ID, GUID: "g1", URL: "https://Example.com/post#x", Title: "AI 新闻标题",
		Summary: "新闻摘要", Author: "作者乙", PublishedAt: 2000,
	}, 2000)
	if err != nil {
		t.Fatalf("写入条目失败：%v", err)
	}
	res, err := lib.PromoteFeedItem(ctx, item.ID, 3000)
	if err != nil {
		t.Fatalf("提升条目失败：%v", err)
	}
	if !res.Created || res.NoteID == "" || res.JobID == "" {
		t.Fatalf("提升结果不符：%+v", res)
	}
	if res.Fragment.SourceURL != "https://Example.com/post#x" || res.Fragment.Author != "作者乙" || res.Fragment.Intent != "来自信息流收藏" {
		t.Fatalf("碎片字段不符：%+v", res.Fragment)
	}
	page, err := lib.List(ctx, 0)
	if err != nil || len(page.Notes) != 1 || page.Notes[0].Title != "AI 新闻标题" || page.Notes[0].Body != "新闻摘要" {
		t.Fatalf("提升后的笔记不符：%+v %v", page, err)
	}
	updated, err := feeds.GetItem(ctx, lib.db, item.ID)
	if err != nil || updated == nil || updated.State != feeds.ItemSaved {
		t.Fatalf("条目状态应变为 saved：%+v %v", updated, err)
	}
	// 同一 URL 再次提升：去重合并，不新建笔记，仍保持 saved。
	again, err := lib.PromoteFeedItem(ctx, item.ID, 3100)
	if err != nil || again.Created || !again.DedupeHit || again.NoteID != res.NoteID {
		t.Fatalf("重复提升应去重：%+v %v", again, err)
	}
	if page, _ := lib.List(ctx, 0); len(page.Notes) != 1 {
		t.Fatalf("重复提升不应新增笔记：%d", len(page.Notes))
	}
	// 无链接条目拒绝。
	noURL, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{SourceID: source.ID, GUID: "g2", Title: "无链接条目"}, 2200)
	if err != nil {
		t.Fatalf("写入无链接条目失败：%v", err)
	}
	if _, err := lib.PromoteFeedItem(ctx, noURL.ID, 3200); err == nil || !strings.Contains(err.Error(), "来源链接") {
		t.Fatalf("无链接条目应拒绝：%v", err)
	}
	if _, err := lib.PromoteFeedItem(ctx, "missing", 3200); err == nil {
		t.Fatal("不存在条目应拒绝")
	}
	// 只读库拒绝。
	path := filepath.Join(t.TempDir(), "ro.db")
	writable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读库失败：%v", err)
	}
	_ = writable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.PromoteFeedItem(ctx, "x", 4000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
}
