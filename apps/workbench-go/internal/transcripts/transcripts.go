// Package transcripts 保存音视频转写的派生结果（按 note + 来源附件 + 重转写版本组织）。
// 原件音频与转写分离：重转写产生新版本，不覆盖旧版本；删除笔记时级联删除。
package transcripts

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/google/uuid"
)

type Segment struct {
	ID        string `json:"id"`
	NoteID    string `json:"noteId"`
	SourceRef string `json:"sourceRef"`
	StartMs   int64  `json:"startMs"`
	EndMs     int64  `json:"endMs"`
	Text      string `json:"text"`
	Lang      string `json:"lang"`
	Speaker   string `json:"speaker"`
	Model     string `json:"model"`
	Rev       int64  `json:"rev"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

type SegmentInput struct {
	StartMs int64
	EndMs   int64
	Text    string
	Lang    string
	Speaker string
}

type Run struct {
	NoteID       string `json:"noteId"`
	SourceRef    string `json:"sourceRef"`
	Rev          int64  `json:"rev"`
	Model        string `json:"model"`
	Lang         string `json:"lang"`
	SegmentCount int    `json:"segmentCount"`
	AudioMs      int64  `json:"audioMs"`
	CreatedAt    int64  `json:"createdAt"`
}

type SaveInput struct {
	NoteID    string
	SourceRef string
	Model     string
	Lang      string
	AudioMs   int64
	Segments  []SegmentInput
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS transcript_runs (
    note_id       TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    source_ref    TEXT NOT NULL DEFAULT '',
    rev           INTEGER NOT NULL,
    model         TEXT NOT NULL DEFAULT '',
    lang          TEXT NOT NULL DEFAULT '',
    segment_count INTEGER NOT NULL DEFAULT 0,
    audio_ms      INTEGER NOT NULL DEFAULT 0,
    created_at    INTEGER NOT NULL,
    PRIMARY KEY (note_id, source_ref, rev)
);
CREATE TABLE IF NOT EXISTS transcript_segments (
    id         TEXT PRIMARY KEY,
    note_id    TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    source_ref TEXT NOT NULL DEFAULT '',
    rev        INTEGER NOT NULL,
    start_ms   INTEGER NOT NULL,
    end_ms     INTEGER NOT NULL,
    text       TEXT NOT NULL,
    lang       TEXT NOT NULL DEFAULT '',
    speaker    TEXT NOT NULL DEFAULT '',
    model      TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_transcript_segments_note
    ON transcript_segments(note_id, source_ref, rev, start_ms, id);
`

type sqlTx interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Save 写入一次转写运行：版本号在同一 (note_id, source_ref) 上单调递增，旧版本保持不变。
func Save(ctx context.Context, db *sql.DB, in SaveInput, now int64) (Run, error) {
	if db == nil {
		return Run{}, errors.New("转写存储需要数据库连接")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Run{}, err
	}
	defer func() { _ = tx.Rollback() }()
	run, err := saveTx(ctx, tx, in, now)
	if err != nil {
		return Run{}, err
	}
	if err := tx.Commit(); err != nil {
		return Run{}, err
	}
	return run, nil
}

// SaveTx 允许把转写结果写入与其它业务变更放在同一事务里。
func SaveTx(ctx context.Context, tx *sql.Tx, in SaveInput, now int64) (Run, error) {
	if tx == nil {
		return Run{}, errors.New("转写事务不能为空")
	}
	return saveTx(ctx, tx, in, now)
}

func saveTx(ctx context.Context, ex sqlTx, in SaveInput, now int64) (Run, error) {
	noteID := strings.TrimSpace(in.NoteID)
	if noteID == "" {
		return Run{}, errors.New("转写必须关联一篇笔记")
	}
	var exists int
	if err := ex.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ? AND is_deleted = 0", noteID).Scan(&exists); err != nil {
		return Run{}, err
	}
	if exists == 0 {
		return Run{}, errors.New("笔记不存在或已在回收站，无法保存转写")
	}
	sourceRef := strings.TrimSpace(in.SourceRef)
	model := strings.TrimSpace(in.Model)
	lang := strings.TrimSpace(in.Lang)
	if in.AudioMs < 0 {
		return Run{}, errors.New("音频时长不能为负")
	}
	segments := make([]SegmentInput, 0, len(in.Segments))
	for _, seg := range in.Segments {
		text := strings.TrimSpace(seg.Text)
		if seg.StartMs < 0 || seg.EndMs <= seg.StartMs {
			return Run{}, errors.New("转写分段时间范围无效")
		}
		if text == "" {
			return Run{}, errors.New("转写分段文本不能为空")
		}
		segLang := strings.TrimSpace(seg.Lang)
		if segLang == "" {
			segLang = lang
		}
		segments = append(segments, SegmentInput{
			StartMs: seg.StartMs, EndMs: seg.EndMs, Text: text,
			Lang: segLang, Speaker: strings.TrimSpace(seg.Speaker),
		})
	}
	var lastRev int64
	if err := ex.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(rev), 0) FROM transcript_runs WHERE note_id = ? AND source_ref = ?",
		noteID, sourceRef).Scan(&lastRev); err != nil {
		return Run{}, err
	}
	rev := lastRev + 1
	if _, err := ex.ExecContext(ctx,
		`INSERT INTO transcript_runs (note_id, source_ref, rev, model, lang, segment_count, audio_ms, created_at)
		 VALUES (?,?,?,?,?,?,?,?)`,
		noteID, sourceRef, rev, model, lang, len(segments), in.AudioMs, now); err != nil {
		return Run{}, err
	}
	for _, seg := range segments {
		if _, err := ex.ExecContext(ctx,
			`INSERT INTO transcript_segments (id, note_id, source_ref, rev, start_ms, end_ms, text, lang, speaker, model, created_at, updated_at)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
			uuid.NewString(), noteID, sourceRef, rev, seg.StartMs, seg.EndMs, seg.Text, seg.Lang, seg.Speaker, model, now, now); err != nil {
			return Run{}, err
		}
	}
	return Run{
		NoteID: noteID, SourceRef: sourceRef, Rev: rev, Model: model, Lang: lang,
		SegmentCount: len(segments), AudioMs: in.AudioMs, CreatedAt: now,
	}, nil
}

func scanRun(s interface{ Scan(...any) error }) (Run, error) {
	var run Run
	err := s.Scan(&run.NoteID, &run.SourceRef, &run.Rev, &run.Model, &run.Lang,
		&run.SegmentCount, &run.AudioMs, &run.CreatedAt)
	return run, err
}

// LatestRun 返回指定 (note, sourceRef) 的最新一次转写运行；没有时返回 nil。
func LatestRun(ctx context.Context, db *sql.DB, noteID, sourceRef string) (*Run, error) {
	run, err := scanRun(db.QueryRowContext(ctx,
		`SELECT note_id, source_ref, rev, model, lang, segment_count, audio_ms, created_at
		 FROM transcript_runs WHERE note_id = ? AND source_ref = ? ORDER BY rev DESC LIMIT 1`,
		strings.TrimSpace(noteID), strings.TrimSpace(sourceRef)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// LatestRunForNote 返回某篇笔记最近一次转写运行（跨来源附件）；没有时返回 nil。
func LatestRunForNote(ctx context.Context, db *sql.DB, noteID string) (*Run, error) {
	run, err := scanRun(db.QueryRowContext(ctx,
		`SELECT note_id, source_ref, rev, model, lang, segment_count, audio_ms, created_at
		 FROM transcript_runs WHERE note_id = ? ORDER BY created_at DESC, rev DESC LIMIT 1`,
		strings.TrimSpace(noteID)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &run, nil
}

// ListRuns 按版本倒序列出转写运行。
func ListRuns(ctx context.Context, db *sql.DB, noteID, sourceRef string) ([]Run, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT note_id, source_ref, rev, model, lang, segment_count, audio_ms, created_at
		 FROM transcript_runs WHERE note_id = ? AND source_ref = ? ORDER BY rev DESC`,
		strings.TrimSpace(noteID), strings.TrimSpace(sourceRef))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Run, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

// Segments 返回一次运行的分段（按开始时间排序）。rev<=0 时取最新版本；没有运行时返回空切片。
func Segments(ctx context.Context, db *sql.DB, noteID, sourceRef string, rev int64) ([]Segment, error) {
	noteID = strings.TrimSpace(noteID)
	sourceRef = strings.TrimSpace(sourceRef)
	if rev <= 0 {
		latest, err := LatestRun(ctx, db, noteID, sourceRef)
		if err != nil {
			return nil, err
		}
		if latest == nil {
			return []Segment{}, nil
		}
		rev = latest.Rev
	}
	rows, err := db.QueryContext(ctx,
		`SELECT id, note_id, source_ref, rev, start_ms, end_ms, text, lang, speaker, model, created_at, updated_at
		 FROM transcript_segments
		 WHERE note_id = ? AND source_ref = ? AND rev = ?
		 ORDER BY start_ms ASC, id ASC`,
		noteID, sourceRef, rev)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Segment, 0)
	for rows.Next() {
		var item Segment
		if err := rows.Scan(&item.ID, &item.NoteID, &item.SourceRef, &item.Rev,
			&item.StartMs, &item.EndMs, &item.Text, &item.Lang, &item.Speaker,
			&item.Model, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
