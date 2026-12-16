// Package webmeta 从 HTML 文本中抽取页面元数据（标题、描述、站点名、作者、规范链接）。
// 不执行脚本、不加载外部资源；只做只读标记扫描（WP-05 捕获补全）。
package webmeta

import (
	"strings"

	"golang.org/x/net/html"
)

type Meta struct {
	Title        string `json:"title"`
	Description  string `json:"description"`
	SiteName     string `json:"siteName"`
	Author       string `json:"author"`
	CanonicalURL string `json:"canonicalUrl"`
}

func clean(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func metaKey(token html.Token) string {
	var property, name string
	for _, attr := range token.Attr {
		key := strings.ToLower(attr.Key)
		switch key {
		case "property":
			property = strings.ToLower(strings.TrimSpace(attr.Val))
		case "name":
			name = strings.ToLower(strings.TrimSpace(attr.Val))
		}
	}
	if property != "" {
		return property
	}
	return name
}

func metaContent(token html.Token) string {
	for _, attr := range token.Attr {
		if strings.ToLower(attr.Key) == "content" {
			return clean(attr.Val)
		}
	}
	return ""
}

// Extract 扫描 HTML 提取元数据；meta 名称遵循常见约定（og:/twitter:/description/author）。
func Extract(raw string) Meta {
	if strings.TrimSpace(raw) == "" {
		return Meta{}
	}
	var meta Meta
	titleText := ""
	inTitle := false
	z := html.NewTokenizer(strings.NewReader(raw))
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			token := z.Token()
			tag := strings.ToLower(token.Data)
			switch tag {
			case "title":
				if tt == html.StartTagToken {
					inTitle = true
				}
			case "meta":
				key := metaKey(token)
				content := metaContent(token)
				if content == "" {
					continue
				}
				switch key {
				case "og:title", "twitter:title":
					if meta.Title == "" {
						meta.Title = content
					}
				case "og:description", "twitter:description", "description":
					if meta.Description == "" {
						meta.Description = content
					}
				case "og:site_name":
					if meta.SiteName == "" {
						meta.SiteName = content
					}
				case "author", "article:author", "twitter:creator":
					if meta.Author == "" {
						meta.Author = strings.TrimPrefix(content, "@")
					}
				}
			case "link":
				rel := ""
				href := ""
				for _, attr := range token.Attr {
					switch strings.ToLower(attr.Key) {
					case "rel":
						rel = strings.ToLower(strings.TrimSpace(attr.Val))
					case "href":
						href = strings.TrimSpace(attr.Val)
					}
				}
				if rel == "canonical" && meta.CanonicalURL == "" && href != "" {
					meta.CanonicalURL = href
				}
			}
		case html.TextToken:
			if inTitle {
				titleText += string(z.Text())
			}
		case html.EndTagToken:
			token := z.Token()
			if strings.ToLower(token.Data) == "title" {
				inTitle = false
			}
		}
	}
	if meta.Title == "" {
		meta.Title = clean(titleText)
	}
	return meta
}
