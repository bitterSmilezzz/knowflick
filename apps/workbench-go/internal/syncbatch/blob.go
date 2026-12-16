package syncbatch

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
)

const (
	DefaultChunkSize = 4 * 1024 * 1024
	MaxChunkSize     = 16 * 1024 * 1024
	MaxChunkCount    = 4096
)

type BlobChunk struct {
	Index  int    `json:"index"`
	Offset int64  `json:"offset"`
	Length int64  `json:"length"`
	SHA256 string `json:"sha256"`
}

type ChunkData struct {
	Chunk BlobChunk
	Data  []byte
}

// SplitBlob 按固定大小把媒体字节切成分块清单（每块带偏移/长度/SHA-256），用于断点续传与校验。
func SplitBlob(data []byte, chunkSize int) ([]BlobChunk, error) {
	if len(data) == 0 {
		return nil, errors.New("媒体内容不能为空")
	}
	if chunkSize == 0 {
		chunkSize = DefaultChunkSize
	}
	if chunkSize < 0 {
		return nil, errors.New("分块大小不能为负")
	}
	if chunkSize > MaxChunkSize {
		return nil, fmt.Errorf("分块大小不能超过 %d MB", MaxChunkSize/1024/1024)
	}
	count := (len(data) + chunkSize - 1) / chunkSize
	if count > MaxChunkCount {
		return nil, fmt.Errorf("媒体分块数量超过上限 %d", MaxChunkCount)
	}
	chunks := make([]BlobChunk, 0, count)
	for offset := 0; offset < len(data); offset += chunkSize {
		end := offset + chunkSize
		if end > len(data) {
			end = len(data)
		}
		part := data[offset:end]
		chunks = append(chunks, BlobChunk{
			Index: len(chunks), Offset: int64(offset), Length: int64(len(part)), SHA256: shaHex(part),
		})
	}
	return chunks, nil
}

// ReassembleBlob 按分块清单重组媒体字节：校验总数、索引连续、偏移连续、每块长度与 SHA-256、最终总大小。
func ReassembleBlob(totalSize int64, parts []ChunkData) ([]byte, error) {
	if totalSize <= 0 {
		return nil, errors.New("媒体总大小无效")
	}
	if len(parts) == 0 {
		return nil, errors.New("媒体分块不能为空")
	}
	if len(parts) > MaxChunkCount {
		return nil, fmt.Errorf("媒体分块数量超过上限 %d", MaxChunkCount)
	}
	sorted := append([]ChunkData(nil), parts...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Chunk.Index < sorted[j].Chunk.Index })
	var buffer bytes.Buffer
	var expectedOffset int64
	for i, part := range sorted {
		if part.Chunk.Index != i {
			return nil, errors.New("媒体分块索引不连续")
		}
		if part.Chunk.Offset != expectedOffset {
			return nil, errors.New("媒体分块偏移不连续")
		}
		if int64(len(part.Data)) != part.Chunk.Length {
			return nil, errors.New("媒体分块长度不一致")
		}
		if part.Chunk.Length <= 0 || part.Chunk.Length > MaxChunkSize {
			return nil, errors.New("媒体分块大小无效")
		}
		if shaHex(part.Data) != part.Chunk.SHA256 {
			return nil, errors.New("媒体分块校验失败")
		}
		expectedOffset += part.Chunk.Length
		buffer.Write(part.Data)
	}
	if expectedOffset != totalSize || int64(buffer.Len()) != totalSize {
		return nil, errors.New("媒体分块总大小与清单不一致")
	}
	return buffer.Bytes(), nil
}
