package library

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/transcripts"
)

const (
	meetingPackVersion  = 1
	meetingPackMaxBytes = 256 * 1024 * 1024
)

type MeetingPack struct {
	FileName    string   `json:"fileName"`
	NoteID      string   `json:"noteId"`
	Data        []byte   `json:"data"`
	Minutes     int      `json:"minutes"`
	Transcripts int      `json:"transcripts"`
	Attachments []string `json:"attachments"`
	Skipped     []string `json:"skipped,omitempty"`
}

type meetingPackManifest struct {
	Version     int      `json:"version"`
	GeneratedAt int64    `json:"generatedAt"`
	NoteID      string   `json:"noteId"`
	Title       string   `json:"title"`
	Files       []string `json:"files"`
	Attachments []string `json:"attachments"`
	Skipped     []string `json:"skipped,omitempty"`
}

func formatPackTime(ms int64) string {
	if ms < 0 {
		ms = 0
	}
	totalSeconds := ms / 1000
	return fmt.Sprintf("%02d:%02d:%02d", totalSeconds/3600, (totalSeconds%3600)/60, totalSeconds%60)
}

// BuildMeetingPack 把一篇会议笔记打包成可分享的 zip：笔记正文、各音源最新转写、
// 关联纪要产物与正文引用的媒体附件。只读操作；超过总大小上限的附件记入 skipped 并跳过。
func (l *Library) BuildMeetingPack(ctx context.Context, noteID string, now int64) (MeetingPack, error) {
	noteID = strings.TrimSpace(noteID)
	if noteID == "" {
		return MeetingPack{}, errors.New("导出会议包需要 noteId")
	}
	note, err := l.get(ctx, noteID)
	if err != nil {
		return MeetingPack{}, err
	}
	if note == nil || note.Deleted {
		return MeetingPack{}, errors.New("笔记不存在或已在回收站")
	}
	var manifest meetingPackManifest
	manifest.Version = meetingPackVersion
	manifest.GeneratedAt = now
	manifest.NoteID = noteID
	manifest.Title = note.Title

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	writeEntry := func(name string, data []byte) error {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}

	// 1. 笔记正文
	noteMarkdown := "# " + strings.TrimSpace(note.Title) + "\n\n" + note.Body
	if err := writeEntry("note.md", []byte(noteMarkdown)); err != nil {
		return MeetingPack{}, errors.New("写入笔记正文失败")
	}
	manifest.Files = append(manifest.Files, "note.md")

	// 2. 正文引用的媒体附件（识别音频/图片/文档/笔迹）
	paths := meeting.ExtractAttachmentPaths(note.Body)
	var totalBytes int64
	attachmentIndex := 0
	for _, rel := range paths {
		info, statErr := os.Stat(filepath.Join(l.dir, filepath.FromSlash(rel)))
		if statErr != nil || !info.Mode().IsRegular() {
			manifest.Skipped = append(manifest.Skipped, rel)
			continue
		}
		if totalBytes+info.Size() > meetingPackMaxBytes {
			manifest.Skipped = append(manifest.Skipped, rel)
			continue
		}
		data, readErr := os.ReadFile(filepath.Join(l.dir, filepath.FromSlash(rel)))
		if readErr != nil {
			manifest.Skipped = append(manifest.Skipped, rel)
			continue
		}
		entryName := "attachments/" + rel
		if err := writeEntry(entryName, data); err != nil {
			return MeetingPack{}, errors.New("写入附件失败")
		}
		manifest.Files = append(manifest.Files, entryName)
		manifest.Attachments = append(manifest.Attachments, rel)
		totalBytes += int64(len(data))
		attachmentIndex++
		// 对音频附件按最新转写导出
		if strings.HasPrefix(rel, "media/audio/") {
			latest, err := transcripts.LatestRun(ctx, l.db, noteID, rel)
			if err != nil {
				return MeetingPack{}, err
			}
			if latest == nil {
				continue
			}
			segments, err := transcripts.Segments(ctx, l.db, noteID, rel, latest.Rev)
			if err != nil {
				return MeetingPack{}, err
			}
			var transcript strings.Builder
			transcript.WriteString("# 转写 · " + rel + "\n\n")
			transcript.WriteString(fmt.Sprintf("- 模型：%s · 语言：%s · 版本：r%d · 时长：%s\n\n", latest.Model, latest.Lang, latest.Rev, formatPackTime(latest.AudioMs)))
			for _, seg := range segments {
				line := fmt.Sprintf("[%s-%s] ", formatPackTime(seg.StartMs), formatPackTime(seg.EndMs))
				if speaker := strings.TrimSpace(seg.Speaker); speaker != "" {
					line += speaker + "："
				}
				line += strings.TrimSpace(seg.Text)
				transcript.WriteString(line)
				transcript.WriteString("\n")
			}
			transcriptName := fmt.Sprintf("transcripts/%02d-%s.md", attachmentIndex, SafeExportFileName(filepath.Base(rel)))
			if err := writeEntry(transcriptName, []byte(transcript.String())); err != nil {
				return MeetingPack{}, errors.New("写入转写失败")
			}
			manifest.Files = append(manifest.Files, transcriptName)
		}
	}

	// 3. 关联的会议纪要产物（不依赖附件引用，按 source_note_ids 过滤）
	allArtifacts, err := artifacts.List(ctx, l.db, 500, 0)
	if err != nil {
		return MeetingPack{}, err
	}
	minutesCount := 0
	for _, artifact := range allArtifacts {
		linked := false
		for _, sourceID := range artifact.SourceNoteIDs {
			if sourceID == noteID {
				linked = true
				break
			}
		}
		if !linked || artifact.ArtifactType != "meeting_minutes" {
			continue
		}
		minutesCount++
		content := "# " + artifact.Title + "\n\n" +
			"<!-- template=" + artifact.Template + " model=" + artifact.Model + " basedOn=" + artifact.BasedOn + " generatedAt=" + fmt.Sprintf("%d", artifact.GeneratedAt) + " -->\n\n" +
			artifact.ContentMarkdown + "\n"
		name := fmt.Sprintf("minutes/%02d-%s.md", minutesCount, SafeExportFileName(artifact.ID))
		if err := writeEntry(name, []byte(content)); err != nil {
			return MeetingPack{}, errors.New("写入纪要失败")
		}
		manifest.Files = append(manifest.Files, name)
	}

	// 4. 清单
	manifestData, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return MeetingPack{}, errors.New("会议包清单序列化失败")
	}
	if err := writeEntry("manifest.json", manifestData); err != nil {
		return MeetingPack{}, errors.New("写入会议包清单失败")
	}
	transcriptCount := 0
	for _, name := range manifest.Files {
		if strings.HasPrefix(name, "transcripts/") {
			transcriptCount++
		}
	}
	// README 放最后写（内容依赖计数）
	var readme strings.Builder
	readme.WriteString("# " + strings.TrimSpace(note.Title) + "\n\n")
	readme.WriteString(fmt.Sprintf("- 生成时间：%d\n- 转写：%d 份\n- 纪要：%d 份\n- 附件：%d 个\n", now, transcriptCount, minutesCount, len(manifest.Attachments)))
	if len(manifest.Skipped) > 0 {
		readme.WriteString("- 未纳入附件：" + strings.Join(manifest.Skipped, "、") + "\n")
	}
	if err := writeEntry("README.md", []byte(readme.String())); err != nil {
		return MeetingPack{}, errors.New("写入会议包说明失败")
	}
	manifest.Files = append(manifest.Files, "README.md")
	if err := writer.Close(); err != nil {
		return MeetingPack{}, errors.New("打包会议包失败")
	}
	fileName := SafeExportFileName(note.Title)
	if fileName == "" {
		fileName = "meeting"
	}
	return MeetingPack{
		FileName: fileName + "-会议包.zip", NoteID: noteID, Data: archive.Bytes(),
		Minutes: minutesCount, Transcripts: transcriptCount,
		Attachments: manifest.Attachments, Skipped: manifest.Skipped,
	}, nil
}
