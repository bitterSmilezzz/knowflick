package mediapipe

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestPocMediaChunkedTranscode3h 是 P-03 的真实 ffmpeg 3 小时音频实测（默认跳过，避免 CI 依赖 ffmpeg）。
// 运行方式：KF_POC_MEDIA_DIR=<含 source-3h.ogg 的目录> go test ./internal/mediapipe -run TestPocMedia -v
func TestPocMediaChunkedTranscode3h(t *testing.T) {
	dir := strings.TrimSpace(os.Getenv("KF_POC_MEDIA_DIR"))
	if dir == "" {
		t.Skip("未设置 KF_POC_MEDIA_DIR，跳过真实 3h 音频 PoC")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("本机没有 ffmpeg，跳过真实 3h 音频 PoC")
	}
	input := filepath.Join(dir, "source-3h.ogg")
	if _, err := os.Stat(input); err != nil {
		t.Fatalf("缺少 3h 测试音频 %s：%v", input, err)
	}
	const totalMs = int64(3 * 60 * 60 * 1000)
	const chunkMs = int64(10 * 60 * 1000)
	outDir := filepath.Join(dir, "chunks")
	_ = os.RemoveAll(outDir)

	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	manifest, err := TranscodeAudioChunked(context.Background(), input, outDir, totalMs, chunkMs, AudioEncodeOptions{BitrateKbps: 32}, ".ogg", time.Now().UnixMilli(), nil)
	elapsed := time.Since(start)
	runtime.ReadMemStats(&after)
	if err != nil {
		t.Fatalf("3h chunked transcode: %v", err)
	}
	if !manifest.Completed || manifest.CompletedCount() != 18 || len(manifest.Chunks) != 18 {
		t.Fatalf("3h manifest: completed=%v count=%d chunks=%d", manifest.Completed, manifest.CompletedCount(), len(manifest.Chunks))
	}
	var totalBytes int64
	for _, chunk := range manifest.Chunks {
		totalBytes += chunk.SizeBytes
		if chunk.SizeBytes <= 0 {
			t.Fatalf("chunk %d empty", chunk.Index)
		}
	}
	// 用 ffprobe 累加各分片时长，确认 3 小时音频没有缺口。
	if probe, err := exec.LookPath("ffprobe"); err == nil {
		var totalSeconds float64
		for _, chunk := range manifest.Chunks {
			cmd := exec.Command(probe, "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", filepath.Join(outDir, chunk.File))
			out, probeErr := cmd.Output()
			if probeErr != nil {
				t.Fatalf("ffprobe chunk %d: %v", chunk.Index, probeErr)
			}
			seconds, parseErr := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
			if parseErr != nil {
				t.Fatalf("ffprobe duration chunk %d: %q", chunk.Index, string(out))
			}
			totalSeconds += seconds
		}
		if totalSeconds < 10795 || totalSeconds > 10801 {
			t.Fatalf("sum of chunk durations = %.2fs, want ~10800s", totalSeconds)
		}
		t.Logf("ffprobe 分片时长合计 %.2fs（18 片）", totalSeconds)
	}
	// 模拟断点续转：删掉一片再跑，只应补做该片。
	if err := os.Remove(filepath.Join(outDir, "chunk-0005.ogg")); err != nil {
		t.Fatalf("remove chunk for resume: %v", err)
	}
	resumeStart := time.Now()
	resumed, err := TranscodeAudioChunked(context.Background(), input, outDir, totalMs, chunkMs, AudioEncodeOptions{BitrateKbps: 32}, ".ogg", time.Now().UnixMilli(), nil)
	resumeElapsed := time.Since(resumeStart)
	if err != nil || !resumed.Completed || resumed.CompletedCount() != 18 {
		t.Fatalf("resume failed: %v completed=%v count=%d", err, resumed.Completed, resumed.CompletedCount())
	}
	t.Logf("P-03 3h 分片转码：耗时 %.2fs，输出 %d 字节，清单/哈希校验通过；Go 堆分配增量 %.2f MB；断点补单片耗时 %.2fs",
		elapsed.Seconds(), totalBytes, float64(after.TotalAlloc-before.TotalAlloc)/1024/1024, resumeElapsed.Seconds())
}
