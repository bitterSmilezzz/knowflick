package transcripts

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func openTranscriptTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "transcripts.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("pragma foreign_keys: %v", err)
	}
	notesSchema := `CREATE TABLE IF NOT EXISTS notes (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL DEFAULT '',
		is_deleted INTEGER NOT NULL DEFAULT 0
	);`
	if _, err := db.Exec(notesSchema + SchemaSQL); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestSaveValidation(t *testing.T) {
	ctx := context.Background()
	db := openTranscriptTestDB(t)
	if _, err := db.Exec(`INSERT INTO notes (id, title, is_deleted) VALUES ('active', '会议', 0), ('trash', '已删', 1)`); err != nil {
		t.Fatalf("seed notes: %v", err)
	}

	if _, err := Save(ctx, nil, SaveInput{NoteID: "active"}, 100); err == nil {
		t.Fatal("expected nil db error")
	}
	if _, err := SaveTx(ctx, nil, SaveInput{NoteID: "active"}, 100); err == nil {
		t.Fatal("expected nil tx error")
	}
	cases := []struct {
		name string
		in   SaveInput
	}{
		{"blank note id", SaveInput{NoteID: "  "}},
		{"missing note", SaveInput{NoteID: "nope"}},
		{"trashed note", SaveInput{NoteID: "trash"}},
		{"negative audio ms", SaveInput{NoteID: "active", AudioMs: -1}},
		{"negative segment start", SaveInput{NoteID: "active", Segments: []SegmentInput{{StartMs: -10, EndMs: 100, Text: "hi"}}}},
		{"end before start", SaveInput{NoteID: "active", Segments: []SegmentInput{{StartMs: 200, EndMs: 200, Text: "hi"}}}},
		{"blank segment text", SaveInput{NoteID: "active", Segments: []SegmentInput{{StartMs: 0, EndMs: 100, Text: "   "}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Save(ctx, db, tc.in, 100); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestVersioningOrderingAndCascade(t *testing.T) {
	ctx := context.Background()
	db := openTranscriptTestDB(t)
	if _, err := db.Exec(`INSERT INTO notes (id, title) VALUES ('n1', '周会')`); err != nil {
		t.Fatalf("seed note: %v", err)
	}

	// Empty lookup returns nil / empty slice.
	latest, err := LatestRun(ctx, db, "n1", "a.m4a")
	if err != nil || latest != nil {
		t.Fatalf("expected nil run, got %+v err=%v", latest, err)
	}
	segs, err := Segments(ctx, db, "n1", "a.m4a", 0)
	if err != nil || len(segs) != 0 {
		t.Fatalf("expected empty segments, got %+v err=%v", segs, err)
	}

	// Save rev 1 with unsorted segments; lang falls back to run lang.
	r1, err := Save(ctx, db, SaveInput{
		NoteID: "n1", SourceRef: "a.m4a", Model: "base", Lang: "zh", AudioMs: 10000,
		Segments: []SegmentInput{
			{StartMs: 5000, EndMs: 9000, Text: " 第二段 ", Speaker: " B "},
			{StartMs: 0, EndMs: 4000, Text: "第一段", Lang: "en"},
		},
	}, 1000)
	if err != nil || r1.Rev != 1 || r1.SegmentCount != 2 {
		t.Fatalf("save r1: %+v err=%v", r1, err)
	}

	// Save rev 2 via SaveTx; rev 1 must stay untouched.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	r2, err := SaveTx(ctx, tx, SaveInput{
		NoteID: "n1", SourceRef: "a.m4a", Model: "small", Lang: "zh", AudioMs: 10000,
		Segments: []SegmentInput{{StartMs: 0, EndMs: 10000, Text: "重转写"}},
	}, 2000)
	if err != nil {
		_ = tx.Rollback()
		t.Fatalf("save tx r2: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit tx: %v", err)
	}
	if r2.Rev != 2 {
		t.Fatalf("expected rev 2, got %d", r2.Rev)
	}

	// Separate source_ref gets independent rev 1.
	rOther, err := Save(ctx, db, SaveInput{
		NoteID: "n1", SourceRef: "b.m4a", Model: "small", Lang: "zh", AudioMs: 3000,
		Segments: []SegmentInput{{StartMs: 0, EndMs: 3000, Text: "补充录音"}},
	}, 3000)
	if err != nil || rOther.Rev != 1 {
		t.Fatalf("save b.m4a: %+v err=%v", rOther, err)
	}

	runs, err := ListRuns(ctx, db, "n1", "a.m4a")
	if err != nil || len(runs) != 2 || runs[0].Rev != 2 || runs[1].Rev != 1 {
		t.Fatalf("unexpected runs: %+v err=%v", runs, err)
	}
	latestForNote, err := LatestRunForNote(ctx, db, "n1")
	if err != nil || latestForNote == nil || latestForNote.SourceRef != "b.m4a" {
		t.Fatalf("unexpected latest for note: %+v err=%v", latestForNote, err)
	}

	// Explicit rev 1 still sorted by start_ms and preserves lang fallback.
	v1Segs, err := Segments(ctx, db, "n1", "a.m4a", 1)
	if err != nil || len(v1Segs) != 2 {
		t.Fatalf("v1 segments: %+v err=%v", v1Segs, err)
	}
	if v1Segs[0].Text != "第一段" || v1Segs[0].Lang != "en" || v1Segs[1].Text != "第二段" || v1Segs[1].Lang != "zh" || v1Segs[1].Speaker != "B" {
		t.Fatalf("unexpected v1 segments: %+v", v1Segs)
	}

	// Default rev<=0 fetches rev 2.
	latestSegs, err := Segments(ctx, db, "n1", "a.m4a", 0)
	if err != nil || len(latestSegs) != 1 || latestSegs[0].Text != "重转写" {
		t.Fatalf("unexpected latest segments: %+v err=%v", latestSegs, err)
	}

	// Deleting note cascades runs and segments.
	if _, err := db.Exec(`DELETE FROM notes WHERE id = 'n1'`); err != nil {
		t.Fatalf("delete note: %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM transcript_runs`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expected 0 runs after cascade, got %d err=%v", count, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM transcript_segments`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("expected 0 segments after cascade, got %d err=%v", count, err)
	}
}
