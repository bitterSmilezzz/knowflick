package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/syncback"
	"knowflick.local/workbench-go/internal/syncbatch"
)

// 媒体 blob 通道（同步 v2）：内容寻址、按块上传、可断点续传、每块 SHA-256 校验。
// 远端对象命名（扁平、无路径分隔符，兼容各 WebDAV/S3 适配器）：
//
//	blob-<sha>-part-<index>-<chunkSHA前16位>  分块数据
//	blob-<sha>-manifest.json                  清单（所有分块上传成功后才写）
const (
	blobObjectPrefix = "blob-"
	blobPartMarker   = "-part-"
	blobManifestSuf  = "-manifest.json"
	blobManifestVer  = 1
	// DefaultBlobChunkSize 与 syncbatch.DefaultChunkSize 对齐（4 MiB）。
	DefaultBlobChunkSize = syncbatch.DefaultChunkSize
)

type RemoteBlobManifest struct {
	Version   int                   `json:"version"`
	SHA256    string                `json:"sha256"`
	Size      int64                 `json:"size"`
	Mime      string                `json:"mime,omitempty"`
	Kind      string                `json:"kind,omitempty"`
	ChunkSize int                   `json:"chunkSize"`
	Chunks    []syncbatch.BlobChunk `json:"chunks"`
}

type BlobPushResult struct {
	Blobs          int      `json:"blobs"`
	UploadedChunks int      `json:"uploadedChunks"`
	SkippedChunks  int      `json:"skippedChunks"`
	Manifests      []string `json:"manifests"`
}

type BlobPullResult struct {
	Applied          int   `json:"applied"`
	Skipped          int   `json:"skipped"`
	DownloadedChunks int   `json:"downloadedChunks"`
	TotalBytes       int64 `json:"totalBytes"`
}

func blobPartName(sha string, chunk syncbatch.BlobChunk) string {
	short := chunk.SHA256
	if len(short) > 16 {
		short = short[:16]
	}
	return fmt.Sprintf("%s%s%s%05d-%s", blobObjectPrefix, sha, blobPartMarker, chunk.Index, short)
}

func blobManifestName(sha string) string {
	return blobObjectPrefix + sha + blobManifestSuf
}

func parseBlobManifestName(name string) (string, bool) {
	if !strings.HasPrefix(name, blobObjectPrefix) || !strings.HasSuffix(name, blobManifestSuf) {
		return "", false
	}
	sha := strings.TrimSuffix(strings.TrimPrefix(name, blobObjectPrefix), blobManifestSuf)
	if !isShardDigest(sha) {
		return "", false
	}
	return sha, true
}

func (l *Library) blobStore() (*blobstore.Store, error) {
	store, err := blobstore.New(l.db, l.dir)
	if err != nil {
		return nil, err
	}
	return store, nil
}

// PushMediaBlobs 把本地媒体库中的 blob 分块上传：远端已有的块跳过（断点续传/幂等），
// 所有块就绪后最后上传清单。返回跳过/上传的块数以证明重复推送不会重传。
func (l *Library) PushMediaBlobs(ctx context.Context, adapter syncback.Adapter, chunkSize int, now int64) (BlobPushResult, error) {
	result := BlobPushResult{Manifests: []string{}}
	if !l.writable {
		return result, ErrReadOnly
	}
	if chunkSize == 0 {
		chunkSize = DefaultBlobChunkSize
	}
	if chunkSize < 0 || chunkSize > syncbatch.MaxChunkSize {
		return result, errors.New("媒体分块大小超出允许范围")
	}
	store, err := l.blobStore()
	if err != nil {
		return result, err
	}
	remote, err := adapter.List(ctx, "")
	if err != nil {
		return result, errtext.Wrap("列举远端媒体清单失败", err)
	}
	existing := map[string]bool{}
	for _, ref := range remote.Objects {
		existing[ref.Name] = true
	}
	rows, err := l.db.QueryContext(ctx, "SELECT sha256 FROM media_blobs ORDER BY sha256 ASC")
	if err != nil {
		return result, errtext.Wrap("读取待同步媒体列表失败", err)
	}
	var shas []string
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			rows.Close()
			return result, errtext.Wrap("读取待同步媒体列表失败", err)
		}
		shas = append(shas, sha)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, errtext.Wrap("读取待同步媒体列表失败", err)
	}
	for _, sha := range shas {
		info, err := store.Stat(ctx, sha)
		if err != nil {
			return result, err
		}
		if info == nil {
			continue
		}
		data, err := store.Get(ctx, sha)
		if err != nil {
			return result, errtext.Wrap("读取本地媒体内容失败", err)
		}
		chunks, err := syncbatch.SplitBlob(data, chunkSize)
		if err != nil {
			return result, err
		}
		manifestName := blobManifestName(sha)
		allRemote := existing[manifestName]
		uploadedForBlob := 0
		skippedForBlob := 0
		for _, chunk := range chunks {
			name := blobPartName(sha, chunk)
			if allRemote || existing[name] {
				skippedForBlob++
				continue
			}
			part := data[chunk.Offset : chunk.Offset+chunk.Length]
			if err := adapter.Upload(ctx, syncback.ObjectRef{Name: name}, part); err != nil {
				return result, err
			}
			existing[name] = true
			uploadedForBlob++
		}
		manifest := RemoteBlobManifest{
			Version: blobManifestVer, SHA256: sha, Size: info.SizeBytes, Mime: info.Mime, Kind: info.Kind,
			ChunkSize: chunkSize, Chunks: chunks,
		}
		manifestData, err := json.Marshal(manifest)
		if err != nil {
			return result, errors.New("媒体清单序列化失败")
		}
		if !allRemote {
			if err := adapter.Upload(ctx, syncback.ObjectRef{Name: manifestName}, manifestData); err != nil {
				return result, err
			}
			existing[manifestName] = true
			result.Manifests = append(result.Manifests, manifestName)
		}
		result.Blobs++
		result.UploadedChunks += uploadedForBlob
		result.SkippedChunks += skippedForBlob
	}
	return result, nil
}

