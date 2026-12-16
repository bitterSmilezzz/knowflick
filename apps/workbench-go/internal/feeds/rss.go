package feeds

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const maxFeedItems = 500

type ParsedItem struct {
	GUID        string `json:"guid"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Author      string `json:"author"`
	PublishedAt int64  `json:"publishedAt"`
	ContentHash string `json:"contentHash"`
}

type FeedMeta struct {
	Title   string       `json:"title"`
	SiteURL string       `json:"siteUrl"`
	Items   []ParsedItem `json:"items"`
}

type IngestReport struct {
	FeedTitle string `json:"feedTitle"`
	Parsed    int    `json:"parsed"`
	Created   int    `json:"created"`
	Updated   int    `json:"updated"`
}

var htmlTagPattern = regexp.MustCompile(`<[^>]+>`)

func plainText(raw string) string {
	text := htmlTagPattern.ReplaceAllString(raw, " ")
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text)
}

func resolveFeedURL(raw, baseURL string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if !parsed.IsAbs() {
		base, baseErr := url.Parse(baseURL)
		if baseErr != nil {
			return ""
		}
		parsed = base.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return ""
	}
	return parsed.String()
}

var feedDateLayouts = []string{
	time.RFC1123Z,
	time.RFC1123,
	time.RFC822Z,
	time.RFC822,
	time.RFC3339Nano,
	time.RFC3339,
	"Mon, 2 Jan 2006 15:04:05 -0700",
	"Mon, 2 Jan 2006 15:04:05 MST",
	"2006-01-02 15:04:05",
}

func parseFeedDate(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range feedDateLayouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

func contentHashFor(title, summary, link string) string {
	sum := sha256.Sum256([]byte(title + "\n" + summary + "\n" + link))
	return hex.EncodeToString(sum[:])
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

type rssDocument struct {
	Channel struct {
		Title string `xml:"title"`
		Link  string `xml:"link"`
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			GUID        string `xml:"guid"`
			Description string `xml:"description"`
			Content     string `xml:"encoded"`
			Author      string `xml:"author"`
			Creator     string `xml:"creator"`
			PubDate     string `xml:"pubDate"`
			Published   string `xml:"published"`
			Updated     string `xml:"updated"`
		} `xml:"item"`
	} `xml:"channel"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
}

type atomDocument struct {
	Title   string     `xml:"title"`
	Links   []atomLink `xml:"link"`
	Entries []struct {
		Title   string     `xml:"title"`
		ID      string     `xml:"id"`
		Links   []atomLink `xml:"link"`
		Summary string     `xml:"summary"`
		Content string     `xml:"content"`
		Authors []struct {
			Name string `xml:"name"`
		} `xml:"author"`
		Published string `xml:"published"`
		Updated   string `xml:"updated"`
	} `xml:"entry"`
}

func atomLinkHref(links []atomLink, baseURL string) string {
	var fallback string
	for _, link := range links {
		href := strings.TrimSpace(link.Href)
		if href == "" {
			continue
		}
		rel := strings.TrimSpace(link.Rel)
		if rel == "" || rel == "alternate" {
			return resolveFeedURL(href, baseURL)
		}
		if fallback == "" {
			fallback = resolveFeedURL(href, baseURL)
		}
	}
	return fallback
}

func feedRootName(body []byte) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	for {
		token, err := decoder.Token()
		if err != nil {
			return "", errors.New("订阅内容不是合法的 RSS/Atom XML")
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name.Local, nil
		}
	}
}

// ParseFeed 解析 RSS 2.0 或 Atom；返回标题、站点地址与规范化后的条目（最多 500 条）。
func ParseFeed(body []byte, baseURL string) (FeedMeta, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return FeedMeta{}, errors.New("订阅内容为空")
	}
	root, err := feedRootName(body)
	if err != nil {
		return FeedMeta{}, err
	}
	meta := FeedMeta{Title: plainText(baseURL), SiteURL: baseURL, Items: []ParsedItem{}}
	switch root {
	case "rss":
		var doc rssDocument
		if err := xml.Unmarshal(body, &doc); err != nil {
			return FeedMeta{}, errors.New("RSS 解析失败")
		}
		meta.Title = plainText(doc.Channel.Title)
		meta.SiteURL = resolveFeedURL(doc.Channel.Link, baseURL)
		if meta.SiteURL == "" {
			meta.SiteURL = baseURL
		}
		for _, entry := range doc.Channel.Items {
			if len(meta.Items) >= maxFeedItems {
				break
			}
			title := plainText(firstNonEmpty(entry.Title, entry.Description))
			if title == "" {
				continue
			}
			summary := plainText(firstNonEmpty(entry.Description, entry.Content))
			link := resolveFeedURL(entry.Link, baseURL)
			author := plainText(firstNonEmpty(entry.Creator, entry.Author))
			meta.Items = append(meta.Items, ParsedItem{
				GUID: strings.TrimSpace(firstNonEmpty(entry.GUID, link, title)),
				URL:  link, Title: title, Summary: summary, Author: author,
				PublishedAt: parseFeedDate(firstNonEmpty(entry.PubDate, entry.Published, entry.Updated)),
				ContentHash: contentHashFor(title, summary, link),
			})
		}
	case "feed":
		var doc atomDocument
		if err := xml.Unmarshal(body, &doc); err != nil {
			return FeedMeta{}, errors.New("Atom 解析失败")
		}
		meta.Title = plainText(doc.Title)
		meta.SiteURL = atomLinkHref(doc.Links, baseURL)
		if meta.SiteURL == "" {
			meta.SiteURL = baseURL
		}
		for _, entry := range doc.Entries {
			if len(meta.Items) >= maxFeedItems {
				break
			}
			title := plainText(firstNonEmpty(entry.Title, entry.Summary, entry.Content))
			if title == "" {
				continue
			}
			summary := plainText(firstNonEmpty(entry.Summary, entry.Content))
			link := atomLinkHref(entry.Links, baseURL)
			author := ""
			if len(entry.Authors) > 0 {
				author = plainText(entry.Authors[0].Name)
			}
			meta.Items = append(meta.Items, ParsedItem{
				GUID: strings.TrimSpace(firstNonEmpty(entry.ID, link, title)),
				URL:  link, Title: title, Summary: summary, Author: author,
				PublishedAt: parseFeedDate(firstNonEmpty(entry.Published, entry.Updated)),
				ContentHash: contentHashFor(title, summary, link),
			})
		}
	default:
		return FeedMeta{}, errors.New("不支持的订阅格式（需要 RSS 2.0 或 Atom）")
	}
	return meta, nil
}

// IngestFeed 解析订阅内容并写入 feed_items（同来源按 GUID/URL 去重，保留既有阅读状态）。
func IngestFeed(ctx context.Context, db *sql.DB, sourceID string, body []byte, baseURL string, now int64) (IngestReport, error) {
	meta, err := ParseFeed(body, baseURL)
	if err != nil {
		return IngestReport{}, err
	}
	report := IngestReport{FeedTitle: meta.Title, Parsed: len(meta.Items)}
	for _, item := range meta.Items {
		_, created, err := UpsertItem(ctx, db, ItemInput{
			SourceID: sourceID, GUID: item.GUID, URL: item.URL, Title: item.Title,
			Summary: item.Summary, Author: item.Author, PublishedAt: item.PublishedAt,
			ContentHash: item.ContentHash,
		}, now)
		if err != nil {
			return report, err
		}
		if created {
			report.Created++
		} else {
			report.Updated++
		}
	}
	return report, nil
}
