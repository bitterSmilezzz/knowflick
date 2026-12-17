// Package blobstore 提供基于本地文件系统的内容寻址媒体存储（WP-03）。
// 文件路径固定为 <libraryDir>/blobs/<sha前两位>/<sha256>；元数据（大小/类型/引用计数）存同库 media_blobs 表。
package blobstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const MaxBlobBytes = 256 * 1024 * 1024

type Blob struct {
	SHA256         string `json:"sha256"`
	SizeBytes      int64  `json:"sizeBytes"`
	Mime           string `json:"mime"`
	Kind           string `json:"kind"`
	RefCount       int64  `json:"refCount"`
	CreatedAt      int64  `json:"createdAt"`
	LastVerifiedAt int64  `json:"lastVerifiedAt"`
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS media_blobs (
    sha256           TEXT PRIMARY KEY,
    size_bytes       INTEGER NOT NULL,
    mime             TEXT NOT NULL DEFAULT '',
    kind             TEXT NOT NULL DEFAULT '',
    ref_count        INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL,
    last_verified_at INTEGER NOT NULL DEFAULT 0
);
`

type Store struct {
	db   *sql.DB
	root string
}

func New(db *sql.DB, libraryDir string) (*Store, error) {
	if db == nil {
		return nil, errors.New("媒体存储需要数据库连接")
	}
	if strings.TrimSpace(libraryDir) == "" {
		return nil, errors.New("媒体存储需要资料库目录")
	}
	abs, err := filepath.Abs(libraryDir)
	if err != nil {
		return nil, errors.New("资料库目录无效")
	}
	return &Store{db: db, root: filepath.Join(abs, "blobs")}, nil
}

func validSHA(sha string) bool {
	if len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

// Path 返回某个 blob 的本地绝对路径（仅供内部/运维校验；调用方不得据此绕过内容寻址）。
func (s *Store) Path(sha string) (string, error) {
	if !validSHA(sha) {
		return "", errors.New("媒体校验标识无效")
	}
	return filepath.Join(s.root, sha[:2], sha), nil
}

func (s *Store) writeFile(sha string, data []byte) (bool, error) {
	path, err := s.Path(sha)
	if err != nil {
		return false, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, errors.New("无法创建媒体目录")
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() == int64(len(data)) {
		return false, nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, errors.New("无法读取媒体文件")
	}
	temp := filepath.Join(dir, "."+sha+".part")
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return false, errors.New("无法写入媒体文件")
	}
	written, writeErr := file.Write(data)
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil || written != len(data) || syncErr != nil || closeErr != nil {
		_ = os.Remove(temp)
		return false, errors.New("媒体文件没有写完整，已丢弃这次写入")
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return false, errors.New("无法放置媒体文件")
	}
	return true, nil
}

// Put 写入内容寻址 blob：相同内容只存一份；返回的 created 表示是否首次落盘。
// 只写字节与元数据，不修改引用计数（引用由 AddRef/Release 管理）。
func (s *Store) Put(ctx context.Context, kind, mime string, data []byte, now int64) (Blob, bool, error) {
	if len(data) == 0 {
		return Blob{}, false, errors.New("没有内容可保存")
	}
	if len(data) > MaxBlobBytes {
		return Blob{}, false, fmt.Errorf("媒体内容超过 %d MB 上限", MaxBlobBytes/1024/1024)
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	existing, err := s.Stat(ctx, sha)
	if err != nil {
		return Blob{}, false, err
	}
	if existing != nil {
		// 元数据已存在但文件可能丢失：补写文件但不改元数据/引用计数。
		if _, err := s.writeFile(sha, data); err != nil {
			return Blob{}, false, err
		}
		return *existing, false, nil
	}
	createdFile, err := s.writeFile(sha, data)
	if err != nil {
		return Blob{}, false, err
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO media_blobs (sha256, size_bytes, mime, kind, ref_count, created_at, last_verified_at)
		 VALUES (?,?,?,?,0,?,0)`,
		sha, int64(len(data)), strings.TrimSpace(mime), strings.TrimSpace(kind), now); err != nil {
		// 元数据写入失败时回收刚落盘的字节，避免留下无主媒体文件占空间。
		if path, pathErr := s.Path(sha); pathErr == nil {
			_ = os.Remove(path)
		}
		return Blob{}, false, err
	}
	return Blob{
		SHA256: sha, SizeBytes: int64(len(data)), Mime: strings.TrimSpace(mime),
		Kind: strings.TrimSpace(kind), RefCount: 0, CreatedAt: now,
	}, createdFile, nil
}

