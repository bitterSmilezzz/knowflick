package meeting

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/asr"
	"knowflick.local/workbench-go/internal/taskqueue"
	"knowflick.local/workbench-go/internal/transcripts"
)

const JobKindTranscribe = "meeting.transcribe"

type TranscribeJobPayload struct {
	NoteID    string `json:"noteId"`
	AudioPath string `json:"audioPath"`
	SourceRef string `json:"sourceRef"`
	Model     string `json:"model"`
}

func TranscribePayload(p TranscribeJobPayload) string {
	encoded, _ := json.Marshal(p)
	return string(encoded)
}

// TranscribeFunc 抽象语音转写调用（生产接本地 whisper 或用户自配云端 ASR，测试用假实现）。
type TranscribeFunc func(ctx context.Context, audioPath, model string) (asr.Result, error)

// TranscribeHandler 返回 meeting.transcribe 任务处理器：
// 调转写 → 写入 transcripts 新版本。ASR 返回带时间戳的分段时逐段保存；否则退化为覆盖 0..audioMs 的单段。
func TranscribeHandler(db *sql.DB, transcribe TranscribeFunc, now func() time.Time) taskqueue.Handler {
	if now == nil {
		now = time.Now
	}
	return func(ctx context.Context, job taskqueue.Job, report func(int, string)) error {
		if transcribe == nil {
			return errors.New("缺少转写实现")
		}
		var payload TranscribeJobPayload
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil {
			return errors.New("meeting.transcribe 载荷无效")
		}
		noteID := strings.TrimSpace(payload.NoteID)
		audioPath := strings.TrimSpace(payload.AudioPath)
		if noteID == "" {
			return errors.New("meeting.transcribe 需要 noteId")
		}
		if audioPath == "" {
			return errors.New("meeting.transcribe 需要 audioPath")
		}
		sourceRef := strings.TrimSpace(payload.SourceRef)
		if sourceRef == "" {
			sourceRef = audioPath
		}
		model := strings.TrimSpace(payload.Model)
		report(10, "开始转写会议音频")
		result, err := transcribe(ctx, audioPath, model)
		if err != nil {
			return err
		}
		text := strings.TrimSpace(result.Text)
		if text == "" {
			return errors.New("转写没有产出文本，音频已保留")
		}
		report(70, "保存转写结果")
		audioMs := result.AudioMS
		if audioMs <= 0 {
			audioMs = 1
		}
		savedModel := model
		if savedModel == "" {
			savedModel = strings.TrimSpace(result.Model)
		}
		segments := make([]transcripts.SegmentInput, 0, len(result.Segments))
		for _, seg := range result.Segments {
			segText := strings.TrimSpace(seg.Text)
			if segText == "" {
				continue
			}
			start, end := seg.StartMs, seg.EndMs
			if start < 0 {
				start = 0
			}
			if end < start {
				end = start
			}
			segments = append(segments, transcripts.SegmentInput{StartMs: start, EndMs: end, Text: segText})
		}
		if len(segments) == 0 {
			segments = []transcripts.SegmentInput{{StartMs: 0, EndMs: audioMs, Text: text}}
		}
		run, err := transcripts.Save(ctx, db, transcripts.SaveInput{
			NoteID: noteID, SourceRef: sourceRef, Model: savedModel, AudioMs: result.AudioMS,
			Segments: segments,
		}, now().UnixMilli())
		if err != nil {
			return err
		}
		report(100, "转写已完成并保存")
		_ = run
		return nil
	}
}
