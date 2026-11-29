package main

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"time"

	"knowflick.local/workbench-go/internal/materials"
	"knowflick.local/workbench-go/internal/media"
)

// maxDocumentB64Chars 是 32 MiB 原始字节的 base64 长度上限（含 padding 余量）。
// 先于解码拒绝，避免为了判大小先分配几十 MB；解码后再按真字节复核一次。
const maxDocumentB64Chars = int64(media.MaxDocument)/3*4 + 8

// ImportDocument 导入桌面端解析过的 PDF / DOCX / PPTX：正文由前端提取，
// Go 只保存原始字节，返回规范化的素材行（含 mediaPath / fileSha256）。
func (s *PreviewService) ImportDocument(ctx context.Context, generation int, fileName, title, text, dataB64 string) (materials.Material, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil || s.generation != generation {
		return materials.Material{}, errors.New("请重新打开资料库")
	}
	if !s.writable {
		return materials.Material{}, errors.New("当前是只读模式，请先点「启用编辑」")
	}
	if int64(len(dataB64)) > maxDocumentB64Chars {
		return materials.Material{}, errors.New("文档超过 32 MiB 上限")
	}
	data, err := base64.StdEncoding.DecodeString(dataB64)
	if err != nil {
		return materials.Material{}, errors.New("文档数据无效，无法解码")
	}
	return s.current.ImportDocument(ctx, filepath.Dir(s.path), fileName, title, text, data, time.Now().UnixMilli())
}
