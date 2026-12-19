package taskqueue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "jobs.db")
	dsn := "file:" + path + "?mode=rwc&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newTestQueue(t *testing.T, clock *fakeClock, opts Options) (*Queue, *sql.DB) {
	t.Helper()
	db := openTestDB(t)
	if opts.Now == nil {
		opts.Now = clock.Now
	}
	q, err := New(context.Background(), db, opts)
	if err != nil {
		t.Fatalf("new queue: %v", err)
	}
	return q, db
}

func mustEnqueue(t *testing.T, q *Queue, in JobInput) Job {
	t.Helper()
	job, _, err := q.Enqueue(context.Background(), in)
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	return job
}

func TestEnqueueAndIdempotency(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{})

	first, created, err := q.Enqueue(ctx, JobInput{
		Kind: "capture.fetch", Priority: PriorityBackground, Payload: `{"url":"https://example.com"}`,
		IdempotencyKey: "capture:https://example.com",
	})
	if err != nil || !created {
		t.Fatalf("first enqueue: created=%v err=%v", created, err)
	}
	if first.State != StateQueued || first.Attempts != 0 || first.Priority != PriorityBackground {
		t.Fatalf("unexpected job: %+v", first)
	}
	if first.NextRunAt != clock.Now().UnixMilli() || first.CreatedAt != clock.Now().UnixMilli() {
		t.Fatalf("timestamps not from injected clock: %+v", first)
	}

	dup, created, err := q.Enqueue(ctx, JobInput{
		Kind: "capture.fetch", Priority: PriorityUser, Payload: "different",
		IdempotencyKey: "capture:https://example.com",
	})
	if err != nil || created {
		t.Fatalf("duplicate enqueue: created=%v err=%v", created, err)
	}
	if dup.ID != first.ID || dup.Payload != first.Payload || dup.Priority != first.Priority {
		t.Fatalf("idempotent enqueue must return original job: %+v vs %+v", dup, first)
	}

	a, createdA, err := q.Enqueue(ctx, JobInput{Kind: "note.index"})
	b, createdB, err2 := q.Enqueue(ctx, JobInput{Kind: "note.index"})
	if err != nil || err2 != nil || !createdA || !createdB || a.ID == b.ID {
		t.Fatalf("jobs without idempotency key must create separate rows: %v %v %v %v", a.ID, b.ID, createdA, createdB)
	}

	if _, _, err := q.Enqueue(ctx, JobInput{Kind: "  "}); err == nil {
		t.Fatal("empty kind must be rejected")
	}

	counts, err := q.Counts(ctx)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if counts[StateQueued] != 3 {
		t.Fatalf("queued=%d, want 3 (%v)", counts[StateQueued], counts)
	}
}

func TestEnqueueTxAtomicity(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, db := newTestQueue(t, clock, Options{})

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, _, err := q.EnqueueTx(ctx, tx, JobInput{Kind: "capture.fetch", IdempotencyKey: "tx-1"}); err != nil {
		t.Fatalf("enqueue tx: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if jobs, err := q.List(ctx, Filter{}); err != nil || len(jobs) != 0 {
		t.Fatalf("rolled back enqueue must not persist: %+v %v", jobs, err)
	}
	counts, _ := q.Counts(ctx)
	if counts[StateQueued] != 0 {
		t.Fatalf("queued should be 0 after rollback, got %v", counts)
	}

	tx2, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx2: %v", err)
	}
	job, created, err := q.EnqueueTx(ctx, tx2, JobInput{Kind: "capture.fetch", IdempotencyKey: "tx-2"})
	if err != nil || !created {
		t.Fatalf("enqueue tx2: %v %v", created, err)
	}
	if err := tx2.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	got, err := q.Get(ctx, job.ID)
	if err != nil || got == nil || got.State != StateQueued {
		t.Fatalf("committed job missing: %v %v", got, err)
	}
}

