package library

import (
	"context"
	"encoding/json"
	"testing"

	"knowflick.local/workbench-go/internal/questions"
	"knowflick.local/workbench-go/internal/syncback"
)

// TestPullV2AppliesAndroidPushedQuestion 钉住「安卓推上来的题目桌面能接住」：
// 分片体与安卓 SyncShardProtocol.encode 同一形状（kind=question、id 带设备前缀、
// payload 是 syncedQuestion 的 JSON），桌面 PullV2 必须把它写进题库。
func TestPullV2AppliesAndroidPushedQuestion(t *testing.T) {
	ctx := context.Background()
	target, _ := emptyTargetLibrary(t)

	item := syncedQuestion{
		ID:   "android-device-a-q-1",
		Type: questions.TypeSingle,
		Stem: "安卓建的单选",
		Options: []questions.Option{
			{Key: "A", Text: "甲"},
			{Key: "B", Text: "乙"},
		},
		Answer:     questions.Answer{Keys: []string{"B"}},
		NodeIDs:    []string{},
		SourceKind: questions.SourceUser,
		CreatedAt:  100,
		UpdatedAt:  200,
	}
	payload, err := json.Marshal(item)
	if err != nil {
		t.Fatalf("编码题目载荷失败：%v", err)
	}
	body := syncShardBody{
		Kind: SyncKindQuestion, ID: item.ID, Revision: 1,
		OriginDevice: "device-a", Payload: payload,
	}
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("编码分片失败：%v", err)
	}
	adapter := newMemAdapter()
	name := SyncShardName(body.Kind, body.ID, body.Revision) + "." + shardDigest(data)
	if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, data); err != nil {
		t.Fatalf("上传分片失败：%v", err)
	}

	pulled, err := target.PullV2(ctx, adapter, 1000)
	if err != nil {
		t.Fatalf("拉取失败：%+v err=%v", pulled, err)
	}
	if pulled.Applied != 1 || pulled.Conflicts != 0 {
		t.Fatalf("回执不符：%+v", pulled)
	}
	got, err := target.GetQuestion(ctx, item.ID)
	if err != nil || got == nil {
		t.Fatalf("题库缺少安卓推上来的题目：%+v err=%v", got, err)
	}
	if got.Stem != "安卓建的单选" || len(got.Options) != 2 || got.Options[1].Key != "B" ||
		len(got.Answer.Keys) != 1 || got.Answer.Keys[0] != "B" {
		t.Fatalf("题目内容不符：%+v", got)
	}

	// 重放幂等：回执在，不再重复应用。
	again, err := target.PullV2(ctx, adapter, 2000)
	if err != nil || again.Applied != 0 {
		t.Fatalf("重放应幂等：%+v err=%v", again, err)
	}
}
