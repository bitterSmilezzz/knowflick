package syncback_test

// WebDAV 同步加密的端到端验收探针（E1 的一部分）。
//
// 它验证的是**真实传输路径**上的四件事，而不是进程内 mock：
//  1. 设置口令前上传的分片，在服务端目录里是**明文 JSON**（基线）；
//  2. RepushRemote 把那片**同名就地加密**——对象名集合不变，字节变成信封；
//  3. 之后的新推送也全是信封，服务端目录里**没有任何一片**能被 JSON 解析、
//     也不含任何一段正文原文；
//  4. 另一个库、另一份凭据用同一口令能拉取并解密，用错口令必须明确失败
//     （不能静默当成空分片）。
//
// **它不能替代什么**（写清楚，避免下一个人把它当成 E1 已验收）：
//  · 服务端不是 Nextcloud / S3，而是 rclone 的 `serve webdav`；核对 rclone v1.76.0
//    源码后确认它内部同样用 `golang.org/x/net/webdav`。所以这条证据覆盖的是
//    「真实 HTTP + 真实文件系统落盘 + 独立进程」，**不是异构协议实现**。
//  · 只在本机回环地址上跑，没有经过公网、代理、真实证书与鉴权。
//  · 没有外部密码学评审。
//
// 用法：`tools/verify_sync_encryption_e2e.sh`（它起服务、跑本文件、清理临时目录）。

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/e2ee"
	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/syncback"
)

