package feeds

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
)

type xCall struct {
	url    string
	bearer string
}

func fakeXTransport(t *testing.T, calls *[]xCall, handler func(url string, header http.Header) (int, http.Header, string)) XTransport {
	t.Helper()
	return func(_ context.Context, targetURL, bearer string) (int, http.Header, []byte, error) {
		*calls = append(*calls, xCall{url: targetURL, bearer: bearer})
		reqHeader := http.Header{}
		status, header, body := handler(targetURL, reqHeader)
		if header == nil {
			header = http.Header{}
		}
		return status, header, []byte(body), nil
	}
}

func TestXFetchTimelinePaginationAndCursor(t *testing.T) {
	ctx := context.Background()
	var calls []xCall
	transport := fakeXTransport(t, &calls, func(targetURL string, _ http.Header) (int, http.Header, string) {
		switch {
		case strings.Contains(targetURL, "/2/users/by/username/"):
			return 200, nil, `{"data":{"id":"12345","username":"openai","name":"OpenAI"}}`
		case strings.Contains(targetURL, "/2/users/12345/tweets"):
			if strings.Contains(targetURL, "pagination_token=p2") {
				return 200, nil, `{"data":[{"id":"1010","text":"第二条分页内容","author_id":"12345","created_at":"2026-12-15T08:00:00.000Z","entities":{"urls":[{"expanded_url":"https://example.com/b"}]}}],"meta":{"newest_id":"1010","oldest_id":"1010","result_count":1}}`
			}
			if !strings.Contains(targetURL, "since_id=") {
				t.Logf("首轮请求不带 since_id: %s", targetURL)
			}
			return 200, nil, `{
				"data":[
					{"id":"1001","text":"AI 新闻第一条  带链接","author_id":"12345","created_at":"2026-12-14T08:00:00.000Z","entities":{"urls":[{"expanded_url":"https://example.com/a"}]}},
					{"id":"1005","text":"第二条较新推文","author_id":"12345","created_at":"2026-12-14T09:00:00.000Z"}
				],
				"meta":{"newest_id":"1005","oldest_id":"1001","result_count":2,"next_token":"p2"}
			}`
		default:
			t.Fatalf("unexpected X API URL: %s", targetURL)
			return 500, nil, ""
		}
	})
	client := &XClient{Transport: transport, MaxPages: 5, MaxResults: 100}
	result, err := client.FetchTimeline(ctx, "@OpenAI", "secret-token-xyz", "")
	if err != nil {
		t.Fatalf("fetch timeline: %v", err)
	}
	if result.Handle != "OpenAI" || result.Pages != 2 || result.Requests != 3 || result.Cursor != "1010" {
		t.Fatalf("timeline meta: %+v", result)
	}
	if len(result.Items) != 3 {
		t.Fatalf("expected 3 tweets, got %d", len(result.Items))
	}
	first := result.Items[0]
	if first.GUID != "x:1001" || first.URL != "https://x.com/OpenAI/status/1001" || first.Author != "@OpenAI" ||
		first.Title != "AI 新闻第一条 带链接" || !strings.Contains(first.Summary, "https://example.com/a") ||
		first.PublishedAt != time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC).UnixMilli() || first.ContentHash == "" {
		t.Fatalf("first parsed item: %+v", first)
	}
	if result.Items[2].GUID != "x:1010" || result.Items[2].Title != "第二条分页内容" || result.Items[2].URL != "https://x.com/OpenAI/status/1010" {
		t.Fatalf("paged item: %+v", result.Items[2])
	}
	for _, call := range calls {
		if call.bearer != "secret-token-xyz" {
			t.Fatalf("bearer not passed correctly: %+v", call)
		}
		if strings.Contains(call.url, "secret-token-xyz") {
			t.Fatalf("token must not leak into URL: %s", call.url)
		}
	}
	if !strings.Contains(calls[2].url, "pagination_token=p2") {
		t.Fatalf("second page request missing pagination_token: %s", calls[2].url)
	}

	// 带 since_id 的增量请求会传给 timeline 接口。
	var sinceCalls []xCall
	client2 := &XClient{Transport: fakeXTransport(t, &sinceCalls, func(targetURL string, _ http.Header) (int, http.Header, string) {
		if strings.Contains(targetURL, "/2/users/by/username/") {
			return 200, nil, `{"data":{"id":"12345"}}`
		}
		if !strings.Contains(targetURL, "since_id=1010") {
			t.Fatalf("since_id missing in %s", targetURL)
		}
		return 200, nil, `{"data":[],"meta":{"result_count":0,"newest_id":""}}`
	})}
	incremental, err := client2.FetchTimeline(ctx, "openai", "token", "1010")
	if err != nil || len(incremental.Items) != 0 || incremental.Cursor != "1010" {
		t.Fatalf("incremental fetch: %+v err=%v", incremental, err)
	}
}

