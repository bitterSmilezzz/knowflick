package library

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/mediapipe"
	"knowflick.local/workbench-go/internal/taskqueue"
)

const JobKindMediaTranscode = "media.transcode"

type TranscodeJobPayload struct {
	InputPath   string `json:"inputPath"`
	OutputPath  string `json:"outputPath"`
	BitrateKbps int    `json:"bitrateKbps"`
	SampleRate  int    `json:"sampleRate"`
	Channels    int    `json:"channels"`
}

func TranscodePayload(p TranscodeJobPayload) string {
	encoded, _ := json.Marshal(p)
	return string(encoded)
}

// resolveLibraryRelative 把相对资料库目录的路径限制在库目录内，拒绝绝对路径与 .. 穿越。
func (l *Library) resolveLibraryRelative(relative string) (string, error) {
	relative = strings.TrimSpace(relative)
	if relative == "" {
		return "", errors.New("需要相对资料库的文件路径")
	}
	if filepath.IsAbs(relative) {
		return "", errors.New("只能使用资料库内的相对路径")
	}
	cleaned := filepath.Clean(relative)
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", errors.New("路径不能离开资料库目录")
	}
	return filepath.Join(l.dir, cleaned), nil
}

// MediaTranscodeHandler 是 media.transcode 任务处理器：把库内音频转码为 Opus/AAC（输出目录自动创建）。
func (l *Library) MediaTranscodeHandler(runner mediapipe.ExecRunner, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if !l.writable {
			return ErrReadOnly
		}
		var payload TranscodeJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("media.transcode 载荷无效")
		}
		inputs, err := l.resolveLibraryRelative(payload.InputPath)
		if err != nil {
			return err
		}
		output, err := l.resolveLibraryRelative(payload.OutputPath)
		if err != nil {
			return err
		}
		if info, err := os.Stat(inputs); err != nil || info.IsDir() {
			return errors.New("待转码音频不存在")
		}
		if _, err := mediapipe.FFmpegAudioArgs(inputs, output, mediapipe.AudioEncodeOptions{
			BitrateKbps: payload.BitrateKbps, SampleRate: payload.SampleRate, Channels: payload.Channels,
		}); err != nil {
			return err
		}
		report(10, "开始音频转码")
		if err := mediapipe.TranscodeAudio(ctx, inputs, output, mediapipe.AudioEncodeOptions{
			BitrateKbps: payload.BitrateKbps, SampleRate: payload.SampleRate, Channels: payload.Channels,
		}, runner); err != nil {
			return err
		}
		report(100, "音频转码完成")
		return nil
	}
}

// EnqueueMediaTranscode 入队一次库内音频转码任务。
func (l *Library) EnqueueMediaTranscode(ctx context.Context, payload TranscodeJobPayload) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	inputs, err := l.resolveLibraryRelative(payload.InputPath)
	if err != nil {
		return "", err
	}
	output, err := l.resolveLibraryRelative(payload.OutputPath)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(inputs); err != nil || info.IsDir() {
		return "", errors.New("待转码音频不存在")
	}
	if _, err := mediapipe.FFmpegAudioArgs(inputs, output, mediapipe.AudioEncodeOptions{
		BitrateKbps: payload.BitrateKbps, SampleRate: payload.SampleRate, Channels: payload.Channels,
	}); err != nil {
		return "", err
	}
	queue, err := l.NewQueue(ctx)
	if err != nil {
		return "", err
	}
	job, _, err := queue.Enqueue(ctx, taskqueue.JobInput{
		Kind:     JobKindMediaTranscode,
		Priority: taskqueue.PriorityBackground,
		Payload:  TranscodePayload(payload),
	})
	if err != nil {
		return "", err
	}
	return job.ID, nil
}
