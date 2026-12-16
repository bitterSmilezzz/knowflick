package library

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/blobstore"
)

func TestLibrarySchemaIncludesBlobStore(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	store, err := blobstore.New(lib.db, lib.dir)
	if err != nil {
		t.Fatalf("创建媒体存储失败：%v", err)
	}

	data := []byte("meeting-audio-bytes")
	blob, created, err := store.Put(ctx, "audio", "audio/webm; codecs=opus", data, 1000)
	if err != nil || !created {
		t.Fatalf("Put 失败：%+v created=%v err=%v", blob, created, err)
	}
	if len(blob.SHA256) != 64 || blob.SizeBytes != int64(len(data)) || blob.Kind != "audio" || blob.RefCount != 0 || blob.CreatedAt != 1000 {
		t.Fatalf("blob 字段不符：%+v", blob)
	}
	read, err := store.Get(ctx, blob.SHA256)
	if err != nil || !bytes.Equal(read, data) {
		t.Fatalf("Get 往返不符：%q %v", read, err)
	}
	again, createdAgain, err := store.Put(ctx, "image", "image/png", data, 1100)
	if err != nil || createdAgain || again.SHA256 != blob.SHA256 || again.Kind != "audio" || again.Mime != "audio/webm; codecs=opus" {
		t.Fatalf("相同内容应去重并保留首次元数据：%+v created=%v err=%v", again, createdAgain, err)
	}
	if total, err := store.TotalBytes(ctx); err != nil || total != int64(len(data)) {
		t.Fatalf("总大小不符：%d %v", total, err)
	}

	// 引用计数：两次引用，逐次释放，归零删除文件与元数据。
	if err := store.AddRef(ctx, blob.SHA256, 1200); err != nil {
		t.Fatalf("AddRef 1 失败：%v", err)
	}
	if err := store.AddRef(ctx, blob.SHA256, 1300); err != nil {
		t.Fatalf("AddRef 2 失败：%v", err)
	}
	stat, _ := store.Stat(ctx, blob.SHA256)
	if stat == nil || stat.RefCount != 2 {
		t.Fatalf("引用计数应为 2：%+v", stat)
	}
	removed, err := store.Release(ctx, blob.SHA256, 1400)
	if err != nil || removed {
		t.Fatalf("第一次释放不应删除：%v %v", removed, err)
	}
	stat, _ = store.Stat(ctx, blob.SHA256)
	if stat == nil || stat.RefCount != 1 {
		t.Fatalf("引用计数应为 1：%+v", stat)
	}
	removed, err = store.Release(ctx, blob.SHA256, 1500)
	if err != nil || !removed {
		t.Fatalf("第二次释放应删除：%v %v", removed, err)
	}
	if gone, _ := store.Stat(ctx, blob.SHA256); gone != nil {
		t.Fatalf("删除后元数据应不存在：%+v", gone)
	}
	if _, err := store.Get(ctx, blob.SHA256); err == nil {
		t.Fatal("删除后 Get 应报错")
	}
	path, _ := store.Path(blob.SHA256)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("删除后文件应不存在：err=%v", err)
	}
	if total, err := store.TotalBytes(ctx); err != nil || total != 0 {
		t.Fatalf("释放后总大小应为 0：%d %v", total, err)
	}

	// 损坏校验：篡改文件内容后 Get/Verify 必须拒绝。
	second, created, err := store.Put(ctx, "image", "image/png", []byte("image-bytes"), 2000)
	if err != nil || !created {
		t.Fatalf("第二个 blob Put 失败：%+v %v", second, err)
	}
	secondPath, _ := store.Path(second.SHA256)
	if err := os.WriteFile(secondPath, []byte("tampered"), 0o644); err != nil {
		t.Fatalf("篡改文件失败：%v", err)
	}
	if _, err := store.Get(ctx, second.SHA256); err == nil {
		t.Fatal("被篡改的 blob 不应读成功")
	}
	if err := store.Verify(ctx, second.SHA256, 2100); err == nil {
		t.Fatal("被篡改的 blob Verify 应报错")
	}

	// 输入校验。
	if _, _, err := store.Put(ctx, "audio", "audio/webm", nil, 2200); err == nil {
		t.Fatal("空内容应被拒绝")
	}
	if err := store.AddRef(ctx, "not-a-sha", 2200); err == nil {
		t.Fatal("非法校验标识应被拒绝")
	}
	if err := store.AddRef(ctx, strings.Repeat("a", 64), 2200); err == nil {
		t.Fatal("不存在的媒体 AddRef 应报错")
	}
	if removed, err := store.Release(ctx, strings.Repeat("b", 64), 2200); err != nil || removed {
		t.Fatalf("不存在的媒体 Release 应为 no-op：%v %v", removed, err)
	}
}
