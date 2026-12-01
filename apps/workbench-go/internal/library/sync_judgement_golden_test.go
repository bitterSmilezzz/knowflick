package library

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// 黄金向量导出器（跨端判据对拍）。
//
// 安卓要复刻同一套同步判据，但它不能调 Go 代码——两套实现必然漂移。
// 办法与 NoteEditingParityTest 相同：**期望值来自桌面的实际输出**，
// 不是手写。
//
// 用法：
//
//	go test ./internal/library -run TestGenerateShardJudgementVectors -write-golden
//
// 生成 shared 契约夹具；Kotlin 侧 :shared-data 的 JVM 测试回放同一批向量。
// 改了 Go 侧判据 → 重新生成 → Kotlin 测试若不跟着改就会红。
//
// 夹具放哪：apps/android/shared-data/src/jvmTest/resources/sync-judgement-vectors.json
//
// 注意这是一条**跨模块依赖**：Go 测试会读安卓测试资源目录里的文件。
// 常规 go test 会校验「夹具与判据逐字节一致」，所以改了判据却没重新生成向量时
// 这里会直接红——这是有意的，防的是「两边悄悄漂移」。
// CI 用完整 checkout（workbench.yml 没有 sparse-checkout），夹具已入库，
// 因此不会出现「文件不在、测试莫名失败」。
const goldenVectorsPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-judgement-vectors.json"

// writeGolden 由测试标志控制：默认不写文件，避免普通跑测试时改动仓库。
var writeGolden = flag.Bool("write-golden", false, "写出同步判据黄金向量")

type goldenVector struct {
	Name   string              `json:"name"`
	Input  ShardJudgementInput `json:"input"`
	Expect ShardDecision       `json:"expect"`
}

func TestGenerateShardJudgementVectors(t *testing.T) {
	vectors := buildGoldenVectors(t)
	data, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !*writeGolden {
		checkedIn, err := os.ReadFile(goldenVectorsPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(checkedIn, data) {
			t.Fatal("同步判据向量过期，请运行 go test ./internal/library -run TestGenerateShardJudgementVectors -write-golden")
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(goldenVectorsPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goldenVectorsPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条黄金向量到 %s", len(vectors), goldenVectorsPath)
}

// buildGoldenVectors 覆盖四步判据的每条分支。
// 这些输入是**手工构造的判据场景**（不是期望值）——期望值由 JudgeShard 实际算出。
func buildGoldenVectors(t *testing.T) []goldenVector {
	t.Helper()
	payloadA := json.RawMessage(`{"id":"n1","title":"标题","bodyMd":"正文","currentRevision":2}`)
	payloadB := json.RawMessage(`{"id":"n1","title":"标题","bodyMd":"另一份正文","currentRevision":2}`)
	deletedAt := int64(1700000000000)
	synced := int64(2)
	cases := []struct {
		name   string
		input  ShardJudgementInput
		expect string
	}{
		{
			name: "基线精确匹配即跳过",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 2, Base: shardDigest(payloadB),
				Payload: payloadB, Baseline: shardDigest(payloadB), LocalPayload: payloadA,
			},
			expect: ShardActionSkip,
		},
		{
			name: "较新的删除与本地分叉时记录冲突",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3, DeletedAt: &deletedAt,
				Payload: payloadB, LocalPayload: payloadA, LocalSyncedRevision: &synced,
			},
			expect: ShardActionConflict,
		},
		{
			name: "较新的删除基线吻合时应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3, DeletedAt: &deletedAt,
				Payload: payloadB, LocalPayload: payloadA, LocalSyncedRevision: &synced, Base: shardDigest(payloadA),
			},
			expect: ShardActionApply,
		},
		{
			name: "恢复时历史中已有正文且基线吻合，仍应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3, LocalDeleted: true, HistoryHasContent: true,
				Payload: payloadB, LocalPayload: payloadA, LocalSyncedRevision: &synced, Base: shardDigest(payloadA),
			},
			expect: ShardActionApply,
		},
		{
			name: "恢复时历史中已有正文但基线不符，记录冲突",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3, LocalDeleted: true, HistoryHasContent: true,
				Payload: payloadB, LocalPayload: payloadA, LocalSyncedRevision: &synced,
			},
			expect: ShardActionConflict,
		},
		{
			name: "内容在本端历史里出现过即跳过",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 1,
				Payload: payloadB, Baseline: "", LocalPayload: payloadA,
				HistoryHasContent: true,
			},
			expect: ShardActionSkip,
		},
		{
			name: "本端内容相同则确认同步基线",
			input: ShardJudgementInput{
				Kind: "material", ID: "n1", Revision: 2, Payload: payloadA, LocalPayload: payloadA,
			},
			expect: ShardActionAcknowledge,
		},
		{
			name: "同基线独立改动即应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 2, Base: shardDigest(payloadA),
				Payload: payloadB, LocalPayload: payloadA,
			},
			expect: ShardActionApply,
		},
		{
			name: "本端没有这篇即应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 1,
				Payload: payloadB,
			},
			expect: ShardActionApply,
		},
		{
			name: "基线不符即记冲突",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 5, Base: "别的基线",
				Payload: payloadB, LocalPayload: payloadA,
			},
			expect: ShardActionConflict,
		},
	}
	vectors := make([]goldenVector, 0, len(cases))
	for _, item := range cases {
		decision := JudgeShard(item.input)
		if decision.Action != item.expect {
			t.Errorf("%s：动作应为 %q，得到 %q", item.name, item.expect, decision.Action)
		}
		vectors = append(vectors, goldenVector{Name: item.name, Input: item.input, Expect: decision})
	}
	return vectors
}
