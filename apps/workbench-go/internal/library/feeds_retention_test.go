package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/feeds"
)

func TestPruneFeedItemsRespectsRetentionAndSaved(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	now := int64(10 * 24 * 3600 * 1000)
	source, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "新闻", TargetURL: "https://example.com/feed", RetentionDays: 3,
	}, 1000)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	oldItem, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: source.ID, GUID: "old", URL: "https://example.com/old", Title: "旧未收藏", PublishedAt: now - 5*24*3600*1000,
	}, 1000)
	if err != nil {
		t.Fatalf("写入旧条目失败：%v", err)
	}
	savedItem, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: source.ID, GUID: "saved-old", URL: "https://example.com/saved", Title: "旧收藏", PublishedAt: now - 5*24*3600*1000,
	}, 1000)
	if err != nil {
		t.Fatalf("写入旧收藏失败：%v", err)
	}
	if _, err := lib.SetFeedItemState(ctx, savedItem.ID, feeds.ItemSaved, 1100); err != nil {
		t.Fatalf("收藏旧条目失败：%v", err)
	}
	recentItem, _, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: source.ID, GUID: "recent", URL: "https://example.com/recent", Title: "新条目", PublishedAt: now - 1*24*3600*1000,
	}, 1000)
	if err != nil {
		t.Fatalf("写入新条目失败：%v", err)
	}
	removed, err := lib.PruneFeedItems(ctx, now)
	if err != nil || removed != 1 {
		t.Fatalf("清理数量不符：removed=%d err=%v", removed, err)
	}
	if _, err := feeds.GetItem(ctx, lib.db, oldItem.ID); err != nil {
		t.Fatalf("查询旧条目失败：%v", err)
	}
	if got, _ := feeds.GetItem(ctx, lib.db, oldItem.ID); got != nil {
		t.Fatalf("超过保留期的未收藏条目应被清理：%+v", got)
	}
	if got, _ := feeds.GetItem(ctx, lib.db, savedItem.ID); got == nil || got.State != feeds.ItemSaved {
		t.Fatalf("收藏条目不应被清理：%+v", got)
	}
	if got, _ := feeds.GetItem(ctx, lib.db, recentItem.ID); got == nil {
		t.Fatalf("未到期条目不应被清理：%+v", got)
	}
	// 再清理一次应为空操作。
	again, err := lib.PruneFeedItems(ctx, now)
	if err != nil || again != 0 {
		t.Fatalf("二次清理应为空：%d %v", again, err)
	}
}
