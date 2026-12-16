package webmeta

import "testing"

func TestExtractOpenGraphAndFallbacks(t *testing.T) {
	raw := `<!doctype html><html><head>
		<title>  原始标题 &amp; 更多 </title>
		<meta property="og:title" content="OG 标题">
		<meta property="og:description" content="  一段  描述 &amp; 说明 ">
		<meta property="og:site_name" content="示例站点">
		<meta name="author" content="作者甲">
		<link rel="canonical" href="https://example.com/post/1">
	</head><body><h1>正文</h1></body></html>`
	meta := Extract(raw)
	if meta.Title != "OG 标题" || meta.Description != "一段 描述 & 说明" || meta.SiteName != "示例站点" ||
		meta.Author != "作者甲" || meta.CanonicalURL != "https://example.com/post/1" {
		t.Fatalf("extract: %+v", meta)
	}
}

func TestExtractFallbacksAndEdgeCases(t *testing.T) {
	plain := `<html><head><title>只有标题</title>
		<meta name="description" content="普通描述">
		<meta name="twitter:creator" content="@writer">
	</head><body></body></html>`
	meta := Extract(plain)
	if meta.Title != "只有标题" || meta.Description != "普通描述" || meta.Author != "writer" || meta.SiteName != "" {
		t.Fatalf("fallback extract: %+v", meta)
	}
	if got := Extract(""); got != (Meta{}) {
		t.Fatalf("empty should yield zero meta: %+v", got)
	}
	if got := Extract("<html><head><title>未闭合"); got.Title == "" {
		// 未闭合时允许拿不到标题，不 panic 即可——这里只验证不崩溃。
		_ = got
	}
	if got := Extract("not html <<<>><meta"); got.Title != "" || got.Description != "" {
		t.Fatalf("garbage should not fabricate meta: %+v", got)
	}
}
