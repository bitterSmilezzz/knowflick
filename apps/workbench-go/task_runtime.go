package main

import (
	"context"
	"sync"
	"time"

	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/mediapipe"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
)

type libraryTaskOptions struct {
	Fetch            library.CaptureFetcher
	Logf             func(string, ...any)
	PollInterval     time.Duration
	Concurrency      int
	Complete         meeting.CompleteFunc
	Transcribe       meeting.TranscribeFunc
	FeedPollInterval time.Duration
}

type libraryTaskRuntime struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// start 为当前可写资料库启动后台任务 Runner（当前注册 capture.fetch）。
// 同一时刻只保留一个运行中的 Runner；调用方负责在关闭旧资料库前先 stop。
func (r *libraryTaskRuntime) start(lib *library.Library, opts libraryTaskOptions) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
	queue, err := lib.NewQueue(context.Background())
	if err != nil {
		return err
	}
	handlers := map[string]taskqueue.Handler{
		"capture.fetch":                     lib.CaptureFetchHandler(opts.Fetch, time.Now),
		feeds.JobKindFeedPoll:               lib.FeedPollHandler(nil, time.Now),
		feeds.JobKindDigest:                 lib.FeedDigestHandler(opts.Complete, time.Now),
		library.JobKindMediaTranscode:       lib.MediaTranscodeHandler(mediapipe.OSExecRunner(), time.Now),
		meeting.JobKindTranscribe:           lib.MeetingTranscribeHandler(opts.Transcribe, time.Now),
		meeting.JobKindMinutes:              lib.MeetingMinutesHandler(opts.Complete, time.Now),
		meeting.JobKindSelectionAssist:      lib.SelectionAssistHandler(opts.Complete, time.Now),
		learning.JobKindTutor:               lib.TutorHandler(opts.Complete, time.Now),
		learning.JobKindAuthorityCandidates: lib.AuthorityCandidatesHandler(opts.Complete, time.Now),
	}
	runner, err := taskqueue.NewRunner(queue, handlers, taskqueue.RunnerOptions{
		WorkerID:     "workbench",
		Concurrency:  opts.Concurrency,
		PollInterval: opts.PollInterval,
		OnError: func(err error) {
			if opts.Logf != nil {
				opts.Logf("后台任务错误：%v", err)
			}
		},
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = runner.Run(ctx)
	}()
	if opts.FeedPollInterval > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ticker := time.NewTicker(opts.FeedPollInterval)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					nowMs := time.Now().UnixMilli()
					if _, err := lib.EnqueueDueFeedPolls(ctx, nowMs); err != nil && ctx.Err() == nil && opts.Logf != nil {
						opts.Logf("调度到期订阅源失败：%v", err)
					}
					if removed, err := lib.PruneFeedItems(ctx, nowMs); err != nil {
						if ctx.Err() == nil && opts.Logf != nil {
							opts.Logf("清理过期信息流条目失败：%v", err)
						}
					} else if removed > 0 && opts.Logf != nil {
						opts.Logf("已清理过期信息流条目 %d 条", removed)
					}
				}
			}
		}()
	}
	go func() {
		wg.Wait()
		close(done)
	}()
	r.cancel = cancel
	r.done = done
	return nil
}

func (r *libraryTaskRuntime) stop() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stopLocked()
}

func (r *libraryTaskRuntime) stopLocked() {
	if r.cancel == nil {
		return
	}
	r.cancel()
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
	}
	r.cancel = nil
	r.done = nil
}
