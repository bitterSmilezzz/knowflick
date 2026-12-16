package main

import (
	"context"
	"errors"

	"knowflick.local/workbench-go/internal/library"
)

// TriggerMediaTranscode 入队一次库内音频转码任务（输出相对路径如 media/audio/out.ogg）。
func (s *PreviewService) TriggerMediaTranscode(ctx context.Context, generation int, inputPath, outputPath string, bitrateKbps, sampleRate, channels int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return "", errors.New("请重新打开资料库")
	}
	if !s.writable {
		return "", errors.New("当前是只读模式，请先点「启用编辑」")
	}
	return s.current.EnqueueMediaTranscode(ctx, library.TranscodeJobPayload{
		InputPath: inputPath, OutputPath: outputPath,
		BitrateKbps: bitrateKbps, SampleRate: sampleRate, Channels: channels,
	})
}
