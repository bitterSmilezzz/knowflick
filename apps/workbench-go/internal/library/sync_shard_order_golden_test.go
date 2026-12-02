package library

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// 拉取排序规则的黄金向量导出器（跨端对拍）。
//
// 为什么要有它：拉取顺序是**流程语义**，不是字节格式。
// 字节层早有黄金向量（分片体、payload），但流程语义一直是盲区——
// 两端各写一遍排序，只要有一边写错，就要等到用户遇到假冲突或内容回滚才会被发现。
// 例如安卓曾写成「先按分片名、再按修订号」，而同一实体的分片名必然各不相同，
// 二级排序永远轮不到，字典序把 r10 排到 r9 前面。
//
// 用法：
//
//	go test ./internal/library -run TestGenerateShardOrderVectors -write-order-golden
const shardOrderGoldenPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-shard-order-vectors.json"

var writeOrderGolden = flag.Bool("write-order-golden", false, "写出拉取排序黄金向量")

type shardOrderVector struct {
	Name string `json:"name"`
	// Input 是远端列举出来的分片名（顺序随机）。
	Input []string `json:"input"`
	// Expect 是桌面排出来的处理顺序。
	Expect []string `json:"expect"`
}

func TestGenerateShardOrderVectors(t *testing.T) {
	vectors := buildShardOrderVectors(t)
	data, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !*writeOrderGolden {
		checkedIn, err := os.ReadFile(shardOrderGoldenPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(checkedIn) != string(data) {
			t.Fatal("排序向量过期，请运行 go test ./internal/library -run TestGenerateShardOrderVectors -write-order-golden")
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(shardOrderGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shardOrderGoldenPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条排序向量到 %s", len(vectors), shardOrderGoldenPath)
}

func buildShardOrderVectors(t *testing.T) []shardOrderVector {
	t.Helper()
	const digest = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	name := func(kind, id string, revision int) string {
		return kind + "-" + id + "-r" + itoaForTest(revision) + "." + digest
	}
	cases := []struct {
		name  string
		input []string
	}{
		{
			name:  "两位数修订号按数值排（字典序会颠倒 r10 与 r9）",
			input: []string{name("note", "n1", 10), name("note", "n1", 9), name("note", "n1", 11)},
		},
		{
			name:  "多个实体按 kind 再按 id",
			input: []string{name("note", "b", 1), name("material", "a", 1), name("note", "a", 1)},
		},
		{
			name:  "解析不出来的排在前面",
			input: []string{name("note", "n1", 1), "other-tool-file.txt", "note-abc-r0"},
		},
		{
			name:  "同一实体的多版从旧到新",
			input: []string{name("note", "n1", 3), name("note", "n1", 1), name("note", "n1", 2)},
		},
	}
	vectors := make([]shardOrderVector, 0, len(cases))
	for _, item := range cases {
		vectors = append(vectors, shardOrderVector{
			Name: item.name, Input: item.input, Expect: OrderShardNamesForPull(item.input),
		})
	}
	return vectors
}
