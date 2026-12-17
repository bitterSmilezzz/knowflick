package taskqueue

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newRealQueue(t *testing.T, opts Options) (*Queue, *sql.DB) {
	t.Helper()
	db := openTestDB(t)
	q, err := New(context.Background(), db, opts)
	if err != nil {
		t.Fatalf("new queue: %v", err)
	}
	return q, db
}

func waitForState(t *testing.T, q *Queue, id string, want State, timeout time.Duration) Job {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		job, err := q.Get(context.Background(), id)
		if err != nil {
			t.Fatalf("get job: %v", err)
		}
		if job != nil && job.State == want {
			return *job
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s state=%v, want %s (timeout)", id, stateOf(job), want)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func stateOf(job *Job) State {
	if job == nil {
		return "<nil>"
	}
	return job.State
}

func TestRunnerExecutesJobAndReportsProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q, _ := newRealQueue(t, Options{})

	var calls atomic.Int32
	runner, err := NewRunner(q, map[string]Handler{
		"note.embed": func(_ context.Context, job Job, report func(int, string)) error {
			calls.Add(1)
			if job.Priority != PriorityBackground || job.Attempts != 1 {
				return errors.New("unexpected job metadata")
			}
			report(50, "一半完成")
			return nil
		},
	}, RunnerOptions{WorkerID: "test", PollInterval: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	job, _, err := q.Enqueue(ctx, JobInput{Kind: "note.embed", Priority: PriorityBackground})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()

	finished := waitForState(t, q, job.ID, StateSucceeded, 3*time.Second)
	if calls.Load() != 1 {
		t.Fatalf("handler calls=%d, want 1", calls.Load())
	}
	if finished.Progress != 100 || finished.Attempts != 1 || finished.LeaseOwner != "" || finished.FinishedAt == nil {
		t.Fatalf("finished job: %+v", finished)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runner.Run: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not stop after cancel")
	}
}

func TestRunnerRetriesThenDead(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q, _ := newRealQueue(t, Options{RetryBase: 2 * time.Millisecond, RetryMax: 4 * time.Millisecond, DefaultMaxAttempts: 2})

	var calls atomic.Int32
	runner, err := NewRunner(q, map[string]Handler{
		"capture.fetch": func(context.Context, Job, func(int, string)) error {
			calls.Add(1)
			return errors.New("网络不可达")
		},
	}, RunnerOptions{PollInterval: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	job, _, err := q.Enqueue(ctx, JobInput{Kind: "capture.fetch"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	go func() { _ = runner.Run(ctx) }()

	dead := waitForState(t, q, job.ID, StateDead, 3*time.Second)
	if calls.Load() != 2 || dead.Attempts != 2 {
		t.Fatalf("calls=%d attempts=%d, want 2/2", calls.Load(), dead.Attempts)
	}
	if dead.LastError != "网络不可达" || dead.FinishedAt == nil {
		t.Fatalf("dead job: %+v", dead)
	}
}

func TestRunnerPanicAndUnknownKind(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q, _ := newRealQueue(t, Options{RetryBase: 2 * time.Millisecond, RetryMax: 4 * time.Millisecond, DefaultMaxAttempts: 1})

	runner, err := NewRunner(q, map[string]Handler{
		"boom.job": func(context.Context, Job, func(int, string)) error {
			panic("panic boom")
		},
	}, RunnerOptions{PollInterval: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	panicky, _, err := q.Enqueue(ctx, JobInput{Kind: "boom.job"})
	if err != nil {
		t.Fatalf("enqueue panic job: %v", err)
	}
	unknown, _, err := q.Enqueue(ctx, JobInput{Kind: "unknown.job"})
	if err != nil {
		t.Fatalf("enqueue unknown job: %v", err)
	}
	go func() { _ = runner.Run(ctx) }()

	deadPanic := waitForState(t, q, panicky.ID, StateDead, 3*time.Second)
	if !strings.Contains(deadPanic.LastError, "处理器崩溃") || !strings.Contains(deadPanic.LastError, "panic boom") {
		t.Fatalf("panic error not recorded: %q", deadPanic.LastError)
	}
	deadUnknown := waitForState(t, q, unknown.ID, StateDead, 3*time.Second)
	if !strings.Contains(deadUnknown.LastError, "未知任务类型") {
		t.Fatalf("unknown kind error not recorded: %q", deadUnknown.LastError)
	}
}

func TestRunnerConcurrencyLimit(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	q, _ := newRealQueue(t, Options{})

	var active atomic.Int32
	var maxActive atomic.Int32
	var handled atomic.Int32
	runner, err := NewRunner(q, map[string]Handler{
		"slow.job": func(ctx context.Context, _ Job, _ func(int, string)) error {
			now := active.Add(1)
			for {
				prev := maxActive.Load()
				if now <= prev || maxActive.CompareAndSwap(prev, now) {
					break
				}
			}
			defer active.Add(-1)
			select {
			case <-time.After(15 * time.Millisecond):
			case <-ctx.Done():
				return ctx.Err()
			}
			handled.Add(1)
			return nil
		},
	}, RunnerOptions{Concurrency: 2, PollInterval: time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	const total = 6
	for i := 0; i < total; i++ {
		if _, _, err := q.Enqueue(ctx, JobInput{Kind: "slow.job"}); err != nil {
			t.Fatalf("enqueue: %v", err)
		}
	}
	go func() { _ = runner.Run(ctx) }()

	deadline := time.Now().Add(5 * time.Second)
	for handled.Load() < total {
		if time.Now().After(deadline) {
			t.Fatalf("handled=%d, want %d (maxActive=%d)", handled.Load(), total, maxActive.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if maxActive.Load() > 2 {
		t.Fatalf("max concurrency=%d, want <=2", maxActive.Load())
	}
	if maxActive.Load() < 2 {
		t.Fatalf("max concurrency=%d, want 2 (parallelism not used)", maxActive.Load())
	}
	// handler 的 handled.Add(1) 先于 runner 把状态写回 succeeded；直接查一次 Counts 会读到
	// 「handler 已返回、状态仍为 running」的瞬时态（本机 -count=30 复现）。轮询到全部落定再断言。
	deadline = time.Now().Add(5 * time.Second)
	for {
		counts, err := q.Counts(ctx)
		if err == nil && counts[StateSucceeded] == total {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("counts=%v err=%v", counts, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRunnerGracefulCancelRequeues(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	q, _ := newRealQueue(t, Options{RetryBase: time.Hour, RetryMax: time.Hour, DefaultMaxAttempts: 3})

	started := make(chan struct{}, 1)
	runner, err := NewRunner(q, map[string]Handler{
		"long.job": func(ctx context.Context, _ Job, _ func(int, string)) error {
			started <- struct{}{}
			<-ctx.Done()
			return ctx.Err()
		},
	}, RunnerOptions{PollInterval: 2 * time.Millisecond})
	if err != nil {
		t.Fatalf("new runner: %v", err)
	}
	job, _, err := q.Enqueue(ctx, JobInput{Kind: "long.job"})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runner.Run: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runner did not stop after cancel")
	}
	requeued, err := q.Get(context.Background(), job.ID)
	if err != nil || requeued == nil {
		t.Fatalf("get job: %v %v", requeued, err)
	}
	if requeued.State != StateQueued || requeued.Attempts != 1 || !strings.Contains(requeued.LastError, "服务停止") {
		t.Fatalf("requeued job: %+v", requeued)
	}
	if requeued.NextRunAt <= time.Now().UnixMilli() {
		t.Fatalf("requeued job should respect retry backoff: %+v", requeued)
	}
}
