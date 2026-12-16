package library

import (
	"context"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func (l *Library) TutorHandler(complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return learning.TutorHandler(l.db, complete, now)(ctx, job, report)
	}
}

// EnqueueTutorAnswer 入队一次 AI 导师回答生成任务。
func (l *Library) EnqueueTutorAnswer(ctx context.Context, input learning.TutorInput, model string) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	if strings.TrimSpace(input.Question) == "" {
		return "", errors.New("导师问题不能为空")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     learning.JobKindTutor,
		Priority: taskqueue.PriorityUser,
		Payload:  learning.TutorPayload(input, strings.TrimSpace(model)),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
