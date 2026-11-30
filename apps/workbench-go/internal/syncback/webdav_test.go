package syncback

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
)

// newFakeWebDAV 是进程内的最小 WebDAV 服务端：GET / PUT / DELETE / PROPFIND / MKCOL。
// 内存存储，用来把适配器的四个方法跑成真闭环——不 mock 适配器，mock 服务端。
type fakeDAV struct {
	mu      sync.Mutex
	files   map[string][]byte
	dirs    map[string]bool
	user    string
	pass    string
	status  int      // 非 0 时所有请求直接返回该状态码（用于鉴权/故障分支）
	noSlash bool     // PROPFIND 返回 301，模拟「地址少尾斜杠」
	seen    []string // 便于失败时看出实际收到了哪些请求
}

func itoaTest(n int) string {
	if n == 0 {
		return "0"
	}
	out := ""
	for n > 0 {
		out = string(rune('0'+n%10)) + out
		n /= 10
	}
	return out
}

func newFakeDAV() *fakeDAV {
	return &fakeDAV{files: map[string][]byte{}, dirs: map[string]bool{}}
}

func (f *fakeDAV) authorized(r *http.Request) bool {
	if f.user == "" {
		return true
	}
	u, p, ok := r.BasicAuth()
	return ok && u == f.user && p == f.pass
}

