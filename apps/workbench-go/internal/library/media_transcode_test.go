package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMediaTranscodeHandlerAndEnqueue(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	if err := os.MkdirAll(filepath.Join(lib.dir, "media", "audio"), 0o755); err != nil {
		t.Fatalf("创建媒体目录失败：%v", err)
	}
	inputRel := "media/audio/in.wav"
	if err := os.WriteFile(filepath.Join(lib.dir, inputRel), []byte("wav-bytes"), 0o644); err != nil {
		t.Fatalf("写入假音频失败：%v", err)
	}

	// 入队并领取任务。
	jobID, err := lib.EnqueueMediaTranscode(ctx, TranscodeJobPayload{
		InputPath: inputRel, OutputPath: "media/audio/out.ogg", BitrateKbps: 48,
	})
	if err != nil || jobID == "" {
		t.Fatalf("入队转码失败：%q %v", jobID, err)
	}
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatalf("队列失败：%v", err)
	}
	job, err := queue.Claim(ctx, "w")
	if err != nil || job == nil || job.Kind != JobKindMediaTranscode || job.ID != jobID {
		t.Fatalf("领取转码任务不符：%+v %v", job, err)
	}
	var gotName string
	var gotArgs []string
	handler := lib.MediaTranscodeHandler(func(_ context.Context, name string, args ...string) ([]byte, error) {
		gotName = name
		gotArgs = append([]string(nil), args...)
		// 模拟 ffmpeg 产出文件。
		_ = os.WriteFile(filepath.Join(lib.dir, "media", "audio", "out.ogg"), []byte("ogg"), 0o644)
		return nil, nil
	}, nil)
	var lastReport string
	if err := handler(ctx, *job, func(_ int, message string) { lastReport = message }); err != nil {
		t.Fatalf("转码 handler 失败：%v", err)
	}
	if gotName != "ffmpeg" || !strings.Contains(strings.Join(gotArgs, " "), "-b:a 48k") {
		t.Fatalf("ffmpeg 调用不符：name=%q args=%v", gotName, gotArgs)
	}
	if !strings.Contains(lastReport, "转码完成") {
		t.Fatalf("回执不符：%q", lastReport)
	}
	if _, err := os.Stat(filepath.Join(lib.dir, "media", "audio", "out.ogg")); err != nil {
		t.Fatalf("输出文件应存在：%v", err)
	}

	// 路径安全与输入校验：绝对路径、穿越路径、缺失文件、非法扩展名都拒绝。
	for i, payload := range []TranscodeJobPayload{
		{InputPath: "/etc/passwd", OutputPath: "media/audio/out.ogg"},
		{InputPath: "../outside.wav", OutputPath: "media/audio/out.ogg"},
		{InputPath: inputRel, OutputPath: "../outside.ogg"},
		{InputPath: "media/audio/missing.wav", OutputPath: "media/audio/out.ogg"},
		{InputPath: inputRel, OutputPath: "media/audio/out.mp3"},
	} {
		if _, err := lib.EnqueueMediaTranscode(ctx, payload); err == nil {
			t.Fatalf("非法转码入队 %d 应被拒绝", i)
		}
	}
	// 只读库拒绝。
	path := filepath.Join(t.TempDir(), "ro.db")
	writable, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("创建只读库失败：%v", err)
	}
	_ = writable.Close()
	ro, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("只读打开失败：%v", err)
	}
	defer func() { _ = ro.Close() }()
	if _, err := ro.EnqueueMediaTranscode(ctx, TranscodeJobPayload{InputPath: inputRel, OutputPath: "media/audio/x.ogg"}); err != ErrReadOnly {
		t.Fatalf("只读库应拒绝：%v", err)
	}
}
