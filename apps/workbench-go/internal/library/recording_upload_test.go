package library

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/media"
)

func TestRecordingChunkUploadResumeAndFinalize(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	uploadID := "rec-upload-12345"
	part0 := []byte("webm-header-part-0")
	part1 := []byte("webm-body-part-1")
	part2 := []byte("webm-tail-part-2")
	if _, err := lib.UploadRecordingChunk(ctx, uploadID, "audio/webm;codecs=opus", 0, part0); err != nil {
		t.Fatalf("上传分片0失败：%v", err)
	}
	if _, err := lib.UploadRecordingChunk(ctx, uploadID, "audio/webm", 1, part1); err != nil {
		t.Fatalf("上传分片1失败：%v", err)
	}
	// 同序号重传幂等覆盖。
	if _, err := lib.UploadRecordingChunk(ctx, uploadID, "audio/webm", 1, part1); err != nil {
		t.Fatalf("重传分片1失败：%v", err)
	}
	// 缺分片时合并必须失败且保留分片目录，便于补传后重试。
	if _, err := lib.FinalizeRecordingUpload(ctx, uploadID, "audio/webm", 3); err == nil {
		t.Fatal("缺分片应失败")
	}
	if _, err := os.Stat(filepath.Join(lib.dir, recordingUploadDirName, uploadID, "000000.part")); err != nil {
		t.Fatalf("失败后应保留分片：%v", err)
	}
	count, err := lib.UploadRecordingChunk(ctx, uploadID, "audio/webm", 2, part2)
	if err != nil || count != 3 {
		t.Fatalf("补传分片2失败：count=%d err=%v", count, err)
	}
	relative, err := lib.FinalizeRecordingUpload(ctx, uploadID, "audio/webm", 3)
	if err != nil {
		t.Fatalf("合并失败：%v", err)
	}
	if relative == "" || filepath.Ext(relative) != ".webm" {
		t.Fatalf("合并路径不符：%q", relative)
	}
	data, err := media.Read(lib.dir, relative)
	if err != nil || !bytes.Equal(data, append(append(append([]byte{}, part0...), part1...), part2...)) {
		t.Fatalf("合并内容不符：%q err=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(lib.dir, recordingUploadDirName, uploadID)); !os.IsNotExist(err) {
		t.Fatalf("合并成功后应清理分片目录：%v", err)
	}
}

func TestRecordingChunkUploadValidation(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	for name, run := range map[string]func() error{
		"短上传ID": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "short", "audio/webm", 0, []byte("x"))
			return err
		},
		"路径穿越ID": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "../escape-12345", "audio/webm", 0, []byte("x"))
			return err
		},
		"非法格式": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "upload-123456", "text/plain", 0, []byte("x"))
			return err
		},
		"空分片": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "upload-123456", "audio/webm", 0, nil)
			return err
		},
		"负序号": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "upload-123456", "audio/webm", -1, []byte("x"))
			return err
		},
		"超大分片": func() error {
			_, err := lib.UploadRecordingChunk(ctx, "upload-123456", "audio/webm", 0, make([]byte, maxRecordingChunkBytes+1))
			return err
		},
		"非法总数":   func() error { _, err := lib.FinalizeRecordingUpload(ctx, "upload-123456", "audio/webm", 0); return err },
		"无效格式合并": func() error { _, err := lib.FinalizeRecordingUpload(ctx, "upload-123456", "text/plain", 1); return err },
	} {
		if err := run(); err == nil {
			t.Fatalf("%s 应报错", name)
		}
	}
	// 未完成上传的列表与丢弃。
	if _, err := lib.UploadRecordingChunk(ctx, "pending-123456", "audio/ogg;codecs=opus", 0, []byte("partial")); err != nil {
		t.Fatal(err)
	}
	pending, err := lib.ListRecordingUploads(ctx)
	if err != nil || len(pending) != 1 || pending[0].UploadID != "pending-123456" || pending[0].Chunks != 1 || pending[0].Mime != "audio/ogg" || pending[0].TotalBytes != 7 {
		t.Fatalf("pending uploads: %+v err=%v", pending, err)
	}
	if err := lib.DiscardRecordingUpload(ctx, "pending-123456"); err != nil {
		t.Fatalf("discard: %v", err)
	}
	pending, err = lib.ListRecordingUploads(ctx)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending after discard: %+v err=%v", pending, err)
	}
	if err := lib.DiscardRecordingUpload(ctx, "../escape-12345"); err == nil {
		t.Fatal("invalid upload id discard should fail")
	}
	// 合并失败不能越权读到目录外文件。
	if _, err := lib.UploadRecordingChunk(ctx, "upload-123456", "audio/webm", 0, []byte("x")); err != nil {
		t.Fatal(err)
	}
}
