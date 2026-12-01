package library

import (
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
//   go test -run TestGenerateShardJudgementVectors -write-golden ./internal/library
// 生成 shared 契约夹具；Kotlin 侧 :shared-data 的 JVM 测试回放同一批向量。
// 改了 Go 侧判据 → 重新生成 → Kotlin 测试若不跟着改就会红。
//
// 夹具放哪：apps/android/shared-data/src/jvmTest/resources/sync-judgement-vectors.json
const goldenVectorsPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-judgement-vectors.json"

// writeGolden 由测试标志控制：默认不写文件，避免普通跑测试时改动仓库。
var writeGolden = flag.Bool("write-golden", false, "写出同步判据黄金向量")

type goldenVector struct {
	Name   string              `json:"name"`
	Input  ShardJudgementInput `json:"input"`
	Expect ShardDecision       `json:"expect"`
}

func TestGenerateShardJudgementVectors(t *testing.T) {
	if !*writeGolden {
		t.Skip("用 -write-golden 生成")
	}
	vectors := buildGoldenVectors()
	data, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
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
func buildGoldenVectors() []goldenVector {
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
			name: "远端删除且比已对齐版本新即应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3, DeletedAt: &deletedAt,
				Payload: payloadB, Baseline: "", LocalPayload: payloadA,
				LocalDeleted: false, LocalSyncedRevision: &synced,
			},
			expect: ShardActionApply,
		},
		{
			name: "恢复（远端未删但本端删了）也优先应用",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 3,
				Payload: payloadB, Baseline: "", LocalPayload: payloadA,
				LocalDeleted: true, LocalSyncedRevision: &synced,
			},
			expect: ShardActionApply,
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
			name: "本端已是这份内容即跳过",
			input: ShardJudgementInput{
				Kind: "note", ID: "n1", Revision: 2,
				Payload: payloadA, Baseline: "", LocalPayload: payloadA,
			},
		expect: ShardActionSkip,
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
		// Payload 也按原始字节导出（base64），与 LocalPayload 同一种编码——
		// 安卓侧算指纹时才能拿到与桌面逐字节相同的内容。
		input := item.input
		vectors = append(vectors, goldenVector{
			Name: item.name, Input: input, Expect: JudgeShard(input),
		})
	}
	return vectors
}