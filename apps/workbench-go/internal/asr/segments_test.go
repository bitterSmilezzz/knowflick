package asr

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseWhisperTimestamp(t *testing.T) {
	for raw, want := range map[string]int64{
		"00:00:00,000": 0,
		"00:01:05,500": 65500,
		"01:02:03.4":   3723400,
		"00:00:01,05":  1050,
	} {
		got, ok := parseWhisperTimestamp(raw)
		if !ok || got != want {
			t.Fatalf("parseWhisperTimestamp(%q) = %d,%v want %d", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"", "abc", "aa:bb:cc"} {
		if _, ok := parseWhisperTimestamp(raw); ok {
			t.Fatalf("invalid timestamp accepted: %q", raw)
		}
	}
}

func TestReadWhisperJSONSegments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.json")
	content := `{"transcription":[
		{"offsets":{"from":0,"to":1500},"text":" 第一段 "},
		{"offsets":{"from":1500,"to":1500},"timestamps":{"from":"00:00:03,000","to":"00:00:05,250"},"text":"时间戳回退"},
		{"offsets":{"from":0,"to":0},"text":"   "},
		{"offsets":{"from":6000,"to":5000},"text":"倒序钳制"}
	]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	segments, err := readWhisperJSON(path)
	if err != nil {
		t.Fatalf("readWhisperJSON: %v", err)
	}
	if len(segments) != 3 {
		t.Fatalf("segments = %+v", segments)
	}
	if segments[0].StartMs != 0 || segments[0].EndMs != 1500 || segments[0].Text != "第一段" {
		t.Fatalf("segment 0: %+v", segments[0])
	}
	if segments[1].StartMs != 3000 || segments[1].EndMs != 5250 || segments[1].Text != "时间戳回退" {
		t.Fatalf("segment 1: %+v", segments[1])
	}
	if segments[2].StartMs != 6000 || segments[2].EndMs != 6000 {
		t.Fatalf("segment 2 clamp: %+v", segments[2])
	}
	if _, err := readWhisperJSON(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing json should fail")
	}
	if err := os.WriteFile(path, []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readWhisperJSON(path); err == nil {
		t.Fatal("invalid json should fail")
	}
}

func TestTranscribeUsesWhisperJSONSegments(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake whisper-cli shell script test skipped on windows")
	}
	dir := t.TempDir()
	modelPath := filepath.Join(dir, "model.bin")
	if err := os.WriteFile(modelPath, []byte("fake model"), 0o644); err != nil {
		t.Fatal(err)
	}
	wavPath := filepath.Join(dir, "audio.wav")
	samples := make([]int16, 32000) // 采样率 16k → 2000ms
	writeWAV(t, wavPath, samples)
	binDir := filepath.Join(dir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -of) out="$2"; shift 2;;
    *) shift;;
  esac
done
printf '第一句\n第二句\n' > "$out.txt"
cat > "$out.json" <<'JSON'
{"transcription":[
  {"offsets":{"from":0,"to":900},"text":"第一句"},
  {"offsets":{"from":900,"to":2000},"text":"第二句"}
]}
JSON
`
	if err := os.WriteFile(filepath.Join(binDir, "whisper-cli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	result, err := Transcribe(context.Background(), modelPath, wavPath, "tiny")
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if result.Text != "第一句\n第二句" || result.AudioMS != 2000 || result.Model != "tiny" {
		t.Fatalf("result: %+v", result)
	}
	if len(result.Segments) != 2 || result.Segments[0].StartMs != 0 || result.Segments[0].EndMs != 900 ||
		result.Segments[1].StartMs != 900 || result.Segments[1].EndMs != 2000 || result.Segments[1].Text != "第二句" {
		t.Fatalf("segments: %+v", result.Segments)
	}

	// 只有 txt、没有 json 时回退全文（仍然返回结果，不分段）。
	scriptNoJSON := `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -of) out="$2"; shift 2;;
    *) shift;;
  esac
done
printf '只有全文\n' > "$out.txt"
`
	if err := os.WriteFile(filepath.Join(binDir, "whisper-cli"), []byte(scriptNoJSON), 0o755); err != nil {
		t.Fatal(err)
	}
	fallback, err := Transcribe(context.Background(), modelPath, wavPath, "tiny")
	if err != nil || strings.TrimSpace(fallback.Text) != "只有全文" || len(fallback.Segments) != 0 {
		t.Fatalf("fallback result: %+v err=%v", fallback, err)
	}

	// 只有 json、没有 txt 时用分段拼出全文。
	scriptJSONOnly := `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -of) out="$2"; shift 2;;
    *) shift;;
  esac
done
cat > "$out.json" <<'JSON'
{"transcription":[{"offsets":{"from":0,"to":500},"text":"仅 JSON 一"},{"offsets":{"from":500,"to":1000},"text":"仅 JSON 二"}]}
JSON
`
	if err := os.WriteFile(filepath.Join(binDir, "whisper-cli"), []byte(scriptJSONOnly), 0o755); err != nil {
		t.Fatal(err)
	}
	jsonOnly, err := Transcribe(context.Background(), modelPath, wavPath, "tiny")
	if err != nil || jsonOnly.Text != "仅 JSON 一\n仅 JSON 二" || len(jsonOnly.Segments) != 2 {
		t.Fatalf("json-only result: %+v err=%v", jsonOnly, err)
	}
}
