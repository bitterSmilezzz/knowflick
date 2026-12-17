package feeds

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/taskqueue"
)

const (
	JobKindFeedPoll = "feed.poll"
	MaxFeedBytes    = 8 * 1024 * 1024
)

type Fetcher func(ctx context.Context, targetURL string) (body []byte, finalURL string, err error)

type FetchError struct {
	StatusCode int
	Message    string
}

func (e *FetchError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("拉取失败（HTTP %d）：%s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("拉取失败（HTTP %d）", e.StatusCode)
}

// HTTPFetcher 是默认的订阅拉取器：匿名只读、20s 超时、8 MB 上限、不接收或发送 Cookie。
func HTTPFetcher(client *http.Client) Fetcher {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	return func(ctx context.Context, targetURL string) ([]byte, string, error) {
		normalized, err := fragments.NormalizeSourceURL(targetURL)
		if err != nil {
			return nil, "", err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, normalized, nil)
		if err != nil {
			return nil, "", errors.New("订阅地址无效")
		}
		req.Header.Set("User-Agent", "KnowFlick/0.9 (personal feed reader)")
		req.Header.Set("Accept", "application/rss+xml, application/atom+xml, application/xml, text/xml;q=0.9, */*;q=0.5")
		resp, err := client.Do(req)
		if err != nil {
			return nil, "", errors.New("订阅拉取失败：" + err.Error())
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			return nil, "", &FetchError{StatusCode: resp.StatusCode}
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBytes+1))
		if err != nil {
			return nil, "", errors.New("读取订阅内容失败")
		}
		if len(body) > MaxFeedBytes {
			return nil, "", errors.New("订阅内容超过 8 MB 上限")
		}
		finalURL := normalized
		if resp.Request != nil && resp.Request.URL != nil {
			finalURL = resp.Request.URL.String()
		}
		return body, finalURL, nil
	}
}

type pollPayload struct {
	SourceID string `json:"sourceId"`
}

func FeedPollPayload(sourceID string) string {
	encoded, _ := json.Marshal(pollPayload{SourceID: strings.TrimSpace(sourceID)})
	return string(encoded)
}

// PollOptions 是 feed.poll 处理器的依赖注入配置（测试可替换传输、凭据与时钟）。
type PollOptions struct {
	Fetch      Fetcher
	X          *XClient
	Credential func(ref string) (string, error)
	Now        func() time.Time
}

// PollHandler 返回一个 feed.poll 任务处理器：拉取 → 解析 → 写入条目去重 → 回写来源状态与游标。
// 失败时写回 last_status/last_error 并返回错误（交给任务队列退避重试）。
func PollHandler(db *sql.DB, fetch Fetcher, now func() time.Time) taskqueue.Handler {
	return PollHandlerWithOptions(db, PollOptions{Fetch: fetch, Now: now})
}

