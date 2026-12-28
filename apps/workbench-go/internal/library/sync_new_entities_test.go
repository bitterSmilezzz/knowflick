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

func TestSyncedShardPayloadRejectsCorruptJSON(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name    string
		setup   func(t *testing.T, lib *Library) (kind, id string)
		wantErr string
	}{
		{
			name: "learning_goal subjects_json",
			setup: func(t *testing.T, lib *Library) (string, string) {
				goal, err := lib.CreateLearningGoal(ctx, learning.GoalInput{
					ExamName: "考试", ExamDate: 1900000000000, Subjects: []string{"科目"},
				}, 1000)
				if err != nil {
					t.Fatalf("创建学习目标失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE learning_goals SET subjects_json = '{bad' WHERE id = ?", goal.ID); err != nil {
					t.Fatalf("注入损坏科目 JSON 失败：%v", err)
				}
				return SyncKindLearningGoal, goal.ID
			},
			wantErr: "解析学习目标科目列表失败",
		},
		{
			name: "question options_json",
			setup: func(t *testing.T, lib *Library) (string, string) {
				q, err := lib.SaveQuestion(ctx, questions.QuestionInput{
					Type: questions.TypeJudge, Stem: "题干", Answer: questions.Answer{Bool: boolPtr(true)},
					Difficulty: 1, SourceKind: questions.SourceUser,
				}, 1000)
				if err != nil {
					t.Fatalf("保存题目失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE questions SET options_json = '{bad' WHERE id = ?", q.ID); err != nil {
					t.Fatalf("注入损坏选项 JSON 失败：%v", err)
				}
				return SyncKindQuestion, q.ID
			},
			wantErr: "解析题目选项失败",
		},
		{
			name: "question answer_json",
			setup: func(t *testing.T, lib *Library) (string, string) {
				q, err := lib.SaveQuestion(ctx, questions.QuestionInput{
					Type: questions.TypeJudge, Stem: "题干", Answer: questions.Answer{Bool: boolPtr(true)},
					Difficulty: 1, SourceKind: questions.SourceUser,
				}, 1000)
				if err != nil {
					t.Fatalf("保存题目失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE questions SET answer_json = '{bad' WHERE id = ?", q.ID); err != nil {
					t.Fatalf("注入损坏答案 JSON 失败：%v", err)
				}
				return SyncKindQuestion, q.ID
			},
			wantErr: "解析题目答案失败",
		},
		{
			name: "question node_ids_json",
			setup: func(t *testing.T, lib *Library) (string, string) {
				q, err := lib.SaveQuestion(ctx, questions.QuestionInput{
					Type: questions.TypeJudge, Stem: "题干", Answer: questions.Answer{Bool: boolPtr(true)},
					Difficulty: 1, SourceKind: questions.SourceUser,
				}, 1000)
				if err != nil {
					t.Fatalf("保存题目失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE questions SET node_ids_json = '{bad' WHERE id = ?", q.ID); err != nil {
					t.Fatalf("注入损坏知识点 JSON 失败：%v", err)
				}
				return SyncKindQuestion, q.ID
			},
			wantErr: "解析题目关联知识点失败",
		},
		{
			name: "artifact source_card_ids",
			setup: func(t *testing.T, lib *Library) (string, string) {
				if err := lib.SaveArtifact(ctx, artifacts.Artifact{
					ID: "art-bad-cards", ArtifactType: "meeting_minutes", Title: "纪要",
					ContentMarkdown: "内容", SourceCardIDs: []string{}, SourceNoteIDs: []string{},
					Status: artifacts.StatusReady, GeneratedAt: 1000, CreatedAt: 1000, UpdatedAt: 1000,
				}); err != nil {
					t.Fatalf("保存产物失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE artifacts SET source_card_ids = '{bad' WHERE id = 'art-bad-cards'"); err != nil {
					t.Fatalf("注入损坏来源卡片 JSON 失败：%v", err)
				}
				return SyncKindArtifact, "art-bad-cards"
			},
			wantErr: "解析产物来源卡片列表失败",
		},
		{
			name: "artifact source_note_ids",
			setup: func(t *testing.T, lib *Library) (string, string) {
				if err := lib.SaveArtifact(ctx, artifacts.Artifact{
					ID: "art-bad-notes", ArtifactType: "meeting_minutes", Title: "纪要",
					ContentMarkdown: "内容", SourceCardIDs: []string{}, SourceNoteIDs: []string{},
					Status: artifacts.StatusReady, GeneratedAt: 1000, CreatedAt: 1000, UpdatedAt: 1000,
				}); err != nil {
					t.Fatalf("保存产物失败：%v", err)
				}
				if _, err := lib.db.ExecContext(ctx, "UPDATE artifacts SET source_note_ids = '{bad' WHERE id = 'art-bad-notes'"); err != nil {
					t.Fatalf("注入损坏来源笔记 JSON 失败：%v", err)
				}
				return SyncKindArtifact, "art-bad-notes"
			},
			wantErr: "解析产物来源笔记列表失败",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
			if err != nil {
				t.Fatalf("建库失败：%v", err)
			}
			defer func() { _ = lib.Close() }()
			kind, id := tc.setup(t, lib)
			tx, err := lib.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatalf("开启事务失败：%v", err)
			}
			defer func() { _ = tx.Rollback() }()
			_, handled, err := syncedShardPayload(ctx, tx, kind, id)
			if !handled {
				t.Fatalf("期望 handled=true，kind=%s", kind)
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("期望包含 %q 的错误，得到：%v", tc.wantErr, err)
			}
		})
	}
}
