package library

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/learning"
)

func TestAuthorityCandidatesEnqueueHandlerAndFallback(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	if _, err := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{Gap: " "}, ""); err == nil {
		t.Fatal("空缺口应拒绝入队")
	}
	jobID, err := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{
		Gap: "中级会计 长期股权投资", GoalID: "goal-1", GoalName: "中级会计",
		SyllabusSource: "官方大纲", AllowedDomains: []string{"gov.cn"},
	}, "model-x")
	if err != nil || jobID == "" {
		t.Fatalf("入队候选任务失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != learning.JobKindAuthorityCandidates || job.ID != jobID {
		t.Fatalf("领取候选任务不符：%+v %v", job, err)
	}
	var gotUser string
	handler := lib.AuthorityCandidatesHandler(func(_ context.Context, system, user string) (string, error) {
		gotUser = user
		if !strings.Contains(system, "不得编造") || !strings.Contains(user, "中级会计 长期股权投资") || !strings.Contains(user, "gov.cn") {
			t.Fatalf("候选 prompt 不符：%s / %s", system, user)
		}
		return `[
			{"title":"社区经验帖","url":"https://bbs.example.com/p/1","publisher":"学习社区","authority":"community"},
			{"title":"官方考试大纲","url":"https://gov.cn/syllabus","publisher":"财政部","authority":"official_syllabus","license":"公开"}
		]`, nil
	}, func() time.Time { return time.UnixMilli(7000) })
	reportMessages := []string{}
	report := func(_ int, message string) { reportMessages = append(reportMessages, message) }
	if err := handler(ctx, *job, report); err != nil {
		t.Fatalf("候选 handler 失败：%v", err)
	}
	if gotUser == "" {
		t.Fatal("handler 没有调用模型")
	}
	items, err := lib.ListAuthorityCandidates(ctx, learning.CandidateFilter{Status: learning.CandidatePending})
	if err != nil || len(items) != 2 {
		t.Fatalf("候选列表不符：%+v %v", items, err)
	}
	// 排序：官方大纲在前，社区在后；全部 pending。
	if items[0].Title != "官方考试大纲" || items[0].Authority != learning.AuthorityOfficialSyllabus || items[0].Status != learning.CandidatePending ||
		items[1].Title != "社区经验帖" || items[0].GoalID != "goal-1" || items[0].Gap != "中级会计 长期股权投资" {
		t.Fatalf("候选内容不符：%+v", items)
	}
	if len(reportMessages) == 0 || !strings.Contains(reportMessages[len(reportMessages)-1], "2 条") {
		t.Fatalf("回执不符：%+v", reportMessages)
	}
	arts, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(arts) != 1 || arts[0].ArtifactType != "authority_candidates" || arts[0].Template != "authority_candidates" ||
		arts[0].Status != artifacts.StatusReady || arts[0].Model != "model-x" || !strings.Contains(arts[0].ContentMarkdown, "官方考试大纲") {
		t.Fatalf("候选产物不符：%+v %v", arts, err)
	}

	// 模型输出无法解析时降级为草稿产物保存原文，不丢内容，不新增候选。
	job2ID, err := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{Gap: "财务报表"}, "")
	if err != nil {
		t.Fatalf("入队第二个任务失败：%v", err)
	}
	job2, err := queue.Claim(ctx, "w")
	if err != nil || job2 == nil || job2.ID != job2ID {
		t.Fatalf("领取第二个任务：%+v %v", job2, err)
	}
	fallback := lib.AuthorityCandidatesHandler(func(context.Context, string, string) (string, error) {
		return "这里是一段无法解析的模型输出", nil
	}, func() time.Time { return time.UnixMilli(8000) })
	if err := fallback(ctx, *job2, report); err != nil {
		t.Fatalf("降级路径不应失败：%v", err)
	}
	itemsAfter, _ := lib.ListAuthorityCandidates(ctx, learning.CandidateFilter{Status: learning.CandidatePending})
	if len(itemsAfter) != 2 {
		t.Fatalf("解析失败不应写入候选：%+v", itemsAfter)
	}
	artsAfter, _ := artifacts.List(ctx, lib.db, 10, 0)
	if len(artsAfter) != 2 {
		t.Fatalf("解析失败应保留原文产物：%+v", artsAfter)
	}
	var foundDraft bool
	for _, art := range artsAfter {
		if art.Status == artifacts.StatusDraft && strings.Contains(art.ContentMarkdown, "无法解析的模型输出") && strings.Contains(art.ContentMarkdown, "未能解析") {
			foundDraft = true
		}
	}
	if !foundDraft {
		t.Fatalf("缺少未结构化草稿产物：%+v", artsAfter)
	}

	// 空数组结果也是合法成功（未找到来源）。
	job3ID, _ := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{Gap: "空白缺口"}, "")
	job3, _ := queue.Claim(ctx, "w")
	emptyHandler := lib.AuthorityCandidatesHandler(func(context.Context, string, string) (string, error) {
		return `[]`, nil
	}, func() time.Time { return time.UnixMilli(9000) })
	if job3 == nil || job3.ID != job3ID {
		t.Fatalf("领取第三个任务：%+v", job3)
	}
	if err := emptyHandler(ctx, *job3, report); err != nil {
		t.Fatalf("空候选也应成功：%v", err)
	}
	// 缺少模型函数返回错误。
	before := len(artsAfter)
	job4ID, _ := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{Gap: "无模型"}, "")
	job4, _ := queue.Claim(ctx, "w")
	if job4 == nil || job4.ID != job4ID {
		t.Fatal("缺少第四个任务")
	}
	if err := lib.AuthorityCandidatesHandler(nil, nil)(ctx, *job4, report); err == nil {
		t.Fatal("缺少模型函数应报错")
	}
	afterArts, _ := artifacts.List(ctx, lib.db, 10, 0)
	if len(afterArts) <= before {
		t.Fatalf("空候选应保存产物（之前 %d，之后 %d）", before, len(afterArts))
	}
}

