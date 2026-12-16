package main

import (
	"context"
	"encoding/base64"
	"errors"
	"time"
)

// MeetingPackExport 是会议笔记包导出的前端可传输形状（base64 字节交给保存对话框）。
type MeetingPackExport struct {
	FileName    string   `json:"fileName"`
	DataBase64  string   `json:"dataBase64"`
	Minutes     int      `json:"minutes"`
	Transcripts int      `json:"transcripts"`
	Attachments []string `json:"attachments"`
	Skipped     []string `json:"skipped,omitempty"`
}

// ExportMeetingPack 生成会议笔记包（正文 + 转写 + 纪要 + 附件）并返回 base64 内容。
func (s *PreviewService) ExportMeetingPack(ctx context.Context, generation int, noteID string) (MeetingPackExport, error) {
	s.mu.RLock()
	lib := s.current
	gen := s.generation
	s.mu.RUnlock()
	if lib == nil || gen != generation {
		return MeetingPackExport{}, errors.New("请重新打开资料库")
	}
	pack, err := lib.BuildMeetingPack(ctx, noteID, time.Now().UnixMilli())
	if err != nil {
		return MeetingPackExport{}, err
	}
	return MeetingPackExport{
		FileName: pack.FileName, DataBase64: base64.StdEncoding.EncodeToString(pack.Data),
		Minutes: pack.Minutes, Transcripts: pack.Transcripts, Attachments: pack.Attachments, Skipped: pack.Skipped,
	}, nil
}
