package library

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/httpx"
	"knowflick.local/workbench-go/internal/syncback"
)

// rclone 自建 WebDAV 服务端上的端到端验收（第二个**独立实现**）。
//
// 为什么还要这一档：
//   - `x/net/webdav` 是 Go 生态的参考实现，但我们与它同属「Go 写的服务端」；
//   - 自写的 `MiniWebDavServer` / 假适配器更弱（不校验报文）；
//   - rclone 是完全独立的第三方实现，报文字节、状态码、目录列举行为都由它决定。
//
// 三者叠加才谈得上「协议兼容」。
//
// 由 `tools/verify_rclone_webdav.sh` 起服务并通过环境变量注入地址：
//
//	KF_RCLONE_WEBDAV_URL=http://127.0.0.1:PORT/ \
//	KF_RCLONE_WEBDAV_USER=... KF_RCLONE_WEBDAV_PASS=... \
//	go test ./internal/library -run TestSyncThroughRcloneWebDAV
//
// 没配环境变量时 SKIP：CI 不该依赖本机装了 rclone。
func rcloneAdapter(t *testing.T) syncback.WebDAV {
	t.Helper()
	base := os.Getenv("KF_RCLONE_WEBDAV_URL")
	if base == "" {
		t.Skip("未设置 KF_RCLONE_WEBDAV_URL；用 tools/verify_rclone_webdav.sh 起 rclone 服务后再跑")
	}
	// 每个用例用 t.Name() 做子目录：rclone 服务是全进程共用的一个目录，
	// 两条用例共享它时，前一条推上去的分片会被后一条拉到——实测表现为
	// 「同一份代码两次跑结果不同」（第二次 B 里这篇没进回收站，
	// 因为拉到的是前一条用例留下的非删除态版本）。
	root := strings.TrimRight(base, "/")
	sub := url.PathEscape(t.Name())
	// 子目录要先建：WebDAV 的 PUT 不会自动创建父目录（会回 409）。
	status, _, mkErr := httpx.WebDAVMkcol(context.Background(), root+"/"+sub,
		os.Getenv("KF_RCLONE_WEBDAV_USER"), os.Getenv("KF_RCLONE_WEBDAV_PASS"))
	if mkErr != nil {
		t.Fatalf("建远端子目录失败: %v", mkErr)
	}
	// 405 = 已存在，正常（重复跑要能过）。
	if status != 201 && status != 405 {
		t.Fatalf("建远端子目录返回 %d", status)
	}
	return syncback.WebDAV{
		BaseURL:  root + "/" + sub + "/",
		Username: os.Getenv("KF_RCLONE_WEBDAV_USER"),
		Secret:   os.Getenv("KF_RCLONE_WEBDAV_PASS"),
	}
}

// A 改一条 → 推 → B 拉 → B 真的拿到 A 的内容（含合并前快照）。
//
// 断言必须钉 `Applied > 0`：早先真实 WebDAV 那条用例写过 `Applied+Skipped+Conflicts != 0`，
// 被 Skipped 满足，于是「端到端」长期没验过应用路径。
func TestSyncThroughRcloneWebDAV(t *testing.T) {
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := rcloneAdapter(t)
	for _, lib := range []*Library{a, b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatalf("补同步状态: %v", err)
		}
	}
	note, err := a.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatal(err)
	}
	if _, err := a.Upsert(ctx, Note{ID: "note-active", Title: "rclone 上改过的标题", Body: "rclone 上改过的正文"}, note.Revision, 150); err != nil {
		t.Fatalf("A 写笔记: %v", err)
	}
	pushA, err := a.Push(ctx, adapter, 0, 200)
	if err != nil {
		t.Fatalf("A 推送（rclone）: %v", err)
	}
	if pushA.Uploaded == 0 {
		t.Fatal("A 应上传分片")
	}

	pullB, err := b.Pull(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("B 拉取（rclone）: %v", err)
	}
	if pullB.Applied == 0 {
		t.Fatalf("B 必须真的应用一次，得到 %+v", pullB)
	}
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if got.Title != "rclone 上改过的标题" {
		t.Fatalf("B 应拿到 rclone 服务端上的内容，得到 %q", got.Title)
	}
	if snaps, err := b.ListMergeSnapshots(bDir); err != nil || len(snaps) == 0 {
		t.Fatalf("应用前应写合并前快照，得到 %v, %v", snaps, err)
	}
}

// rclone 上的墓碑：A 删 → 推 → B 拉 → B 进回收站，且不复活。
func TestTombstoneThroughRcloneWebDAV(t *testing.T) {
	ctx := context.Background()
	a, aDir := newDocumentLibrary(t)
	b, bDir := newDocumentLibrary(t)
	for _, dir := range []string{aDir, bDir} {
		writeFixtureFile(t, filepath.Join(dir, "media/image/material.png"), []byte{0x89, 0x50, 0x4e, 0x47, 0xff})
		writeFixtureFile(t, filepath.Join(dir, "media/ink/note.json"), []byte("{}"))
	}
	adapter := rcloneAdapter(t)
	for _, lib := range []*Library{a, b} {
		if _, err := lib.BackfillSyncState(ctx, 100); err != nil {
			t.Fatalf("补同步状态: %v", err)
		}
	}
	if deleted, err := a.Delete(ctx, "note-active", 200); err != nil || !deleted {
		t.Fatalf("A 删除: %v %v", deleted, err)
	}
	pushA, err := a.Push(ctx, adapter, 0, 250)
	if err != nil {
		t.Fatalf("A 推墓碑（rclone）: %v", err)
	}
	t.Logf("A 推墓碑回执 %+v", pushA)
	pullB, err := b.Pull(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("B 拉墓碑（rclone）: %v", err)
	}
	t.Logf("B 拉墓碑回执 %+v", pullB)
	got, err := b.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatal(err)
	}
	if !got.Deleted {
		t.Fatal("B 里这篇应进回收站（墓碑要穿过 rclone）")
	}
}