// PollHandlerWithOptions 支持按来源类型分发：RSS/Atom/金融公开 RSS 走抓取解析，X 走官方 API 连接器。
func PollHandlerWithOptions(db *sql.DB, opts PollOptions) taskqueue.Handler {
	fetch := opts.Fetch
	if fetch == nil {
		fetch = HTTPFetcher(nil)
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	xClient := opts.X
	if xClient == nil {
		xClient = NewXClient(nil)
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		var payload pollPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil || strings.TrimSpace(payload.SourceID) == "" {
			return errors.New("feed.poll 需要 sourceId")
		}
		report(0, "读取订阅源")
		source, err := GetSource(ctx, db, payload.SourceID)
		if err != nil {
			return err
		}
		if source == nil {
			return errors.New("订阅源不存在")
		}
		if !source.Enabled {
			report(100, "订阅源已禁用，跳过拉取")
			return nil
		}
		at := now().UnixMilli()
		var items []ParsedItem
		cursor := source.LastCursor
		if source.Type == TypeX {
			report(10, "读取 X 凭据")
			if opts.Credential == nil {
				authErr := errors.New("X 订阅源未配置凭据读取方式")
				_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: StatusUnauthorized, Error: authErr.Error(), PolledAt: at}, at)
				return authErr
			}
			ref := strings.TrimSpace(source.CredentialRef)
			if ref == "" {
				authErr := errors.New("X 订阅源需要填写凭据引用名")
				_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: StatusUnauthorized, Error: authErr.Error(), PolledAt: at}, at)
				return authErr
			}
			token, credErr := opts.Credential(ref)
			if credErr != nil {
				authErr := errors.New("读取 X 订阅源凭据失败")
				_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: StatusUnauthorized, Error: authErr.Error(), PolledAt: at}, at)
				return authErr
			}
			if strings.TrimSpace(token) == "" {
				authErr := errors.New("X 订阅源缺少 Bearer Token 凭据")
				_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: StatusUnauthorized, Error: authErr.Error(), PolledAt: at}, at)
				return authErr
			}
			report(20, "拉取 X 时间线")
			result, fetchErr := xClient.FetchTimeline(ctx, source.TargetURL, strings.TrimSpace(token), source.LastCursor)
			if fetchErr != nil {
				status := StatusError
				var apiErr *XAPIError
				if errors.As(fetchErr, &apiErr) {
					switch apiErr.Kind {
					case "unauthorized":
						status = StatusUnauthorized
					case "rate_limited":
						status = StatusRateLimited
					}
				}
				_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: status, Error: fetchErr.Error(), PolledAt: at}, at)
				return fetchErr
			}
			items = result.Items
			if strings.TrimSpace(result.Cursor) != "" {
				cursor = result.Cursor
			}
			report(60, fmt.Sprintf("写入 %d 条", len(items)))
		} else {
			report(10, "拉取订阅内容")
			body, finalURL, fetchErr := fetch(ctx, source.TargetURL)
			if fetchErr != nil {
				status := StatusError
				var fe *FetchError
				if errors.As(fetchErr, &fe) {
					switch fe.StatusCode {
					case http.StatusUnauthorized, http.StatusForbidden:
						status = StatusUnauthorized
					case http.StatusTooManyRequests:
						status = StatusRateLimited
					}
				}
				_ = RecordPollResult(ctx, db, source.ID, PollResult{
					Status: status, Error: fetchErr.Error(), PolledAt: at,
				}, at)
				return fetchErr
			}
			report(40, "解析订阅内容")
			meta, parseErr := ParseFeed(body, finalURL)
			if parseErr != nil {
				_ = RecordPollResult(ctx, db, source.ID, PollResult{
					Status: StatusError, Error: parseErr.Error(), PolledAt: at,
				}, at)
				return parseErr
			}
			items = meta.Items
			report(60, fmt.Sprintf("写入 %d 条", len(items)))
			var latest int64
			for _, item := range items {
				if item.PublishedAt > latest {
					latest = item.PublishedAt
					cursor = item.GUID
				}
			}
			if latest == 0 && cursor == "" && len(items) > 0 {
				cursor = items[0].GUID
			}
		}
		filters, err := ParseSourceFilters(source.FiltersJSON)
		if err != nil {
			_ = RecordPollResult(ctx, db, source.ID, PollResult{Status: StatusError, Error: err.Error(), PolledAt: at}, at)
			return err
		}
		created, updated, filtered := 0, 0, 0
		for _, item := range items {
			if !filters.Match(item.Title, item.Summary, item.Author) {
				filtered++
				continue
			}
			_, isCreated, err := UpsertItem(ctx, db, ItemInput{
				SourceID: source.ID, GUID: item.GUID, URL: item.URL, Title: item.Title,
				Summary: item.Summary, Author: item.Author, PublishedAt: item.PublishedAt,
				ContentHash: item.ContentHash,
			}, at)
			if err != nil {
				_ = RecordPollResult(ctx, db, source.ID, PollResult{
					Status: StatusPartial, Error: err.Error(), PolledAt: at,
				}, at)
				return err
			}
			if isCreated {
				created++
			} else {
				updated++
			}
		}
		if err := RecordPollResult(ctx, db, source.ID, PollResult{
			Status: StatusOK, Cursor: cursor, PolledAt: at, Success: true,
		}, at); err != nil {
			return err
		}
		if filtered > 0 {
			report(100, fmt.Sprintf("已拉取 %d 条：新增 %d，更新 %d，过滤 %d", len(items), created, updated, filtered))
		} else {
			report(100, fmt.Sprintf("已拉取 %d 条：新增 %d，更新 %d", len(items), created, updated))
		}
		return nil
	}
}
