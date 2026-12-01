package syncback

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakePresign 是进程内的最小「S3 预签名」服务端：按查询参数里的 signature
// 校验链接，过期就回 403。测的是**适配器真的照链接走**，不是 mock 适配器。
type fakePresign struct {
	mu    sync.Mutex
	files map[string][]byte
	// expired 为真时所有请求都回 403，模拟预签名过期。
	expired bool
	// secret 是服务端认的签名值。
	secret string
	seen   []string
}

func newFakePresign(secret string) *fakePresign {
	return &fakePresign{files: map[string][]byte{}, secret: secret}
}

func (f *fakePresign) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seen = append(f.seen, r.Method+" "+r.URL.Path)
	if f.expired || r.URL.Query().Get("signature") != f.secret {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	// 预签名链接自带鉴权：客户端不该塞 Basic 头，塞了说明实现搞错了。
	if r.Header.Get("Authorization") != "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, "/")
	switch r.Method {
	case http.MethodGet:
		data, ok := f.files[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write(data)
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
		f.files[key] = body
		w.WriteHeader(http.StatusOK)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func newPresignAdapter(t *testing.T) (S3Presigned, *fakePresign) {
	t.Helper()
	fake := newFakePresign("ok")
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	// 两个分片各自一份预签名链接：这就是降级模式的真实形态（逐对象签发）。
	links := map[string]string{
		"note-a": server.URL + "/note-a?signature=ok",
		"note-b": server.URL + "/note-b?signature=ok",
	}
	return S3Presigned{ObjectURLs: links}, fake
}

// 上传 → 下载 → 列举：三个方法都在真实服务端上闭环。
func TestS3PresignedRoundTrip(t *testing.T) {
	t.Parallel()
	adapter, fake := newPresignAdapter(t)
	ctx := context.Background()
	if err := adapter.Upload(ctx, ObjectRef{Name: "note-a"}, []byte("分片内容")); err != nil {
		t.Fatalf("上传: %v", err)
	}
	data, err := adapter.Download(ctx, ObjectRef{Name: "note-a"})
	if err != nil || string(data) != "分片内容" {
		t.Fatalf("下载: %q, %v", data, err)
	}
	page, err := adapter.List(ctx, "")
	if err != nil || len(page.Objects) != 2 {
		t.Fatalf("列举应返回登记过的两份: %+v, %v", page.Objects, err)
	}
	if page.Objects[0].Name != "note-a" || page.Objects[1].Name != "note-b" {
		t.Fatalf("列举应按名字排序: %+v", page.Objects)
	}
	_ = fake
}

// 没登记的对象：下载给 ErrNotFound（正常业务态），上传给中文错误（配置缺失要说清）。
func TestS3PresignedMissingObjectIsNotAFault(t *testing.T) {
	t.Parallel()
	adapter, _ := newPresignAdapter(t)
	ctx := context.Background()
	if _, err := adapter.Download(ctx, ObjectRef{Name: "missing"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("没登记的分片应是 ErrNotFound，得到 %v", err)
	}
	err := adapter.Upload(ctx, ObjectRef{Name: "missing"}, []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "预签名链接") {
		t.Fatalf("上传没登记的分片应指路登记链接，得到 %v", err)
	}
}

// 链接过期：必须说清怎么修，而不是只回状态码。
func TestS3PresignedExpiredLinkExplainsHowToFix(t *testing.T) {
	t.Parallel()
	adapter, fake := newPresignAdapter(t)
	fake.mu.Lock()
	fake.expired = true
	fake.mu.Unlock()
	ctx := context.Background()
	_, err := adapter.Download(ctx, ObjectRef{Name: "note-a"})
	if err == nil || !strings.Contains(err.Error(), "重新签发") {
		t.Fatalf("过期应提示重新签发，得到 %v", err)
	}
	err = adapter.Upload(ctx, ObjectRef{Name: "note-a"}, []byte("x"))
	if err == nil || !strings.Contains(err.Error(), "重新签发") {
		t.Fatalf("上传过期也应提示重新签发，得到 %v", err)
	}
}

// 删除在预签名模式下做不到：必须返回错误而不是假装成功。
// 静默成功会让引擎以为墓碑已清掉，远端其实还在——已删内容会复活。
func TestS3PresignedDeleteIsExplicitlyUnsupported(t *testing.T) {
	t.Parallel()
	adapter, _ := newPresignAdapter(t)
	if err := adapter.Delete(context.Background(), ObjectRef{Name: "note-a"}); err == nil {
		t.Fatal("预签名模式不支持删除，不能返回 nil")
	} else if !strings.Contains(err.Error(), "不支持删除") {
		t.Fatalf("错误应说明不支持删除，得到 %v", err)
	}
}

// 预签名链接自带鉴权，客户端不能额外塞 Authorization 头。
// 服务端对本例返回 400，所以这条会真的抓到「顺手加了 Basic」这类改动。
func TestS3PresignedDoesNotAddAuthorizationHeader(t *testing.T) {
	t.Parallel()
	adapter, fake := newPresignAdapter(t)
	ctx := context.Background()
	if _, err := adapter.Download(ctx, ObjectRef{Name: "note-a"}); !errors.Is(err, ErrNotFound) {
		// 文件还没写过：404 走 ErrNotFound，说明请求通过了签名与鉴权头检查。
		t.Fatalf("首次下载应是 ErrNotFound，得到 %v", err)
	}
	fake.mu.Lock()
	seen := append([]string(nil), fake.seen...)
	fake.mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("适配器没有发出请求")
	}
}
