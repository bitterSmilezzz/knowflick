package library

import (
	"context"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/taskqueue"
)

// FeedPollHandler 把 feeds.PollHandler 包装成资料库可写性守卫后的任务处理器。
func (l *Library) FeedPollHandler(fetch feeds.Fetcher, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	poll := feeds.PollHandlerWithOptions(l.db, feeds.PollOptions{
		Fetch: fetch,
		Credential: func(ref string) (string, error) {
			return creds.Read(l.dir, strings.TrimSpace(ref))
		},
		Now: now,
	})
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return poll(ctx, job, report)
	}
}

// EnqueueFeedPoll 立即为指定订阅源入队一次 feed.poll 任务，返回任务 ID。
func (l *Library) EnqueueFeedPoll(ctx context.Context, sourceID string) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	sourceID = strings.TrimSpace(sourceID)
	source, err := feeds.GetSource(ctx, l.db, sourceID)
	if err != nil {
		return "", err
	}
	if source == nil {
		return "", errors.New("订阅源不存在")
	}
	if !source.Enabled {
		return "", errors.New("订阅源已禁用")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     feeds.JobKindFeedPoll,
		Priority: taskqueue.PriorityBackground,
		Payload:  feeds.FeedPollPayload(source.ID),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
