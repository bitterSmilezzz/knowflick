package feeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// X（Twitter）官方 API v2 连接器：只走官方只读接口，用户自备 Bearer Token；
// 令牌只放进 Authorization 头，不进 URL、错误信息、日志或数据库。
const (
	XDefaultBaseURL   = "https://api.twitter.com"
	XMaxResponseBytes = 8 * 1024 * 1024
)

// XAPIError 把失败分类成设置页/信息流可展示的状态；RetryAt 为限流重置时间（Unix 毫秒，0 表示未知）。
type XAPIError struct {
	Kind       string // unauthorized / rate_limited / not_found / network / parse
	StatusCode int
	RetryAt    int64
	Message    string
}

func (e *XAPIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.StatusCode > 0 {
		return fmt.Sprintf("X API 请求失败（HTTP %d）", e.StatusCode)
	}
	return "X API 请求失败"
}

// XTransport 抽象一次 HTTP GET（测试注入夹具；真实实现见 NewXClient）。
type XTransport func(ctx context.Context, targetURL, bearer string) (status int, header http.Header, body []byte, err error)

// XClient 访问官方 user timeline 接口。
type XClient struct {
	BaseURL    string
	Transport  XTransport
	MaxPages   int
	MaxResults int
	Now        func() time.Time
}

// NewXClient 用给定 HTTP 客户端构造真实传输；默认 20s 超时、8 MB 响应上限。
func NewXClient(client *http.Client) *XClient {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	transport := func(ctx context.Context, targetURL, bearer string) (int, http.Header, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
		if err != nil {
			return 0, nil, nil, &XAPIError{Kind: "network", Message: "X API 请求地址无效"}
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("User-Agent", "KnowFlick/0.9 (personal feed reader)")
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, nil, &XAPIError{Kind: "network", Message: "X API 网络请求失败，请检查网络后重试"}
		}
		defer resp.Body.Close()
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, XMaxResponseBytes+1))
		if readErr != nil {
			return 0, nil, nil, &XAPIError{Kind: "network", Message: "读取 X API 响应失败"}
		}
		if len(body) > XMaxResponseBytes {
			return 0, nil, nil, &XAPIError{Kind: "parse", Message: "X API 响应超过 8 MB 上限"}
		}
		return resp.StatusCode, resp.Header, body, nil
	}
	return &XClient{BaseURL: XDefaultBaseURL, Transport: transport, MaxPages: 5, MaxResults: 100, Now: time.Now}
}

var validXHandlePattern = func(handle string) bool {
	if len(handle) < 1 || len(handle) > 15 {
		return false
	}
	for _, r := range handle {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
			return false
		}
	}
	return true
}

// NormalizeXHandle 接受 @handle、handle、x.com/handle 或 twitter.com/handle；其他输入拒绝。
func NormalizeXHandle(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	value = strings.TrimPrefix(value, "@")
	lower := strings.ToLower(value)
	for _, prefix := range []string{"https://x.com/", "https://twitter.com/", "https://www.x.com/", "https://www.twitter.com/", "x.com/", "twitter.com/"} {
		if strings.HasPrefix(lower, prefix) {
			value = value[len(prefix):]
			value = strings.Trim(value, "/")
			if idx := strings.IndexAny(value, "/?#"); idx >= 0 {
				value = value[:idx]
			}
			break
		}
	}
	if !validXHandlePattern(value) {
		return "", errors.New("X 账号名无效（只允许 1-15 位字母、数字或下划线）")
	}
	return value, nil
}

type xTimelineResponse struct {
	Data []struct {
		ID        string `json:"id"`
		Text      string `json:"text"`
		AuthorID  string `json:"author_id"`
		CreatedAt string `json:"created_at"`
		Entities  struct {
			URLs []struct {
				ExpandedURL string `json:"expanded_url"`
				DisplayURL  string `json:"display_url"`
				URL         string `json:"url"`
			} `json:"urls"`
		} `json:"entities"`
	} `json:"data"`
	Meta struct {
		NewestID    string `json:"newest_id"`
		OldestID    string `json:"oldest_id"`
		ResultCount int    `json:"result_count"`
		NextToken   string `json:"next_token"`
	} `json:"meta"`
	Errors []struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Type   string `json:"type"`
	} `json:"errors"`
}

type XTimelineResult struct {
	Handle   string
	Items    []ParsedItem
	Cursor   string
	Pages    int
	Requests int
}

