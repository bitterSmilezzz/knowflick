package library

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/taskqueue"
)

type CaptureFragmentInput struct {
	NoteID      string         `json:"noteId"`
	NoteTitle   string         `json:"noteTitle"`
	NoteBody    string         `json:"noteBody"`
	Kind        fragments.Kind `json:"kind"`
	SourceURL   string         `json:"sourceUrl"`
	Site        string         `json:"site"`
	Author      string         `json:"author"`
	Intent      string         `json:"intent"`
	CapturedAt  int64          `json:"capturedAt"`
	SnapshotRef string         `json:"snapshotRef"`
}

type CaptureFragmentResult struct {
	NoteID    string             `json:"noteId"`
	Created   bool               `json:"created"`
	JobID     string             `json:"jobId,omitempty"`
	Revision  int64              `json:"revision"`
	Fragment  fragments.Fragment `json:"fragment"`
	DedupeHit bool               `json:"dedupeHit,omitempty"`
}

type captureFetchPayload struct {
	NoteID        string `json:"noteId"`
	URL           string `json:"url"`
	NormalizedURL string `json:"normalizedUrl,omitempty"`
	Kind          string `json:"kind"`
}

// NewQueue 为当前可写资料库创建一个任务队列句柄（与资料库共用同一个 SQLite 库）。
func (l *Library) NewQueue(ctx context.Context) (*taskqueue.Queue, error) {
	if !l.writable {
		return nil, ErrReadOnly
	}
	return taskqueue.New(ctx, l.db, taskqueue.Options{})
}