func TestWebDAVSyncEncryptionEndToEnd(t *testing.T) {
	endpoint := os.Getenv("KF_SYNC_E2E_WEBDAV_URL")
	serverDir := os.Getenv("KF_SYNC_E2E_SERVER_DIR")
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || serverDir == "" {
		t.Skip("需要 tools/verify_sync_encryption_e2e.sh 提供的本机回环服务与独立目录")
	}
	// 服务端可以是本仓自带脚本起的 rclone（无认证），也可以是 wsgidav 这类要 Basic 认证的
	// 异构实现（用户名/密码由脚本注入）。两者跑的是同一份判据。
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 两个独立库：发送端与接收端各有自己的 .db 与自己的凭据目录。
	// 两个库在同一进程里建是刻意的——它证明的是「凭据与库绑定」，
	// 不是「同一进程内共享状态」。
	newLibrary := func() (*library.Library, string) {
		dir := t.TempDir()
		path := filepath.Join(dir, "knowflick.db")
		lib, err := library.Create(ctx, path)
		if err != nil {
			t.Fatalf("建库失败：%v", err)
		}
		t.Cleanup(func() { _ = lib.Close() })
		return lib, dir
	}
	sender, senderDir := newLibrary()
	receiver, receiverDir := newLibrary()

	// 口令随机生成：写死常量会变成「看起来验过、其实每次都一样」。
	var seed [24]byte
	if _, err := rand.Read(seed[:]); err != nil {
		t.Fatalf("生成口令失败：%v", err)
	}
	passphrase := hex.EncodeToString(seed[:])

	original := "e2e-original-body"
	updated := "e2e-updated-body"
	writePassphrase := func(dir, value string) {
		t.Helper()
		// 走正式凭据层（`PreviewService.WriteSyncPassphrase` 就是调它），
		// 不在测试里复制文件名与权限规则。
		if err := creds.Write(dir, library.SyncPassphraseCredential, value); err != nil {
			t.Fatalf("写同步口令失败：%v", err)
		}
	}

	// 服务端要鉴权时用 WebDAV 的 Basic 认证：真实 Nextcloud 同样需要它，
	// 「无认证的本地服务」才是特例。
	adapter := syncback.WebDAV{
		BaseURL:  endpoint,
		Username: os.Getenv("KF_SYNC_E2E_USERNAME"),
		Secret:   os.Getenv("KF_SYNC_E2E_PASSWORD"),
	}

	// 1. 未设口令：明文上行，服务端应是可直接解析的 JSON。
	if _, err := sender.Upsert(ctx, library.Note{ID: "e2e-note", Title: "加密验收", Body: original}, 0, 1); err != nil {
		t.Fatalf("写笔记失败：%v", err)
	}
	first, err := sender.Push(ctx, adapter, 0, 2)
	if err != nil {
		t.Fatalf("首次推送失败：%v", err)
	}
	if first.Uploaded != 1 || len(first.Shards) != 1 {
		t.Fatalf("首次推送应只上传 1 片，回执：%+v", first)
	}
	shard := first.Shards[0]
	plain, err := os.ReadFile(filepath.Join(serverDir, shard))
	if err != nil || !json.Valid(plain) || !bytes.Contains(plain, []byte(original)) {
		t.Fatalf("设置口令前，服务端应看到一分明文分片（err=%v，%d 字节）", err, len(plain))
	}

	// 2. 设置口令后把既有明文分片就地加密：同名覆盖，对象名不变。
	writePassphrase(senderDir, passphrase)
	reseal, err := library.RepushRemote(ctx, adapter, passphrase)
	if err != nil {
		t.Fatalf("远端就地加密失败：%v", err)
	}
	if reseal.Sealed != 1 || reseal.Failed != 0 || len(reseal.Shards) != 1 || reseal.Shards[0] != shard {
		t.Fatalf("应把那一片同名加密，回执：%+v", reseal)
	}

	// 3. 再有新推送也要是密文；服务端目录里不许留下任何可分片解析的明文。
	if _, err := sender.Upsert(ctx, library.Note{ID: "e2e-note", Title: "加密验收", Body: updated}, 1, 3); err != nil {
		t.Fatalf("改笔记失败：%v", err)
	}
	second, err := sender.Push(ctx, library.SealAdapter(adapter, passphrase), first.Cursor, 4)
	if err != nil {
		t.Fatalf("加密后推送失败：%v", err)
	}
	if second.Uploaded != 1 {
		t.Fatalf("改一条笔记应只上传 1 片，回执：%+v", second)
	}
	entries, err := os.ReadDir(serverDir)
	if err != nil {
		t.Fatalf("读服务端目录失败：%v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("服务端应只有两个分片对象，实际 %d 个", len(entries))
	}
	for _, entry := range entries {
		diskBytes, err := os.ReadFile(filepath.Join(serverDir, entry.Name()))
		if err != nil {
			t.Fatalf("读 %s 失败：%v", entry.Name(), err)
		}
		if !e2ee.IsEnvelope(diskBytes) || json.Valid(diskBytes) {
			t.Fatalf("服务端分片 %s 不是密文信封", entry.Name())
		}
		for _, secret := range []string{original, updated} {
			if bytes.Contains(diskBytes, []byte(secret)) {
				t.Fatalf("服务端分片 %s 里能搜到正文原文 %q", entry.Name(), secret)
			}
		}
	}

	// 4. 另一个库、另一份凭据：错口令必须明确失败，对口令才能读回最新正文。
	writePassphrase(receiverDir, "not-the-same-passphrase")
	if _, err := receiver.Pull(ctx, library.SealAdapter(adapter, "not-the-same-passphrase"), 5); err == nil {
		t.Fatal("错口令必须明确失败——静默当成空分片会让用户以为同步成功但什么都没拉到")
	} else if !strings.Contains(err.Error(), "无法解密") {
		t.Fatalf("错口令应给出「无法解密」的中文原因，实际：%v", err)
	}
	writePassphrase(receiverDir, passphrase)
	pulled, err := receiver.Pull(ctx, library.SealAdapter(adapter, passphrase), 6)
	if err != nil {
		t.Fatalf("独立库解密拉取失败：%v", err)
	}
	if pulled.Applied != 2 || pulled.Conflicts != 0 {
		t.Fatalf("独立库应应用两片且无冲突，回执：%+v", pulled)
	}
	note, err := receiver.NoteByID(ctx, "e2e-note")
	if err != nil || note.Body != updated {
		t.Fatalf("独立库没读回最新正文（err=%v）", err)
	}

	t.Logf("服务端落盘 %d 片全为密文；旧明文 1 片已同名加密；错口令明确失败；独立库解密应用 %d 片并读回最新正文",
		len(entries), pulled.Applied)
}
