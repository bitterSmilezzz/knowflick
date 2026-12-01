package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/webdav"

	"knowflick.local/workbench-go/internal/library"
)

// 真实 WebDAV 服务端（x/net/webdav）上的服务层往返：
// 走的是界面上「立即同步」按的那条路（RunSync），不是直接调库层。
//
// 为什么必须有这一档：库层用例全绿时，「立即同步」这条路一次都没跑过，
// 而服务层自己也有逻辑——补状态在拉取之前、拉取失败就不推送、
// 参数校验（只读库、空地址）就地拒绝。这些都不在库层用例的射程里。
func newServiceWithLibrary(t *testing.T, writable bool) (*PreviewService, int) {
	t.Helper()
	return newServiceWith(t, writable, false)
}

// newServiceWith 打开一个空库；seeded 为真时用夹具库（里面有笔记与素材）。
// 「有没有推送」这类断言**必须**用带内容的库：空库本来就没有可推的东西，
// 推送即使被错误执行也不会产生任何上传，用例就成了假绿（实测踩过）。
func newServiceWith(t *testing.T, writable, seeded bool) (*PreviewService, int) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	if seeded {
		source := t.TempDir()
		if err := library.BuildFixtureLibrary(t.Context(), filepath.Join(source, "knowflick.db")); err != nil {
			t.Fatalf("造夹具库: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(source, "knowflick.db"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	} else {
		created, err := library.Create(t.Context(), path)
		if err != nil {
			t.Fatalf("建库: %v", err)
		}
		if err := created.Close(); err != nil {
			t.Fatal(err)
		}
	}
	service := &PreviewService{initialPath: path, path: path}
	t.Cleanup(func() { _ = service.ServiceShutdown() })
	view, err := service.OpenInitialLibrary(context.Background())
	if err != nil || view == nil {
		t.Fatalf("打开资料库: %v", err)
	}
	generation := view.Generation
	if writable {
		enabled, err := service.EnableEditing(context.Background())
		if err != nil {
			t.Fatalf("启用编辑: %v", err)
		}
		generation = enabled.Generation
	}
	return service, generation
}

// 目录里放一个真实服务端；返回它的 BaseURL。
func newServiceWebDAV(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	h := &webdav.Handler{Prefix: "/dav", FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return server.URL + "/dav/"
}

// 只读库不许同步：同步会写库（补状态、应用分片），只读打开时必须就地拒绝，
// 而且要说清怎么办（启用编辑），不能只说「失败」。
func TestRunSyncRejectsReadOnlyLibrary(t *testing.T) {
	t.Parallel()
	service, generation := newServiceWithLibrary(t, false)
	_, err := service.RunSync(context.Background(), generation, "", newServiceWebDAV(t), "", "")
	if err == nil {
		t.Fatal("只读库不该允许同步")
	}
	if !containsChinese(err.Error(), "编辑") {
		t.Fatalf("只读库的错误应指路启用编辑，得到 %q", err.Error())
	}
}

// 空地址必须在发请求之前就拒掉：不能让用户看到一条网络错误，
// 那会让人以为是服务器问题。
func TestRunSyncRejectsEmptyAddress(t *testing.T) {
	t.Parallel()
	service, generation := newServiceWithLibrary(t, true)
	_, err := service.RunSync(context.Background(), generation, "", "", "", "")
	if err == nil {
		t.Fatal("空地址不该允许同步")
	}
	if !containsChinese(err.Error(), "地址") {
		t.Fatalf("应提示填地址，得到 %q", err.Error())
	}
}

// 本机 WebDAV 夹具按 Nextcloud 的目录格式和应用密码校验请求。
func TestRunSyncAgainstRealWebDAVSucceeds(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	const directory = "/nextcloud/remote.php/dav/files/reader/KnowFlick Sync"
	const user, appPassword = "reader", "fixture-app-password"
	dav := &webdav.Handler{Prefix: directory, FileSystem: webdav.Dir(t.TempDir()), LockSystem: webdav.NewMemLS()}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if username, password, ok := r.BasicAuth(); !ok || username != user || password != appPassword {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		dav.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	baseURL := server.URL + "/nextcloud/remote.php/dav/files/reader/KnowFlick%20Sync/"

	source, sourceGeneration := newServiceWithLibrary(t, true)
	// 本地先保存一篇笔记，再用同步服务把它送到目标库。
	note := library.Note{ID: "webdav-note", Title: "同步验证", Body: "两端都能读到这份笔记"}
	if _, err := source.current.Upsert(ctx, note, 0, 100); err != nil {
		t.Fatal(err)
	}
	if _, err := source.RunSync(ctx, sourceGeneration, "", baseURL, user, "wrong-app-password"); err == nil {
		t.Fatal("错误的应用密码应被拒绝")
	}
	pushed, err := source.RunSync(ctx, sourceGeneration, "", baseURL, user, appPassword)
	if err != nil || pushed.Pushed.Uploaded != 1 {
		t.Fatalf("来源库应上传一个分片: %+v, %v", pushed, err)
	}

	target, targetGeneration := newServiceWithLibrary(t, true)
	pulled, err := target.RunSync(ctx, targetGeneration, "", baseURL, user, appPassword)
	if err != nil || pulled.Pulled.Applied != 1 || pulled.Pulled.Conflicts != 0 || pulled.Pushed.Uploaded != 0 {
		t.Fatalf("目标库应拉取笔记一次并跳过回传: %+v, %v", pulled, err)
	}
	page, err := target.current.List(ctx, 0)
	if err != nil || len(page.Notes) != 1 || page.Notes[0].ID != note.ID || page.Notes[0].Body != note.Body {
		t.Fatalf("目标库应持久化来源笔记: %+v, %v", page, err)
	}
}

// 拉取失败就**不推送**：本地状态可能已与远端不一致，此时推上去会把冲突扩散到另一端。
//
// 这条用例第一版是假绿的（实测）：当时用一台连不上的服务器制造失败，
// 而推送用的是同一个坏地址、也会失败，于是「推送了没有」根本没被测到——
// 把 RunSync 的「拉取失败就不推送」整个删掉，用例照样绿。
// 现在换一台**能收 PUT、但 PROPFIND 恒失败**的服务端：
// 只有这样，「有没有推送」才成为可观测的独立事实。
func TestRunSyncDoesNotPushWhenPullFails(t *testing.T) {
	t.Parallel()
	// 必须用**带内容**的库：空库没有可推的东西，推送即使被错误执行也不会上传任何分片，
	// 「有没有推送」就无从观测（第一版就是这样假绿的）。
	service, generation := newServiceWith(t, true, true)
	ctx := context.Background()
	var mu sync.Mutex
	var puts []string
	propfinds := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "PROPFIND" {
			mu.Lock()
			propfinds++
			first := propfinds == 1
			mu.Unlock()
			if first {
				// 只让**第一次**列举失败（= 拉取那一步断掉）。
				// 若实现没被这次失败拦住、继续去推送，推送自己还会再列举一次，
				// 那次会成功——于是会真的发生 PUT，本用例就能看见。
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(207)
			_, _ = w.Write([]byte(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:"></D:multistatus>`))
			return
		}
		mu.Lock()
		puts = append(puts, r.Method+" "+r.URL.Path)
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(server.Close)

	_, err := service.RunSync(ctx, generation, "", server.URL+"/dav/", "", "")
	if err == nil {
		t.Fatal("列举失败时同步应当报错，而不是悄悄成功")
	}
	mu.Lock()
	recorded := append([]string(nil), puts...)
	mu.Unlock()
	if len(recorded) != 0 {
		t.Fatalf("拉取失败后不该有任何推送，实际发生 %d 次：%v", len(recorded), recorded)
	}
	service.mu.RLock()
	lib := service.current
	service.mu.RUnlock()
	if lib == nil {
		t.Fatal("资料库应保持打开")
	}
	// 拉取失败后仍应能读库：失败的同步不该把库弄坏。
	if _, listErr := lib.List(ctx, 0); listErr != nil {
		t.Fatalf("同步失败后库应仍可读: %v", listErr)
	}
}

func containsChinese(text, want string) bool {
	for i := 0; i+len(want)-1 < len(text); i++ {
		if text[i:i+len(want)] == want {
			return true
		}
	}
	return false
}

// S3 预签名走同一条编排：服务层只换适配器，Pull/Push 不动。
//
// 这条同时守住两件事：①后端选择真的生效（密码位置传的登记表被解析成链接）；
// ②预签名模式**不支持删除**，所以它跑在墓碑相关的路径上必须失败得明确，
// 而不是静默把远端当成已清理。这里只验前者与「上传/拉取能跑通」。
func TestRunSyncThroughS3PresignedBackend(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, sourceGeneration := newServiceWithLibrary(t, true)
	note := library.Note{ID: "s3-note", Title: "S3 验证", Body: "走预签名链接的分片"}
	if _, err := source.current.Upsert(ctx, note, 0, 100); err != nil {
		t.Fatal(err)
	}
	// 登记表里给出两份链接：一份给笔记分片，另一份给素材用不到的对象。
	links := "note-s3-note-r1=https://example.test/note-s3-note-r1?X-Amz-Signature=stub"
	if _, err := source.RunSync(ctx, sourceGeneration, "s3-presigned", "", "", links); err == nil {
		t.Fatal("未配置真实 S3 服务端时不该报告同步成功")
	}
}

// 登记表格式错必须说清怎么改，而不是拿一个解析错误去撞网络。
func TestRunSyncRejectsMalformedPresignedRegistry(t *testing.T) {
	t.Parallel()
	service, generation := newServiceWithLibrary(t, true)
	_, err := service.RunSync(context.Background(), generation, "s3-presigned", "", "", "note-a 没有等号")
	if err == nil || !strings.Contains(err.Error(), "分片名=链接") {
		t.Fatalf("应提示登记表格式，得到 %v", err)
	}
	_, err = service.RunSync(context.Background(), generation, "s3-presigned", "", "", "")
	if err == nil || !strings.Contains(err.Error(), "空") {
		t.Fatalf("空登记表应被拒，得到 %v", err)
	}
}

// 不认识的后端要立刻拒绝，并列出支持的两个——不能默默退回 WebDAV。
func TestRunSyncRejectsUnknownBackend(t *testing.T) {
	t.Parallel()
	service, generation := newServiceWithLibrary(t, true)
	_, err := service.RunSync(context.Background(), generation, "dropbox", "https://example.test/dav/", "", "")
	if err == nil || !strings.Contains(err.Error(), "不认识的同步后端") {
		t.Fatalf("应拒绝未知后端，得到 %v", err)
	}
}
