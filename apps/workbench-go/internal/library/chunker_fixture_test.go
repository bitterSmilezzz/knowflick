package library

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestChunkMarkdownPreservesOffsetsAroundHardSplit(t *testing.T) {
	body := "短段 ✨\n\n" + strings.Repeat("字", HardLimitChars) + "\n\n短段尾部。"
	runes := []rune(body)
	chunks := ChunkMarkdown(body)
	if len(chunks) != 4 {
		t.Fatalf("chunks: got %d, want 4", len(chunks))
	}
	end := 0
	for _, chunk := range chunks {
		if chunk.CharStart != end || chunk.CharEnd > len(runes) {
			t.Fatalf("chunk %d: invalid offset range [%d, %d) after offset %d", chunk.Index, chunk.CharStart, chunk.CharEnd, end)
		}
		if got := strings.TrimSpace(string(runes[chunk.CharStart:chunk.CharEnd])); got != strings.TrimSpace(chunk.Content) {
			t.Fatalf("chunk %d does not match its original text", chunk.Index)
		}
		end = chunk.CharEnd
	}
}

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
		"短段 ✨\n\n" + strings.Repeat("字", HardLimitChars) + "\n\n短段尾部。",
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
