// Package syncbatch 定义同步 v2 的批量分片打包与媒体 blob 清单契约（WP-09）。
// 只做确定性打包/校验，不涉及传输与加密（加密仍在上传前由现有 E2EE 负责）。
package syncbatch

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const (
	ManifestVersion   = 1
	MaxEntries        = 500
	MaxUncompressed   = 64 * 1024 * 1024
	manifestEntryName = "manifest.json"
	entryPrefix       = "shards/"
)

type Entry struct {
	Name string
	Data []byte
}

type ManifestEntry struct {
	Name   string `json:"name"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

type Manifest struct {
	Version   int             `json:"version"`
	CreatedAt int64           `json:"createdAt"`
	Entries   []ManifestEntry `json:"entries"`
}

func validEntryName(name string) bool {
	if name == "" || strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

func shaHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Pack 把多条分片打包成一个确定性 zip（含 manifest.json）：条目按名字排序、重复名与不安全名拒绝。
func Pack(entries []Entry, now int64) ([]byte, Manifest, error) {
	if len(entries) == 0 {
		return nil, Manifest{}, errors.New("批量分片不能为空")
	}
	if len(entries) > MaxEntries {
		return nil, Manifest{}, fmt.Errorf("批量分片超过上限 %d 条", MaxEntries)
	}
	byName := make(map[string][]byte, len(entries))
	names := make([]string, 0, len(entries))
	total := 0
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if !validEntryName(name) {
			return nil, Manifest{}, errors.New("分片名无效：" + name)
		}
		if _, exists := byName[name]; exists {
			return nil, Manifest{}, errors.New("批量分片包含重复名字：" + name)
		}
		total += len(entry.Data)
		if total > MaxUncompressed {
			return nil, Manifest{}, errors.New("批量分片总大小超过 64 MB 上限")
		}
		byName[name] = entry.Data
		names = append(names, name)
	}
	sort.Strings(names)
	manifest := Manifest{Version: ManifestVersion, CreatedAt: now, Entries: make([]ManifestEntry, 0, len(names))}
	for _, name := range names {
		data := byName[name]
		manifest.Entries = append(manifest.Entries, ManifestEntry{Name: name, Size: len(data), SHA256: shaHex(data)})
	}
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		return nil, Manifest{}, errors.New("清单序列化失败")
	}
	if err := writeZipEntry(writer, manifestEntryName, manifestData, now); err != nil {
		return nil, Manifest{}, err
	}
	for _, name := range names {
		if err := writeZipEntry(writer, entryPrefix+name, byName[name], now); err != nil {
			return nil, Manifest{}, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, Manifest{}, errors.New("批量分片打包失败")
	}
	return buffer.Bytes(), manifest, nil
}

func writeZipEntry(writer *zip.Writer, name string, data []byte, now int64) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	if now > 0 {
		header.Modified = time.UnixMilli(now).UTC()
	}
	entry, err := writer.CreateHeader(header)
	if err != nil {
		return errors.New("批量分片写入失败")
	}
	if _, err := entry.Write(data); err != nil {
		return errors.New("批量分片写入失败")
	}
	return nil
}

// Unpack 解包并校验：manifest 版本、条目数/总大小上限、条目路径白名单、每个条目的 SHA-256 与大小。
func Unpack(data []byte) ([]Entry, Manifest, error) {
	if len(data) == 0 {
		return nil, Manifest{}, errors.New("批量分片为空")
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, Manifest{}, errors.New("批量分片不是有效的 zip")
	}
	if len(reader.File) > MaxEntries+1 {
		return nil, Manifest{}, errors.New("批量分片条目数超过上限")
	}
	var manifest Manifest
	files := map[string][]byte{}
	var total int64
	for _, file := range reader.File {
		if file.UncompressedSize64 > MaxUncompressed {
			return nil, Manifest{}, errors.New("批量分片条目过大")
		}
		rc, err := file.Open()
		if err != nil {
			return nil, Manifest{}, errors.New("批量分片条目无法读取")
		}
		content, err := io.ReadAll(io.LimitReader(rc, MaxUncompressed+1))
		closeErr := rc.Close()
		if err != nil || closeErr != nil {
			return nil, Manifest{}, errors.New("批量分片条目损坏")
		}
		total += int64(len(content))
		if total > MaxUncompressed {
			return nil, Manifest{}, errors.New("批量分片总大小超过上限")
		}
		switch {
		case file.Name == manifestEntryName:
			if err := json.Unmarshal(content, &manifest); err != nil {
				return nil, Manifest{}, errors.New("批量分片清单不是合法 JSON")
			}
		case strings.HasPrefix(file.Name, entryPrefix):
			name := strings.TrimPrefix(file.Name, entryPrefix)
			if !validEntryName(name) {
				return nil, Manifest{}, errors.New("批量分片包含无效条目名")
			}
			if _, exists := files[name]; exists {
				return nil, Manifest{}, errors.New("批量分片包含重复条目")
			}
			files[name] = content
		default:
			return nil, Manifest{}, errors.New("批量分片包含未知条目")
		}
	}
	if manifest.Version != ManifestVersion {
		return nil, Manifest{}, errors.New("批量分片清单版本不受支持")
	}
	if len(manifest.Entries) == 0 || len(manifest.Entries) != len(files) {
		return nil, Manifest{}, errors.New("批量分片清单与内容数量不一致")
	}
	seen := map[string]bool{}
	entries := make([]Entry, 0, len(manifest.Entries))
	for _, item := range manifest.Entries {
		if item.Name == "" || seen[item.Name] {
			return nil, Manifest{}, errors.New("批量分片清单条目无效或重复")
		}
		content, ok := files[item.Name]
		if !ok {
			return nil, Manifest{}, errors.New("批量分片缺少清单中的条目：" + item.Name)
		}
		if len(content) != item.Size || shaHex(content) != item.SHA256 {
			return nil, Manifest{}, errors.New("批量分片条目校验失败：" + item.Name)
		}
		seen[item.Name] = true
		entries = append(entries, Entry{Name: item.Name, Data: content})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries, manifest, nil
}

type BlobRef struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Mime   string `json:"mime,omitempty"`
}

type BlobManifest struct {
	Version int       `json:"version"`
	Blobs   []BlobRef `json:"blobs"`
}

// BuildBlobManifest 校验并规范化媒体 blob 清单：SHA-256 小写 64 位十六进制、大小非负、按 SHA 排序去重。
func BuildBlobManifest(refs []BlobRef) (BlobManifest, error) {
	if len(refs) == 0 {
		return BlobManifest{}, errors.New("媒体 blob 清单不能为空")
	}
	bySHA := make(map[string]BlobRef, len(refs))
	for _, ref := range refs {
		sha := strings.ToLower(strings.TrimSpace(ref.SHA256))
		if len(sha) != 64 {
			return BlobManifest{}, errors.New("媒体 blob 校验标识无效")
		}
		if _, err := hex.DecodeString(sha); err != nil {
			return BlobManifest{}, errors.New("媒体 blob 校验标识无效")
		}
		if ref.Size < 0 {
			return BlobManifest{}, errors.New("媒体 blob 大小不能为负")
		}
		if existing, ok := bySHA[sha]; ok {
			if existing.Size != ref.Size {
				return BlobManifest{}, errors.New("同一媒体 blob 的大小不一致")
			}
			continue
		}
		bySHA[sha] = BlobRef{SHA256: sha, Size: ref.Size, Mime: strings.TrimSpace(ref.Mime)}
	}
	shas := make([]string, 0, len(bySHA))
	for sha := range bySHA {
		shas = append(shas, sha)
	}
	sort.Strings(shas)
	manifest := BlobManifest{Version: ManifestVersion, Blobs: make([]BlobRef, 0, len(shas))}
	for _, sha := range shas {
		manifest.Blobs = append(manifest.Blobs, bySHA[sha])
	}
	return manifest, nil
}

// MissingBlobs 返回本地清单中尚未在远端存在的 blob（按 SHA 排序）。
func MissingBlobs(manifest BlobManifest, hasRemote func(sha string) bool) []BlobRef {
	if hasRemote == nil {
		return append([]BlobRef(nil), manifest.Blobs...)
	}
	missing := make([]BlobRef, 0)
	for _, blob := range manifest.Blobs {
		if !hasRemote(blob.SHA256) {
			missing = append(missing, blob)
		}
	}
	return missing
}
