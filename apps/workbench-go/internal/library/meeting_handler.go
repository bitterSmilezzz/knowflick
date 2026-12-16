package library

import (
	"context"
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
		return meeting.TranscribeHandler(l.db, transcribe, now)(ctx, job, report)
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
