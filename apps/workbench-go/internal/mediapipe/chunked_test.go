package mediapipe

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeChunkRunner(t *testing.T, calls *[]string, failAt int) ExecRunner {
	t.Helper()
	index := -1
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "ffmpeg" {
			t.Fatalf("unexpected runner name: %s", name)
		}
		index++
		*calls = append(*calls, strings.Join(args, " "))
		if failAt >= 0 && index == failAt {
			return []byte("simulated ffmpeg failure"), errors.New("exit status 1")
		}
		output := args[len(args)-1]
		content := "chunk-data:" + output
		if err := os.WriteFile(output, []byte(content), 0o644); err != nil {
			t.Fatalf("write fake chunk: %v", err)
		}
		return nil, nil
	}
}

func TestChunkFFmpegArgs(t *testing.T) {
	args, err := ChunkFFmpegArgs("/in/3h.m4a", AudioChunk{Index: 2, StartMs: 600_000, EndMs: 900_000}, "/out/chunk-0002.ogg", AudioEncodeOptions{BitrateKbps: 48})
	if err != nil {
		t.Fatalf("chunk args: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"-ss 600.000", "-t 300.000", "-i /in/3h.m4a", "-c:a libopus", "-b:a 48k", "-ac 1", "-ar 16000", "/out/chunk-0002.ogg"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("chunk args missing %q: %s", want, joined)
		}
	}
	for _, bad := range []struct {
		chunk AudioChunk
		out   string
	}{
		{AudioChunk{StartMs: 10, EndMs: 10}, "/out/x.ogg"},
		{AudioChunk{StartMs: -1, EndMs: 10}, "/out/x.ogg"},
		{AudioChunk{StartMs: 0, EndMs: 10}, "/out/x.mp3"},
	} {
		if _, err := ChunkFFmpegArgs("/in.m4a", bad.chunk, bad.out, AudioEncodeOptions{}); err == nil {
			t.Fatalf("invalid chunk args accepted: %+v", bad)
		}
	}
}

func TestTranscodeAudioChunkedResumesAfterFailure(t *testing.T) {
	dir := t.TempDir()
	outDir := filepath.Join(dir, "chunks")
	// 36 秒按 10 秒分段 → 4 段（最后一段 6 秒），模拟长音频。
	var calls []string
	runner := fakeChunkRunner(t, &calls, 2)
	manifest, err := TranscodeAudioChunked(context.Background(), "/in/audio.m4a", outDir, 36_000, 10_000, AudioEncodeOptions{}, ".ogg", 1000, runner)
	if err == nil || !strings.Contains(err.Error(), "音频分片 2 转码失败") {
		t.Fatalf("expected chunk 2 failure, got %v", err)
	}
	if len(calls) != 3 {
		t.Fatalf("first run should call 3 times, got %d", len(calls))
	}
	if manifest.Completed || manifest.CompletedCount() != 2 {
		t.Fatalf("partial progress: %+v", manifest)
	}
	loaded, err := LoadTranscodeManifest(outDir)
	if err != nil || loaded.CompletedCount() != 2 {
		t.Fatalf("persisted manifest: %+v %v", loaded, err)
	}

	// 第二次运行：只补做第 2、3 段（前两段跳过），并完成。
	var resumeCalls []string
	runner2 := fakeChunkRunner(t, &resumeCalls, -1)
	done, err := TranscodeAudioChunked(context.Background(), "/in/audio.m4a", outDir, 36_000, 10_000, AudioEncodeOptions{}, ".ogg", 2000, runner2)
	if err != nil {
		t.Fatalf("resume run: %v", err)
	}
	if !done.Completed || done.CompletedCount() != 4 {
		t.Fatalf("resume completion: %+v", done)
	}
	if len(resumeCalls) != 2 {
		t.Fatalf("resume should only transcode 2 chunks, got %d: %v", len(resumeCalls), resumeCalls)
	}
	for _, call := range resumeCalls {
		if !strings.Contains(call, "-ss 20.000") && !strings.Contains(call, "-ss 30.000") {
			t.Fatalf("unexpected resumed chunk args: %s", call)
		}
	}
	if !strings.Contains(resumeCalls[1], "-t 6.000") {
		t.Fatalf("last chunk duration should be 6s: %s", resumeCalls[1])
	}
	// 已完成再跑一次：不调用 ffmpeg。
	var thirdCalls []string
	again, err := TranscodeAudioChunked(context.Background(), "/in/audio.m4a", outDir, 36_000, 10_000, AudioEncodeOptions{}, ".ogg", 3000, fakeChunkRunner(t, &thirdCalls, -1))
	if err != nil || !again.Completed || len(thirdCalls) != 0 {
		t.Fatalf("completed rerun should be no-op: err=%v calls=%d manifest=%+v", err, len(thirdCalls), again)
	}
}

