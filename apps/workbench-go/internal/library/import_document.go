package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"knowflick.local/workbench-go/internal/materials"
	"knowflick.local/workbench-go/internal/media"
)

// documentPlaceholder 是扫描件等没有文字层文档的正文占位：素材正文不能为空，
// 但这里不伪造识别结果，界面仍按「未提取到文字」展示原件。
const documentPlaceholder = "（未提取到文字，可能是扫描件；原件已保存）"

// documentMIME 只按扩展名决定类型：PDF / Word / PowerPoint，不接收调用方自报的 MIME。
func documentMIME(name string) (string, error) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".pdf":
		return "application/pdf", nil
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", nil
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation", nil
	default:
		return "", errors.New("只支持 PDF、Word（.docx）或 PowerPoint（.pptx）文档")
	}
}

// safeDocumentName 只保留文件名本身：去掉用户传来的目录段与控制字符，
// 落盘名仍由 media.Save 随机生成，元数据里的 fileName 只用于展示与同名去重。
func safeDocumentName(raw string) (string, error) {
	name := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	if name == "" || name == "." || name == ".." {
		return "", errors.New("文档文件名无效，请重新选择文件")
	}
	if len(name) > 160 {
		return "", errors.New("文档文件名过长，请重命名后再导入")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("文档文件名含有不可见字符，请重命名后再导入")
		}
	}
	return name, nil
}

// ImportDocument 导入一份文档原件：正文由前端解析后传入，Go 只保存原始字节与素材行。
// 同一份文件可重复导入（新标识、新附件），去重交给前端按 fileName + fileSha256 决定。
//
// 等价于 ImportDocumentWithSegments 且不建附件文本索引——保留旧签名是为了不打断
// 既有调用方与测试；新导入路径（带页/幻灯片分段）应走 ImportDocumentWithSegments。
func (l *Library) ImportDocument(ctx context.Context, dir, fileName, title, text string, data []byte, now int64) (materials.Material, error) {
	return l.ImportDocumentWithSegments(ctx, dir, fileName, title, text, "", data, now)
}

// ImportDocumentWithSegments 导入一份文档原件及其附件文本分段。
//
// segmentsJSON 是前端解析结果（[{kind,index,label,text}]）；空字符串 / null / [] 都合法，
// 表示没有可索引文字（扫描件），素材与原件照常保存，索引行数为 0。
//
// 素材行、素材全文索引、附件字节与附件分段索引在**同一个事务**里提交：
// 任一步失败（含分段格式无效、FTS 写入失败）都不留下可见素材，也不留孤立的索引行。
func (l *Library) ImportDocumentWithSegments(ctx context.Context, dir, fileName, title, text, segmentsJSON string, data []byte, now int64) (materials.Material, error) {
	var empty materials.Material
	if !l.writable {
		return empty, ErrReadOnly
	}
	name, err := safeDocumentName(fileName)
	if err != nil {
		return empty, err
	}
	mimeType, err := documentMIME(name)
	if err != nil {
		return empty, err
	}
	if len(data) == 0 {
		return empty, errors.New("文档内容为空，请重新选择文件")
	}
	if len(data) > media.MaxDocument {
		return empty, errors.New("文档超过 32 MiB 上限")
	}
	// 分段先校验：JSON 坏了就不该落盘，更不该先写半个素材再回滚。
	segments, err := attachmentSegments(segmentsJSON)
	if err != nil {
		return empty, err
	}
	body := text
	if strings.TrimSpace(body) == "" {
		body = documentPlaceholder
	}
	sum := sha256.Sum256(data)
	metadata, err := json.Marshal(map[string]string{
		"mime":       mimeType,
		"fileName":   name,
		"fileSha256": hex.EncodeToString(sum[:]),
	})
	if err != nil {
		return empty, err
	}
	displayTitle := strings.TrimSpace(title)
	if displayTitle == "" {
		displayTitle = strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	}
	if displayTitle == "" {
		displayTitle = name
	}
	material := ImportedMaterial{
		ID: uuid.NewString(), SourceType: "document", Title: displayTitle, RawText: body,
		MetadataJSON: string(metadata), InboxStatus: "inbox", CreatedAt: now, UpdatedAt: now,
	}
	id, relative, err := l.saveMaterialAttachmentWithSegments(ctx, material, dir, "document", mimeType, data, segments, attachmentParser(mimeType), now)
	if err != nil {
		return empty, err
	}
	contentSum := sha256.Sum256([]byte(body))
	path := relative
	return materials.Material{
		ID: id, SourceType: "document", Title: displayTitle, RawText: body,
		// 与其他 Go 写入路径（SaveImportedMaterial）一致：库内 content_hash 是正文 SHA-256。
		ContentHash: hex.EncodeToString(contentSum[:]), MediaPath: &path, MediaSizeBytes: int64(len(data)),
		MetadataJSON: string(metadata), InboxStatus: "inbox", CreatedAt: now, UpdatedAt: now,
	}, nil
}
