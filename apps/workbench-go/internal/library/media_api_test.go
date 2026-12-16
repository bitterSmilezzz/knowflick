package library

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/blobstore"
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 90, A: 255})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func TestMediaUsageThumbnailAndDerivedCleanup(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	store, err := blobstore.New(lib.db, lib.dir)
	if err != nil {
		t.Fatalf("媒体存储失败：%v", err)
	}
	imageData := testPNG(t, 400, 200)
	imageBlob, _, err := store.Put(ctx, "image", "image/png", imageData, 100)
	if err != nil {
		t.Fatalf("写入原图失败：%v", err)
	}
	audioBlob, _, err := store.Put(ctx, "audio", "audio/ogg", []byte("audio-bytes-original"), 110)
	if err != nil {
		t.Fatalf("写入音频失败：%v", err)
	}

	thumb, err := lib.GenerateThumbnail(ctx, imageBlob.SHA256, 128, 200)
	if err != nil {
		t.Fatalf("生成缩略图失败：%v", err)
	}
	if thumb.Kind != "thumbnail" || thumb.Mime != "image/jpeg" || thumb.SHA256 == imageBlob.SHA256 || thumb.SizeBytes <= 0 {
		t.Fatalf("缩略图 blob 不符：%+v", thumb)
	}
	thumbData, err := store.Get(ctx, thumb.SHA256)
	if err != nil || !bytes.HasPrefix(thumbData, []byte{0xFF, 0xD8}) {
		t.Fatalf("缩略图不是 JPEG：%v", err)
	}
	config, _, _ := image.DecodeConfig(bytes.NewReader(thumbData))
	if config.Width != 128 || config.Height != 64 {
		t.Fatalf("缩略图尺寸不符：%dx%d", config.Width, config.Height)
	}
	// 再生成一张缩略图（不同尺寸），并给它加引用，验证清理只删未引用的派生件。
	referencedThumb, err := lib.GenerateThumbnail(ctx, imageBlob.SHA256, 64, 210)
	if err != nil {
		t.Fatalf("生成第二张缩略图失败：%v", err)
	}
	if err := store.AddRef(ctx, referencedThumb.SHA256, 220); err != nil {
		t.Fatalf("增加引用失败：%v", err)
	}
	// 一个显式派生件（未引用）。
	derived, _, err := store.Put(ctx, "derived", "application/octet-stream", []byte("transcode-derived"), 230)
	if err != nil {
		t.Fatalf("写入派生件失败：%v", err)
	}

	usage, err := lib.MediaStorageUsage(ctx, 1)
	if err != nil {
		t.Fatalf("读取用量失败：%v", err)
	}
	wantUsed := imageBlob.SizeBytes + audioBlob.SizeBytes + thumb.SizeBytes + referencedThumb.SizeBytes + derived.SizeBytes
	if usage.UsedBytes != wantUsed || usage.OriginalBytes != imageBlob.SizeBytes+audioBlob.SizeBytes ||
		usage.DerivedBytes != thumb.SizeBytes+referencedThumb.SizeBytes+derived.SizeBytes {
		t.Fatalf("用量分类不符：%+v wantUsed=%d", usage, wantUsed)
	}
	if !usage.Exceeded || usage.RemainingBytes != 0 || usage.LimitBytes != 1 {
		t.Fatalf("超限配额不符：%+v", usage)
	}
	if usage.ReclaimableCount != 2 || usage.ReclaimableBytes != thumb.SizeBytes+derived.SizeBytes {
		t.Fatalf("可清理统计不符：%+v", usage)
	}
	if len(usage.Kinds) != 4 {
		t.Fatalf("分类统计数量不符：%+v", usage.Kinds)
	}
	// 无限额配额。
	unlimited, err := lib.MediaStorageUsage(ctx, 0)
	if err != nil || unlimited.Exceeded || unlimited.RemainingBytes != -1 || unlimited.LimitBytes != 0 {
		t.Fatalf("不限额配额不符：%+v %v", unlimited, err)
	}

	cleanup, err := lib.CleanupDerivedMedia(ctx, 300)
	if err != nil {
		t.Fatalf("清理派生件失败：%v", err)
	}
	if cleanup.Removed != 2 || cleanup.FreedBytes != thumb.SizeBytes+derived.SizeBytes {
		t.Fatalf("清理回执不符：%+v", cleanup)
	}
	// 原件与有引用的派生件都还在。
	for _, sha := range []string{imageBlob.SHA256, audioBlob.SHA256, referencedThumb.SHA256} {
		if _, err := store.Get(ctx, sha); err != nil {
			t.Fatalf("清理误删了 %s：%v", sha, err)
		}
	}
	for _, sha := range []string{thumb.SHA256, derived.SHA256} {
		if _, err := store.Get(ctx, sha); err == nil {
			t.Fatalf("未引用的派生件 %s 应已清理", sha)
		}
	}
	after, _ := lib.MediaStorageUsage(ctx, 0)
	if after.DerivedBytes != referencedThumb.SizeBytes || after.ReclaimableCount != 0 || after.ReclaimableBytes != 0 {
		t.Fatalf("清理后用量不符：%+v", after)
	}
	again, err := lib.CleanupDerivedMedia(ctx, 400)
	if err != nil || again.Removed != 0 || again.FreedBytes != 0 {
		t.Fatalf("二次清理应为空操作：%+v %v", again, err)
	}

	// 错误路径：不存在的源、非法缩略图尺寸、非图片内容。
	if _, err := lib.GenerateThumbnail(ctx, strings.Repeat("0", 64), 128, 500); err == nil {
		t.Fatal("不存在的源应报错")
	}
	if _, err := lib.GenerateThumbnail(ctx, audioBlob.SHA256, 128, 500); err == nil {
		t.Fatal("非图片内容应报错")
	}
	if _, err := lib.GenerateThumbnail(ctx, imageBlob.SHA256, 4, 500); err == nil {
		t.Fatal("非法边长应报错")
	}
}
