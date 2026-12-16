package mediapipe

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
)

const (
	MinThumbnailSide      = 16
	MaxThumbnailSide      = 2048
	DefaultThumbnailSide  = 320
	maxThumbnailSourcePix = 50_000_000
)

// ThumbnailJPEG 把图片字节缩放为最长边不超过 maxSide 的 JPEG 缩略图（面积平均缩放，避免锯齿）。
// 解码前先读尺寸头：像素数过大的图片直接拒绝，防止图片炸弹耗尽内存。
func ThumbnailJPEG(data []byte, maxSide int) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("生成缩略图需要图片内容")
	}
	if maxSide == 0 {
		maxSide = DefaultThumbnailSide
	}
	if maxSide < MinThumbnailSide || maxSide > MaxThumbnailSide {
		return nil, fmt.Errorf("缩略图边长必须在 %d 到 %d 像素之间", MinThumbnailSide, MaxThumbnailSide)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("无法识别图片格式，不能生成缩略图")
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New("图片尺寸无效")
	}
	if int64(config.Width)*int64(config.Height) > maxThumbnailSourcePix {
		return nil, errors.New("图片像素过大，拒绝生成缩略图")
	}
	_ = format
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("图片内容损坏，无法解码")
	}
	bounds := source.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, errors.New("图片尺寸无效")
	}
	dstW, dstH := srcW, srcH
	if srcW > maxSide || srcH > maxSide {
		if srcW >= srcH {
			dstW = maxSide
			dstH = srcH * maxSide / srcW
			if dstH < 1 {
				dstH = 1
			}
		} else {
			dstH = maxSide
			dstW = srcW * maxSide / srcH
			if dstW < 1 {
				dstW = 1
			}
		}
	}
	thumb := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	if dstW == srcW && dstH == srcH {
		for y := 0; y < srcH; y++ {
			for x := 0; x < srcW; x++ {
				thumb.Set(x, y, source.At(bounds.Min.X+x, bounds.Min.Y+y))
			}
		}
	} else {
		// 面积平均：每个目标像素覆盖源图对应矩形区域，逐通道求均值。
		for dy := 0; dy < dstH; dy++ {
			y0 := dy * srcH / dstH
			y1 := (dy + 1) * srcH / dstH
			if y1 <= y0 {
				y1 = y0 + 1
			}
			if y1 > srcH {
				y1 = srcH
			}
			for dx := 0; dx < dstW; dx++ {
				x0 := dx * srcW / dstW
				x1 := (dx + 1) * srcW / dstW
				if x1 <= x0 {
					x1 = x0 + 1
				}
				if x1 > srcW {
					x1 = srcW
				}
				var r, g, b, a, count uint64
				for sy := y0; sy < y1; sy++ {
					for sx := x0; sx < x1; sx++ {
						pr, pg, pb, pa := source.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
						r += uint64(pr >> 8)
						g += uint64(pg >> 8)
						b += uint64(pb >> 8)
						a += uint64(pa >> 8)
						count++
					}
				}
				if count == 0 {
					count = 1
				}
				// 透明像素按白底合成，避免缩略图出现黑块。
				alpha := float64(a) / float64(count) / 255.0
				blend := func(channel uint64) uint8 {
					value := float64(channel)/float64(count)*alpha + 255.0*(1-alpha)
					if value > 255 {
						value = 255
					}
					return uint8(value + 0.5)
				}
				thumb.SetRGBA(dx, dy, color.RGBA{R: blend(r), G: blend(g), B: blend(b), A: 255})
			}
		}
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, thumb, &jpeg.Options{Quality: 82}); err != nil {
		return nil, errors.New("缩略图编码失败")
	}
	return out.Bytes(), nil
}