func numericIDGreater(a, b string) bool {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	if len(a) != len(b) {
		return len(a) > len(b)
	}
	return a > b
}

func validNumericID(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func parseRetryAt(header http.Header, now time.Time) int64 {
	if header == nil {
		return 0
	}
	if raw := strings.TrimSpace(header.Get("X-Rate-Limit-Reset")); raw != "" {
		if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil && seconds > 0 {
			return seconds * 1000
		}
	}
	if raw := strings.TrimSpace(header.Get("Retry-After")); raw != "" {
		if seconds, err := strconv.ParseInt(raw, 10, 64); err == nil && seconds > 0 {
			return now.Add(time.Duration(seconds) * time.Second).UnixMilli()
		}
	}
	return 0
}

func classifyXStatus(status int, header http.Header, body []byte, now time.Time) *XAPIError {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &XAPIError{Kind: "unauthorized", StatusCode: status, Message: fmt.Sprintf("X API 凭据无效或无权限（HTTP %d），请检查 Bearer Token", status)}
	case status == http.StatusTooManyRequests:
		retryAt := parseRetryAt(header, now)
		message := "X API 限流，请稍后重试"
		if retryAt > 0 {
			message = "X API 限流，将于 " + time.UnixMilli(retryAt).Format("15:04") + " 重置"
		}
		return &XAPIError{Kind: "rate_limited", StatusCode: status, RetryAt: retryAt, Message: message}
	case status == http.StatusNotFound:
		return &XAPIError{Kind: "not_found", StatusCode: status, Message: "X API 资源不存在（HTTP 404），请检查账号名"}
	case status >= 400:
		detail := ""
		var payload struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		}
		if json.Unmarshal(body, &payload) == nil {
			detail = strings.TrimSpace(firstNonEmpty(payload.Detail, payload.Title))
		}
		if detail == "" {
			detail = fmt.Sprintf("HTTP %d", status)
		}
		return &XAPIError{Kind: "parse", StatusCode: status, Message: "X API 返回错误：" + detail}
	}
	return nil
}

func (c *XClient) get(ctx context.Context, targetURL, bearer string) (int, http.Header, []byte, error) {
	if c.Transport == nil {
		return 0, nil, nil, &XAPIError{Kind: "network", Message: "X API 传输未配置"}
	}
	return c.Transport(ctx, targetURL, bearer)
}

