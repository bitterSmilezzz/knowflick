package library

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
	"knowflick.local/workbench-go/internal/syncback"
)

// TestSyncV2CarriesQuestionAttempts 验作答事件（不可变）跨端同步：
// 源库答题 → PushV2 → 目标库 PullV2 → 作答在、错题本派生一致、重放幂等。
func TestSyncV2CarriesQuestionAttempts(t *testing.T) {
	ctx := context.Background()
	source, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建源库失败：%v", err)
	}
	defer func() { _ = source.Close() }()
	question, err := source.SaveQuestion(ctx, questions.QuestionInput{
		Type: questions.TypeJudge, Stem: "流动资产包括现金", Answer: questions.Answer{Bool: boolPtr(true)},
		SourceKind: questions.SourceUser,
	}, 1000)
	if err != nil {
		t.Fatalf("保存题目失败：%v", err)
	}
	first, err := source.SaveQuestionAttempt(ctx, questions.AttemptInput{
		QuestionID: question.ID, Mode: questions.ModeDrill, DurationMs: 4000,
		ResponseJSON: `{"bool":false}`, Correct: false,
	}, 1100)
	if err != nil {
		t.Fatalf("保存首次作答失败：%v", err)
	}
	if _, err := source.SaveQuestionAttempt(ctx, questions.AttemptInput{
		QuestionID: question.ID, Mode: questions.ModeReview, DurationMs: 3000,
		ResponseJSON: `{"bool":true}`, Correct: true,
	}, 1200); err != nil {
		t.Fatalf("保存第二次作答失败：%v", err)
	}

	adapter := newMemAdapter()
	if _, err := source.PushV2(ctx, adapter, 0, 2000); err != nil {
		t.Fatalf("推送失败：%v", err)
	}
	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, adapter, 3000)
	if err != nil {
		t.Fatalf("拉取失败：%+v err=%v", pulled, err)
	}
	if pulled.Applied < 3 || pulled.Conflicts != 0 {
		t.Fatalf("回执不符（题目 + 两次作答）：%+v", pulled)
	}
	attempts, err := target.ListQuestionAttempts(ctx, question.ID, 10)
	if err != nil || len(attempts) != 2 {
		t.Fatalf("目标库作答数不符：%+v err=%v", attempts, err)
	}
	if attempts[0].ID == first.ID || attempts[1].ID != first.ID {
		t.Fatalf("作答顺序或标识不符：%+v", attempts)
	}
	if !attempts[0].Correct || attempts[1].Correct || attempts[0].ResponseJSON != `{"bool":true}` {
		t.Fatalf("作答内容不符：%+v", attempts)
	}
	wrong, err := target.WrongQuestionIDs(ctx, 10)
	if err != nil || len(wrong) != 0 {
		t.Fatalf("最新作答正确，错题本应为空：%+v err=%v", wrong, err)
	}
	// 不可变：重放不追加、不改写。
	again, err := target.PullV2(ctx, adapter, 4000)
	if err != nil || again.Applied != 0 {
		t.Fatalf("重放应幂等：%+v err=%v", again, err)
	}
	if replayed, err := target.ListQuestionAttempts(ctx, question.ID, 10); err != nil || len(replayed) != 2 {
		t.Fatalf("重放后作答被改写：%+v err=%v", replayed, err)
	}
}

// TestPullV2DefersAttemptUntilQuestionArrives 验「作答先到、题目后到」不会被吞也不会卡住整批：
// 第一轮跳过且不记回执；题目到齐后的下一轮才落库。
func TestPullV2DefersAttemptUntilQuestionArrives(t *testing.T) {
	ctx := context.Background()
	questionID := "q-deferred"
	attemptPayload, err := json.Marshal(syncedAttempt{
		ID: "a-deferred", QuestionID: questionID, Mode: questions.ModeDrill,
		StartedAt: 1000, DurationMs: 2000, ResponseJSON: `{"bool":true}`, Correct: true, CreatedAt: 1000,
	})
	if err != nil {
		t.Fatalf("编码作答失败：%v", err)
	}
	attemptBody := syncShardBody{
		Kind: SyncKindAttempt, ID: "a-deferred", Revision: 1,
		OriginDevice: "device-a", Payload: attemptPayload,
	}
	attemptBytes, err := json.Marshal(attemptBody)
	if err != nil {
		t.Fatalf("编码分片失败：%v", err)
	}
	questionPayload, err := json.Marshal(syncedQuestion{
		ID: questionID, Type: questions.TypeJudge, Stem: "延后到达的题目",
		Options: []questions.Option{}, Answer: questions.Answer{Bool: boolPtr(true)},
		NodeIDs: []string{}, SourceKind: questions.SourceUser, CreatedAt: 1000, UpdatedAt: 1000,
	})
	if err != nil {
		t.Fatalf("编码题目失败：%v", err)
	}
	questionBody := syncShardBody{
		Kind: SyncKindQuestion, ID: questionID, Revision: 1,
		OriginDevice: "device-a", Payload: questionPayload,
	}
	questionBytes, err := json.Marshal(questionBody)
	if err != nil {
		t.Fatalf("编码题目分片失败：%v", err)
	}

	adapter := newMemAdapter()
	attemptName := SyncShardName(attemptBody.Kind, attemptBody.ID, attemptBody.Revision) + "." + shardDigest(attemptBytes)
	if err := adapter.Upload(ctx, syncback.ObjectRef{Name: attemptName}, attemptBytes); err != nil {
		t.Fatalf("上传作答分片失败：%v", err)
	}
	target, _ := emptyTargetLibrary(t)
	first, err := target.PullV2(ctx, adapter, 2000)
	if err != nil {
		t.Fatalf("题目未到时拉取不该失败：%+v err=%v", first, err)
	}
	if first.Applied != 0 {
		t.Fatalf("题目未到时作答不该落库：%+v", first)
	}
	var seen int
	if err := target.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_seen_shards WHERE name = ?", attemptName).Scan(&seen); err != nil {
		t.Fatalf("读回执失败：%v", err)
	}
	if seen != 0 {
		t.Fatal("延后的分片不该记回执：否则题目到齐后它永远不会被应用")
	}

	questionName := SyncShardName(questionBody.Kind, questionBody.ID, questionBody.Revision) + "." + shardDigest(questionBytes)
	if err := adapter.Upload(ctx, syncback.ObjectRef{Name: questionName}, questionBytes); err != nil {
		t.Fatalf("上传题目分片失败：%v", err)
	}
	second, err := target.PullV2(ctx, adapter, 3000)
	if err != nil {
		t.Fatalf("题目到齐后拉取失败：%+v err=%v", second, err)
	}
	if second.Applied != 2 {
		t.Fatalf("题目与作答都应落库：%+v", second)
	}
	attempts, err := target.ListQuestionAttempts(ctx, questionID, 10)
	if err != nil || len(attempts) != 1 || !attempts[0].Correct {
		t.Fatalf("延后的作答未落库：%+v err=%v", attempts, err)
	}
}
