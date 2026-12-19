package library

import (
	"context"

	"knowflick.local/workbench-go/internal/taskqueue"
)

// TaskQueueSummary 是任务队列的诊断视图（WP-02）：各状态计数 + 失败（dead）任务清单。
type TaskQueueSummary struct {
	Counts   map[string]int  `json:"counts"`
	Failures []taskqueue.Job `json:"failures"`
	Paused   []string        `json:"paused"`
}

// TaskQueueSummary 读取任务队列诊断信息。需要可写资料库：队列句柄与业务写入共用同一个库。
func (l *Library) TaskQueueSummary(ctx context.Context, failureLimit int) (TaskQueueSummary, error) {
	if !l.writable {
		return TaskQueueSummary{}, ErrReadOnly
	}
	if failureLimit <= 0 || failureLimit > 200 {
		failureLimit = 50
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return TaskQueueSummary{}, err
	}
	counts, err := queue.Counts(ctx)
	if err != nil {
		return TaskQueueSummary{}, err
	}
	out := TaskQueueSummary{Counts: map[string]int{}, Failures: []taskqueue.Job{}, Paused: []string{}}
	for state, count := range counts {
		out.Counts[string(state)] = count
	}
	failures, err := queue.List(ctx, taskqueue.Filter{State: taskqueue.StateDead, Limit: failureLimit})
	if err != nil {
		return TaskQueueSummary{}, err
	}
	if failures != nil {
		out.Failures = failures
	}
	paused, err := queue.PausedKinds(ctx)
	if err != nil {
		return TaskQueueSummary{}, err
	}
	if paused != nil {
		out.Paused = paused
	}
	return out, nil
}

// RetryTask 把一条 dead 任务重新放回队列；返回是否真的发生了变化。
func (l *Library) RetryTask(ctx context.Context, id string) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return false, err
	}
	return queue.Retry(ctx, id)
}

// PauseTaskKind 暂停某类任务的领取；ResumeTaskKind 恢复。返回恢复是否真的发生了变化。
func (l *Library) PauseTaskKind(ctx context.Context, kind string) error {
	if !l.writable {
		return ErrReadOnly
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return err
	}
	return queue.Pause(ctx, kind)
}

func (l *Library) ResumeTaskKind(ctx context.Context, kind string) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return false, err
	}
	return queue.Resume(ctx, kind)
}