func (c *XClient) resolveUserID(ctx context.Context, handle, bearer string) (string, error) {
	endpoint := strings.TrimRight(c.baseURL(), "/") + "/2/users/by/username/" + url.PathEscape(handle)
	status, header, body, err := c.get(ctx, endpoint, bearer)
	if err != nil {
		return "", err
	}
	if apiErr := classifyXStatus(status, header, body, c.now()); apiErr != nil {
		if apiErr.Kind == "not_found" {
			apiErr.Message = "X 用户不存在：@" + handle
		}
		return "", apiErr
	}
	var payload struct {
		Data struct {
			ID       string `json:"id"`
			Username string `json:"username"`
		} `json:"data"`
		Errors []struct {
			Title  string `json:"title"`
			Detail string `json:"detail"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", &XAPIError{Kind: "parse", Message: "X API 用户信息响应不是合法 JSON"}
	}
	if !validNumericID(payload.Data.ID) {
		return "", &XAPIError{Kind: "parse", Message: "X API 用户信息缺少有效 ID"}
	}
	return payload.Data.ID, nil
}

func (c *XClient) baseURL() string {
	if strings.TrimSpace(c.BaseURL) == "" {
		return XDefaultBaseURL
	}
	return strings.TrimSpace(c.BaseURL)
}

func (c *XClient) maxPages() int {
	if c.MaxPages <= 0 {
		return 5
	}
	if c.MaxPages > 20 {
		return 20
	}
	return c.MaxPages
}

func (c *XClient) maxResults() int {
	if c.MaxResults == 0 {
		return 100
	}
	if c.MaxResults < 5 {
		return 5
	}
	if c.MaxResults > 100 {
		return 100
	}
	return c.MaxResults
}

func (c *XClient) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

func tweetTitle(text string) string {
	line := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	runes := []rune(line)
	if len(runes) == 0 {
		return ""
	}
	if len(runes) > 120 {
		return string(runes[:120]) + "…"
	}
	return string(runes)
}

func tweetSummary(text string, urls []string) string {
	summary := strings.TrimSpace(text)
	if len(urls) == 0 {
		return summary
	}
	seen := map[string]bool{}
	extra := make([]string, 0, len(urls))
	for _, link := range urls {
		link = strings.TrimSpace(link)
		if link == "" || seen[link] {
			continue
		}
		seen[link] = true
		extra = append(extra, link)
	}
	if len(extra) == 0 {
		return summary
	}
	if summary == "" {
		return strings.Join(extra, "\n")
	}
	return summary + "\n\n" + strings.Join(extra, "\n")
}

// FetchTimeline 拉取指定 X 账号的时间线（支持 sinceID 增量与分页）：
// 返回解析后的条目与新的游标（最新推文 ID）；令牌不出现在任何错误文本中。
func (c *XClient) FetchTimeline(ctx context.Context, rawHandle, bearer, sinceID string) (XTimelineResult, error) {
	var result XTimelineResult
	handle, err := NormalizeXHandle(rawHandle)
	if err != nil {
		return result, err
	}
	result.Handle = handle
	if strings.TrimSpace(bearer) == "" {
		return result, &XAPIError{Kind: "unauthorized", Message: "X 订阅源缺少 Bearer Token 凭据"}
	}
	userID, err := c.resolveUserID(ctx, handle, bearer)
	if err != nil {
		return result, err
	}
	result.Requests++
	since := strings.TrimSpace(sinceID)
	if !validNumericID(since) {
		since = ""
	}
	result.Cursor = since
	seen := map[string]bool{}
	nextToken := ""
	var newestID, oldestID string
	for page := 0; page < c.maxPages(); page++ {
		query := url.Values{}
		query.Set("max_results", strconv.Itoa(c.maxResults()))
		query.Set("tweet.fields", "created_at,author_id,entities")
		if since != "" {
			query.Set("since_id", since)
		}
		if nextToken != "" {
			query.Set("pagination_token", nextToken)
		}
		endpoint := strings.TrimRight(c.baseURL(), "/") + "/2/users/" + url.PathEscape(userID) + "/tweets?" + query.Encode()
		status, header, body, err := c.get(ctx, endpoint, bearer)
		result.Requests++
		if err != nil {
			return result, err
		}
		if apiErr := classifyXStatus(status, header, body, c.now()); apiErr != nil {
			return result, apiErr
		}
		var payload xTimelineResponse
		if err := json.Unmarshal(body, &payload); err != nil {
			return result, &XAPIError{Kind: "parse", Message: "X API 时间线响应不是合法 JSON"}
		}
		result.Pages++
		for _, tweet := range payload.Data {
			if !validNumericID(tweet.ID) || seen[tweet.ID] {
				continue
			}
			seen[tweet.ID] = true
			if numericIDGreater(tweet.ID, result.Cursor) {
				result.Cursor = tweet.ID
			}
			if numericIDGreater(tweet.ID, newestID) {
				newestID = tweet.ID
			}
			if oldestID == "" || !numericIDGreater(tweet.ID, oldestID) {
				oldestID = tweet.ID
			}
			links := make([]string, 0, len(tweet.Entities.URLs))
			for _, entity := range tweet.Entities.URLs {
				if expanded := strings.TrimSpace(entity.ExpandedURL); expanded != "" {
					links = append(links, expanded)
				}
			}
			title := tweetTitle(tweet.Text)
			if title == "" {
				title = "X 帖子 " + tweet.ID
			}
			postedAt := parseFeedDate(tweet.CreatedAt)
			link := "https://x.com/" + handle + "/status/" + tweet.ID
			result.Items = append(result.Items, ParsedItem{
				GUID:        "x:" + tweet.ID,
				URL:         link,
				Title:       title,
				Summary:     tweetSummary(tweet.Text, links),
				Author:      "@" + handle,
				PublishedAt: postedAt,
				ContentHash: contentHashFor(title, tweetSummary(tweet.Text, links), link),
			})
		}
		if payload.Meta.NewestID != "" && validNumericID(payload.Meta.NewestID) {
			newestID = payload.Meta.NewestID
			if numericIDGreater(newestID, result.Cursor) {
				result.Cursor = newestID
			}
		}
		if strings.TrimSpace(payload.Meta.NextToken) == "" || payload.Meta.NextToken == nextToken || len(payload.Data) == 0 {
			break
		}
		nextToken = payload.Meta.NextToken
	}
	return result, nil
}
