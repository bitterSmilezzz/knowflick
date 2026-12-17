package feeds

import (
	"context"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
)

func TestParseSourceFiltersAndMatch(t *testing.T) {
	empty, err := ParseSourceFilters(" ")
	if err != nil || !empty.Match("任意", "", "") {
		t.Fatalf("empty filters: %+v %v", empty, err)
	}
	if _, err := ParseSourceFilters("{bad"); err == nil {
		t.Fatal("invalid filters JSON should fail")
	}
	filters, err := ParseSourceFilters(`{"include":[" AI ","ai","模型"],"exclude":["广告","广告",""]}`)
	if err != nil {
		t.Fatalf("parse filters: %v", err)
	}
	if len(filters.Include) != 2 || len(filters.Exclude) != 1 {
		t.Fatalf("normalized filters: %+v", filters)
	}
	if !filters.Match("AI 新模型发布", "摘要", "") {
		t.Fatal("include keyword should match")
	}
	if filters.Match("今日广告：AI 课程", "摘要", "") {
		t.Fatal("exclude keyword should win")
	}
	if filters.Match("普通财经新闻", "摘要", "") {
		t.Fatal("non-matching should be filtered")
	}
	excludeOnly, _ := ParseSourceFilters(`{"exclude":["营销"]}`)
	if !excludeOnly.Match("正常新闻", "", "") || excludeOnly.Match("营销活动", "", "") {
		t.Fatalf("exclude-only behavior: %+v", excludeOnly)
	}
}

func TestPollHandlerAppliesSourceFilters(t *testing.T) {
	ctx := context.Background()
	db := openFeedsTestDB(t, false)
	source, err := SaveSource(ctx, db, SourceInput{
		Type: TypeRSS, Title: "AI 关注", TargetURL: "https://example.com/feed.xml",
		FiltersJSON: `{"include":["AI"],"exclude":["广告"]}`,
	}, 1000)
	if err != nil {
		t.Fatalf("save source: %v", err)
	}
	now := func() time.Time { return time.UnixMilli(5000) }
	rss := `<rss version="2.0"><channel><title>Feed</title>
		<item><title>AI 新模型</title><link>https://example.com/1</link><guid>g1</guid><pubDate>Tue, 16 Dec 2026 10:00:00 GMT</pubDate></item>
		<item><title>AI 广告推广</title><link>https://example.com/2</link><guid>g2</guid></item>
		<item><title>财经观察</title><link>https://example.com/3</link><guid>g3</guid></item>
	</channel></rss>`
	var lastReport string
	handler := PollHandler(db, func(context.Context, string) ([]byte, string, error) {
		return []byte(rss), "https://example.com/feed.xml", nil
	}, now)
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("poll: %v", err)
	}
	if !strings.Contains(lastReport, "过滤 2") {
		t.Fatalf("report should mention filtered count: %q", lastReport)
	}
	items, err := ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 || items[0].GUID != "g1" {
		t.Fatalf("filtered items: %+v err=%v", items, err)
	}
	// 非法过滤规则应报错并回写 error。
	badSource, err := SaveSource(ctx, db, SourceInput{
		Type: TypeRSS, Title: "坏过滤", TargetURL: "https://example.com/feed.xml",
	}, 1100)
	if err != nil {
		t.Fatal(err)
	}
	// SaveSource 校验合法 JSON 对象；直接写坏值模拟旧库脏数据。
	if _, err := db.ExecContext(ctx, "UPDATE feed_sources SET filters_json = ? WHERE id = ?", "{bad", badSource.ID); err != nil {
		t.Fatal(err)
	}
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(badSource.ID)}, func(int, string) {}); err == nil {
		t.Fatal("invalid stored filters should error")
	}
	after, _ := GetSource(ctx, db, badSource.ID)
	if after == nil || after.LastStatus != StatusError {
		t.Fatalf("bad filter source status: %+v", after)
	}
}
