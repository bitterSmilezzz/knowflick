package meeting

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
)

const JobKindMinutes = "meeting.minutes"

type MinutesJobPayload struct {
	NoteID        string             `json:"noteId"`
	NoteTitle     string             `json:"noteTitle"`
	TemplateID    string             `json:"templateId"`
	Model         string             `json:"model"`
	SourceRef     string             `json:"sourceRef"`
	TranscriptRev int64              `json:"transcriptRev"`
	Attachments   []AttachmentDigest `json:"attachments,omitempty"`
}

func MinutesPayload(p MinutesJobPayload) string {
	encoded, _ := json.Marshal(p)
	return string(encoded)
}

// MinutesHandler 返回 meeting.minutes 任务处理器：读取指定（或最新）转写分段 → 生成纪要 → 保存带溯源的产物。
func MinutesHandler(db *sql.DB, complete CompleteFunc, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		var payload MinutesJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil || strings.TrimSpace(payload.NoteID) == "" {
			return errors.New("meeting.minutes 需要 noteId")
		}
		noteID := strings.TrimSpace(payload.NoteID)
		sourceRef := strings.TrimSpace(payload.SourceRef)
		report(0, "读取会议转写与附件")
		rev := payload.TranscriptRev
		var segments []transcripts.Segment
		if rev <= 0 {
			var latest *transcripts.Run
			if sourceRef == "" {
				found, err := transcripts.LatestRunForNote(ctx, db, noteID)
				if err != nil {
					return err
				}
				latest = found
			} else {
				found, err := transcripts.LatestRun(ctx, db, noteID, sourceRef)
				if err != nil {
					return err
				}
				latest = found
			}
			if latest != nil {
				rev = latest.Rev
				if sourceRef == "" {
					sourceRef = latest.SourceRef
				}
			}
		}
		if rev > 0 {
			found, err := transcripts.Segments(ctx, db, noteID, sourceRef, rev)
			if err != nil {
				return err
			}
			segments = found
		}
		attachments := payload.Attachments
		if len(attachments) == 0 {
			collected, err := collectAttachments(ctx, db, noteID)
			if err != nil {
				return err
			}
			attachments = collected
		}
		if len(segments) == 0 && len(attachments) == 0 {
			return errors.New("会议笔记还没有转写或附件内容")
		}
		report(30, fmt.Sprintf("生成纪要（转写版本 %d，%d 段，%d 个附件）", rev, len(segments), len(attachments)))
		artifact, err := Generate(ctx, db, GenerateInput{
			MinutesInput: MinutesInput{
				NoteID: noteID, NoteTitle: payload.NoteTitle, TemplateID: payload.TemplateID,
				Model: payload.Model, TranscriptRev: rev, Segments: segments, Attachments: attachments,
			},
			Complete: complete,
			Now:      now().UnixMilli(),
		})
		if err != nil {
			return err
		}
		report(100, "纪要已生成："+artifact.Title)
		return nil
	}
}
