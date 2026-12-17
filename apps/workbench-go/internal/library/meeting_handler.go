package library

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func (l *Library) MeetingTranscribeHandler(transcribe meeting.TranscribeFunc, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		if err := meeting.TranscribeHandler(l.db, transcribe, now)(ctx, job, report); err != nil {
			return err
		}
		var payload meeting.TranscribeJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("meeting.transcribe 载荷无效")
		}
		noteID := strings.TrimSpace(payload.NoteID)
		if noteID == "" {
			return errors.New("meeting.transcribe 需要 noteId")
		}
		_, err := l.TouchSyncState(ctx, SyncKindTranscript, noteID, now().UnixMilli())
		return err
	}
}

func (l *Library) MeetingMinutesHandler(complete meeting.CompleteFunc, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return meeting.MinutesHandler(l.db, complete, now)(ctx, job, report)
	}
}

// EnqueueMeetingTranscribe 入队一次会议转写任务。
func (l *Library) EnqueueMeetingTranscribe(ctx context.Context, noteID, audioPath, sourceRef, model string) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	noteID = strings.TrimSpace(noteID)
	audioPath = strings.TrimSpace(audioPath)
	if noteID == "" {
		return "", errors.New("会议转写需要 noteId")
	}
	if audioPath == "" {
		return "", errors.New("会议转写需要音频路径")
	}
	note, err := l.get(ctx, noteID)
	if err != nil {
		return "", err
	}
	if note == nil || note.Deleted {
		return "", errors.New("笔记不存在或已在回收站")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     meeting.JobKindTranscribe,
		Priority: taskqueue.PriorityForeground,
		Payload: meeting.TranscribePayload(meeting.TranscribeJobPayload{
			NoteID: noteID, AudioPath: audioPath, SourceRef: sourceRef, Model: model,
		}),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// SelectionAssistHandler 包装资料库可写性守卫后的选区 AI 任务处理器。
func (l *Library) SelectionAssistHandler(complete meeting.CompleteFunc, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		return meeting.SelectionAssistHandler(l.db, complete, now)(ctx, job, report)
	}
}

// EnqueueSelectionAssist 入队一次选区 AI 任务。
func (l *Library) EnqueueSelectionAssist(ctx context.Context, input meeting.SelectionInput) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	if strings.TrimSpace(input.Selection) == "" {
		return "", errors.New("选区 AI 需要选中的文本")
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     meeting.JobKindSelectionAssist,
		Priority: taskqueue.PriorityUser,
		Payload:  meeting.SelectionPayload(input),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}

// EnqueueMeetingMinutes 入队一次会议纪要生成任务。
func (l *Library) EnqueueMeetingMinutes(ctx context.Context, noteID, noteTitle, templateID, model, sourceRef string, transcriptRev int64) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	noteID = strings.TrimSpace(noteID)
	if noteID == "" {
		return "", errors.New("会议纪要需要 noteId")
	}
	if strings.TrimSpace(templateID) == "" {
		return "", errors.New("会议纪要需要模板")
	}
	note, err := l.get(ctx, noteID)
	if err != nil {
		return "", err
	}
	if note == nil || note.Deleted {
		return "", errors.New("笔记不存在或已在回收站")
	}
	if strings.TrimSpace(noteTitle) == "" {
		noteTitle = note.Title
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     meeting.JobKindMinutes,
		Priority: taskqueue.PriorityForeground,
		Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
			NoteID: noteID, NoteTitle: noteTitle, TemplateID: templateID,
			Model: model, SourceRef: sourceRef, TranscriptRev: transcriptRev,
		}),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
