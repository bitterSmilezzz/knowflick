package feeds

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

const sampleRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:content="http://purl.org/rss/1.0/modules/content/">
<channel>
  <title>AI 观察</title>
  <link>https://example.com/</link>
  <item>
    <title>第一篇 AI 新闻</title>
    <link>/posts/1?utm=1&amp;x=2</link>
    <guid>guid-1</guid>
    <description><![CDATA[<p>这是 <b>摘要</b> 正文。</p>]]></description>
    <author>alice@example.com</author>
    <pubDate>Wed, 16 Dec 2026 08:00:00 +0800</pubDate>
  </item>
  <item>
    <title></title>
    <description></description>
  </item>
</channel>
</rss>`

func TestParseFeedRSS(t *testing.T) {
	meta, err := ParseFeed([]byte(sampleRSS), "https://example.com/feed.xml")
	if err != nil {
		t.Fatalf("parse rss: %v", err)
	}
	if meta.Title != "AI 观察" || meta.SiteURL != "https://example.com/" {
		t.Fatalf("meta: %+v", meta)
	}
	if len(meta.Items) != 1 {
		t.Fatalf("items: %+v", meta.Items)
	}
	item := meta.Items[0]
	if item.GUID != "guid-1" || item.URL != "https://example.com/posts/1?utm=1&x=2" {
		t.Fatalf("guid/url: %+v", item)
	}
	if item.Title != "第一篇 AI 新闻" || item.Summary != "这是 摘要 正文。" || item.Author != "alice@example.com" {
		t.Fatalf("title/summary/author: %+v", item)
	}
	if item.PublishedAt == 0 || len(item.ContentHash) != 64 {
		t.Fatalf("published/hash: %+v", item)
	}
}

const sampleAtom = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title>金融快讯</title>
  <link rel="alternate" href="https://fin.example.com/"/>
  <entry>
    <id>urn:entry:1</id>
    <title>市场早报</title>
    <link rel="alternate" href="/news/1"/>
    <summary>美股收涨。</summary>
    <author><name>编辑部</name></author>
    <published>2026-12-16T00:30:00Z</published>
  </entry>
</feed>`

func TestParseFeedAtom(t *testing.T) {
	meta, err := ParseFeed([]byte(sampleAtom), "https://fin.example.com/feed.atom")
	if err != nil {
		t.Fatalf("parse atom: %v", err)
	}
	if meta.Title != "金融快讯" || meta.SiteURL != "https://fin.example.com/" {
		t.Fatalf("meta: %+v", meta)
	}
	if len(meta.Items) != 1 {
		t.Fatalf("items: %+v", meta.Items)
	}
	item := meta.Items[0]
	if item.GUID != "urn:entry:1" || item.URL != "https://fin.example.com/news/1" ||
		item.Title != "市场早报" || item.Summary != "美股收涨。" || item.Author != "编辑部" || item.PublishedAt == 0 {
		t.Fatalf("atom item: %+v", item)
	}
}

func TestParseFeedRejectsBadInput(t *testing.T) {
	for _, body := range []string{"", "   ", "not xml at all", "<html><body>hi</body></html>", "<rss><channel>"} {
		if meta, err := ParseFeed([]byte(body), "https://example.com/"); err == nil {
			t.Fatalf("expected error for %q, got %+v", body, meta)
		}
	}
}

func TestIngestFeedDedupesAndPreservesState(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "feeds.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(SchemaSQL); err != nil {
		t.Fatalf("schema: %v", err)
	}
	source, err := SaveSource(ctx, db, SourceInput{Type: TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml"}, 1000)
	if err != nil {
		t.Fatalf("save source: %v", err)
	}

	report, err := IngestFeed(ctx, db, source.ID, []byte(sampleRSS), "https://example.com/feed.xml", 2000)
	if err != nil || report.Parsed != 1 || report.Created != 1 || report.Updated != 0 || report.FeedTitle != "AI 观察" {
		t.Fatalf("first ingest: %+v %v", report, err)
	}
	items, err := ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 {
		t.Fatalf("items after first: %+v %v", items, err)
	}
	if _, err := SetItemState(ctx, db, items[0].ID, ItemSaved, 2100); err != nil {
		t.Fatalf("set saved: %v", err)
	}
	// 再次拉取同一内容：不新增，保留收藏状态。
	report, err = IngestFeed(ctx, db, source.ID, []byte(sampleRSS), "https://example.com/feed.xml", 2200)
	if err != nil || report.Created != 0 || report.Updated != 1 {
		t.Fatalf("second ingest: %+v %v", report, err)
	}
	items, _ = ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if len(items) != 1 || items[0].State != ItemSaved {
		t.Fatalf("state after re-ingest: %+v", items)
	}
	// 同 GUID 标题更新：内容字段更新，仍只有一条。
	updatedBody := strings.Replace(sampleRSS, "第一篇 AI 新闻", "第一篇 AI 新闻（更新）", 1)
	report, err = IngestFeed(ctx, db, source.ID, []byte(updatedBody), "https://example.com/feed.xml", 2300)
	if err != nil || report.Created != 0 || report.Updated != 1 {
		t.Fatalf("third ingest: %+v %v", report, err)
	}
	items, _ = ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if len(items) != 1 || items[0].Title != "第一篇 AI 新闻（更新）" || items[0].State != ItemSaved {
		t.Fatalf("updated item: %+v", items)
	}
	// 无效 XML 返回错误且不改库。
	if _, err := IngestFeed(ctx, db, source.ID, []byte("<bad>"), "https://example.com/feed.xml", 2400); err == nil {
		t.Fatal("bad feed should error")
	}
}