func TestXFetchTimelineErrorsAndHandleValidation(t *testing.T) {
	ctx := context.Background()
	for input, want := range map[string]string{
		"@OpenAI":                    "OpenAI",
		"openai":                     "openai",
		"https://x.com/OpenAI/":      "OpenAI",
		"https://twitter.com/a_b_1":  "a_b_1",
		"https://x.com/foo/status/1": "foo",
	} {
		got, err := NormalizeXHandle(input)
		if err != nil || got != want {
			t.Fatalf("NormalizeXHandle(%q)=%q,%v want %q", input, got, err, want)
		}
	}
	for _, bad := range []string{"", "bad/handle", "a?x=1", "this_handle_is_too_long", "空格"} {
		if _, err := NormalizeXHandle(bad); err == nil {
			t.Fatalf("invalid handle accepted: %q", bad)
		}
	}

	// 空令牌直接拒绝，不发任何请求。
	calls := 0
	client := &XClient{Transport: func(context.Context, string, string) (int, http.Header, []byte, error) {
		calls++
		return 200, nil, nil, nil
	}}
	if _, err := client.FetchTimeline(ctx, "openai", "  ", ""); err == nil || calls != 0 {
		t.Fatalf("empty bearer should fail before request: err=%v calls=%d", err, calls)
	}
	var apiErr *XAPIError
	if !errors.As((func() error { _, err := client.FetchTimeline(ctx, "openai", "", ""); return err })(), &apiErr) || apiErr.Kind != "unauthorized" {
		t.Fatalf("empty bearer kind: %+v", apiErr)
	}

	// 401/403 映射 unauthorized，错误文本不含令牌。
	var seenCalls []xCall
	authClient := &XClient{Transport: fakeXTransport(t, &seenCalls, func(string, http.Header) (int, http.Header, string) {
		return 401, nil, `{"title":"Unauthorized"}`
	})}
	_, err := authClient.FetchTimeline(ctx, "openai", "top-secret-token", "")
	if err == nil || !strings.Contains(err.Error(), "凭据无效") || strings.Contains(err.Error(), "top-secret-token") {
		t.Fatalf("401 err: %v", err)
	}
	if !errors.As(err, &apiErr) || apiErr.Kind != "unauthorized" {
		t.Fatalf("401 kind: %+v", apiErr)
	}

	// 限流：解析重置时间，状态分类为 rate_limited。
	resetAt := time.Unix(1800000000, 0)
	var rateCalls []xCall
	rateClient := &XClient{
		Now: func() time.Time { return resetAt },
		Transport: fakeXTransport(t, &rateCalls, func(string, http.Header) (int, http.Header, string) {
			header := http.Header{}
			header.Set("X-Rate-Limit-Reset", "1800000600")
			return 429, header, `{"title":"Too Many Requests"}`
		}),
	}
	_, err = rateClient.FetchTimeline(ctx, "openai", "top-secret-token", "")
	if !errors.As(err, &apiErr) || apiErr.Kind != "rate_limited" || apiErr.RetryAt != 1800000600*1000 || !strings.Contains(err.Error(), "限流") {
		t.Fatalf("429 err: %v apiErr=%+v", err, apiErr)
	}

	// 404 用户不存在；非法 JSON 明确报解析失败。
	var notFoundCalls []xCall
	nfClient := &XClient{Transport: fakeXTransport(t, &notFoundCalls, func(string, http.Header) (int, http.Header, string) {
		return 404, nil, `{"errors":[{"detail":"Could not find user"}]}`
	})}
	if _, err := nfClient.FetchTimeline(ctx, "ghost_user", "t", ""); err == nil || !strings.Contains(err.Error(), "X 用户不存在") {
		t.Fatalf("404 err: %v", err)
	}
	var badJSONCalls []xCall
	badClient := &XClient{Transport: fakeXTransport(t, &badJSONCalls, func(string, http.Header) (int, http.Header, string) {
		return 200, nil, `<html>not json</html>`
	})}
	if _, err := badClient.FetchTimeline(ctx, "openai", "t", ""); err == nil || !strings.Contains(err.Error(), "不是合法 JSON") {
		t.Fatalf("bad json err: %v", err)
	}
	// MaxPages 限制分页死循环。
	loopCalls := 0
	loopClient := &XClient{MaxPages: 2, Transport: func(_ context.Context, targetURL, _ string) (int, http.Header, []byte, error) {
		loopCalls++
		if strings.Contains(targetURL, "/2/users/by/username/") {
			return 200, http.Header{}, []byte(`{"data":{"id":"1"}}`), nil
		}
		return 200, http.Header{}, []byte(`{"data":[{"id":"10","text":"循环"}],"meta":{"next_token":"same"}}`), nil
	}}
	result, err := loopClient.FetchTimeline(ctx, "openai", "t", "")
	if err != nil || result.Pages != 2 || loopCalls != 3 {
		t.Fatalf("max pages guard: pages=%d calls=%d err=%v", result.Pages, loopCalls, err)
	}
}

