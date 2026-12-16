package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/fragments"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func newCaptureTestLibrary(t *testing.T) (*Library, *taskqueue.Queue) {
	t.Helper()
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	t.Cleanup(func() { _ = lib.Close() })
	q, err := taskqueue.New(ctx, lib.db, taskqueue.Options{})
	if err != nil {
		t.Fatalf("建队列失败：%v", err)
	}
	return lib, q
}

func captureCountRows(t *testing.T, db *sql.DB, query string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func TestCaptureFragmentCreatesNoteFragmentAndJob(t *testing.T) {
	ctx := context.Background()
	lib, q := newCaptureTestLibrary(t)
	now := time.Now().UnixMilli()

	res, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind:       fragments.KindLink,
		SourceURL:  "https://Example.com/post#section",
		Site:       "Example",
		Author:     "作者",
		Intent:     "收藏来参考 UI 风格",
		CapturedAt: now - 1000,
	}, now)
	if err != nil {
		t.Fatalf("捕获失败：%v", err)
	}
	if !res.Created || res.NoteID == "" || res.JobID == "" || res.Revision != 1 {
		t.Fatalf("捕获结果不符：%+v", res)
	}
	if res.Fragment.NormalizedURL != "https://example.com/post" || res.Fragment.Status != fragments.StatusInbox {
		t.Fatalf("碎片字段不符：%+v", res.Fragment)
	}
	if res.Fragment.CapturedAt != now-1000 || res.Fragment.CreatedAt != now {
		t.Fatalf("时间戳不符：%+v", res.Fragment)
	}

	page, err := lib.List(ctx, 0)
	if err != nil || len(page.Notes) != 1 {
		t.Fatalf("列表应有 1 篇笔记：%+v %v", page, err)
	}
	if page.Notes[0].ID != res.NoteID || page.Notes[0].Title != "example.com" || page.Notes[0].Revision != 1 {
		t.Fatalf("捕获笔记不符：%+v", page.Notes[0])
	}
	hist, err := lib.History(ctx, res.NoteID)
	if err != nil || len(hist) != 1 || hist[0].Revision != 1 {
		t.Fatalf("应生成 revision 1：%+v %v", hist, err)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM fts_notes WHERE note_id = '"+res.NoteID+"'"); n != 1 {
		t.Fatalf("fts_notes 行数=%d, want 1", n)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM sync_state WHERE entity_kind='note' AND entity_id='"+res.NoteID+"'"); n != 1 {
		t.Fatalf("sync_state 行数=%d, want 1", n)
	}

	claimed, err := q.Claim(ctx, "capture-test-worker")
	if err != nil || claimed == nil {
		t.Fatalf("应能领取抓取任务：%+v %v", claimed, err)
	}
	if claimed.ID != res.JobID || claimed.Kind != "capture.fetch" || claimed.Priority != taskqueue.PriorityForeground {
		t.Fatalf("任务字段不符：%+v", claimed)
	}
	var payload struct {
		NoteID        string `json:"noteId"`
		URL           string `json:"url"`
		NormalizedURL string `json:"normalizedUrl"`
	}
	if err := json.Unmarshal([]byte(claimed.Payload), &payload); err != nil {
		t.Fatalf("任务载荷不是合法 JSON：%v", err)
	}
	if payload.NoteID != res.NoteID || payload.URL != "https://Example.com/post#section" || payload.NormalizedURL != "https://example.com/post" {
		t.Fatalf("任务载荷不符：%+v", payload)
	}
}

func TestCaptureFragmentDeduplicatesByNormalizedURL(t *testing.T) {
	ctx := context.Background()
	lib, q := newCaptureTestLibrary(t)
	now := time.Now().UnixMilli()

	first, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://example.com/post#one", Intent: "第一条批注", CapturedAt: now - 500,
	}, now)
	if err != nil {
		t.Fatalf("首次捕获失败：%v", err)
	}
	second, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "HTTPS://EXAMPLE.com/post#two", Intent: "第一条批注\n第二条批注",
		Site: "Example", Author: "作者", CapturedAt: now,
	}, now)
	if err != nil {
		t.Fatalf("重复捕获失败：%v", err)
	}
	if second.Created || !second.DedupeHit || second.NoteID != first.NoteID || second.JobID != "" {
		t.Fatalf("应命中已有碎片并合并：%+v", second)
	}
	if second.Fragment.Intent != "第一条批注\n第二条批注" || second.Fragment.Site != "Example" || second.Fragment.Author != "作者" {
		t.Fatalf("批注/元信息合并不符：%+v", second.Fragment)
	}
	if second.Fragment.CapturedAt != now {
		t.Fatalf("应保留最近捕获时间：%+v", second.Fragment)
	}
	if second.Revision != 0 || second.Fragment.NoteID != first.NoteID {
		t.Fatalf("去重结果不符：%+v", second)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM notes"); n != 1 {
		t.Fatalf("notes 行数=%d, want 1", n)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM note_fragments"); n != 1 {
		t.Fatalf("note_fragments 行数=%d, want 1", n)
	}
	counts, err := q.Counts(ctx)
	if err != nil || counts[taskqueue.StateQueued] != 1 {
		t.Fatalf("去重不应重复入队：%+v %v", counts, err)
	}
	// 再次捕获相同批注不重复拼接。
	third, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "https://example.com/post", Intent: "第二条批注",
	}, now+100)
	if err != nil || third.Created {
		t.Fatalf("第三次捕获应去重：%+v %v", third, err)
	}
	if third.Fragment.Intent != second.Fragment.Intent {
		t.Fatalf("重复批注不应重复拼接：%q", third.Fragment.Intent)
	}
}

