package feeds

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
	_ "modernc.org/sqlite"
)

func openFeedsTestDB(t *testing.T, withQueue bool) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "feeds.db")+"?mode=rwc&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(SchemaSQL); err != nil {
		t.Fatalf("feeds schema: %v", err)
	}
	if withQueue {
		if _, err := db.Exec(taskqueue.SchemaSQL); err != nil {
			t.Fatalf("taskqueue schema: %v", err)
		}
	}
	return db
}

func TestPollHandlerSuccessAndFailure(t *testing.T) {
	ctx := context.Background()
	db := openFeedsTestDB(t, false)
	source, err := SaveSource(ctx, db, SourceInput{
		Type: TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1000)
	if err != nil {
		t.Fatalf("save source: %v", err)
	}
	nowValue := int64(5000)
	now := func() time.Time { return time.UnixMilli(nowValue) }
	var gotReports []string
	report := func(progress int, message string) {
		gotReports = append(gotReports, message)
	}

	handler := PollHandler(db, func(_ context.Context, target string) ([]byte, string, error) {
		if target != source.TargetURL {
			t.Fatalf("unexpected target %q", target)
		}
		return []byte(sampleRSS), "https://example.com/feed.xml", nil
	}, now)
	if err := handler(ctx, taskqueue.Job{Kind: JobKindFeedPoll, Payload: FeedPollPayload(source.ID)}, report); err != nil {
		t.Fatalf("poll handler: %v", err)
	}
	updated, _ := GetSource(ctx, db, source.ID)
	if updated == nil || updated.LastStatus != StatusOK || updated.LastCursor != "guid-1" ||
		updated.LastSuccessAt != 5000 || updated.LastPolledAt != 5000 || updated.LastError != "" {
		t.Fatalf("source after success: %+v", updated)
	}
	items, err := ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 || items[0].GUID != "guid-1" {
		t.Fatalf("items after poll: %+v %v", items, err)
	}
	if len(gotReports) == 0 || !strings.Contains(gotReports[len(gotReports)-1], "新增 1") {
		t.Fatalf("progress reports: %+v", gotReports)
	}

	// 401 映射为 unauthorized，并保留上次成功信息。
	nowValue = 6000
	handlerAuth := PollHandler(db, func(context.Context, string) ([]byte, string, error) {
		return nil, "", &FetchError{StatusCode: 401}
	}, now)
	if err := handlerAuth(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report); err == nil {
		t.Fatal("401 fetch should return error")
	}
	afterAuth, _ := GetSource(ctx, db, source.ID)
	if afterAuth == nil || afterAuth.LastStatus != StatusUnauthorized || !strings.Contains(afterAuth.LastError, "401") ||
		afterAuth.LastSuccessAt != 5000 || afterAuth.LastCursor != "guid-1" || afterAuth.LastPolledAt != 6000 {
		t.Fatalf("source after 401: %+v", afterAuth)
	}

	// 第二次成功轮询：同一内容去重（更新 1、新增 0），游标不变。
	nowValue = 7000
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report); err != nil {
		t.Fatalf("second poll: %v", err)
	}
	afterSecond, _ := GetSource(ctx, db, source.ID)
	if afterSecond.LastStatus != StatusOK || afterSecond.LastSuccessAt != 7000 || afterSecond.LastError != "" {
		t.Fatalf("source after second poll: %+v", afterSecond)
	}
	items, _ = ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if len(items) != 1 {
		t.Fatalf("dedupe failed: %d items", len(items))
	}

	// 解析失败回写 error。
	handlerBad := PollHandler(db, func(context.Context, string) ([]byte, string, error) {
		return []byte("<html>not a feed</html>"), "https://example.com/feed.xml", nil
	}, now)
	if err := handlerBad(ctx, taskqueue.Job{Payload: FeedPollPayload(source.ID)}, report); err == nil {
		t.Fatal("bad feed should error")
	}
	afterBad, _ := GetSource(ctx, db, source.ID)
	if afterBad.LastStatus != StatusError || afterBad.LastSuccessAt != 7000 {
		t.Fatalf("source after parse failure: %+v", afterBad)
	}

	// 参数与边界。
	if err := handler(ctx, taskqueue.Job{Payload: `{}`}, report); err == nil {
		t.Fatal("missing sourceId should error")
	}
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload("missing")}, report); err == nil {
		t.Fatal("missing source should error")
	}
	disabled := false
	disabledSource, err := SaveSource(ctx, db, SourceInput{Type: TypeRSS, TargetURL: "https://example.com/x", Enabled: &disabled}, 8000)
	if err != nil {
		t.Fatalf("save disabled source: %v", err)
	}
	if err := handler(ctx, taskqueue.Job{Payload: FeedPollPayload(disabledSource.ID)}, report); err != nil {
		t.Fatalf("disabled source should be skipped without error: %v", err)
	}
}

func TestPollHandlerThroughTaskQueueRunner(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db := openFeedsTestDB(t, true)
	source, err := SaveSource(ctx, db, SourceInput{
		Type: TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1000)
	if err != nil {
		t.Fatalf("save source: %v", err)
	}
	queue, err := taskqueue.New(ctx, db, taskqueue.Options{RetryBase: time.Millisecond, RetryMax: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new queue: %v", err)
	}
	var mu sync.Mutex
	fetchCount := 0
	fetch := func(context.Context, string) ([]byte, string, error) {
		mu.Lock()
		fetchCount++
		mu.Unlock()
		return []byte(sampleRSS), "https://example.com/feed.xml", nil
	}
	runner, err := taskqueue.NewRunner(queue, map[string]taskqueue.Handler{
		JobKindFeedPoll: PollHandler(db, fetch, nil),
	}, taskqueue.RunnerOptions{PollInterval: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	if _, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind: JobKindFeedPoll, Payload: FeedPollPayload(source.ID), IdempotencyKey: "feed.poll:" + source.ID + ":test",
	}); err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	go func() { _ = runner.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		got, err := GetSource(ctx, db, source.ID)
		if err != nil {
			t.Fatalf("get source: %v", err)
		}
		if got != nil && got.LastStatus == StatusOK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("poll did not complete: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	items, err := ListItems(ctx, db, ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 {
		t.Fatalf("items after runner poll: %+v %v", items, err)
	}
	countDeadline := time.Now().Add(3 * time.Second)
	for {
		counts, err := queue.Counts(ctx)
		if err != nil {
			t.Fatalf("task counts: %v", err)
		}
		if counts[taskqueue.StateSucceeded] == 1 {
			break
		}
		if time.Now().After(countDeadline) {
			t.Fatalf("task should reach succeeded: %+v", counts)
		}
		time.Sleep(2 * time.Millisecond)
	}
}
