package library

import (
	"context"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/taskqueue"
)

// AuthorityCandidatesHandler 包装真实资料库可写性守卫后的候选发现任务处理器。
func (l *Library) AuthorityCandidatesHandler(complete func(ctx context.Context, system, user string) (string, error), now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return learning.AuthorityCandidatesHandler(l.db, complete, now)(ctx, job, report)
	}
}

// EnqueueAuthorityCandidates 入队一次「查找权威内容候选」任务。
func (l *Library) EnqueueAuthorityCandidates(ctx context.Context, input learning.CandidateSearchInput, model string) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	if strings.TrimSpace(input.Gap) == "" {
		return "", errors.New("需要指定学习缺口")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     learning.JobKindAuthorityCandidates,
		Priority: taskqueue.PriorityUser,
		Payload:  learning.AuthorityCandidatePayload(input, model),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

func (l *Library) ListAuthorityCandidates(ctx context.Context, filter learning.CandidateFilter) ([]learning.StoredCandidate, error) {
	return learning.ListCandidates(ctx, l.db, filter)
}

func (l *Library) DismissAuthorityCandidate(ctx context.Context, id string, now int64) (learning.StoredCandidate, error) {
	if !l.writable {
		return learning.StoredCandidate{}, ErrReadOnly
	}
	candidate, err := learning.GetCandidate(ctx, l.db, id)
	if err != nil {
		return learning.StoredCandidate{}, err
	}
	if candidate == nil {
		return learning.StoredCandidate{}, errors.New("候选不存在")
	}
	if candidate.Status == learning.CandidateConfirmed {
		return learning.StoredCandidate{}, errors.New("已确认导入的候选不能再忽略")
	}
	return learning.SetCandidateStatus(ctx, l.db, candidate.ID, learning.CandidateDismissed, "", now)
}

// ConfirmAuthorityCandidate 把待确认候选导入为笔记 + 链接碎片（走统一捕获事务管线，
// 相同 URL 自动去重合并），并记录导入的笔记 ID。
func (l *Library) ConfirmAuthorityCandidate(ctx context.Context, id string, now int64) (CaptureFragmentResult, error) {
	if !l.writable {
		return CaptureFragmentResult{}, ErrReadOnly
	}
	candidate, err := learning.GetCandidate(ctx, l.db, id)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	if candidate == nil {
		return CaptureFragmentResult{}, errors.New("候选不存在")
	}
	if candidate.Status == learning.CandidateDismissed {
		return CaptureFragmentResult{}, errors.New("候选已忽略，不能导入")
	}
	if candidate.Status == learning.CandidateConfirmed {
		return CaptureFragmentResult{}, errors.New("候选已确认导入")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	var body strings.Builder
	body.WriteString("来源等级：" + learning.AuthorityLabel(candidate.Authority) + "\n")
	if candidate.Publisher != "" {
		body.WriteString("机构：" + candidate.Publisher + "\n")
	}
	body.WriteString("原始链接：" + candidate.URL + "\n")
	if candidate.License != "" {
		body.WriteString("许可：" + candidate.License + "\n")
	}
	if candidate.Note != "" {
		body.WriteString("备注：" + candidate.Note + "\n")
	}
	body.WriteString("适用缺口：" + candidate.Gap + "\n\n")
	body.WriteString("（由权威内容候选确认导入；使用前请核对来源、日期与许可。）\n")
	result, err := l.CaptureFragment(ctx, queue, CaptureFragmentInput{
		NoteTitle:  candidate.Title,
		NoteBody:   body.String(),
		Kind:       fragments.KindLink,
		SourceURL:  candidate.URL,
		Site:       candidate.Publisher,
		Author:     candidate.Publisher,
		Intent:     "学习资料",
		CapturedAt: now,
	}, now)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	if _, err := learning.SetCandidateStatus(ctx, l.db, candidate.ID, learning.CandidateConfirmed, result.NoteID, now); err != nil {
		return result, err
	}
	return result, nil
}
