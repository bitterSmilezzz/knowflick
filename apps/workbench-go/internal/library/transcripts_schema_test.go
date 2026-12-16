package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/transcripts"
)

func TestLibrarySchemaIncludesTranscripts(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES ('n1','会议','',1,1000,1000)"); err != nil {
		t.Fatalf("插入笔记失败：%v", err)
	}
	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at,is_deleted) VALUES ('n2','回收站','',1,1000,1000,1)"); err != nil {
		t.Fatalf("插入回收站笔记失败：%v", err)
	}

	src := "media/audio/meeting.webm"
	run1, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", SourceRef: src, Model: "whisper-small", Lang: "zh", AudioMs: 60000,
		Segments: []transcripts.SegmentInput{
			{StartMs: 3000, EndMs: 5200, Text: " 第二句 "},
			{StartMs: 0, EndMs: 2800, Text: "第一句", Speaker: "说话人A"},
		},
	}, 2000)
	if err != nil {
		t.Fatalf("保存转写失败：%v", err)
	}
	if run1.Rev != 1 || run1.SegmentCount != 2 || run1.Model != "whisper-small" || run1.Lang != "zh" {
		t.Fatalf("运行记录不符：%+v", run1)
	}
	latest, err := transcripts.LatestRun(ctx, lib.db, "n1", src)
	if err != nil || latest == nil || latest.Rev != 1 || latest.AudioMs != 60000 {
		t.Fatalf("最新运行不符：%+v %v", latest, err)
	}
	segs, err := transcripts.Segments(ctx, lib.db, "n1", src, 0)
	if err != nil || len(segs) != 2 {
		t.Fatalf("分段数量不符：%+v %v", segs, err)
	}
	if segs[0].StartMs != 0 || segs[0].Text != "第一句" || segs[0].Speaker != "说话人A" || segs[0].Lang != "zh" || segs[0].Model != "whisper-small" {
		t.Fatalf("第一段不符：%+v", segs[0])
	}
	if segs[1].StartMs != 3000 || segs[1].Text != "第二句" {
		t.Fatalf("第二段不符：%+v", segs[1])
	}

	// 重转写产生新版本；旧版本仍可读取；默认取最新。
	run2, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", SourceRef: src, Model: "whisper-large", Lang: "zh", AudioMs: 60000,
		Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 60000, Text: "新版本全文"}},
	}, 3000)
	if err != nil || run2.Rev != 2 || run2.SegmentCount != 1 {
		t.Fatalf("重转写不符：%+v %v", run2, err)
	}
	oldSegs, err := transcripts.Segments(ctx, lib.db, "n1", src, 1)
	if err != nil || len(oldSegs) != 2 || oldSegs[0].Text != "第一句" {
		t.Fatalf("旧版本应保持可读：%+v %v", oldSegs, err)
	}
	newSegs, err := transcripts.Segments(ctx, lib.db, "n1", src, 0)
	if err != nil || len(newSegs) != 1 || newSegs[0].Text != "新版本全文" || newSegs[0].Model != "whisper-large" {
		t.Fatalf("最新转写不符：%+v %v", newSegs, err)
	}
	runs, err := transcripts.ListRuns(ctx, lib.db, "n1", src)
	if err != nil || len(runs) != 2 || runs[0].Rev != 2 || runs[1].Rev != 1 {
		t.Fatalf("运行列表不符：%+v %v", runs, err)
	}

	// 不同来源附件独立计数版本。
	otherRun, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", SourceRef: "media/audio/second.webm", Lang: "en", AudioMs: 5000,
		Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 4000, Text: "hello"}},
	}, 4000)
	if err != nil || otherRun.Rev != 1 {
		t.Fatalf("不同来源版本应独立：%+v %v", otherRun, err)
	}

	// 校验：缺笔记、回收站笔记、非法分段、空文本、负时长都应拒绝。
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{NoteID: "missing"}, 5000); err == nil {
		t.Fatal("缺少笔记应被拒绝")
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{NoteID: "n2"}, 5000); err == nil {
		t.Fatal("回收站笔记不应允许保存转写")
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", Segments: []transcripts.SegmentInput{{StartMs: 500, EndMs: 500, Text: "x"}},
	}, 5000); err == nil {
		t.Fatal("结束时间不大于开始时间应被拒绝")
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "n1", Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 10, Text: "  "}},
	}, 5000); err == nil {
		t.Fatal("空文本分段应被拒绝")
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{NoteID: "n1", AudioMs: -1}, 5000); err == nil {
		t.Fatal("负时长应被拒绝")
	}
	if empty, err := transcripts.Segments(ctx, lib.db, "n1", "media/audio/none.webm", 0); err != nil || len(empty) != 0 {
		t.Fatalf("没有转写时应返回空切片：%+v %v", empty, err)
	}

	// SaveTx 事务回滚不留数据。
	tx, err := lib.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	if _, err := transcripts.SaveTx(ctx, tx, transcripts.SaveInput{
		NoteID: "n1", SourceRef: src, Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 10, Text: "回滚"}},
	}, 6000); err != nil {
		t.Fatalf("save tx: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if latest, _ := transcripts.LatestRun(ctx, lib.db, "n1", src); latest == nil || latest.Rev != 2 {
		t.Fatalf("回滚后不应产生新版本：%+v", latest)
	}

	// 删除笔记时级联清理转写。
	if _, err := lib.db.ExecContext(ctx, "DELETE FROM notes WHERE id='n1'"); err != nil {
		t.Fatalf("删除笔记失败：%v", err)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT (SELECT COUNT(*) FROM transcript_segments) + (SELECT COUNT(*) FROM transcript_runs)").Scan(&count); err != nil || count != 0 {
		t.Fatalf("删除笔记后转写应级联删除：count=%d err=%v", count, err)
	}
}
