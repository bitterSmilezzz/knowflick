package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/media"
)

const (
	maxRecordingChunkBytes = 8 * 1024 * 1024
	maxRecordingChunks     = 200000
	recordingUploadDirName = "recording-uploads"
)

func validRecordingUploadID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			continue
		}
		return false
	}
	return true
}

func normalizeRecordingMime(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("录音格式无效")
	}
	contentType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return "", errors.New("录音格式无效")
	}
	switch contentType {
	case "audio/webm", "audio/ogg", "audio/mp4", "audio/wav", "audio/mpeg":
		return contentType, nil
	default:
		return "", errors.New("暂不支持该录音格式")
	}
}

func (l *Library) recordingUploadPath(uploadID string) (string, error) {
	if !validRecordingUploadID(uploadID) {
		return "", errors.New("录音上传标识无效")
	}
	root, err := filepath.Abs(l.dir)
	if err != nil {
		return "", errors.New("资料库目录无效")
	}
	dir := filepath.Join(root, recordingUploadDirName, uploadID)
	if !strings.HasPrefix(dir, filepath.Join(root, recordingUploadDirName)+string(os.PathSeparator)) {
		return "", errors.New("录音上传目录无效")
	}
	return dir, nil
}

func recordingChunkPath(dir string, index int) string {
	return filepath.Join(dir, fmt.Sprintf("%06d.part", index))
}

// UploadRecordingChunk 保存一个录音分片（同一 uploadID 下按 index 幂等覆盖）：
// 分片落在库内 recording-uploads/<id>/，供断点续传与中断恢复；最终由 FinalizeRecordingUpload 合并。
func (l *Library) UploadRecordingChunk(ctx context.Context, uploadID, mimeType string, index int, data []byte) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	if _, err := normalizeRecordingMime(mimeType); err != nil {
		return 0, err
	}
	if index < 0 || index >= maxRecordingChunks {
		return 0, errors.New("录音分片序号无效")
	}
	if len(data) == 0 {
		return 0, errors.New("录音分片内容为空")
	}
	if len(data) > maxRecordingChunkBytes {
		return 0, errors.New("单个录音分片超过 8 MB 上限")
	}
	dir, err := l.recordingUploadPath(uploadID)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, errors.New("无法创建录音分片目录")
	}
	temp := recordingChunkPath(dir, index) + ".tmp"
	if err := os.WriteFile(temp, data, 0o644); err != nil {
		return 0, errors.New("无法写入录音分片")
	}
	if err := os.Rename(temp, recordingChunkPath(dir, index)); err != nil {
		_ = os.Remove(temp)
		return 0, errors.New("无法保存录音分片")
	}
	contentType, _ := normalizeRecordingMime(mimeType)
	if meta, marshalErr := json.Marshal(map[string]string{"mime": contentType}); marshalErr == nil {
		_ = os.WriteFile(filepath.Join(dir, "meta.json"), meta, 0o644)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, errors.New("无法读取录音分片列表")
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".part") {
			count++
		}
	}
	return count, nil
}

