package mediapipe

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func samplePNG(t *testing.T, width, height int, transparent bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			alpha := uint8(255)
			if transparent && (x+y)%2 == 0 {
				alpha = 0
			}
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 255 / width), G: uint8(y * 255 / height), B: 128, A: alpha})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buffer.Bytes()
}

func TestThumbnailJPEGScalesToMaxSideAndEncodes(t *testing.T) {
	source := samplePNG(t, 800, 600, false)
	thumb, err := ThumbnailJPEG(source, 200)
	if err != nil {
		t.Fatalf("thumbnail: %v", err)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(thumb))
	if err != nil || format != "jpeg" || config.Width != 200 || config.Height != 150 {
		t.Fatalf("thumbnail config: %dx%d format=%s err=%v", config.Width, config.Height, format, err)
	}
	// 横图按最长边缩放；竖图与默认值同理。
	portrait := samplePNG(t, 300, 900, false)
	thumbPortrait, err := ThumbnailJPEG(portrait, 100)
	if err != nil {
		t.Fatalf("portrait thumbnail: %v", err)
	}
	pConfig, _, _ := image.DecodeConfig(bytes.NewReader(thumbPortrait))
	if pConfig.Height != 100 || pConfig.Width != 33 {
		t.Fatalf("portrait thumbnail: %dx%d", pConfig.Width, pConfig.Height)
	}
	// 小图不放大。
	small := samplePNG(t, 40, 20, false)
	thumbSmall, err := ThumbnailJPEG(small, 0)
	if err != nil {
		t.Fatalf("small thumbnail: %v", err)
	}
	sConfig, _, _ := image.DecodeConfig(bytes.NewReader(thumbSmall))
	if sConfig.Width != 40 || sConfig.Height != 20 {
		t.Fatalf("small image should keep size: %dx%d", sConfig.Width, sConfig.Height)
	}
	// 默认边长：640x320 → 320x160。
	wide := samplePNG(t, 640, 320, false)
	thumbWide, err := ThumbnailJPEG(wide, 0)
	if err != nil {
		t.Fatalf("default thumbnail: %v", err)
	}
	wConfig, _, _ := image.DecodeConfig(bytes.NewReader(thumbWide))
	if wConfig.Width != 320 || wConfig.Height != 160 {
		t.Fatalf("default side: %dx%d", wConfig.Width, wConfig.Height)
	}
	// 透明像素按白底合成，仍能正常编码。
	if _, err := ThumbnailJPEG(samplePNG(t, 64, 64, true), 32); err != nil {
		t.Fatalf("transparent thumbnail: %v", err)
	}
}

func TestThumbnailJPEGRejectsBadInputs(t *testing.T) {
	if _, err := ThumbnailJPEG(nil, 100); err == nil {
		t.Fatal("empty data should fail")
	}
	if _, err := ThumbnailJPEG([]byte("not an image"), 100); err == nil {
		t.Fatal("garbage should fail")
	}
	source := samplePNG(t, 20, 20, false)
	for _, side := range []int{-1, 4, MaxThumbnailSide + 1} {
		if _, err := ThumbnailJPEG(source, side); err == nil {
			t.Fatalf("invalid maxSide %d should fail", side)
		}
	}
	// 截断的 PNG：尺寸头可读但内容解码失败。
	if _, err := ThumbnailJPEG(source[:len(source)/2], 10); err == nil {
		t.Fatal("truncated image should fail")
	}
}