func TestPollHandlerXConnectorIntegration(t *testing.T) {
	ctx := context.Background()
	db := openFeedsTestDB(t, false)
	source, err := SaveSource(ctx, db, SourceInput{
		Type: TypeX, Title: "OpenAI 动态", TargetURL: "@openai", CredentialRef: "x-openai.credential",
	}, 1000)
	if err != nil {
		t.Fatalf("save X source: %v", err)
	}
	nowValue := int64(5000)
	now := func() time.Time { return time.UnixMilli(nowValue) }
	const token = "x-bearer-secret-value"
	mode := "ok"
	var lastURLs []string
	transport := func(_ context.Context, targetURL, bearer string) (int, http.Header, []byte, error) {
		if bearer != token {
			t.Fatalf("unexpected bearer")
		}
		lastURLs = append(lastURLs, targetURL)
		if strings.Contains(targetURL, "/2/users/by/username/") {
			return 200, http.Header{}, []byte(`{"data":{"id":"42","username":"openai"}}`), nil
		}
		switch mode {
		case "rate":
			header := http.Header{}
			header.Set("Retry-After", "120")
			return 429, header, []byte(`{"title":"Too Many Requests"}`), nil
		case "auth":
			return 401, http.Header{}, []byte(`{"title":"Unauthorized"}`), nil
		default:
			if strings.Contains(targetURL, "since_id=200") {
				return 200, http.Header{}, []byte(`{"data":[],"meta":{"result_count":0}}`), nil
			}
			return 200, http.Header{}, []byte(`{"data":[{"id":"200","text":"开放模型发布","created_at":"2026-12-15T00:00:00Z"}],"meta":{"newest_id":"200","result_count":1}}`), nil
		}
	}
	handler := PollHandlerWithOptions(db, PollOptions{
		X:          &XClient{Transport: transport},
		Credential: func(ref string) (string, error) { return token, nil },
		Now:        now,
	})
	report := func(int, string) {}
	if err := handler(ctx, taskqueue.Job{Kind: JobKindFeedPoll, Payload: FeedPollPayload(source.ID)}, report); err != nil {
		t.Fatalf("X poll: %v", err)
	}
	updated, _ := GetSource(ctx, db, source.ID)
	if updated == nil || updated.LastStatus != StatusOK || updated.LastCursor != "200" || updated.LastSuccessAt != 5000 || updated.LastError != "" {
		t.Fatalf("source after X poll: %+v", updated)
	}
	items, err := ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 || items[0].GUID != "x:200" || items[0].Author != "@openai" || items[0].Title != "开放模型发布" {
		t.Fatalf("X items: %+v err=%v", items, err)
	}
	if strings.Contains(updated.LastError, token) {
		t.Fatal("token must never appear in source error")
	}

	// 第二轮带上 since_id=200，无新内容时游标保持。
	nowValue = 6000
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report); err != nil {
		t.Fatalf("second X poll: %v", err)
	}
	second, _ := GetSource(ctx, db, source.ID)
	if second.LastCursor != "200" || second.LastSuccessAt != 6000 || second.LastStatus != StatusOK {
		t.Fatalf("second poll state: %+v", second)
	}
	if len(lastURLs) == 0 || !strings.Contains(lastURLs[len(lastURLs)-1], "since_id=200") {
		t.Fatalf("incremental poll should pass since_id: %v", lastURLs)
	}

	// 限流：状态为 rate_limited，游标与上次成功信息保留，错误不含令牌。
	nowValue = 7000
	mode = "rate"
	err = handler(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report)
	if err == nil || !strings.Contains(err.Error(), "限流") || strings.Contains(err.Error(), token) {
		t.Fatalf("rate limited err: %v", err)
	}
	limited, _ := GetSource(ctx, db, source.ID)
	if limited.LastStatus != StatusRateLimited || limited.LastCursor != "200" || limited.LastSuccessAt != 6000 ||
		!strings.Contains(limited.LastError, "限流") || strings.Contains(limited.LastError, token) {
		t.Fatalf("source after rate limit: %+v", limited)
	}

	// 401：unauthorized，游标保留。
	nowValue = 8000
	mode = "auth"
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report); err == nil {
		t.Fatal("401 should error")
	}
	unauthorized, _ := GetSource(ctx, db, source.ID)
	if unauthorized.LastStatus != StatusUnauthorized || unauthorized.LastCursor != "200" || strings.Contains(unauthorized.LastError, token) {
		t.Fatalf("source after auth error: %+v", unauthorized)
	}

	// 缺少凭据引用 / 凭据为空：直接 unauthorized，不发请求。
	noCredSource, err := SaveSource(ctx, db, SourceInput{Type: TypeX, Title: "无凭据", TargetURL: "openai"}, 9000)
	if err != nil {
		t.Fatalf("save no-cred source: %v", err)
	}
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(noCredSource.ID)}, report); err == nil {
		t.Fatal("missing credential ref should error")
	}
	missing, _ := GetSource(ctx, db, noCredSource.ID)
	if missing.LastStatus != StatusUnauthorized {
		t.Fatalf("missing cred status: %+v", missing)
	}
	emptyHandler := PollHandlerWithOptions(db, PollOptions{
		X:          &XClient{Transport: transport},
		Credential: func(string) (string, error) { return "", nil },
		Now:        now,
	})
	emptyCredSource, _ := SaveSource(ctx, db, SourceInput{Type: TypeX, Title: "空凭据", TargetURL: "openai", CredentialRef: "x.credential"}, 9100)
	if err := emptyHandler(ctx, taskqueue.Job{Payload: FeedPollPayload(emptyCredSource.ID)}, report); err == nil {
		t.Fatal("empty credential should error")
	}
	empty, _ := GetSource(ctx, db, emptyCredSource.ID)
	if empty.LastStatus != StatusUnauthorized {
		t.Fatalf("empty cred status: %+v", empty)
	}

	// RSS 抓取遇到 429 也标记 rate_limited（状态词统一）。
	rssSource, _ := SaveSource(ctx, db, SourceInput{Type: TypeRSS, Title: "限流 RSS", TargetURL: "https://example.com/feed.xml"}, 9200)
	rateHandler := PollHandler(db, func(context.Context, string) ([]byte, string, error) {
		return nil, "", &FetchError{StatusCode: 429}
	}, now)
	if err := rateHandler(ctx, taskqueue.Job{Payload: FeedPollPayload(rssSource.ID)}, report); err == nil {
		t.Fatal("429 rss should error")
	}
	rssAfter, _ := GetSource(ctx, db, rssSource.ID)
	if rssAfter.LastStatus != StatusRateLimited {
		t.Fatalf("rss 429 status: %+v", rssAfter)
	}
}
