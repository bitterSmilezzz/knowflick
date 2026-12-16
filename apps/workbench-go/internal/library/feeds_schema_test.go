package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/feeds"
)

func TestLibrarySchemaIncludesFeeds(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	src, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 新闻", TargetURL: "https://example.com/feed.xml",
		CredentialRef: "feed-token", FiltersJSON: `{"keywords":["AI"]}`,
	}, 1000)
	if err != nil {
		t.Fatalf("创建订阅源失败：%v", err)
	}
	if src.Type != feeds.TypeRSS || src.IntervalMinutes != 360 || src.RetentionDays != 30 || !src.Enabled ||
		src.LastStatus != feeds.StatusIdle || src.FiltersJSON != `{"keywords":["AI"]}` {
		t.Fatalf("订阅源默认值不符：%+v", src)
	}
	disabled := false
	src2, err := feeds.SaveSource(ctx, lib.db, feeds.SourceInput{
		Type: feeds.TypeX, Title: "X 关注", TargetURL: "x-list:1", Enabled: &disabled,
	}, 1100)
	if err != nil || src2.Enabled {
		t.Fatalf("禁用订阅源保存不符：%+v %v", src2, err)
	}
	active, err := feeds.ListSources(ctx, lib.db, false)
	if err != nil || len(active) != 1 || active[0].ID != src.ID {
		t.Fatalf("默认列表应只含启用源：%+v %v", active, err)
	}
	allSources, err := feeds.ListSources(ctx, lib.db, true)
	if err != nil || len(allSources) != 2 {
		t.Fatalf("含禁用列表数量不符：%+v %v", allSources, err)
	}

	for i, bad := range []feeds.SourceInput{
		{Type: "bogus"},
		{Type: feeds.TypeRSS, IntervalMinutes: -1},
		{Type: feeds.TypeRSS, RetentionDays: -1},
		{Type: feeds.TypeRSS, FiltersJSON: "{not-json"},
		{Type: feeds.TypeRSS, FiltersJSON: "[]"},
	} {
		if _, err := feeds.SaveSource(ctx, lib.db, bad, 1200); err == nil {
			t.Fatalf("无效订阅源 %d 应被拒绝", i)
		}
	}

	// 条目写入与去重。
	item, created, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: src.ID, GUID: "g1", URL: "https://Example.com/post#a", Title: "第一篇",
		Summary: "摘要", Author: "作者", PublishedAt: 5000, ContentHash: "h1",
	}, 2000)
	if err != nil || !created {
		t.Fatalf("写入条目失败：%+v created=%v err=%v", item, created, err)
	}
	if item.State != feeds.ItemUnread || item.NormalizedURL != "https://example.com/post" || item.FetchedAt != 2000 {
		t.Fatalf("条目字段不符：%+v", item)
	}
	if changed, err := feeds.SetItemState(ctx, lib.db, item.ID, feeds.ItemSaved, 2100); err != nil || !changed {
		t.Fatalf("收藏条目失败：%v %v", changed, err)
	}
	// 同 GUID 再次拉取：不新建，更新内容字段但保留阅读状态。
	updated, created, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: src.ID, GUID: "g1", URL: "https://example.com/post#b", Title: "第一篇（更新）",
		Summary: "新摘要", PublishedAt: 5100,
	}, 2200)
	if err != nil || created || updated.ID != item.ID {
		t.Fatalf("去重更新不符：%+v created=%v err=%v", updated, created, err)
	}
	if updated.Title != "第一篇（更新）" || updated.State != feeds.ItemSaved || updated.CreatedAt != 2000 || updated.UpdatedAt != 2200 {
		t.Fatalf("去重后字段不符：%+v", updated)
	}
	// 不同 GUID 但同规范化 URL：仍去重。
	sameURL, created, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: src.ID, GUID: "g2", URL: "https://example.com/post#c", Title: "同链接转载",
	}, 2300)
	if err != nil || created || sameURL.ID != item.ID {
		t.Fatalf("按规范化 URL 去重失败：%+v created=%v err=%v", sameURL, created, err)
	}
	// 不同来源同 GUID 可独立存在。
	other, created, err := feeds.UpsertItem(ctx, lib.db, feeds.ItemInput{
		SourceID: src2.ID, GUID: "g1", Title: "另一来源的同 GUID 条目", PublishedAt: 6000,
	}, 2400)
	if err != nil || !created {
		t.Fatalf("不同来源应允许同 GUID：%+v created=%v err=%v", other, created, err)
	}
	if other.State != feeds.ItemUnread || other.PublishedAt != 6000 {
		t.Fatalf("第二条目字段不符：%+v", other)
	}
	for i, bad := range []feeds.ItemInput{
		{SourceID: "missing", Title: "x"},
		{SourceID: src.ID, Title: "  "},
		{SourceID: src.ID, Title: "x", URL: "javascript:alert(1)"},
	} {
		if _, _, err := feeds.UpsertItem(ctx, lib.db, bad, 2500); err == nil {
			t.Fatalf("无效条目 %d 应被拒绝", i)
		}
	}
	if _, err := feeds.SetItemState(ctx, lib.db, item.ID, "bogus", 2600); err == nil {
		t.Fatal("非法条目状态应被拒绝")
	}
	if changed, err := feeds.SetItemState(ctx, lib.db, "missing", feeds.ItemRead, 2600); err != nil || changed {
		t.Fatalf("不存在的条目应返回 false：%v %v", changed, err)
	}

	listed, err := feeds.ListItems(ctx, lib.db, feeds.ItemFilter{SourceID: src.ID, State: feeds.ItemSaved, Limit: 10})
	if err != nil || len(listed) != 1 || listed[0].ID != item.ID {
		t.Fatalf("按来源/状态筛选不符：%+v %v", listed, err)
	}
	allItems, err := feeds.ListItems(ctx, lib.db, feeds.ItemFilter{Limit: 10})
	if err != nil || len(allItems) != 2 || allItems[0].ID != other.ID {
		t.Fatalf("条目列表顺序/数量不符：%+v %v", allItems, err)
	}
	counts, err := feeds.CountsByState(ctx, lib.db, "")
	if err != nil || counts[feeds.ItemUnread] != 1 || counts[feeds.ItemSaved] != 1 {
		t.Fatalf("状态计数不符：%+v %v", counts, err)
	}

	// 拉取状态记录。
	if err := feeds.RecordPollResult(ctx, lib.db, src.ID, feeds.PollResult{
		Status: feeds.StatusOK, Cursor: "cursor-1", PolledAt: 3000, Success: true,
	}, 3000); err != nil {
		t.Fatalf("记录成功拉取失败：%v", err)
	}
	afterOK, _ := feeds.GetSource(ctx, lib.db, src.ID)
	if afterOK == nil || afterOK.LastStatus != feeds.StatusOK || afterOK.LastCursor != "cursor-1" || afterOK.LastSuccessAt != 3000 || afterOK.LastPolledAt != 3000 || afterOK.LastError != "" {
		t.Fatalf("成功拉取状态不符：%+v", afterOK)
	}
	if err := feeds.RecordPollResult(ctx, lib.db, src.ID, feeds.PollResult{
		Status: feeds.StatusUnauthorized, Error: "令牌过期", PolledAt: 4000,
	}, 4000); err != nil {
		t.Fatalf("记录失败拉取失败：%v", err)
	}
	afterErr, _ := feeds.GetSource(ctx, lib.db, src.ID)
	if afterErr == nil || afterErr.LastStatus != feeds.StatusUnauthorized || afterErr.LastError != "令牌过期" ||
		afterErr.LastSuccessAt != 3000 || afterErr.LastCursor != "cursor-1" || afterErr.LastPolledAt != 4000 {
		t.Fatalf("失败拉取应保留上次成功信息：%+v", afterErr)
	}
	if err := feeds.RecordPollResult(ctx, lib.db, src.ID, feeds.PollResult{Status: "bogus"}, 5000); err == nil {
		t.Fatal("非法拉取状态应被拒绝")
	}

	// 删除订阅源级联清理条目。
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM feed_sources WHERE id = ?", src.ID); err != nil {
		t.Fatalf("删除订阅源失败：%v", err)
	}
	var remaining int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM feed_items WHERE source_id = ?", src.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("删除订阅源后条目应级联清理：%d %v", remaining, err)
	}
}