func TestClaimPriorityAndSchedule(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{Lease: 5 * time.Minute})

	low := mustEnqueue(t, q, JobInput{Kind: "embed", Priority: PriorityLow})
	bg := mustEnqueue(t, q, JobInput{Kind: "feed.poll", Priority: PriorityBackground})
	user := mustEnqueue(t, q, JobInput{Kind: "minute.generate", Priority: PriorityUser})
	future := mustEnqueue(t, q, JobInput{
		Kind: "digest.daily", Priority: PriorityUser, NextRunAt: clock.Now().Add(time.Minute).UnixMilli(),
	})

	order := []string{user.ID, bg.ID, low.ID}
	for _, wantID := range order {
		job, err := q.Claim(ctx, "worker-1")
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		if job == nil || job.ID != wantID {
			t.Fatalf("claim order mismatch: got %+v want %s", job, wantID)
		}
		if job.State != StateRunning || job.Attempts != 1 || job.LeaseOwner != "worker-1" {
			t.Fatalf("claim state mismatch: %+v", job)
		}
		if job.StartedAt == nil || *job.StartedAt != clock.Now().UnixMilli() {
			t.Fatalf("startedAt not set: %+v", job)
		}
		if job.LeaseUntil != clock.Now().Add(5*time.Minute).UnixMilli() {
			t.Fatalf("leaseUntil mismatch: %d", job.LeaseUntil)
		}
	}
	if job, err := q.Claim(ctx, "worker-1"); err != nil || job != nil {
		t.Fatalf("future job must not be claimed early: %+v %v", job, err)
	}

	clock.Advance(time.Minute)
	job, err := q.Claim(ctx, "worker-1")
	if err != nil || job == nil || job.ID != future.ID {
		t.Fatalf("future job should be claimable after due: %+v %v", job, err)
	}
	if job.Attempts != 1 {
		t.Fatalf("attempts=%d, want 1", job.Attempts)
	}
}

func TestLeaseRecoveryRetryAndDead(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{
		Lease: 10 * time.Second, RetryBase: time.Second, RetryMax: 4 * time.Second, DefaultMaxAttempts: 2,
	})

	job := mustEnqueue(t, q, JobInput{Kind: "meeting.transcribe"})
	first, err := q.Claim(ctx, "worker-1")
	if err != nil || first == nil || first.ID != job.ID {
		t.Fatalf("claim: %+v %v", first, err)
	}
	clock.Advance(11 * time.Second)

	// 租约过期后另一个 worker 可以回收并领取同一任务；旧 worker 的所有写入都失效。
	reclaimed, err := q.Claim(ctx, "worker-2")
	if err != nil || reclaimed == nil || reclaimed.ID != job.ID {
		t.Fatalf("reclaim: %+v %v", reclaimed, err)
	}
	if reclaimed.Attempts != 2 || reclaimed.LeaseOwner != "worker-2" {
		t.Fatalf("reclaimed job: %+v", reclaimed)
	}
	if err := q.Complete(ctx, job.ID, "worker-1"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale complete err=%v, want ErrLeaseLost", err)
	}
	if err := q.Heartbeat(ctx, job.ID, "worker-1", 0); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale heartbeat err=%v, want ErrLeaseLost", err)
	}
	if err := q.SetProgress(ctx, job.ID, "worker-1", 50, "x"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale progress err=%v, want ErrLeaseLost", err)
	}
	if _, err := q.Fail(ctx, job.ID, "worker-1", "boom"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("stale fail err=%v, want ErrLeaseLost", err)
	}

	// 第二次尝试失败：attempts(2) >= maxAttempts(2) → dead。
	dead, err := q.Fail(ctx, job.ID, "worker-2", "音频解码失败")
	if err != nil {
		t.Fatalf("fail: %v", err)
	}
	if dead.State != StateDead || dead.LastError != "音频解码失败" || dead.FinishedAt == nil {
		t.Fatalf("dead job: %+v", dead)
	}
	if next, err := q.Claim(ctx, "worker-3"); err != nil || next != nil {
		t.Fatalf("dead job must not be claimed: %+v %v", next, err)
	}

	// 退避重试：1s → 2s → 4s（封顶），最终 dead 前从未重复领取超过 maxAttempts。
	retry := mustEnqueue(t, q, JobInput{Kind: "note.embed", MaxAttempts: 4})
	now := clock.Now().UnixMilli()
	j1, _ := q.Claim(ctx, "w")
	if j1 == nil || j1.ID != retry.ID {
		t.Fatalf("claim retry job failed: %+v", j1)
	}
	failed1, err := q.Fail(ctx, retry.ID, "w", "timeout 1")
	if err != nil || failed1.State != StateQueued || failed1.NextRunAt != now+1000 {
		t.Fatalf("first backoff: %+v err=%v (now=%d)", failed1, err, now)
	}
	if j, _ := q.Claim(ctx, "w"); j != nil {
		t.Fatalf("backoff not respected: %+v", j)
	}
	clock.Advance(time.Second)
	now = clock.Now().UnixMilli()
	j2, err := q.Claim(ctx, "w")
	if err != nil || j2 == nil || j2.Attempts != 2 {
		t.Fatalf("second claim: %+v %v", j2, err)
	}
	failed2, err := q.Fail(ctx, retry.ID, "w", "timeout 2")
	if err != nil || failed2.State != StateQueued || failed2.NextRunAt != now+2000 {
		t.Fatalf("second backoff: %+v err=%v (now=%d)", failed2, err, now)
	}
	clock.Advance(2 * time.Second)
	j3, err := q.Claim(ctx, "w")
	if err != nil || j3 == nil || j3.Attempts != 3 {
		t.Fatalf("third claim: %+v %v", j3, err)
	}
	if _, err := q.Fail(ctx, retry.ID, "w", "timeout 3"); err != nil {
		t.Fatalf("third fail: %v", err)
	}
	// 第三次退避按 4s 封顶规则计算。
	third, _ := q.Get(ctx, retry.ID)
	if third == nil || third.NextRunAt != clock.Now().UnixMilli()+4000 {
		t.Fatalf("third backoff should be 4s: %+v", third)
	}
}

