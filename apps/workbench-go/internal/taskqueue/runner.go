package taskqueue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

// Handler 执行一个任务。progress 回调把进度写回任务行；实现应尊重 ctx 取消。
type Handler func(ctx context.Context, job Job, report func(progress int, message string)) error

type RunnerOptions struct {
	WorkerID     string
	Concurrency  int
	PollInterval time.Duration
	OnError      func(error)
}

func (o RunnerOptions) withDefaults() RunnerOptions {
	if strings.TrimSpace(o.WorkerID) == "" {
		o.WorkerID = "worker"
	}
	if o.Concurrency <= 0 {
		o.Concurrency = 1
	}
	if o.PollInterval <= 0 {
		o.PollInterval = 300 * time.Millisecond
	}
	return o
}

type Runner struct {
	queue    *Queue
	handlers map[string]Handler
	opts     RunnerOptions
}

func NewRunner(q *Queue, handlers map[string]Handler, opts RunnerOptions) (*Runner, error) {
	if q == nil {
		return nil, errors.New("任务运行器需要队列")
	}
	registered := make(map[string]Handler, len(handlers))
	for kind, handler := range handlers {
		k := strings.TrimSpace(kind)
		if k == "" {
			return nil, errors.New("任务处理器类型不能为空")
		}
		if handler == nil {
			return nil, fmt.Errorf("任务处理器 %s 不能为空", k)
		}
		registered[k] = handler
	}
	return &Runner{queue: q, handlers: registered, opts: opts.withDefaults()}, nil
}

// Run 阻塞运行直到 ctx 结束；Concurrency 个 worker 并发消费队列。
// 取消时在途任务会收到取消的 ctx，其状态按失败重排队处理（保留已完成进度与尝试计数）。
func (r *Runner) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	for i := 0; i < r.opts.Concurrency; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			workerID := fmt.Sprintf("%s-%d", r.opts.WorkerID, index)
			r.worker(ctx, workerID)
		}(i)
	}
	wg.Wait()
	return nil
}

func (r *Runner) worker(ctx context.Context, workerID string) {
	for {
		if ctx.Err() != nil {
			return
		}
		job, err := r.queue.Claim(ctx, workerID)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			r.reportError(errtext.Wrap("领取任务失败", err))
			if !sleepContext(ctx, r.opts.PollInterval) {
				return
			}
			continue
		}
		if job == nil {
			if !sleepContext(ctx, r.opts.PollInterval) {
				return
			}
			continue
		}
		r.execute(ctx, workerID, *job)
	}
}

func (r *Runner) execute(runCtx context.Context, workerID string, job Job) {
	handler, ok := r.handlers[job.Kind]
	if !ok {
		r.failWith(job, workerID, fmt.Sprintf("未知任务类型：%s", job.Kind))
		return
	}
	jobCtx, cancelJob := context.WithCancel(runCtx)
	defer cancelJob()

	stopHeartbeat := make(chan struct{})
	var heartbeatWG sync.WaitGroup
	heartbeatWG.Add(1)
	go func() {
		defer heartbeatWG.Done()
		interval := r.queue.Lease() / 3
		if interval < 50*time.Millisecond {
			interval = 50 * time.Millisecond
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-stopHeartbeat:
				return
			case <-jobCtx.Done():
				return
			case <-ticker.C:
				hbCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err := r.queue.Heartbeat(hbCtx, job.ID, workerID, 0)
				cancel()
				if errors.Is(err, ErrLeaseLost) {
					// 租约丢给别的 worker（或任务被取消）：尽快让处理器停下来。
					cancelJob()
					return
				}
			}
		}
	}()

	report := func(progress int, message string) {
		pCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = r.queue.SetProgress(pCtx, job.ID, workerID, progress, message)
	}
	var handlerErr error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				handlerErr = fmt.Errorf("处理器崩溃：%v", recovered)
			}
		}()
		handlerErr = handler(jobCtx, job, report)
	}()
	close(stopHeartbeat)
	heartbeatWG.Wait()
	cancelJob()

	opCtx, cancelOp := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelOp()
	if handlerErr == nil {
		if err := r.queue.Complete(opCtx, job.ID, workerID); err != nil && !errors.Is(err, ErrLeaseLost) {
			r.reportError(errtext.Wrap("标记任务完成失败", err))
		}
		return
	}
	message := handlerErr.Error()
	if runCtx.Err() != nil && errors.Is(handlerErr, context.Canceled) {
		message = "服务停止，任务重新排队"
	}
	if _, err := r.queue.Fail(opCtx, job.ID, workerID, message); err != nil && !errors.Is(err, ErrLeaseLost) {
		r.reportError(errtext.Wrap("记录任务失败状态失败", err))
	}
}

func (r *Runner) failWith(job Job, workerID, message string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := r.queue.Fail(ctx, job.ID, workerID, message); err != nil && !errors.Is(err, ErrLeaseLost) {
		r.reportError(errtext.Wrap("记录任务失败状态失败", err))
	}
}

func (r *Runner) reportError(err error) {
	if r.opts.OnError != nil {
		r.opts.OnError(err)
	}
}

func sleepContext(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