// FinalizeRecordingUpload 按序号 0..totalChunks-1 合并录音分片为库内音频附件，成功后清理分片目录；
// 缺片/空片会明确失败并保留已有分片以便重试。
func (l *Library) FinalizeRecordingUpload(ctx context.Context, uploadID, mimeType string, totalChunks int) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	contentType, err := normalizeRecordingMime(mimeType)
	if err != nil {
		return "", err
	}
	if totalChunks <= 0 || totalChunks > maxRecordingChunks {
		return "", errors.New("录音分片总数无效")
	}
	dir, err := l.recordingUploadPath(uploadID)
	if err != nil {
		return "", err
	}
	var total int64
	for index := 0; index < totalChunks; index++ {
		info, statErr := os.Stat(recordingChunkPath(dir, index))
		if statErr != nil || !info.Mode().IsRegular() {
			return "", fmt.Errorf("录音缺少第 %d 个分片，请重试上传", index)
		}
		if info.Size() <= 0 || info.Size() > maxRecordingChunkBytes {
			return "", fmt.Errorf("录音第 %d 个分片大小无效", index)
		}
		total += info.Size()
		if total > media.MaxAudio {
			return "", errors.New("录音超过 64 MB 上限，请降低码率或分段录制")
		}
	}
	buffer := make([]byte, 0, total)
	for index := 0; index < totalChunks; index++ {
		file, openErr := os.Open(recordingChunkPath(dir, index))
		if openErr != nil {
			return "", fmt.Errorf("无法读取录音第 %d 个分片", index)
		}
		part, readErr := io.ReadAll(io.LimitReader(file, maxRecordingChunkBytes+1))
		closeErr := file.Close()
		if readErr != nil || closeErr != nil || len(part) == 0 {
			return "", fmt.Errorf("无法读取录音第 %d 个分片", index)
		}
		buffer = append(buffer, part...)
	}
	relative, err := l.SaveAttachmentBytes(l.dir, "audio", contentType, buffer)
	if err != nil {
		return "", err
	}
	_ = os.RemoveAll(dir)
	return relative, nil
}

// RecordingUploadInfo 是磁盘上未完成录音上传的摘要（应用重启后可恢复合并）。
type RecordingUploadInfo struct {
	UploadID   string `json:"uploadId"`
	Chunks     int    `json:"chunks"`
	TotalBytes int64  `json:"totalBytes"`
	Mime       string `json:"mime"`
	UpdatedAt  int64  `json:"updatedAt"`
}

// ListRecordingUploads 列出库内尚未合并的录音分片上传（按最近更新时间倒序）。
func (l *Library) ListRecordingUploads(ctx context.Context) ([]RecordingUploadInfo, error) {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, errors.New("无法打开资料库目录")
	}
	defer root.Close()
	uploadsRoot := filepath.Join(l.dir, recordingUploadDirName)
	entries, err := os.ReadDir(uploadsRoot)
	if errors.Is(err, os.ErrNotExist) {
		return []RecordingUploadInfo{}, nil
	}
	if err != nil {
		return nil, errors.New("无法读取录音上传目录")
	}
	out := make([]RecordingUploadInfo, 0)
	for _, entry := range entries {
		if !entry.IsDir() || !validRecordingUploadID(entry.Name()) {
			continue
		}
		dir := filepath.Join(uploadsRoot, entry.Name())
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		info := RecordingUploadInfo{UploadID: entry.Name(), Mime: "audio/webm"}
		var newest int64
		if metaData, metaErr := os.ReadFile(filepath.Join(dir, "meta.json")); metaErr == nil {
			var meta struct {
				Mime string `json:"mime"`
			}
			if json.Unmarshal(metaData, &meta) == nil && strings.TrimSpace(meta.Mime) != "" {
				if normalized, mimeErr := normalizeRecordingMime(meta.Mime); mimeErr == nil {
					info.Mime = normalized
				}
			}
		}
		for _, file := range files {
			if file.IsDir() || !strings.HasSuffix(file.Name(), ".part") {
				continue
			}
			fileInfo, statErr := file.Info()
			if statErr != nil {
				continue
			}
			info.Chunks++
			info.TotalBytes += fileInfo.Size()
			if modified := fileInfo.ModTime().UnixMilli(); modified > newest {
				newest = modified
			}
		}
		if info.Chunks == 0 {
			continue
		}
		info.UpdatedAt = newest
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].UploadID < out[j].UploadID
	})
	return out, nil
}

// DiscardRecordingUpload 丢弃未完成的录音分片上传（用户取消恢复时调用）。
func (l *Library) DiscardRecordingUpload(ctx context.Context, uploadID string) error {
	if !l.writable {
		return ErrReadOnly
	}
	dir, err := l.recordingUploadPath(uploadID)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dir); err != nil {
		return errors.New("无法删除未完成的录音上传")
	}
	return nil
}