func TestLeaseExpiryOnMaxAttemptsMarksDead(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{Lease: 5 * time.Second, DefaultMaxAttempts: 1})

	job := mustEnqueue(t, q, JobInput{Kind: "sync.push"})
	claimed, err := q.Claim(ctx, "worker-1")
	if err != nil || claimed == nil || claimed.ID != job.ID {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	clock.Advance(6 * time.Second)
	if next, err := q.Claim(ctx, "worker-2"); err != nil || next != nil {
		t.Fatalf("expired job at max attempts must not be reclaimed: %+v %v", next, err)
	}
	got, _ := q.Get(ctx, job.ID)
	if got == nil || got.State != StateDead {
		t.Fatalf("job should be dead after lease expiry at max attempts: %+v", got)
	}
}

func TestHeartbeatProgressAndComplete(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{Lease: 10 * time.Second})

	job := mustEnqueue(t, q, JobInput{Kind: "ocr.page"})
	if _, err := q.Claim(ctx, "worker-1"); err != nil {
		t.Fatalf("claim: %v", err)
	}
	clock.Advance(6 * time.Second)
	if err := q.Heartbeat(ctx, job.ID, "worker-1", 10*time.Second); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	clock.Advance(6 * time.Second) // 已超过原租约（t0+10s），但在续租后（t0+16s）之内
	if next, err := q.Claim(ctx, "worker-2"); err != nil || next != nil {
		t.Fatalf("renewed lease must not be stolen: %+v %v", next, err)
	}
	if err := q.SetProgress(ctx, job.ID, "worker-1", 42, "识别第 2 页"); err != nil {
		t.Fatalf("progress: %v", err)
	}
	mid, _ := q.Get(ctx, job.ID)
	if mid == nil || mid.Progress != 42 || mid.ProgressMessage != "识别第 2 页" || mid.State != StateRunning {
		t.Fatalf("progress not persisted: %+v", mid)
	}
	if err := q.Complete(ctx, job.ID, "worker-1"); err != nil {
		t.Fatalf("complete: %v", err)
	}
	done, _ := q.Get(ctx, job.ID)
	if done == nil || done.State != StateSucceeded || done.Progress != 100 || done.FinishedAt == nil || done.LeaseOwner != "" {
		t.Fatalf("completed job: %+v", done)
	}
	if err := q.Complete(ctx, job.ID, "worker-1"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("second complete err=%v, want ErrLeaseLost", err)
	}
}

