package library

import (
	"context"
	"encoding/json"
	"strings"

	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/taskqueue"
)

// EnqueueDueFeedPolls 为到期的启用订阅源入队 feed.poll 任务，返回新入队数量。
// 已有 queued/running 的同一来源任务时跳过，避免重复拉取。
func (l *Library) EnqueueDueFeedPolls(ctx context.Context, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	sources, err := feeds.ListSources(ctx, l.db, false)
	if err != nil {
		return 0, err
	}
	if len(sources) == 0 {
		return 0, nil
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return 0, err
	}
	active := map[string]bool{}
	for _, state := range []taskqueue.State{taskqueue.StateQueued, taskqueue.StateRunning} {
		jobs, err := queue.List(ctx, taskqueue.Filter{Kind: feeds.JobKindFeedPoll, State: state, Limit: 500})
		if err != nil {
			return 0, err
		}
		for _, job := range jobs {
			var payload struct {
				SourceID string `json:"sourceId"`
			}
			if json.Unmarshal([]byte(job.Payload), &payload) == nil && strings.TrimSpace(payload.SourceID) != "" {
				active[payload.SourceID] = true
			}
		}
	}
	enqueued := 0
	for _, source := range sources {
		if !source.Enabled || active[source.ID] {
			continue
		}
		interval := source.IntervalMinutes
		if interval <= 0 {
			interval = 360
		}
		if source.LastPolledAt > 0 && now-source.LastPolledAt < int64(interval)*60_000 {
			continue
		}
		if _, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
			Kind:     feeds.JobKindFeedPoll,
			Priority: taskqueue.PriorityBackground,
			Payload:  feeds.FeedPollPayload(source.ID),
		}); err != nil {
			return enqueued, err
		}
		active[source.ID] = true
		enqueued++
	}
	return enqueued, nil
}
