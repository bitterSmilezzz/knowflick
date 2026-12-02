package library

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

// 删除态处置规则的黄金向量导出器（跨端对拍）。
//
// 这段规则决定「删除能不能传播出去」。写错时两端都不会报错：
// 只是删除静默失效（另一端把删除当普通编辑），或者编辑把墓碑抹掉。
// 字节层与排序层都已有向量，这条流程语义此前只有两端各自的用例。
//
// 用法：
//
//	go test ./internal/library -run TestGenerateTombstoneVectors -write-tombstone-golden
const tombstoneGoldenPath = "../../../../apps/android/shared-data/src/jvmTest/resources/sync-tombstone-vectors.json"

var writeTombstoneGolden = flag.Bool("write-tombstone-golden", false, "写出删除态处置黄金向量")

type tombstoneVector struct {
	Name string `json:"name"`
	// Mode 是处置方式：keep / set / clear。
	Mode string `json:"mode"`
	// SetValue 只在 mode=set 时有意义。
	SetValue int64 `json:"setValue"`
	// CurrentValid 表示库里原本有没有墓碑；Current 是那个值。
	CurrentValid bool  `json:"currentValid"`
	Current      int64 `json:"current"`
	// ExpectValid / Expect 是算出来的新删除态。
	ExpectValid bool  `json:"expectValid"`
	Expect      int64 `json:"expect"`
}

func TestGenerateTombstoneVectors(t *testing.T) {
	vectors := buildTombstoneVectors(t)
	data, err := json.MarshalIndent(vectors, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if !*writeTombstoneGolden {
		checkedIn, err := os.ReadFile(tombstoneGoldenPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(checkedIn) != string(data) {
			t.Fatal("删除态向量过期，请运行 go test ./internal/library -run TestGenerateTombstoneVectors -write-tombstone-golden")
		}
		return
	}
	if err := os.MkdirAll(filepath.Dir(tombstoneGoldenPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tombstoneGoldenPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("已写出 %d 条删除态向量到 %s", len(vectors), tombstoneGoldenPath)
}

func buildTombstoneVectors(t *testing.T) []tombstoneVector {
	t.Helper()
	cases := []struct {
		name    string
		mode    string
		setAt   int64
		current int64
		valid   bool
	}{
		// Keep：普通编辑不该动墓碑——这是本轮修过的那条真缺陷。
		{"keep 保留现有墓碑", "keep", 0, 200, true},
		{"keep 在无墓碑时仍无墓碑", "keep", 0, 0, false},
		// Set：删除写入时间。
		{"set 覆盖已有墓碑", "set", 500, 200, true},
		{"set 在无墓碑时新建", "set", 500, 0, false},
		// Clear：恢复明确清空。
		{"clear 清掉已有墓碑", "clear", 0, 200, true},
		{"clear 在无墓碑时仍是空", "clear", 0, 0, false},
	}
	vectors := make([]tombstoneVector, 0, len(cases))
	for _, item := range cases {
		var update TombstoneUpdate
		switch item.mode {
		case "keep":
			update = TombstoneKeep
		case "clear":
			update = TombstoneClear
		default:
			update = TombstoneSet(item.setAt)
		}
		got := ResolveTombstone(update, item.current, item.valid)
		vector := tombstoneVector{
			Name: item.name, Mode: item.mode, SetValue: item.setAt,
			Current: item.current, CurrentValid: item.valid,
		}
		if got != nil {
			vector.ExpectValid = true
			vector.Expect = *got
		}
		vectors = append(vectors, vector)
	}
	return vectors
}
