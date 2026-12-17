package blobstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestStore(t *testing.T) (*Store, *sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "library.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if _, err := db.Exec(SchemaSQL); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	store, err := New(db, dir)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	return store, db, dbPath
}

func shaOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestPutDeduplicatesVerifiesAndReleases(t *testing.T) {
	ctx := context.Background()
	store, db, _ := newTestStore(t)
	defer db.Close()
	data := []byte("会议录音转码后的媒体字节")
	sha := shaOf(data)

	blob, created, err := store.Put(ctx, "audio", "audio/mpeg", data, 100)
	if err != nil || !created {
		t.Fatalf("first put: created=%v err=%v", created, err)
	}
	if blob.SHA256 != sha || blob.SizeBytes != int64(len(data)) || blob.Mime != "audio/mpeg" || blob.Kind != "audio" {
		t.Fatalf("unexpected blob: %+v", blob)
	}
	again, created, err := store.Put(ctx, "audio", "audio/mpeg", data, 200)
	if err != nil || created {
		t.Fatalf("duplicate put should reuse: created=%v err=%v", created, err)
	}
	if again.CreatedAt != 100 {
		t.Fatalf("duplicate put must not change metadata: %+v", again)
	}
	got, err := store.Get(ctx, sha)
	if err != nil || string(got) != string(data) {
		t.Fatalf("get: %q err=%v", got, err)
	}
	if err := store.Verify(ctx, sha, 300); err != nil {
		t.Fatalf("verify: %v", err)
	}
	stat, err := store.Stat(ctx, sha)
	if err != nil || stat == nil || stat.LastVerifiedAt != 300 {
		t.Fatalf("stat after verify: %+v err=%v", stat, err)
	}

	if err := store.AddRef(ctx, sha, 300); err != nil {
		t.Fatalf("add ref 1: %v", err)
	}
	if err := store.AddRef(ctx, sha, 301); err != nil {
		t.Fatalf("add ref 2: %v", err)
	}
	cleaned, err := store.Release(ctx, sha, 302)
	if err != nil || cleaned {
		t.Fatalf("first release should keep blob: cleaned=%v err=%v", cleaned, err)
	}
	cleaned, err = store.Release(ctx, sha, 303)
	if err != nil || !cleaned {
		t.Fatalf("last release should delete blob: cleaned=%v err=%v", cleaned, err)
	}
	if _, err := store.Get(ctx, sha); err == nil {
		t.Fatal("released blob should be gone")
	}
}

func TestPutWriteFailureLeavesNoMetadataOrPartialFile(t *testing.T) {
	ctx := context.Background()
	store, db, _ := newTestStore(t)
	defer db.Close()
	data := []byte("写入失败注入")
	sha := shaOf(data)
	path, err := store.Path(sha)
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	part := filepath.Join(filepath.Dir(path), "."+sha+".part")
	// 把临时写入路径占成目录，模拟磁盘/路径故障导致无法写入。
	if err := os.MkdirAll(part, 0o755); err != nil {
		t.Fatalf("mkdir part: %v", err)
	}
	if _, _, err := store.Put(ctx, "audio", "audio/mpeg", data, 1); err == nil {
		t.Fatal("put should fail when temp path cannot be opened")
	}
	stat, err := store.Stat(ctx, sha)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if stat != nil {
		t.Fatalf("failed put must not write metadata: %+v", stat)
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		t.Fatal("failed put must not leave final blob file")
	}
}

func TestPutRenameFailureCleansTempFile(t *testing.T) {
	ctx := context.Background()
	store, db, _ := newTestStore(t)
	defer db.Close()
	data := []byte("重命名失败注入")
	sha := shaOf(data)
	path, err := store.Path(sha)
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	// 目标路径被目录占据（非空，避免某些平台允许空目录替换），让最后一步 rename 失败。
	if err := os.MkdirAll(filepath.Join(path, "blocker"), 0o755); err != nil {
		t.Fatalf("mkdir target dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(path, "blocker", "keep"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if _, _, err := store.Put(ctx, "image", "image/png", data, 1); err == nil {
		t.Fatal("put should fail when rename target is a non-empty directory")
	}
	part := filepath.Join(filepath.Dir(path), "."+sha+".part")
	if _, err := os.Stat(part); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file should be cleaned up, got err=%v", err)
	}
	stat, err := store.Stat(ctx, sha)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if stat != nil {
		t.Fatalf("failed put must not write metadata: %+v", stat)
	}
}

func TestPutHealsMissingFileWithoutChangingMetadata(t *testing.T) {
	ctx := context.Background()
	store, db, _ := newTestStore(t)
	defer db.Close()
	data := []byte("原始媒体")
	sha := shaOf(data)
	if _, _, err := store.Put(ctx, "audio", "audio/mpeg", data, 10); err != nil {
		t.Fatalf("put: %v", err)
	}
	path, _ := store.Path(sha)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove blob file: %v", err)
	}
	blob, created, err := store.Put(ctx, "audio", "audio/mpeg", data, 20)
	if err != nil || created {
		t.Fatalf("healing put: created=%v err=%v", created, err)
	}
	if blob.CreatedAt != 10 {
		t.Fatalf("healing must keep metadata: %+v", blob)
	}
	if got, err := store.Get(ctx, sha); err != nil || string(got) != string(data) {
		t.Fatalf("get after heal: %q err=%v", got, err)
	}
}

func TestPutMetadataFailureRemovesOrphanFile(t *testing.T) {
	ctx := context.Background()
	store, db, dbPath := newTestStore(t)
	data := []byte("元数据写入失败注入")
	sha := shaOf(data)
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	if _, _, err := store.Put(ctx, "audio", "audio/mpeg", data, 1); err == nil {
		t.Fatal("put should fail when metadata database is unavailable")
	}
	path, err := store.Path(sha)
	if err != nil {
		t.Fatalf("path: %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed metadata insert must clean up blob file, got err=%v", err)
	}

	// 重新打开数据库核对：不应存在任何元数据行。
	reopened, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("reopen sqlite: %v", err)
	}
	defer reopened.Close()
	reopenedStore, err := New(reopened, filepath.Dir(dbPath))
	if err != nil {
		t.Fatalf("new reopened store: %v", err)
	}
	stat, err := reopenedStore.Stat(ctx, sha)
	if err != nil {
		t.Fatalf("stat after reopen: %v", err)
	}
	if stat != nil {
		t.Fatalf("metadata row should not exist: %+v", stat)
	}
}
