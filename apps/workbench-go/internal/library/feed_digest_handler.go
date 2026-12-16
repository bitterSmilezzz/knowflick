package library

import (
	"context"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func (l *Library) FeedDigestHandler(complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return feeds.DigestHandler(l.db, complete, now)(ctx, job, report)
	}
}

// EnqueueFeedDigest 入队一次每日/每周摘要生成任务。
func (l *Library) EnqueueFeedDigest(ctx context.Context, period string, sourceIDs []string, model string) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = feeds.PeriodDaily
	}
	if period != feeds.PeriodDaily && period != feeds.PeriodWeekly {
		return "", errors.New("摘要周期只支持 daily 或 weekly")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     feeds.JobKindDigest,
		Priority: taskqueue.PriorityBackground,
		Payload: feeds.DigestPayload(feeds.DigestJobPayload{
			Period: period, SourceIDs: sourceIDs, Model: strings.TrimSpace(model),
		}),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