func TestAuthorityCandidateConfirmAndDismiss(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	stored, err := learning.SaveCandidates(ctx, lib.db, "长期股权投资", "goal-1", []learning.Candidate{
		{Title: "官方教材章节", URL: "https://gov.cn/accounting/equity", Publisher: "财政部", Authority: learning.AuthorityOfficialTextbook, License: "公开", Note: "官方指定教材"},
		{Title: "重复链接候选", URL: "https://gov.cn/accounting/equity", Publisher: "财政部", Authority: learning.AuthorityOfficialSyllabus},
		{Title: "待忽略来源", URL: "https://bbs.example.com/1", Publisher: "社区", Authority: learning.AuthorityCommunity},
	}, 1000)
	if err != nil || len(stored) != 3 {
		t.Fatalf("保存候选失败：%+v %v", stored, err)
	}
	var first, duplicate, dismissID string
	for _, item := range stored {
		switch item.Title {
		case "官方教材章节":
			first = item.ID
		case "重复链接候选":
			duplicate = item.ID
		case "待忽略来源":
			dismissID = item.ID
		}
	}
	result, err := lib.ConfirmAuthorityCandidate(ctx, first, 5000)
	if err != nil {
		t.Fatalf("确认候选失败：%v", err)
	}
	if result.NoteID == "" || !result.Created || result.Fragment.SourceURL != "https://gov.cn/accounting/equity" {
		t.Fatalf("确认结果不符：%+v", result)
	}
	note, err := lib.get(ctx, result.NoteID)
	if err != nil || note == nil {
		t.Fatalf("导入笔记不存在：%v", err)
	}
	if note.Title != "官方教材章节" || !strings.Contains(note.Body, "官方教材章节") && !strings.Contains(note.Body, "原始链接：https://gov.cn/accounting/equity") {
		t.Fatalf("导入笔记内容不符：%+v", note)
	}
	if !strings.Contains(note.Body, "来源等级：官方教材") || !strings.Contains(note.Body, "许可：公开") || !strings.Contains(note.Body, "适用缺口：长期股权投资") {
		t.Fatalf("导入笔记缺少溯源信息：%s", note.Body)
	}
	confirmed, err := learning.GetCandidate(ctx, lib.db, first)
	if err != nil || confirmed == nil || confirmed.Status != learning.CandidateConfirmed || confirmed.ImportedNoteID != result.NoteID {
		t.Fatalf("候选状态未更新：%+v %v", confirmed, err)
	}
	// 重复确认同一候选：明确拒绝。
	if _, err := lib.ConfirmAuthorityCandidate(ctx, first, 5100); err == nil || !strings.Contains(err.Error(), "已确认") {
		t.Fatalf("重复确认应报错：%v", err)
	}
	// 相同 URL 的候选导入会走去重合并到同一篇笔记。
	deduped, err := lib.ConfirmAuthorityCandidate(ctx, duplicate, 5200)
	if err != nil {
		t.Fatalf("确认重复链接候选失败：%v", err)
	}
	if deduped.NoteID != result.NoteID || !deduped.DedupeHit {
		t.Fatalf("相同 URL 应去重到同一笔记：%+v vs %s", deduped, result.NoteID)
	}
	// 忽略候选：已确认的不能忽略；未处理的可以忽略且不能再导入。
	if _, err := lib.DismissAuthorityCandidate(ctx, first, 5300); err == nil || !strings.Contains(err.Error(), "不能再忽略") {
		t.Fatalf("已确认候选应拒绝忽略：%v", err)
	}
	dismissed, err := lib.DismissAuthorityCandidate(ctx, dismissID, 5400)
	if err != nil || dismissed.Status != learning.CandidateDismissed {
		t.Fatalf("忽略候选失败：%+v %v", dismissed, err)
	}
	if _, err := lib.ConfirmAuthorityCandidate(ctx, dismissID, 5500); err == nil || !strings.Contains(err.Error(), "已忽略") {
		t.Fatalf("已忽略候选应拒绝导入：%v", err)
	}
	if _, err := lib.ConfirmAuthorityCandidate(ctx, "missing", 5600); err == nil {
		t.Fatal("不存在候选应报错")
	}
	if _, err := lib.DismissAuthorityCandidate(ctx, "missing", 5700); err == nil {
		t.Fatal("不存在候选应报错")
	}
	// 入队后队列消费验证（入队 API 与队列兼容）。
	if _, err := lib.EnqueueAuthorityCandidates(ctx, learning.CandidateSearchInput{Gap: "缺口"}, ""); err != nil {
		t.Fatalf("入队候选任务失败：%v", err)
	}
}
