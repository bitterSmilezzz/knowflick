package library

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/feeds"
	"knowflick.local/workbench-go/internal/httpx"
	"knowflick.local/workbench-go/internal/learning"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
)

func taskjob(payload string) taskqueue.Job { return taskqueue.Job{Payload: payload} }

// TestFourScenarioAutomatedAcceptance 用本地 httptest 夹具自动跑通四个场景的服务闭环，
// 不依赖真实外部凭据/设备（对应 D-01..D-08 全权委托后的自动化验收口径）。
func TestFourScenarioAutomatedAcceptance(t *testing.T) {
	ctx := context.Background()
	// 本地 OpenAI 兼容端点夹具：按提示词内容返回对应格式，并校验 Bearer 认证头。
	var authFailures int
	llm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sk-acceptance" {
			authFailures++
		}
		raw, _ := io.ReadAll(r.Body)
		prompt := string(raw)
		content := "## 回答\n- 自动验收回答"
		switch {
		case strings.Contains(prompt, "考纲资料检索助手"):
			content = `[{"title":"官方考试大纲","url":"https://example.org/syllabus","publisher":"财政部门","authority":"official_syllabus","license":"公开"}]`
		case strings.Contains(prompt, "会议纪要助手"):
			content = "## 结论\n- 决定周一发布"
		case strings.Contains(prompt, "选区助手"):
			content = "## 分析\n- 发布窗口明确（推断：风险在测试排期）"
		}
		response, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": content}}},
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(response)
	}))
	defer llm.Close()
	complete := func(ctx context.Context, system, user string) (string, error) {
		body, _ := json.Marshal(map[string]any{
			"model":    "acceptance-model",
			"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}},
		})
		return httpx.ChatComplete(ctx, llm.URL+"/chat/completions", "sk-acceptance", string(body))
	}

	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	now := int64(1_700_000_000_000)
	report := func(int, string) {}

	// 场景一：会议录音 → 转写分段 → 纪要 → 选区 AI。
	if _, err := lib.Upsert(ctx, Note{ID: "accept-meeting", Title: "产品评审会", Body: "会议笔记"}, 0, now); err != nil {
		t.Fatalf("创建会议笔记失败：%v", err)
	}
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "accept-meeting", SourceRef: "media/audio/meeting.ogg", Model: "whisper-small", Lang: "zh",
		Segments: []transcripts.SegmentInput{{StartMs: 0, EndMs: 3000, Text: "确认周一发布"}, {StartMs: 3000, EndMs: 6000, Text: "测试需提前"}},
	}, now); err != nil {
		t.Fatalf("保存转写分段失败：%v", err)
	}
	minutesHandler := meeting.MinutesHandler(lib.db, complete, func() time.Time { return time.UnixMilli(now + 1000) })
	if err := minutesHandler(ctx, taskjob(meeting.MinutesPayload(meeting.MinutesJobPayload{
		NoteID: "accept-meeting", NoteTitle: "产品评审会", TemplateID: meeting.TemplateDecisionsTodo, Model: "acceptance-model",
	})), report); err != nil {
		t.Fatalf("会议纪要自动验收失败：%v", err)
	}
	arts, err := lib.ListArtifacts(ctx, 10, 0)
	if err != nil || len(arts) != 1 || arts[0].ArtifactType != "meeting_minutes" || !strings.Contains(arts[0].ContentMarkdown, "决定周一发布") {
		t.Fatalf("会议纪要产物不符：%+v err=%v", arts, err)
	}
	selectionHandler := meeting.SelectionAssistHandler(lib.db, complete, func() time.Time { return time.UnixMilli(now + 2000) })
	if err := selectionHandler(ctx, taskjob(meeting.SelectionPayload(meeting.SelectionInput{
		NoteID: "accept-meeting", NoteTitle: "产品评审会", Selection: "确认周一发布", Mode: meeting.SelectionModeAnalyze, Model: "acceptance-model",
	})), report); err != nil {
		t.Fatalf("选区 AI 自动验收失败：%v", err)
	}

	// 场景二：学习备考（权威候选 → 确认导入）与学习目标/计划/覆盖。
	goal, err := lib.CreateLearningGoal(ctx, learning.GoalInput{ExamName: "中级会计", ExamDate: now + 30*24*3600*1000, Subjects: []string{"会计实务"}}, now)
	if err != nil {
		t.Fatalf("创建学习目标失败：%v", err)
	}
	candidatesHandler := lib.AuthorityCandidatesHandler(complete, func() time.Time { return time.UnixMilli(now + 3000) })
	if err := candidatesHandler(ctx, taskjob(learning.AuthorityCandidatePayload(learning.CandidateSearchInput{
		Gap: "长期股权投资", GoalID: goal.ID, GoalName: "中级会计", AllowedDomains: []string{"example.org"},
	}, "acceptance-model")), report); err != nil {
		t.Fatalf("权威候选自动验收失败：%v", err)
	}
	candidates, err := lib.ListAuthorityCandidates(ctx, learning.CandidateFilter{GoalID: goal.ID, Status: learning.CandidatePending})
	if err != nil || len(candidates) != 1 || candidates[0].Title != "官方考试大纲" {
		t.Fatalf("权威候选列表不符：%+v err=%v", candidates, err)
	}
	if _, err := lib.ConfirmAuthorityCandidate(ctx, candidates[0].ID, now+4000); err != nil {
		t.Fatalf("确认导入候选失败：%v", err)
	}
	// 场景三：新闻信息流（本地 RSS 源 → 拉取 → 过滤 → 收藏 → 提升碎片）。
	rssServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>AI 观察</title>
			<item><title>AI 新模型发布</title><link>https://example.org/news/1</link><guid>news-1</guid><pubDate>Tue, 16 Dec 2026 10:00:00 GMT</pubDate><description>模型更新</description></item>
			<item><title>AI 广告推广</title><link>https://example.org/news/2</link><guid>news-2</guid><description>广告内容</description></item>
		</channel></rss>`))
	}))
	defer rssServer.Close()
	source, err := lib.SaveFeedSource(ctx, feeds.SourceInput{
		Type: feeds.TypeRSS, Title: "AI 关注", TargetURL: rssServer.URL + "/feed.xml", FiltersJSON: `{"include":["AI"],"exclude":["广告"]}`,
	}, now+5000)
	if err != nil {
		t.Fatalf("保存订阅源失败：%v", err)
	}
	pollHandler := feeds.PollHandler(lib.db, feeds.HTTPFetcher(nil), func() time.Time { return time.UnixMilli(now + 6000) })
	if err := pollHandler(ctx, taskjob(feeds.FeedPollPayload(source.ID)), report); err != nil {
		t.Fatalf("信息流自动验收失败：%v", err)
	}
	items, err := lib.ListFeedItems(ctx, feeds.ItemFilter{SourceID: source.ID})
	if err != nil || len(items) != 1 || items[0].Title != "AI 新模型发布" {
		t.Fatalf("信息流过滤结果不符：%+v err=%v", items, err)
	}
	if _, err := lib.SetFeedItemState(ctx, items[0].ID, feeds.ItemSaved, now+7000); err != nil {
		t.Fatalf("收藏条目失败：%v", err)
	}
	promoted, err := lib.PromoteFeedItem(ctx, items[0].ID, now+8000)
	if err != nil || promoted.NoteID == "" {
		t.Fatalf("收藏提升为碎片失败：%+v err=%v", promoted, err)
	}
	// 场景四：同步 v2 往返（批量打包 + 新实体 + 媒体 blob 清单）。
	adapter := newMemAdapter()
	if _, err := lib.BackfillSyncState(ctx, now+9000); err != nil {
		t.Fatalf("补同步状态失败：%v", err)
	}
	pushed, err := lib.PushV2(ctx, adapter, 0, now+10000)
	if err != nil || pushed.Uploaded == 0 || len(pushed.Batches) == 0 {
		t.Fatalf("同步 v2 推送失败：%+v err=%v", pushed, err)
	}
	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, adapter, now+11000)
	if err != nil || pulled.Applied == 0 || pulled.Conflicts != 0 {
		t.Fatalf("同步 v2 拉取失败：%+v err=%v", pulled, err)
	}
	if got, _ := target.get(ctx, "accept-meeting"); got == nil || got.Title != "产品评审会" {
		t.Fatalf("同步后缺少会议笔记：%+v", got)
	}
	if authFailures > 0 {
		t.Fatalf("本地模型端点收到 %d 次不符合预期的认证头", authFailures)
	}
}