func TestCancel(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{})

	queued := mustEnqueue(t, q, JobInput{Kind: "capture.fetch"})
	changed, err := q.Cancel(ctx, queued.ID)
	if err != nil || !changed {
		t.Fatalf("cancel queued: %v %v", changed, err)
	}
	got, _ := q.Get(ctx, queued.ID)
	if got == nil || got.State != StateCanceled || got.FinishedAt == nil {
		t.Fatalf("canceled queued job: %+v", got)
	}
	if again, err := q.Cancel(ctx, queued.ID); err != nil || again {
		t.Fatalf("second cancel should be no-op: %v %v", again, err)
	}
	if job, err := q.Claim(ctx, "w"); err != nil || job != nil {
		t.Fatalf("canceled job must not be claimed: %+v %v", job, err)
	}

	running := mustEnqueue(t, q, JobInput{Kind: "meeting.transcribe"})
	claimed, err := q.Claim(ctx, "worker-1")
	if err != nil || claimed == nil || claimed.ID != running.ID {
		t.Fatalf("claim running job: %+v %v", claimed, err)
	}
	changed, err = q.Cancel(ctx, running.ID)
	if err != nil || !changed {
		t.Fatalf("cancel running: %v %v", changed, err)
	}
	if err := q.Complete(ctx, running.ID, "worker-1"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("complete canceled running job err=%v, want ErrLeaseLost", err)
	}
	if _, err := q.Fail(ctx, running.ID, "worker-1", "x"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("fail canceled running job err=%v, want ErrLeaseLost", err)
	}
	if changed, err := q.Cancel(ctx, "missing-id"); err != nil || changed {
		t.Fatalf("cancel missing: %v %v", changed, err)
	}
}

func TestListAndCounts(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{})

	a := mustEnqueue(t, q, JobInput{Kind: "capture.fetch", Priority: PriorityUser})
	b := mustEnqueue(t, q, JobInput{Kind: "feed.poll"})
	if _, err := q.Claim(ctx, "w"); err != nil {
		t.Fatalf("claim: %v", err)
	}
	if changed, _ := q.Cancel(ctx, b.ID); !changed {
		t.Fatal("cancel b failed")
	}
	if err := q.Complete(ctx, a.ID, "w"); err != nil {
		t.Fatalf("complete a: %v", err)
	}

	byKind, err := q.List(ctx, Filter{Kind: "feed.poll"})
	if err != nil || len(byKind) != 1 || byKind[0].ID != b.ID {
		t.Fatalf("list by kind: %+v %v", byKind, err)
	}
	done, err := q.List(ctx, Filter{State: StateSucceeded})
	if err != nil || len(done) != 1 || done[0].ID != a.ID {
		t.Fatalf("list succeeded: %+v %v", done, err)
	}
	if limited, err := q.List(ctx, Filter{Limit: 1}); err != nil || len(limited) != 1 {
		t.Fatalf("list limit: %+v %v", limited, err)
	}
	counts, err := q.Counts(ctx)
	if err != nil || counts[StateSucceeded] != 1 || counts[StateCanceled] != 1 || counts[StateQueued] != 0 {
		t.Fatalf("counts: %+v %v", counts, err)
	}
}

func TestConcurrentClaimNoDuplicates(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	clock := newFakeClock()
	db := openTestDB(t)
	db.SetMaxOpenConns(8)
	q, err := New(ctx, db, Options{Now: clock.Now})
	if err != nil {
		t.Fatalf("new queue: %v", err)
	}
	const total = 20
	for i := 0; i < total; i++ {
		if _, _, err := q.Enqueue(ctx, JobInput{Kind: "embed.batch", Priority: i % 3}); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	const workers = 4
	ids := make(chan string, total)
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(worker string) {
			defer wg.Done()
			for {
				job, err := q.Claim(ctx, worker)
				if err != nil {
					errs <- fmt.Errorf("%s: %w", worker, err)
					return
				}
				if job == nil {
					return
				}
				ids <- job.ID
			}
		}(fmt.Sprintf("worker-%d", w))
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatalf("claim error: %v", err)
	}
	seen := map[string]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("job claimed more than once: %s", id)
		}
		seen[id] = true
	}
	if len(seen) != total {
		t.Fatalf("claimed %d unique jobs, want %d", len(seen), total)
	}
	counts, err := q.Counts(ctx)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if counts[StateRunning] != total || counts[StateQueued] != 0 {
		t.Fatalf("final counts: %+v", counts)
	}
	for id := range seen {
		job, err := q.Get(ctx, id)
		if err != nil || job == nil || job.State != StateRunning || job.Attempts != 1 {
			t.Fatalf("claimed job state: %+v %v", job, err)
		}
	}
}

