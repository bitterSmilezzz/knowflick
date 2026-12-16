package library

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/transcripts"
)

func TestBuildMeetingPackExportsNoteTranscriptMinutesAndAttachments(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	body := "会议笔记\n[录音](media/audio/meeting.ogg)\n![白板](media/image/board.png)\n[缺失文档](media/document/missing.pdf)"
	if _, err := lib.Upsert(ctx, Note{ID: "pack-note", Title: "产品评审会", Body: body}, 0, 1000); err != nil {
		t.Fatalf("创建笔记失败：%v", err)
	}
	seedMeetingAttachment(t, lib, "mat-audio", "media/audio/meeting.ogg", "会议录音", "")
	seedMeetingAttachment(t, lib, "mat-board", "media/image/board.png", "白板照片", "")
	if _, err := transcripts.Save(ctx, lib.db, transcripts.SaveInput{
		NoteID: "pack-note", SourceRef: "media/audio/meeting.ogg", Model: "whisper-small", Lang: "zh", AudioMs: 3_723_000,
		Segments: []transcripts.SegmentInput{
			{StartMs: 0, EndMs: 3000, Text: "先评审接口契约", Speaker: "主持"},
			{StartMs: 3661000, EndMs: 3664000, Text: "决定下周一发布"},
		},
	}, 2000); err != nil {
		t.Fatalf("保存转写失败：%v", err)
	}
	minutes := artifacts.Artifact{
		ID: "minutes-1", ArtifactType: "meeting_minutes", Title: "产品评审会 · 结构化摘要",
		ContentMarkdown: "## 结论\n- 下周一发布", SourceNoteIDs: []string{"pack-note"}, SourceCardIDs: []string{},
		Template: meeting.TemplateStructured, Model: "fake-model", BasedOn: "note:pack-note:transcript:1",
		Status: artifacts.StatusReady, GeneratedAt: 3000, CreatedAt: 3000, UpdatedAt: 3000,
	}
	if err := artifacts.Save(ctx, lib.db, minutes); err != nil {
		t.Fatalf("保存纪要失败：%v", err)
	}
	// 关联其它笔记的纪要不应混入。
	if err := artifacts.Save(ctx, lib.db, artifacts.Artifact{
		ID: "minutes-other", ArtifactType: "meeting_minutes", Title: "别处纪要", ContentMarkdown: "x",
		SourceNoteIDs: []string{"other-note"}, SourceCardIDs: []string{}, Template: meeting.TemplateStructured,
		Status: artifacts.StatusReady, CreatedAt: 3100, UpdatedAt: 3100,
	}); err != nil {
		t.Fatalf("保存无关纪要失败：%v", err)
	}
	pack, err := lib.BuildMeetingPack(ctx, "pack-note", 9000)
	if err != nil {
		t.Fatalf("打包会议包失败：%v", err)
	}
	if !strings.HasSuffix(pack.FileName, ".zip") || pack.NoteID != "pack-note" || pack.Minutes != 1 || pack.Transcripts != 1 {
		t.Fatalf("会议包回执不符：%+v", pack)
	}
	if len(pack.Attachments) != 2 || len(pack.Skipped) != 1 || pack.Skipped[0] != "media/document/missing.pdf" {
		t.Fatalf("附件/跳过清单不符：%+v", pack)
	}
	reader, err := zip.NewReader(bytes.NewReader(pack.Data), int64(len(pack.Data)))
	if err != nil {
		t.Fatalf("会议包不是合法 zip：%v", err)
	}
	files := map[string]string{}
	for _, file := range reader.File {
		if strings.Contains(file.Name, "..") || strings.HasPrefix(file.Name, "/") {
			t.Fatalf("会议包包含不安全路径：%s", file.Name)
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("打开包内文件失败：%v", err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("读取包内文件失败：%v", err)
		}
		files[file.Name] = string(data)
	}
	if !strings.Contains(files["note.md"], "# 产品评审会") || !strings.Contains(files["note.md"], "media/audio/meeting.ogg") {
		t.Fatalf("note.md 内容不符：%s", files["note.md"])
	}
	var transcriptName string
	for name := range files {
		if strings.HasPrefix(name, "transcripts/") {
			transcriptName = name
		}
	}
	if transcriptName == "" || !strings.Contains(files[transcriptName], "[00:00:00-00:00:03] 主持：先评审接口契约") ||
		!strings.Contains(files[transcriptName], "[01:01:01-01:01:04] 决定下周一发布") || !strings.Contains(files[transcriptName], "whisper-small") {
		t.Fatalf("转写文件不符：%q\n%s", transcriptName, files[transcriptName])
	}
	var minutesName string
	for name := range files {
		if strings.HasPrefix(name, "minutes/") {
			minutesName = name
		}
	}
	if minutesName == "" || !strings.Contains(files[minutesName], "下周一发布") || !strings.Contains(files[minutesName], "template=minutes.structured") {
		t.Fatalf("纪要文件不符：%q\n%s", minutesName, files[minutesName])
	}
	if len(files) != 7 {
		t.Fatalf("会议包文件数不符（期望 note/transcript/minutes/README/manifest + 2 附件）：%v", keysOf(files))
	}
	for _, want := range []string{"attachments/media/audio/meeting.ogg", "attachments/media/image/board.png", "manifest.json", "README.md"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("缺少包内文件 %s：%v", want, keysOf(files))
		}
	}
	if strings.Contains(files[strings.TrimSuffix(minutesName+"", "")], "别处纪要") {
		t.Fatal("不应包含其它笔记的纪要")
	}
	var manifest meetingPackManifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &manifest); err != nil {
		t.Fatalf("manifest.json 无法解析：%v", err)
	}
	if manifest.NoteID != "pack-note" || manifest.Title != "产品评审会" || len(manifest.Attachments) != 2 || len(manifest.Skipped) != 1 {
		t.Fatalf("manifest 不符：%+v", manifest)
	}
	if !strings.Contains(files["README.md"], "转写：1 份") || !strings.Contains(files["README.md"], "纪要：1 份") || !strings.Contains(files["README.md"], "未纳入附件：media/document/missing.pdf") {
		t.Fatalf("README 不符：%s", files["README.md"])
	}
	// 缺失/空 noteID 与不存在笔记报错。
	if _, err := lib.BuildMeetingPack(ctx, "missing", 1); err == nil {
		t.Fatal("不存在笔记应报错")
	}
	if _, err := lib.BuildMeetingPack(ctx, "", 1); err == nil {
		t.Fatal("空 noteId 应报错")
	}
	_ = time.Now
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