// CaptureFragment 在一个事务里完成「新建笔记（含修订/分块/FTS/同步状态）+ 写入碎片元数据 + 入队抓取任务」。
// 来源 URL 已存在（规范化后相同且笔记未删除）时不新建：把新的保存意图/元信息合并进已有碎片。
func (l *Library) CaptureFragment(ctx context.Context, queue *taskqueue.Queue, in CaptureFragmentInput, now int64) (CaptureFragmentResult, error) {
	if !l.writable {
		return CaptureFragmentResult{}, ErrReadOnly
	}
	if queue == nil {
		return CaptureFragmentResult{}, errors.New("捕获需要任务队列")
	}
	rawURL := strings.TrimSpace(in.SourceURL)
	kind := in.Kind
	if kind == "" {
		if rawURL != "" {
			kind = fragments.KindLink
		} else {
			kind = fragments.KindIdea
		}
	}
	if kind == fragments.KindLink && rawURL == "" {
		return CaptureFragmentResult{}, errors.New("链接碎片需要有来源地址")
	}
	if rawURL != "" {
		if _, err := fragments.NormalizeSourceURL(rawURL); err != nil {
			return CaptureFragmentResult{}, err
		}
	}
	noteID := strings.TrimSpace(in.NoteID)
	if noteID == "" {
		noteID = uuid.NewString()
	}
	capturedAt := in.CapturedAt
	if capturedAt <= 0 {
		capturedAt = now
	}

	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	if rawURL != "" {
		existing, err := fragments.FindBySourceURLTx(ctx, tx, rawURL, 1)
		if err != nil {
			return CaptureFragmentResult{}, err
		}
		if len(existing) > 0 {
			cur := existing[0]
			patch := fragments.MetaPatch{}
			mergedIntent := mergeCaptureIntent(cur.Intent, in.Intent)
			if mergedIntent != cur.Intent {
				patch.Intent = &mergedIntent
			}
			if cur.Site == "" && strings.TrimSpace(in.Site) != "" {
				site := strings.TrimSpace(in.Site)
				patch.Site = &site
			}
			if cur.Author == "" && strings.TrimSpace(in.Author) != "" {
				author := strings.TrimSpace(in.Author)
				patch.Author = &author
			}
			if cur.SnapshotRef == "" && strings.TrimSpace(in.SnapshotRef) != "" {
				snapshot := strings.TrimSpace(in.SnapshotRef)
				patch.SnapshotRef = &snapshot
			}
			if capturedAt > cur.CapturedAt {
				patch.CapturedAt = &capturedAt
			}
			updated, err := fragments.UpdateMetaTx(ctx, tx, cur.NoteID, patch, now)
			if err != nil {
				return CaptureFragmentResult{}, err
			}
			if err := tx.Commit(); err != nil {
				return CaptureFragmentResult{}, err
			}
			_, _ = l.TouchSyncState(ctx, SyncKindNoteFragment, cur.NoteID, now)
			return CaptureFragmentResult{
				NoteID:    cur.NoteID,
				Created:   false,
				Fragment:  updated,
				DedupeHit: true,
			}, nil
		}
	}

	if existing, err := getNoteTx(ctx, tx, noteID); err != nil {
		return CaptureFragmentResult{}, err
	} else if existing != nil {
		return CaptureFragmentResult{}, errors.New("笔记标识已存在，无法重复创建碎片")
	}
	title := strings.TrimSpace(in.NoteTitle)
	if title == "" {
		title = defaultCaptureTitle(rawURL, in.Intent)
	}
	note := Note{ID: noteID, Title: title, Body: in.NoteBody}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO notes (id, title, body_md, notebook, tags_json, is_pinned, is_favorite, archived_at, source_material_id, current_revision, created_at, updated_at, is_deleted, deleted_at, exclude_from_profile) VALUES (?1,?2,?3,?4,?5,?6,?7,?8,?9,1,?10,?10,0,NULL,?11)",
		note.ID, note.Title, note.Body, note.Notebook, tagsOf(note), note.Pinned, note.Favorite, note.ArchivedAt, note.SourceMaterialID, now, note.ExcludeFromProfile); err != nil {
		return CaptureFragmentResult{}, err
	}
	if err := afterContentChange(ctx, tx, note, 1, now); err != nil {
		return CaptureFragmentResult{}, err
	}
	frag, err := fragments.CreateTx(ctx, tx, fragments.CreateInput{
		NoteID:      noteID,
		Kind:        kind,
		SourceURL:   rawURL,
		Site:        in.Site,
		Author:      in.Author,
		CapturedAt:  capturedAt,
		Intent:      in.Intent,
		SnapshotRef: in.SnapshotRef,
	}, now)
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	payload, err := json.Marshal(captureFetchPayload{
		NoteID:        noteID,
		URL:           rawURL,
		NormalizedURL: frag.NormalizedURL,
		Kind:          string(frag.Kind),
	})
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	job, _, err := queue.EnqueueTx(ctx, tx, taskqueue.JobInput{
		Kind:           "capture.fetch",
		Priority:       taskqueue.PriorityForeground,
		Payload:        string(payload),
		IdempotencyKey: "capture.fetch:" + noteID,
	})
	if err != nil {
		return CaptureFragmentResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return CaptureFragmentResult{}, err
	}
	_, _ = l.TouchSyncState(ctx, SyncKindNoteFragment, noteID, now)
	return CaptureFragmentResult{
		NoteID:   noteID,
		Created:  true,
		JobID:    job.ID,
		Revision: 1,
		Fragment: frag,
	}, nil
}

func mergeCaptureIntent(existing, incoming string) string {
	incoming = strings.TrimSpace(incoming)
	if incoming == "" {
		return existing
	}
	existing = strings.TrimSpace(existing)
	if existing == "" {
		return incoming
	}
	if incoming == existing || strings.Contains(existing, incoming) {
		return existing
	}
	if strings.Contains(incoming, existing) {
		return incoming
	}
	return existing + "\n" + incoming
}

func defaultCaptureTitle(rawURL, intent string) string {
	if rawURL != "" {
		if parsed, err := url.Parse(rawURL); err == nil && parsed.Hostname() != "" {
			return strings.ToLower(parsed.Hostname())
		}
	}
	trimmed := strings.TrimSpace(intent)
	if trimmed != "" {
		runes := []rune(trimmed)
		if len(runes) > 24 {
			return string(runes[:24]) + "…"
		}
		return trimmed
	}
	return "未命名碎片"
}
