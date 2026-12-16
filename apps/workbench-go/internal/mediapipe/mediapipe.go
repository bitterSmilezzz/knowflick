// Package mediapipe 提供媒体管线中可测试的纯逻辑：长音频分段规划、转码参数构造与配额计算（WP-03）。
// 真正的进程执行仍由宿主负责（ffmpeg 等外部工具），本包不直接启动进程。
package mediapipe

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type AudioChunk struct {
	Index   int   `json:"index"`
	StartMs int64 `json:"startMs"`
	EndMs   int64 `json:"endMs"`
}

type AudioPlan struct {
	TotalMs    int64        `json:"totalMs"`
	ChunkMs    int64        `json:"chunkMs"`
	ChunkCount int          `json:"chunkCount"`
	Chunks     []AudioChunk `json:"chunks"`
}

// PlanAudioChunks 把一段音频按不超过 maxChunkMs 切成连续分段（最后一段可更短）。
func PlanAudioChunks(totalMs, maxChunkMs int64) (AudioPlan, error) {
	if totalMs <= 0 {
		return AudioPlan{}, errors.New("音频总时长必须大于 0")
	}
	if maxChunkMs <= 0 {
		return AudioPlan{}, errors.New("分段时长必须大于 0")
	}
	plan := AudioPlan{TotalMs: totalMs, ChunkMs: maxChunkMs, Chunks: []AudioChunk{}}
	index := 0
	for start := int64(0); start < totalMs; start += maxChunkMs {
		end := start + maxChunkMs
		if end > totalMs {
			end = totalMs
		}
		plan.Chunks = append(plan.Chunks, AudioChunk{Index: index, StartMs: start, EndMs: end})
		index++
	}
	plan.ChunkCount = len(plan.Chunks)
	return plan, nil
}

type AudioEncodeOptions struct {
	BitrateKbps int
	SampleRate  int
	Channels    int
}

func (o AudioEncodeOptions) withDefaults() AudioEncodeOptions {
	if o.BitrateKbps == 0 {
		o.BitrateKbps = 64
	}
	if o.SampleRate == 0 {
		o.SampleRate = 16000
	}
	if o.Channels == 0 {
		o.Channels = 1
	}
	return o
}

func validateEncodeOptions(opts AudioEncodeOptions) (AudioEncodeOptions, error) {
	opts = opts.withDefaults()
	if opts.BitrateKbps < 8 || opts.BitrateKbps > 256 {
		return opts, errors.New("音频码率必须在 8 到 256 kbps 之间")
	}
	if opts.Channels < 1 || opts.Channels > 2 {
		return opts, errors.New("音频声道数必须为 1 或 2")
	}
	if opts.SampleRate < 8000 || opts.SampleRate > 48000 {
		return opts, errors.New("音频采样率必须在 8000 到 48000 Hz 之间")
	}
	return opts, nil
}

func audioCodecFor(output string) (string, error) {
	ext := strings.ToLower(filepath.Ext(output))
	switch ext {
	case ".ogg", ".opus", ".webm":
		return "libopus", nil
	case ".m4a", ".aac":
		return "aac", nil
	default:
		return "", fmt.Errorf("不支持的音频输出格式：%s", ext)
	}
}

// FFmpegAudioArgs 构造语音转码（Opus/AAC，单声道）的 ffmpeg 参数数组（不经 shell，避免注入）。
func FFmpegAudioArgs(input, output string, opts AudioEncodeOptions) ([]string, error) {
	input = strings.TrimSpace(input)
	output = strings.TrimSpace(output)
	if input == "" || output == "" {
		return nil, errors.New("转码需要输入与输出路径")
	}
	opts, err := validateEncodeOptions(opts)
	if err != nil {
		return nil, err
	}
	codec, err := audioCodecFor(output)
	if err != nil {
		return nil, err
	}
	args := []string{
		"-nostdin", "-y", "-loglevel", "error",
		"-i", input,
		"-vn",
		"-ac", fmt.Sprintf("%d", opts.Channels),
		"-ar", fmt.Sprintf("%d", opts.SampleRate),
		"-c:a", codec,
		"-b:a", fmt.Sprintf("%dk", opts.BitrateKbps),
		output,
	}
	return args, nil
}

type QuotaStatus struct {
	UsedBytes      int64 `json:"usedBytes"`
	LimitBytes     int64 `json:"limitBytes"`
	RemainingBytes int64 `json:"remainingBytes"`
	Exceeded       bool  `json:"exceeded"`
}

// QuotaUsage 计算媒体配额状态；limitBytes <= 0 表示不限额（Exceeded=false，Remaining=-1）。
func QuotaUsage(usedBytes, limitBytes int64) QuotaStatus {
	if usedBytes < 0 {
		usedBytes = 0
	}
	status := QuotaStatus{UsedBytes: usedBytes, LimitBytes: limitBytes, RemainingBytes: -1}
	if limitBytes <= 0 {
		return status
	}
	status.RemainingBytes = limitBytes - usedBytes
	if status.RemainingBytes < 0 {
		status.RemainingBytes = 0
		status.Exceeded = true
	}
	return status
}