func scanBlob(s interface{ Scan(...any) error }) (Blob, error) {
	var item Blob
	err := s.Scan(&item.SHA256, &item.SizeBytes, &item.Mime, &item.Kind, &item.RefCount, &item.CreatedAt, &item.LastVerifiedAt)
	return item, err
}

func (s *Store) Stat(ctx context.Context, sha string) (*Blob, error) {
	if !validSHA(sha) {
		return nil, errors.New("媒体校验标识无效")
	}
	item, err := scanBlob(s.db.QueryRowContext(ctx,
		`SELECT sha256, size_bytes, mime, kind, ref_count, created_at, last_verified_at FROM media_blobs WHERE sha256 = ?`, sha))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// Get 读取 blob 内容并校验哈希，防止磁盘上的损坏内容被当作原件。
func (s *Store) Get(ctx context.Context, sha string) ([]byte, error) {
	item, err := s.Stat(ctx, sha)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, errors.New("媒体不存在")
	}
	path, err := s.Path(sha)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("媒体文件缺失")
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != sha {
		return nil, errors.New("媒体文件损坏（校验和不匹配）")
	}
	return data, nil
}

// Verify 重新计算 blob 哈希并记录校验时间；内容不匹配返回错误。
func (s *Store) Verify(ctx context.Context, sha string, now int64) error {
	data, err := s.Get(ctx, sha)
	if err != nil {
		return err
	}
	_ = data
	_, err = s.db.ExecContext(ctx, "UPDATE media_blobs SET last_verified_at = ? WHERE sha256 = ?", now, sha)
	return err
}

// AddRef 增加一次引用（引用计数达到 0 之前文件不会被清理）。
func (s *Store) AddRef(ctx context.Context, sha string, now int64) error {
	if !validSHA(sha) {
		return errors.New("媒体校验标识无效")
	}
	result, err := s.db.ExecContext(ctx, "UPDATE media_blobs SET ref_count = ref_count + 1 WHERE sha256 = ?", sha)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("媒体不存在")
	}
	return nil
}

// Release 减少一次引用；计数归零时删除元数据与文件，返回是否已清理。
func (s *Store) Release(ctx context.Context, sha string, now int64) (bool, error) {
	if !validSHA(sha) {
		return false, errors.New("媒体校验标识无效")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var refCount int64
	err = tx.QueryRowContext(ctx, "SELECT ref_count FROM media_blobs WHERE sha256 = ?", sha).Scan(&refCount)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if refCount > 1 {
		if _, err := tx.ExecContext(ctx, "UPDATE media_blobs SET ref_count = ref_count - 1 WHERE sha256 = ?", sha); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM media_blobs WHERE sha256 = ?", sha); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	path, pathErr := s.Path(sha)
	if pathErr == nil {
		_ = os.Remove(path)
		_ = os.Remove(filepath.Dir(path))
	}
	return true, nil
}

// TotalBytes 返回所有已存 blob 的总字节数（配额/容量面板的数据来源）。
func (s *Store) TotalBytes(ctx context.Context) (int64, error) {
	var total sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT SUM(size_bytes) FROM media_blobs").Scan(&total); err != nil {
		return 0, err
	}
	if !total.Valid {
		return 0, nil
	}
	return total.Int64, nil
}