// PullMediaBlobs 拉取远端媒体清单并按块重组校验后写入本地内容寻址库：
// 本地已有的 blob 跳过（不重复下载），缺失块或校验不一致会明确失败。
func (l *Library) PullMediaBlobs(ctx context.Context, adapter syncback.Adapter, now int64) (BlobPullResult, error) {
	var result BlobPullResult
	if !l.writable {
		return result, ErrReadOnly
	}
	store, err := l.blobStore()
	if err != nil {
		return result, err
	}
	page, err := adapter.List(ctx, "")
	if err != nil {
		return result, errtext.Wrap("列举远端媒体清单失败", err)
	}
	for _, ref := range page.Objects {
		sha, ok := parseBlobManifestName(ref.Name)
		if !ok {
			continue
		}
		raw, err := adapter.Download(ctx, ref)
		if errors.Is(err, syncback.ErrNotFound) {
			result.Skipped++
			continue
		}
		if err != nil {
			return result, err
		}
		var manifest RemoteBlobManifest
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return result, fmt.Errorf("远端媒体清单 %s 不是合法 JSON", ref.Name)
		}
		if manifest.Version != blobManifestVer || manifest.SHA256 != sha || manifest.Size <= 0 || len(manifest.Chunks) == 0 {
			return result, fmt.Errorf("远端媒体清单 %s 内容无效", ref.Name)
		}
		if existing, statErr := store.Stat(ctx, sha); statErr == nil && existing != nil {
			if _, getErr := store.Get(ctx, sha); getErr == nil {
				result.Skipped++
				continue
			}
		}
		parts := make([]syncbatch.ChunkData, 0, len(manifest.Chunks))
		for _, chunk := range manifest.Chunks {
			partName := blobPartName(sha, chunk)
			partData, downloadErr := adapter.Download(ctx, syncback.ObjectRef{Name: partName})
			if errors.Is(downloadErr, syncback.ErrNotFound) {
				return result, fmt.Errorf("远端媒体 %s 缺少分块 %d", sha, chunk.Index)
			}
			if downloadErr != nil {
				return result, downloadErr
			}
			parts = append(parts, syncbatch.ChunkData{Chunk: chunk, Data: partData})
			result.DownloadedChunks++
		}
		data, err := syncbatch.ReassembleBlob(manifest.Size, parts)
		if err != nil {
			return result, errtext.Wrap("重组远端媒体失败", err)
		}
		stored, created, err := store.Put(ctx, manifest.Kind, manifest.Mime, data, now)
		if err != nil {
			return result, err
		}
		if stored.SHA256 != sha {
			return result, fmt.Errorf("远端媒体 %s 的内容摘要与清单不一致", sha)
		}
		if created {
			result.Applied++
		} else {
			result.Skipped++
		}
		result.TotalBytes += int64(len(data))
	}
	return result, nil
}