func TestPauseKindBlocksClaimUntilResume(t *testing.T) {
	ctx := context.Background()
	clock := newFakeClock()
	q, _ := newTestQueue(t, clock, Options{})
	paused := mustEnqueue(t, q, JobInput{Kind: "feed.poll", Payload: "{}"})
	other := mustEnqueue(t, q, JobInput{Kind: "capture.fetch", Payload: "{}"})

	if err := q.Pause(ctx, "feed.poll"); err != nil {
		t.Fatalf("pause: %v", err)
	}
	// 幂等：重复暂停不改变状态。
	if err := q.Pause(ctx, "feed.poll"); err != nil {
		t.Fatalf("pause again: %v", err)
	}
	if kinds, err := q.PausedKinds(ctx); err != nil || len(kinds) != 1 || kinds[0] != "feed.poll" {
		t.Fatalf("paused kinds 不符：%v %v", kinds, err)
	}

	// 被暂停的类型不领；其他类型照常领。
	claimed, err := q.Claim(ctx, "worker")
	if err != nil || claimed == nil || claimed.ID != other.ID {
		t.Fatalf("应先领到未暂停类型：%+v %v", claimed, err)
	}
	if next, err := q.Claim(ctx, "worker"); err != nil || next != nil {
		t.Fatalf("被暂停类型的任务不该被领取：%+v %v", next, err)
	}
	if got, _ := q.Get(ctx, paused.ID); got == nil || got.State != StateQueued || got.Attempts != 0 {
		t.Fatalf("暂停期间任务应保持 queued 且不计尝试：%+v", got)
	}

	// 恢复后能领到之前积压的任务；重复恢复返回 false。
	if ok, err := q.Resume(ctx, "feed.poll"); err != nil || !ok {
		t.Fatalf("resume 应返回 true：%v %v", ok, err)
	}
	if ok, err := q.Resume(ctx, "feed.poll"); err != nil || ok {
		t.Fatalf("重复恢复不该发生变化：%v %v", ok, err)
	}
	inflight, err := q.Claim(ctx, "worker")
	if err != nil || inflight == nil || inflight.ID != paused.ID {
		t.Fatalf("恢复后应领到积压任务：%+v %v", inflight, err)
	}

	// 在途任务不受影响：暂停后仍可续租、完成。
	if err := q.Pause(ctx, "feed.poll"); err != nil {
		t.Fatalf("pause running kind: %v", err)
	}
	if err := q.Heartbeat(ctx, inflight.ID, "worker", 0); err != nil {
		t.Fatalf("暂停后在途任务仍应可续租：%v", err)
	}
	if err := q.Complete(ctx, inflight.ID, "worker"); err != nil {
		t.Fatalf("暂停后在途任务仍应可完成：%v", err)
	}
	if got, _ := q.Get(ctx, inflight.ID); got == nil || got.State != StateSucceeded {
		t.Fatalf("在途任务完成后状态不对：%+v", got)
	}

	// 暂停期间新入队的同类也不得被领；再来一次暂停/恢复。
	mustEnqueue(t, q, JobInput{Kind: "feed.poll", Payload: "{}"})
	if next, err := q.Claim(ctx, "worker"); err != nil || next != nil {
		t.Fatalf("暂停期间新任务不该被领取：%+v %v", next, err)
	}
	// 其他类型不受影响。
	other2 := mustEnqueue(t, q, JobInput{Kind: "feed.digest", Payload: "{}"})
	if claimed2, err := q.Claim(ctx, "worker"); err != nil || claimed2 == nil || claimed2.ID != other2.ID {
		t.Fatalf("其他类型应照常被领：%+v %v", claimed2, err)
	}
}