func (f *fakeDAV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.status != 0 {
		w.WriteHeader(f.status)
		return
	}
	if !f.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	f.seen = append(f.seen, r.Method+" "+r.URL.Path)
	path := strings.TrimPrefix(r.URL.Path, "/dav")
	if !strings.HasSuffix(path, "/") && r.Method == "PROPFIND" {
		if f.noSlash {
			w.Header().Set("Location", r.URL.Path+"/")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
	}
	switch r.Method {
	case http.MethodPut:
		body := make([]byte, 0)
		buf := make([]byte, 4096)
		for {
			n, err := r.Body.Read(buf)
			body = append(body, buf[:n]...)
			if err != nil {
				break
			}
		}
		f.files[path] = body
		w.WriteHeader(http.StatusCreated)
	case http.MethodGet:
		data, ok := f.files[path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
	case http.MethodDelete:
		if _, ok := f.files[path]; !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		delete(f.files, path)
		w.WriteHeader(http.StatusNoContent)
	case "MKCOL":
		if f.dirs[path] {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		f.dirs[path] = true
		w.WriteHeader(http.StatusCreated)
	case "PROPFIND":
		// 手写 XML 而不是 xml.Marshal：真实服务端的响应是
		// multistatus > response > (href, propstat > prop > getcontentlength)，
		// 用带命名空间的 struct 序列化很容易漏层，测出来就是「解析总是空」。
		names := make([]string, 0, len(f.files))
		for name := range f.files {
			names = append(names, name)
		}
		sort.Strings(names)
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
		// 目录自身也返回：真实服务端都会这样做，适配器必须排除它。
		b.WriteString("<D:response><D:href>" + r.URL.Path + "</D:href></D:response>")
		for _, name := range names {
			// Depth:1 只列**直接子项**：相对路径里不能再带分隔符。
			// 目录列举时 path 是 "/"，所以相对路径要先去掉这个前导斜杠，
			// 否则每个文件名都会因为「含 /」被当成二级子项排除掉——
			// 这正是第一版把列表测成空列表的原因。
			if !strings.HasPrefix(name, path) {
				continue
			}
			rel := strings.TrimPrefix(name, path)
			if strings.Contains(rel, "/") {
				continue
			}
			// href 带服务端自己的前缀（与请求路径未必一致），适配器按最后一段反解。
			b.WriteString("<D:response><D:href>/dav" + name + "</D:href>")
			b.WriteString("<D:propstat><D:prop><D:getcontentlength>")
			b.WriteString(itoaTest(len(f.files[name])))
			b.WriteString("</D:getcontentlength></D:prop></D:propstat></D:response>")
		}
		b.WriteString("</D:multistatus>")
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(207)
		_, _ = w.Write([]byte(b.String()))
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newTestAdapter(t *testing.T) (WebDAV, *fakeDAV) {
	t.Helper()
	fake := newFakeDAV()
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	// httpx 只放行 https 与本机回环的 http——httptest 就是回环，合规。
	return WebDAV{BaseURL: server.URL + "/dav/", Username: "", Secret: ""}, fake
}

// 四个方法在一个真实服务端上闭环：上传 → 列举 → 下载 → 删除 → 再列举为空。
func TestWebDAVAdapterRoundTrip(t *testing.T) {
	t.Parallel()
	adapter, fake := newTestAdapter(t)
	ctx := context.Background()
	ref := ObjectRef{Name: "note/abc123/7"}
	if err := adapter.Upload(ctx, ref, []byte("分片内容")); err != nil {
		t.Fatalf("上传: %v", err)
	}
	// 假服务端在 TrimPrefix(\"/dav\") 之后存键，所以这里查的是去掉前缀的路径。
	if string(fake.files["/note/abc123/7"]) != "分片内容" {
		t.Fatalf("服务端字节不对: %q", fake.files["/note/abc123/7"])
	}
	// Depth:1 只列直接子项：分片名带子目录时列举看不到它。
	// 这是 WebDAV 的真实语义，也是本适配器把分片名当**扁平**命名空间用的原因——
	// 引擎生成分片名时不要套目录，否则 List 会漏掉它们。
	page, err := adapter.List(ctx, "")
	if err != nil {
		t.Fatalf("列举: %v", err)
	}
	if len(page.Objects) != 0 {
		t.Fatalf("带子目录的分片不该出现在 Depth:1 列举里，得到 %+v", page.Objects)
	}
	data, err := adapter.Download(ctx, ref)
	if err != nil || string(data) != "分片内容" {
		t.Fatalf("下载: %q, %v", data, err)
	}
	if err := adapter.Delete(ctx, ref); err != nil {
		t.Fatalf("删除: %v", err)
	}
	if err := adapter.Delete(ctx, ref); err != nil {
		t.Fatalf("重复删除必须幂等（404 不算失败）: %v", err)
	}
	page, err = adapter.List(ctx, "")
	if err != nil || len(page.Objects) != 0 {
		t.Fatalf("删除后应为空: %+v, %v", page.Objects, err)
	}
}

// 目录自身不能被当成一个分片——否则第一次同步就会去下载「目录」。
func TestWebDAVListExcludesDirectoryItself(t *testing.T) {
	t.Parallel()
	adapter, fake := newTestAdapter(t)
	// 键是去掉 /dav 前缀之后的路径——与 handler 的 TrimPrefix 一致。
	fake.files["/a"] = []byte("x")
	fake.files["/b"] = []byte("y")
	page, err := adapter.List(context.Background(), "")
	if err != nil {
		t.Fatalf("列举: %v", err)
	}
	if len(page.Objects) != 2 {
		t.Fatalf("应只有两个文件（目录自身要排除），得到 %+v（服务端收到 %v）", page.Objects, fake.seen)
	}
}

// 下载不存在的分片要给出可判定的 ErrNotFound，而不是一个普通错误——
// 引擎据此区分「远端还没有」与「网络坏了」。
func TestWebDAVDownloadMissingReturnsErrNotFound(t *testing.T) {
	t.Parallel()
	adapter, _ := newTestAdapter(t)
	if _, err := adapter.Download(context.Background(), ObjectRef{Name: "missing"}); err != ErrNotFound {
		t.Fatalf("应是 ErrNotFound，得到 %v", err)
	}
}

// 鉴权失败必须是中文且说下一步，不是把 401 原样抛给用户。
func TestWebDAVAuthFailureHasChineseNextStep(t *testing.T) {
	t.Parallel()
	fake := newFakeDAV()
	fake.user, fake.pass = "u", "p"
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	adapter := WebDAV{BaseURL: server.URL + "/dav/", Username: "u", Secret: "wrong"}
	_, err := adapter.List(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "密码") {
		t.Fatalf("鉴权失败应给中文原因，得到 %v", err)
	}
}

// 地址少尾斜杠时服务端回 301：要说清怎么处理，不能只说「HTTP 301」。
func TestWebDAVListExplainsRedirect(t *testing.T) {
	t.Parallel()
	fake := newFakeDAV()
	fake.noSlash = true
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	// 适配器自己会在 BaseURL 末尾补斜杠（objectURL 的 TrimRight + "/"），
	// 所以「用户少写尾斜杠」不会产生 301——这个错误分支要用手动 301 才能走到，
	// 它守的是「服务端因为别的原因回 301」时用户能看懂怎么处理，不是少写斜杠。
	adapter := WebDAV{BaseURL: server.URL + "/dav/", Username: "", Secret: ""}
	if _, err := adapter.List(context.Background(), ""); err != nil {
		t.Fatalf("带尾斜杠时不该触发重定向分支，得到 %v", err)
	}
	// 另一个服务端把 PROPFIND 重定向到别处（真实场景：反代强制 https）。
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://example.org/dav/")
		w.WriteHeader(http.StatusMovedPermanently)
	}))
	t.Cleanup(redirect.Close)
	second := WebDAV{BaseURL: redirect.URL + "/dav/", Username: "", Secret: ""}
	_, err := second.List(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "斜杠") {
		t.Fatalf("重定向应提示补斜杠，得到 %v", err)
	}
}