func TestTranscodeAudioChunkedRejectsTamperedChunkAndBadPlan(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "chunks")
	var calls []string
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 20_000, 10_000, AudioEncodeOptions{}, ".ogg", 10, fakeChunkRunner(t, &calls, -1)); err != nil {
		t.Fatalf("initial transcode: %v", err)
	}
	// 篡改第 0 片 → 续转应检测到哈希不一致并重做。
	chunkPath := filepath.Join(outDir, "chunk-0000.ogg")
	if err := os.WriteFile(chunkPath, []byte("tampered"), 0o644); err != nil {
		t.Fatalf("tamper chunk: %v", err)
	}
	var rerunCalls []string
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 20_000, 10_000, AudioEncodeOptions{}, ".ogg", 20, fakeChunkRunner(t, &rerunCalls, -1)); err != nil {
		t.Fatalf("rerun after tamper: %v", err)
	}
	if len(rerunCalls) != 1 || !strings.Contains(rerunCalls[0], "-ss 0.000") {
		t.Fatalf("tampered chunk should be re-transcoded: %v", rerunCalls)
	}

	// 参数不一致/路径/扩展名非法时拒绝。
	var noCalls []string
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 30_000, 10_000, AudioEncodeOptions{}, ".ogg", 30, fakeChunkRunner(t, &noCalls, -1)); err == nil {
		t.Fatal("changed total duration should be rejected")
	}
	if _, err := TranscodeAudioChunked(context.Background(), "", outDir, 10_000, 10_000, AudioEncodeOptions{}, ".ogg", 30, fakeChunkRunner(t, &noCalls, -1)); err == nil {
		t.Fatal("empty input should be rejected")
	}
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 30_000, 10_000, AudioEncodeOptions{}, ".mp3", 30, fakeChunkRunner(t, &noCalls, -1)); err == nil {
		t.Fatal("unsupported extension should be rejected")
	}
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 0, 10_000, AudioEncodeOptions{}, ".ogg", 30, fakeChunkRunner(t, &noCalls, -1)); err == nil {
		t.Fatal("zero duration should be rejected")
	}
}

func TestTranscodeAudioChunkedCancellationAndOutputValidation(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "cancel")
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	runner := func(_ context.Context, _ string, args ...string) ([]byte, error) {
		calls++
		if calls == 1 {
			cancel()
			return nil, errors.New("interrupted")
		}
		// 第二次模拟「成功退出但没写输出」。
		output := args[len(args)-1]
		_ = os.Remove(output)
		return nil, nil
	}
	if _, err := TranscodeAudioChunked(ctx, "/in.m4a", outDir, 20_000, 10_000, AudioEncodeOptions{}, ".ogg", 1, runner); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation error: %v", err)
	}
	manifest, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 20_000, 10_000, AudioEncodeOptions{}, ".ogg", 2, runner)
	if err == nil || !strings.Contains(err.Error(), "没有生成有效输出") {
		t.Fatalf("missing output should fail: %v", err)
	}
	if manifest.Completed {
		t.Fatalf("manifest should not be completed: %+v", manifest)
	}
	// 清单损坏/不存在时给出明确错误。
	if _, err := LoadTranscodeManifest(filepath.Join(t.TempDir(), "empty")); err == nil || !strings.Contains(err.Error(), "尚未开始") {
		t.Fatalf("missing manifest err: %v", err)
	}
	if err := os.WriteFile(manifestFilePath(outDir), []byte("{bad"), 0o644); err != nil {
		t.Fatalf("corrupt manifest: %v", err)
	}
	if _, err := LoadTranscodeManifest(outDir); err == nil || !strings.Contains(err.Error(), "损坏") {
		t.Fatalf("corrupt manifest err: %v", err)
	}
}

func TestTranscodeAudioChunkedRejectsManifestPathTampering(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "tamper-manifest")
	// 直接写一个把 File 指向目录外的清单，续转必须拒绝（不信任清单里的路径）。
	bad := ChunkedTranscodeManifest{
		Version: 1, TotalMs: 10_000, ChunkMs: 10_000, OutputExt: ".ogg",
		Chunks: []TranscodeChunk{{Index: 0, StartMs: 0, EndMs: 10_000, File: "../escape.ogg"}},
	}
	data, _ := json.Marshal(bad)
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFilePath(outDir), data, 0o644); err != nil {
		t.Fatal(err)
	}
	var calls []string
	if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 10_000, 10_000, AudioEncodeOptions{}, ".ogg", 2, fakeChunkRunner(t, &calls, -1)); err == nil || !strings.Contains(err.Error(), "不一致") {
		t.Fatalf("path tampered manifest should be rejected: %v", err)
	}

	// 清单 JSON 损坏、版本不符、输出清单参数不符都应给出明确错误。
	for name, raw := range map[string]string{
		"损坏":  "{bad",
		"版本":  `{"version":99,"totalMs":10000,"chunkMs":10000,"outputExt":".ogg","chunks":[]}`,
		"分段数": `{"version":1,"totalMs":10000,"chunkMs":10000,"outputExt":".ogg","chunks":[]}`,
	} {
		if err := os.WriteFile(manifestFilePath(outDir), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := TranscodeAudioChunked(context.Background(), "/in.m4a", outDir, 10_000, 10_000, AudioEncodeOptions{}, ".ogg", 3, fakeChunkRunner(t, &calls, -1)); err == nil {
			t.Fatalf("corrupt manifest %s should be rejected", name)
		}
	}
}
