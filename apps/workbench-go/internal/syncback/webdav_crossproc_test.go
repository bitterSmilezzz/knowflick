package syncback_test

// 跨进程解密：推端与拉端是**两个独立进程**，各带自己的库与凭据。
//
// 为什么还要这条：同进程建两个库已经能证明「库与凭据绑定」，
// 但它共享同一份进程内状态（连接池、路径缓存、可能的全局变量）。
// 「另一台设备解密」的真实形态是两个进程——凭据要能从磁盘读回、
// 密钥派生要能重新走一遍，中间没有可复用的内存对象。
//
// 用法：由 tools/verify_sync_encryption_crossproc.sh 调用：
//   先跑本文件里的 push 端（-run TestCrossProcessPushSide），
//   再跑 pull 端（-run TestCrossProcessPullSide），两段之间是两次独立的进程启动。
//
// 约定：两端通过环境变量交换「库目录」与「口令」，不共享任何内存。

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/creds"
	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/syncback"
)

const crossOriginal = "cross-process-original-body"
const crossUpdated = "cross-process-updated-body"

// crossAdapter 构造适配器；服务端要 Basic 认证时用脚本注入的凭据。
// wsgidav 默认强制认证，不传就会 401——那会被误读成「跨进程解密失败」。
func crossAdapter(endpoint string) syncback.WebDAV {
	return syncback.WebDAV{
		BaseURL:  endpoint,
		Username: os.Getenv("KF_SYNC_E2E_USERNAME"),
		Secret:   os.Getenv("KF_SYNC_E2E_PASSWORD"),
	}
}

// crossEnv 读两段共用的约定参数；缺任何一个就说明不是由脚本调起的。

func crossEnv(t *testing.T) (endpoint, senderDir, receiverDir, passphrase string) {
	t.Helper()
	endpoint = os.Getenv("KF_CROSS_WEBDAV_URL")
	senderDir = os.Getenv("KF_CROSS_SENDER_DIR")
	receiverDir = os.Getenv("KF_CROSS_RECEIVER_DIR")
	passphrase = os.Getenv("KF_CROSS_PASSPHRASE")
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || senderDir == "" || receiverDir == "" || passphrase == "" {
		t.Skip("需要 tools/verify_sync_encryption_crossproc.sh 提供的端点、两个库目录与口令")
	}
	return
}

func openCrossLibrary(t *testing.T, dir string, create bool) *library.Library {
	t.Helper()
	path := filepath.Join(dir, "knowflick.db")
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("建目录失败：%v", err)
		}
		lib, err := library.Create(context.Background(), path)
		if err != nil {
			t.Fatalf("建库失败：%v", err)
		}
		return lib
	}
	lib, err := library.OpenForWrite(context.Background(), path)
	if err != nil {
		t.Fatalf("打开库失败：%v", err)
	}
	return lib
}

// TestCrossProcessPushSide 在**进程 A**里：建库、设口令、写笔记、加密推送。

func TestCrossProcessPushSide(t *testing.T) {
	endpoint, senderDir, _, passphrase := crossEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	lib := openCrossLibrary(t, senderDir, true)
	defer func() { _ = lib.Close() }()

	if err := creds.Write(senderDir, library.SyncPassphraseCredential, passphrase); err != nil {
		t.Fatalf("写口令失败：%v", err)
	}
	if _, err := lib.Upsert(ctx, library.Note{ID: "cross-note", Title: "跨进程验收", Body: crossOriginal}, 0, 1); err != nil {
		t.Fatalf("写笔记失败：%v", err)
	}

	adapter := crossAdapter(endpoint)
	first, err := lib.Push(ctx, library.SealAdapter(adapter, passphrase), 0, 2)
	if err != nil {
		t.Fatalf("加密推送失败：%v", err)
	}
	if first.Uploaded == 0 {
		t.Fatal("推送没有上传任何分片")
	}
	// 再改一版，保证接收端拿到的不止初版。
	if _, err := lib.Upsert(ctx, library.Note{ID: "cross-note", Title: "跨进程验收", Body: crossUpdated}, 1, 3); err != nil {
		t.Fatalf("改笔记失败：%v", err)
	}
	second, err := lib.Push(ctx, library.SealAdapter(adapter, passphrase), first.Cursor, 4)
	if err != nil {
		t.Fatalf("第二次推送失败：%v", err)
	}
	if second.Uploaded == 0 {
		t.Fatal("第二版没有上传")
	}
	t.Logf("进程 A：已加密上传 %d + %d 个分片", first.Uploaded, second.Uploaded)
}

// TestCrossProcessPullSide 在**进程 B**里：全新库 + 从磁盘读回的口令，解密拉取。

func TestCrossProcessPullSide(t *testing.T) {
	endpoint, _, receiverDir, passphrase := crossEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// 接收端是「刚装好应用的空白设备」：库要现建，不能假定文件已存在。
	lib := openCrossLibrary(t, receiverDir, true)
	defer func() { _ = lib.Close() }()

	// 模拟真实「另一台设备」：用户在新设备上也输一次同一个口令，
	// 凭据落盘。**注意这里不共享任何内存**——凭据是从磁盘读回来的。
	if err := creds.Write(receiverDir, library.SyncPassphraseCredential, passphrase); err != nil {
		t.Fatalf("写口令失败：%v", err)
	}

	// 关键：口令从**磁盘**读回，不是从上一个进程的内存里拿的。
	stored, err := creds.Read(receiverDir, library.SyncPassphraseCredential)
	if err != nil {
		t.Fatalf("读回口令失败：%v", err)
	}
	if stored != passphrase {
		t.Fatalf("磁盘上的口令与预期不一致（得到 %q）", stored)
	}

	adapter := crossAdapter(endpoint)
	pulled, err := lib.Pull(ctx, library.SealAdapter(adapter, stored), 5)
	if err != nil {
		t.Fatalf("解密拉取失败：%v", err)
	}
	if pulled.Applied == 0 {
		t.Fatal("没有应用任何分片")
	}
	if pulled.Conflicts != 0 {
		t.Fatalf("不该有冲突：%+v", pulled)
	}

	note, err := lib.NoteByID(ctx, "cross-note")
	if err != nil {
		t.Fatalf("读不到笔记：%v", err)
	}
	// 两版都推过；接收端应拿到最新那一版（旧版按修订顺序应用后会被新版覆盖）。
	if note.Body != crossUpdated {
		t.Fatalf("没读回最新正文：%q", note.Body)
	}
	t.Logf("进程 B：从磁盘读回口令，解密应用 %d 个分片并读回最新正文", pulled.Applied)
}
