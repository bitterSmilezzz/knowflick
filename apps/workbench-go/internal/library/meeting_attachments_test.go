package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/artifacts"
	"knowflick.local/workbench-go/internal/meeting"
	"knowflick.local/workbench-go/internal/taskqueue"
)

func seedMeetingAttachment(t *testing.T, lib *Library, materialID, path, title, rawText string) {
	t.Helper()
	now := int64(1500)
	// 写入真实媒体文件，便于后续导出测试验证附件字节被收集。
	if err := os.MkdirAll(filepath.Join(lib.dir, filepath.Dir(path)), 0o755); err != nil {
		t.Fatalf("创建媒体目录失败：%v", err)
	}
	if err := os.WriteFile(filepath.Join(lib.dir, path), []byte("attachment-bytes-"+materialID), 0o644); err != nil {
		t.Fatalf("写入媒体文件失败：%v", err)
	}
	if _, err := lib.db.ExecContext(context.Background(),
		`INSERT INTO materials (id, source_type, title, raw_text, content_hash, media_path, media_size_bytes, metadata_json, inbox_status, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		materialID, "document", title, rawText, "hash-"+materialID, path, len(rawText), `{"mime":"application/pdf"}`, "inbox", now, now); err != nil {
		t.Fatalf("写入附件素材失败：%v", err)
	}
}

func TestMeetingMinutesHandlerAggregatesNoteAttachments(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	body := "会议笔记\n![白板](media/image/board.png)\n[议程文档](media/document/agenda.pdf)\n[不存在](media/document/missing.pdf)"
	if _, err := lib.Upsert(ctx, Note{ID: "meeting-attach", Title: "评审会", Body: body}, 0, 1000); err != nil {
		t.Fatalf("创建会议笔记失败：%v", err)
	}
	seedMeetingAttachment(t, lib, "mat-agenda", "media/document/agenda.pdf", "评审议程", "议程要点：先评审接口，再评审排期。")
	seedMeetingAttachment(t, lib, "mat-board", "media/image/board.png", "白板照片", "白板文字：接口契约 v2。")
	var gotUser string
	handler := lib.MeetingMinutesHandler(func(_ context.Context, _, user string) (string, error) {
		gotUser = user
		return "## 纪要\n- 先评审接口", nil
	}, func() time.Time { return time.UnixMilli(9000) })
	// 没有转写、只有附件时也能生成纪要（文档内容进入提示词）。
	err = handler(ctx, taskqueue.Job{Payload: meeting.MinutesPayload(meeting.MinutesJobPayload{
		NoteID: "meeting-attach", TemplateID: meeting.TemplateStructured, Model: "fake-model",
	})}, func(int, string) {})
	if err != nil {
		t.Fatalf("附件聚合生成纪要失败：%v", err)
	}
	for _, want := range []string{"附件：评审议程", "议程要点：先评审接口", "附件：白板照片", "白板文字：接口契约 v2"} {
		if !strings.Contains(gotUser, want) {
			t.Fatalf("prompt 缺少附件内容 %q：\n%s", want, gotUser)
		}
	}
	if strings.Contains(gotUser, "missing.pdf") {
		t.Fatalf("不存在的附件不应进入 prompt：\n%s", gotUser)
	}
	list, err := artifacts.List(ctx, lib.db, 10, 0)
	if err != nil || len(list) != 1 || list[0].ArtifactType != "meeting_minutes" || !strings.Contains(list[0].ContentMarkdown, "先评审接口") {
		t.Fatalf("纪要产物不符：%+v %v", list, err)
	}
}
