package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/questions"
)

func TestSyncV2IncludesLearningQuestionsFragmentsAndFeedSaved(t *testing.T) {
	ctx := context.Background()
	source, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建源库失败：%v", err)
	}
	defer func() { _ = source.Close() }()
	if _, err := source.Upsert(ctx, Note{ID: "plain-note", Title: "普通笔记", Body: "正文"}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	queue, err := source.NewQueue(ctx)
	if err != nil {
		t.Fatalf("创建队列失败：%v", err)
	}
	capture, err := source.CaptureFragment(ctx, queue, CaptureFragmentInput{
		NoteID: "frag-note", NoteTitle: "碎片笔记", NoteBody: "碎片正文", Kind: "link",
		SourceURL: "https://example.com/fragment", Site: "示例站", Author: "作者", Intent: "参考",
	}, 1100)
	if err != nil || !capture.Created {
		t.Fatalf("捕获碎片失败：%+v %v", capture, err)
	}
	goal, err := source.CreateLearningGoal(ctx, learning.GoalInput{
		ExamName: "中级会计", ExamDate: 1900000000000, Subjects: []string{"会计实务"},
	}, 1200)
	if err != nil {
		t.Fatalf("创建学习目标失败：%v", err)
	}
	question, err := source.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeJudge, Stem: "流动资产包括现金", Answer: questions.Answer{Bool: boolPtr(true)},
		Difficulty: 1, SourceKind: questions.SourceUser, Verified: true,
	}, 1300)
	if err != nil {
		t.Fatalf("保存题目失败：%v", err)
	}
	feedSource, err := source.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 观察", TargetURL: "https://example.com/feed.xml",
	}, 1400)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	feedItem, _, err := feeds.UpsertItem(ctx, source.db, feeds.ItemInput{
		SourceID: feedSource.ID, GUID: "guid-1", URL: "https://example.com/news/1", Title: "收藏的新闻",
		Summary: "摘要", Author: "记者", PublishedAt: 1500,
	}, 1500)
	if err != nil {
		t.Fatalf("写入信息流条目失败：%v", err)
	}
	if ok, err := source.SetFeedItemState(ctx, feedItem.ID, feeds.ItemSaved, 1600); err != nil || !ok {
		t.Fatalf("收藏条目失败：%v %v", ok, err)
	}

	// 产物（会议纪要/摘要等派生内容）。
	if err := source.SaveArtifact(ctx, artifacts.Artifact{
		ID: "sync-artifact-1", ArtifactType: "meeting_minutes", Title: "周会纪要",
		ContentMarkdown: "## 结论\n- 周一发布", SourceCardIDs: []string{}, SourceNoteIDs: []string{"plain-note"},
		Template: "minutes.structured", Model: "fake-model", BasedOn: "note:plain-note:transcript:1",
		Status: artifacts.StatusReady, GeneratedAt: 1700, CreatedAt: 1700, UpdatedAt: 1700,
	}); err != nil {
		t.Fatalf("保存产物失败：%v", err)
	}

	adapter := newMemAdapter()
	pushed, err := source.PushV2(ctx, adapter, 0, 2000)
	if err != nil {
		t.Fatalf("批量推送失败：%v", err)
	}
	if pushed.Uploaded < 7 {
		t.Fatalf("应推送笔记/碎片/学习目标/题目/收藏等分片，得到 %+v", pushed)
	}
	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, adapter, 3000)
	if err != nil {
		t.Fatalf("批量拉取失败：%+v err=%v", pulled, err)
	}
	if pulled.Applied < 7 || pulled.Conflicts != 0 {
		t.Fatalf("拉取回执不符：%+v", pulled)
	}
	// 碎片与对应笔记都在目标库。
	frag, err := target.get(ctx, "frag-note")
	if err != nil || frag == nil || frag.Title != "碎片笔记" {
		t.Fatalf("目标库缺少碎片笔记：%+v err=%v", frag, err)
	}
	var fragSourceURL, fragIntent string
	if err := target.db.QueryRowContext(ctx, "SELECT source_url, intent FROM note_fragments WHERE note_id = 'frag-note'").Scan(&fragSourceURL, &fragIntent); err != nil || fragSourceURL != "https://example.com/fragment" || fragIntent != "参考" {
		t.Fatalf("目标库碎片元数据不符：%q %q %v", fragSourceURL, fragIntent, err)
	}
	// 学习目标。
	var goalName, subjectsJSON string
	var goalDate int64
	if err := target.db.QueryRowContext(ctx, "SELECT exam_name, exam_date, subjects_json FROM learning_goals WHERE id = ?", goal.ID).Scan(&goalName, &goalDate, &subjectsJSON); err != nil ||
		goalName != "中级会计" || goalDate != 1900000000000 || subjectsJSON == "" {
		t.Fatalf("目标库学习目标不符：%q %d %q %v", goalName, goalDate, subjectsJSON, err)
	}
	// 题目。
	gotQuestion, err := target.GetQuestion(ctx, question.ID)
	if err != nil || gotQuestion == nil || gotQuestion.Stem != "流动资产包括现金" || !gotQuestion.Verified || gotQuestion.Answer.Bool == nil || !*gotQuestion.Answer.Bool {
		t.Fatalf("目标库题目不符：%+v err=%v", gotQuestion, err)
	}
	// 收藏条目与占位订阅源。
	gotItem, err := feeds.GetItem(ctx, target.db, feedItem.ID)
	if err != nil || gotItem == nil || gotItem.State != feeds.ItemSaved || gotItem.Title != "收藏的新闻" || gotItem.SourceID != feedSource.ID {
		t.Fatalf("目标库收藏条目不符号：%+v err=%v", gotItem, err)
	}
	var sourceTitle, sourceTarget string
	if err := target.db.QueryRowContext(ctx, "SELECT title, target_url FROM feed_sources WHERE id = ?", feedSource.ID).Scan(&sourceTitle, &sourceTarget); err != nil ||
		sourceTitle != "AI 观察" || sourceTarget != "https://example.com/feed.xml" {
		t.Fatalf("目标库占位订阅源不符：%q %q %v", sourceTitle, sourceTarget, err)
	}
	// 产物。
	gotArtifact, err := artifacts.Get(ctx, target.db, "sync-artifact-1")
	if err != nil || gotArtifact == nil || gotArtifact.Title != "周会纪要" || gotArtifact.Template != "minutes.structured" || !strings.Contains(gotArtifact.ContentMarkdown, "周一发布") {
		t.Fatalf("目标库产物不符：%+v err=%v", gotArtifact, err)
	}
	// 重放幂等。
	again, err := target.PullV2(ctx, adapter, 4000)
	if err != nil || again.Applied != 0 {
		t.Fatalf("重放应幂等：%+v err=%v", again, err)
	}

	// 回填：清掉同步状态后 BackfillSyncState 应能重新登记新类型。
	if _, err := source.db.ExecContext(ctx, "DELETE FROM sync_state"); err != nil {
		t.Fatalf("清同步状态失败：%v", err)
	}
	backfilled, err := source.BackfillSyncState(ctx, 5000)
	if err != nil || backfilled < 6 {
		t.Fatalf("回填新类型失败：%d %v", backfilled, err)
	}
}

func boolPtr(value bool) *bool { return &value }
