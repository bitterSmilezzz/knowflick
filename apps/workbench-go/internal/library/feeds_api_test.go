package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/feeds"
)

func TestFeedsAPIWrappers(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	src, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1000)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	sources, err := lib.ListFeedSources(ctx, false)
	if err != nil || len(sources) != 1 || sources[0].ID != src.ID {
		t.Fatalf("来源列表不符：%+v %v", sources, err)
	}
	if _, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: src.ID, GUID: "g1", Title: "第一篇", PublishedAt: 2000,
	}, 2000); err != nil {
		t.Fatalf("写入条目失败：%v", err)
	}
	items, err := lib.ListFeedItems(ctx, feeds.ItemFilter{SourceID: src.ID, Limit: 10})
	if err != nil || len(items) != 1 || items[0].Title != "第一篇" {
		t.Fatalf("条目列表不符：%+v %v", items, err)
	}
	if changed, err := lib.SetFeedItemState(ctx, items[0].ID, feeds.ItemSaved, 3000); err != nil || !changed {
		t.Fatalf("收藏条目失败：%v %v", changed, err)
	}
	counts, err := lib.FeedItemCounts(ctx, src.ID)
	if err != nil || counts[feeds.ItemSaved] != 1 {
		t.Fatalf("状态计数不符：%+v %v", counts, err)
	}
	if _, err := lib.SaveFeedSource(ctx, feeds.SourceInput{Type: "bogus"}, 4000); err == nil {
		t.Fatal("非法来源类型应拒绝")
	}
	// 只读库拒绝写入。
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
	if _, err := ro.SaveFeedSource(ctx, feeds.SourceInput{Type: feeds.TypeRSS}, 5000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝保存来源：%v", err)
	}
	if _, err := ro.SetFeedItemState(ctx, "x", feeds.ItemRead, 5000); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝更新条目状态：%v", err)
	}
}
