package mediapipe

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanAudioChunks(t *testing.T) {
	// 3 小时按 5 分钟分段 → 36 段，首尾连续且最后一段结束于总时长。
	plan, err := PlanAudioChunks(10_800_000, 300_000)
	if err != nil {
		t.Fatalf("plan 3h: %v", err)
	}
	if plan.ChunkCount != 36 || len(plan.Chunks) != 36 || plan.Chunks[0].StartMs != 0 || plan.Chunks[35].EndMs != 10_800_000 {
		t.Fatalf("3h plan: %+v", plan)
	}
	for i, chunk := range plan.Chunks {
		if chunk.Index != i {
			t.Fatalf("chunk index %d != %d", chunk.Index, i)
		}
		if chunk.EndMs <= chunk.StartMs || chunk.EndMs-chunk.StartMs > 300_000 {
			t.Fatalf("bad chunk: %+v", chunk)
		}
		if i > 0 && chunk.StartMs != plan.Chunks[i-1].EndMs {
			t.Fatalf("chunk gap/overlap at %d: %+v vs %+v", i, chunk, plan.Chunks[i-1])
		}
	}
	// 不能整除的最后一段更短。
	short, err := PlanAudioChunks(650_000, 300_000)
	if err != nil || short.ChunkCount != 3 {
		t.Fatalf("short plan: %+v %v", short, err)
	}
	if short.Chunks[2].StartMs != 600_000 || short.Chunks[2].EndMs != 650_000 {
		t.Fatalf("last short chunk: %+v", short.Chunks[2])
	}
	for _, bad := range [][2]int64{{0, 1000}, {-1, 1000}, {1000, 0}, {1000, -5}} {
		if _, err := PlanAudioChunks(bad[0], bad[1]); err == nil {
			t.Fatalf("invalid plan args accepted: %v", bad)
		}
	}
}

func TestFFmpegAudioArgs(t *testing.T) {
	args, err := FFmpegAudioArgs("/in/audio.wav", "/out/audio.ogg", AudioEncodeOptions{})
	if err != nil {
		t.Fatalf("opus args: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"-c:a libopus", "-b:a 64k", "-ac 1", "-ar 16000", "-i /in/audio.wav", "/out/audio.ogg"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("opus args missing %q: %s", want, joined)
		}
	}
	if strings.Contains(joined, "libopus") && strings.Contains(joined, "aac") {
		t.Fatalf("unexpected codec mix: %s", joined)
	}
	m4a, err := FFmpegAudioArgs("/in.wav", "/out.M4A", AudioEncodeOptions{BitrateKbps: 96, Channels: 2, SampleRate: 44100})
	if err != nil {
		t.Fatalf("aac args: %v", err)
	}
	joined = strings.Join(m4a, " ")
	for _, want := range []string{"-c:a aac", "-b:a 96k", "-ac 2", "-ar 44100"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("aac args missing %q: %s", want, joined)
		}
	}
	for _, bad := range []struct {
		in, out string
		opts    AudioEncodeOptions
	}{
		{"", "/out.ogg", AudioEncodeOptions{}},
		{"/in.wav", "", AudioEncodeOptions{}},
		{"/in.wav", "/out.mp3", AudioEncodeOptions{}},
		{"/in.wav", "/out.ogg", AudioEncodeOptions{BitrateKbps: 4}},
		{"/in.wav", "/out.ogg", AudioEncodeOptions{BitrateKbps: 999}},
		{"/in.wav", "/out.ogg", AudioEncodeOptions{Channels: 3}},
		{"/in.wav", "/out.ogg", AudioEncodeOptions{SampleRate: 4000}},
	} {
		if _, err := FFmpegAudioArgs(bad.in, bad.out, bad.opts); err == nil {
			t.Fatalf("invalid transcode args accepted: %+v", bad)
		}
	}
}

func TestQuotaUsage(t *testing.T) {
	unlimited := QuotaUsage(1000, 0)
	if unlimited.Exceeded || unlimited.RemainingBytes != -1 || unlimited.UsedBytes != 1000 {
		t.Fatalf("unlimited quota: %+v", unlimited)
	}
	normal := QuotaUsage(400, 1000)
	if normal.Exceeded || normal.RemainingBytes != 600 {
		t.Fatalf("normal quota: %+v", normal)
	}
	exact := QuotaUsage(1000, 1000)
	if exact.Exceeded || exact.RemainingBytes != 0 {
		t.Fatalf("exact quota: %+v", exact)
	}
	over := QuotaUsage(1200, 1000)
	if !over.Exceeded || over.RemainingBytes != 0 {
		t.Fatalf("over quota: %+v", over)
	}
	negative := QuotaUsage(-5, 100)
	if negative.UsedBytes != 0 || negative.Exceeded || negative.RemainingBytes != 100 {
		t.Fatalf("negative used: %+v", negative)
	}
}

func TestTranscodeAudioRunner(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "nested", "out.ogg")
	var gotName string
	var gotArgs []string
	runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		gotName = name
		gotArgs = append([]string(nil), args...)
		return nil, nil
	}
	if err := TranscodeAudio(context.Background(), "/in/audio.wav", output, AudioEncodeOptions{BitrateKbps: 48}, runner); err != nil {
		t.Fatalf("transcode: %v", err)
	}
	if gotName != "ffmpeg" || len(gotArgs) == 0 {
		t.Fatalf("runner call: name=%q args=%v", gotName, gotArgs)
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "-b:a 48k") || !strings.Contains(joined, output) {
		t.Fatalf("runner args: %s", joined)
	}
	if info, err := os.Stat(filepath.Dir(output)); err != nil || !info.IsDir() {
		t.Fatalf("output dir not created: %v", err)
	}

	// runner 失败时带输出摘要。
	failing := func(context.Context, string, ...string) ([]byte, error) {
		return []byte("  invalid data found  "), errors.New("exit status 1")
	}
	err := TranscodeAudio(context.Background(), "/in.wav", filepath.Join(dir, "out.m4a"), AudioEncodeOptions{}, failing)
	if err == nil || !strings.Contains(err.Error(), "音频转码失败") || !strings.Contains(err.Error(), "invalid data found") {
		t.Fatalf("transcode failure err: %v", err)
	}
	// 参数非法时不调用 runner。
	called := false
	if err := TranscodeAudio(context.Background(), "", output, AudioEncodeOptions{}, func(context.Context, string, ...string) ([]byte, error) {
		called = true
		return nil, nil
	}); err == nil || called {
		t.Fatalf("invalid args should fail before runner: called=%v err=%v", called, err)
	}
	// 上下文取消返回 ctx 错误。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := TranscodeAudio(ctx, "/in.wav", filepath.Join(dir, "x.ogg"), AudioEncodeOptions{}, func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, ctx.Err()
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel err: %v", err)
	}
}