func TestCaptureFragmentIdeaWithoutURL(t *testing.T) {
	ctx := context.Background()
	lib, q := newCaptureTestLibrary(t)
	now := time.Now().UnixMilli()

	res, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Intent: "灵光一闪的想法", CapturedAt: now,
	}, now)
	if err != nil {
		t.Fatalf("捕获灵感失败：%v", err)
	}
	if !res.Created || res.Fragment.Kind != fragments.KindIdea || res.Fragment.SourceURL != "" || res.Fragment.NormalizedURL != "" {
		t.Fatalf("灵感碎片不符：%+v", res)
	}
	page, err := lib.List(ctx, 0)
	if err != nil || len(page.Notes) != 1 || page.Notes[0].Title != "灵光一闪的想法" {
		t.Fatalf("灵感笔记标题回退不符：%+v %v", page, err)
	}
	claimed, err := q.Claim(ctx, "w")
	if err != nil || claimed == nil {
		t.Fatalf("灵感捕获也应入队：%+v %v", claimed, err)
	}
}

func TestCaptureFragmentValidationAndAtomicity(t *testing.T) {
	ctx := context.Background()
	lib, q := newCaptureTestLibrary(t)
	now := time.Now().UnixMilli()

	if _, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindLink, SourceURL: "javascript:alert(1)",
	}, now); err == nil {
		t.Fatal("非法 URL 应被拒绝")
	}
	if _, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{Kind: fragments.KindLink}, now); err == nil {
		t.Fatal("链接碎片缺 URL 应被拒绝")
	}
	if _, err := lib.CaptureFragment(ctx, nil, CaptureFragmentInput{Kind: fragments.KindIdea}, now); err == nil {
		t.Fatal("缺队列应被拒绝")
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM notes"); n != 0 {
		t.Fatalf("校验失败后不应留下笔记，got %d", n)
	}

	// 入队失败必须让整个事务回滚（笔记/碎片/修订都不能留下）。
	if _, err := lib.db.ExecContext(ctx, `CREATE TRIGGER fail_jobs BEFORE INSERT ON jobs BEGIN SELECT RAISE(ABORT, 'forced job failure'); END`); err != nil {
		t.Fatalf("安装失败触发器：%v", err)
	}
	if _, err := lib.CaptureFragment(ctx, q, CaptureFragmentInput{
		Kind: fragments.KindIdea, Intent: "入队失败要回滚",
	}, now); err == nil {
		t.Fatal("入队被触发器阻止时应返回错误")
	}
	if _, err := lib.db.ExecContext(ctx, "DROP TRIGGER fail_jobs"); err != nil {
		t.Fatalf("移除失败触发器：%v", err)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM notes"); n != 0 {
		t.Fatalf("入队失败后笔记应回滚，got %d", n)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM note_fragments"); n != 0 {
		t.Fatalf("入队失败后碎片应回滚，got %d", n)
	}
	if n := captureCountRows(t, lib.db, "SELECT COUNT(*) FROM note_revisions"); n != 0 {
		t.Fatalf("入队失败后修订应回滚，got %d", n)
	}

	// 只读库拒绝写入。
	path := filepath.Join(t.TempDir(), "ro.db")
	roWritable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读测试库失败：%v", err)
	}
	_ = roWritable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.CaptureFragment(ctx, q, CaptureFragmentInput{Kind: fragments.KindIdea, Intent: "x"}, now); !errors.Is(err, ErrReadOnly) {
		t.Fatalf("只读库应返回 ErrReadOnly，实际：%v", err)
	}
}
