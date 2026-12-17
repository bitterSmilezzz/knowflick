package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/transcripts"
)

// TestSyncV2SyncsLatestTranscriptPerSourceRef 验证转写分段同步策略：
// 每个 (note, sourceRef) 只同步最新 rev 的 run 与分段；新版本再次同步后远端能取到最新分段。
func TestSyncV2SyncsLatestTranscriptPerSourceRef(t *testing.T) {
	ctx := context.Background()
	source, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建源库失败：%v", err)
	}
	defer func() { _ = source.Close() }()
	if _, err := source.Upsert(ctx, Note{ID: "meeting-note", Title: "周会", Body: "会议记录"}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	run1, err := transcripts.Save(ctx, source.db, transcripts.SaveInput{
		NoteID: "meeting-note", SourceRef: "media/audio/weekly.m4a", Model: "whisper", Lang: "zh", AudioMs: 300000,
		Segments: []transcripts.SegmentInput{
			{StartMs: 0, EndMs: 1500, Text: "第一段转写"},
			{StartMs: 1500, EndMs: 3200, Text: "第二段转写"},
		},
	}, 1100)
	if err != nil {
		t.Fatalf("保存第一版转写失败：%v", err)
	}
	if run1.Rev != 1 {
		t.Fatalf("第一版 rev=%d，期望 1", run1.Rev)
	}
	if _, err := source.TouchSyncState(ctx, SyncKindTranscript, "meeting-note", 1200); err != nil {
		t.Fatalf("标记转写同步状态失败：%v", err)
	}

	adapter := newMemAdapter()
	if pushed, err := source.PushV2(ctx, adapter, 0, 2000); err != nil || pushed.Uploaded < 2 {
		t.Fatalf("推送应包含笔记与转写分片：%+v err=%v", pushed, err)
	}
	target, _ := emptyTargetLibrary(t)
	if pulled, err := target.PullV2(ctx, adapter, 3000); err != nil || pulled.Applied < 2 {
		t.Fatalf("拉取失败：%+v err=%v", pulled, err)
	}
	var model, lang, sourceRef string
	var segCount, audioMs int64
	if err := target.db.QueryRowContext(ctx,
		"SELECT source_ref, model, lang, segment_count, audio_ms FROM transcript_runs WHERE note_id = ? AND rev = 1", "meeting-note").
		Scan(&sourceRef, &model, &lang, &segCount, &audioMs); err != nil {
		t.Fatalf("目标库缺少转写运行：%v", err)
	}
	if sourceRef != "media/audio/weekly.m4a" || model != "whisper" || lang != "zh" || segCount != 2 || audioMs != 300000 {
		t.Fatalf("目标库转写运行不符：%q %q %q %d %d", sourceRef, model, lang, segCount, audioMs)
	}
	rows, err := target.db.QueryContext(ctx,
		"SELECT start_ms, end_ms, text FROM transcript_segments WHERE note_id = ? AND rev = 1 ORDER BY start_ms", "meeting-note")
	if err != nil {
		t.Fatalf("查询分段失败：%v", err)
	}
	got := make([]string, 0, 2)
	for rows.Next() {
		var start, end int64
		var text string
		if err := rows.Scan(&start, &end, &text); err != nil {
			t.Fatalf("扫描分段失败：%v", err)
		}
		got = append(got, text)
		_ = start
		_ = end
	}
	rows.Close()
	if len(got) != 2 || got[0] != "第一段转写" || got[1] != "第二段转写" {
		t.Fatalf("目标库分段不符：%v", got)
	}

	// 第二版转写：同一 (note, sourceRef) 的 rev 递增；再次同步后目标库应能取到最新版本。
	run2, err := transcripts.Save(ctx, source.db, transcripts.SaveInput{
		NoteID: "meeting-note", SourceRef: "media/audio/weekly.m4a", Model: "whisper-v2", Lang: "zh", AudioMs: 300000,
		Segments: []transcripts.SegmentInput{
			{StartMs: 0, EndMs: 1600, Text: "修订后的第一段"},
		},
	}, 4100)
	if err != nil || run2.Rev != 2 {
		t.Fatalf("保存第二版转写失败：%+v err=%v", run2, err)
	}
	if _, err := source.TouchSyncState(ctx, SyncKindTranscript, "meeting-note", 4200); err != nil {
		t.Fatalf("标记第二版同步状态失败：%v", err)
	}
	if _, err := source.PushV2(ctx, adapter, 0, 4300); err != nil {
		t.Fatalf("推送第二版转写失败：%v", err)
	}
	if _, err := target.PullV2(ctx, adapter, 4400); err != nil {
		t.Fatalf("拉取第二版转写失败：%v", err)
	}
	latest, err := transcripts.LatestRun(ctx, target.db, "meeting-note", "media/audio/weekly.m4a")
	if err != nil || latest.Rev != 2 || latest.Model != "whisper-v2" || latest.SegmentCount != 1 {
		t.Fatalf("目标库最新转写运行不符：%+v err=%v", latest, err)
	}
	latestSegs, err := transcripts.Segments(ctx, target.db, "meeting-note", "media/audio/weekly.m4a", 2)
	if err != nil || len(latestSegs) != 1 || latestSegs[0].Text != "修订后的第一段" {
		t.Fatalf("目标库最新分段不符：%+v err=%v", latestSegs, err)
	}
}

// 回填：清掉 sync_state 后，既有转写笔记也要登记进同步状态，避免首次同步漏掉。
func TestBackfillSyncStateIncludesTranscripts(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "会议", Body: "正文"}, 0, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", SourceRef: "week.wav", AudioMs: 1000,
		Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 1000, Text: "内容"}},
	}, 200); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM sync_state"); err != nil {
		t.Fatal(err)
	}
	backfilled, err := lib.BackfillSyncState(ctx, 300)
	if err != nil || backfilled < 2 {
		t.Fatalf("回填失败：%d %v", backfilled, err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_state WHERE entity_kind = ? AND entity_id = ?", SyncKindTranscript, "n1").Scan(&count); err != nil || count != 1 {
		t.Fatalf("转写未登记同步状态：%d err=%v", count, err)
	}
}
