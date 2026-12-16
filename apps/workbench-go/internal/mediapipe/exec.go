package mediapipe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ExecRunner 抽象外部进程调用（默认实现为 os/exec；测试可注入假实现）。
type ExecRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

func OSExecRunner() ExecRunner {
	return func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return exec.CommandContext(ctx, name, args...).CombinedOutput()
	}
}

// TranscodeAudio 调用 ffmpeg 把输入音频转成 Opus/AAC（参数由 FFmpegAudioArgs 生成，不经 shell）。
// 输出目录不存在时自动创建；失败时保留输出尾部作为可读错误摘要（截断 300 字）。
func TranscodeAudio(ctx context.Context, input, output string, opts AudioEncodeOptions, runner ExecRunner) error {
	args, err := FFmpegAudioArgs(input, output, opts)
	if err != nil {
		return err
	}
	if runner == nil {
		runner = OSExecRunner()
	}
	if dir := filepath.Dir(output); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return errors.New("无法创建转码输出目录")
		}
	}
	out, runErr := runner(ctx, "ffmpeg", args...)
	if runErr != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		message := truncateRunes(strings.TrimSpace(string(out)), 300)
		if message != "" {
			return errors.New("音频转码失败：" + message)
		}
		return errors.New("音频转码失败")
	}
	return nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
