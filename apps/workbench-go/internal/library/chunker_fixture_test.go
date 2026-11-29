package library

import (
	"encoding/json"
	"os"
	"testing"
)

// TestExportChunkFixture 导出一份分块夹具，供 TS 侧 blockIdentity 对拍。
// 只在设了 KF_CHUNK_FIXTURE 时运行，避免污染常规测试。
func TestExportChunkFixture(t *testing.T) {
	target := os.Getenv("KF_CHUNK_FIXTURE")
	if target == "" {
		t.Skip("set KF_CHUNK_FIXTURE to export the cross-end chunk fixture")
	}
	bodies := []string{
		"# 甲\n\n第一段。\n\n## 乙\n\n第二段。",
		"第一段。\n\n第二段。\n\n第三段。",
		"",
		"   \n  ",
		"🙋表情段落。\n\n第二段。",
	}
	type out struct {
		Body   string  `json:"body"`
		Chunks []Chunk `json:"chunks"`
	}
	result := make([]out, 0, len(bodies))
	for _, b := range bodies {
		result = append(result, out{Body: b, Chunks: ChunkMarkdown(b)})
	}
	blob, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, blob, 0o644); err != nil {
		t.Fatal(err)
	}
}
