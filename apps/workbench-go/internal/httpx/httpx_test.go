package httpx

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestValidateURLRules(t *testing.T) {
	ok := []string{"https://example.com/a", "http://localhost:11434/v1", "http://127.0.0.1:8080", "http://[::1]:9000"}
	for _, raw := range ok {
		if _, err := ValidateURL(raw); err != nil {
			t.Fatalf("rejected valid url %q: %v", raw, err)
		}
	}
	bad := []string{
		"http://example.com",
		"ftp://example.com",
		"https://user:pass@example.com",
		"not a url",
		"",
	}
	for _, raw := range bad {
		if _, err := ValidateURL(raw); err == nil {
			t.Fatalf("accepted unsafe url %q", raw)
		}
	}
}

// TestPrintsLoopbackVerdictsForCrossPlatformParity 不 assert，只打印判定。
// tools/check_loopback_parity.mjs 用它把 Go 与 TypeScript 两套实现逐条对照；
// 地址批次必须与那个脚本、Android 的 LoopbackHostTest.kt 三处相同。
func TestPrintsLoopbackVerdictsForCrossPlatformParity(t *testing.T) {
	hosts := []string{
		"127.0.0.1",
		"localhost",
		"::1",
		"[::1]",
		"0:0:0:0:0:0:0:1",
		"[0:0:0:0:0:0:0:1]",
		"::",
		"[::]",
		"::ffff:127.0.0.1",
		"[::ffff:7f00:1]",
		"[2001:db8::1]",
		"192.168.1.10",
		"10.0.0.1",
		"example.com",
		"",
		"not a host",
	}
	for _, host := range hosts {
		fmt.Printf("PARITY\t%s\t%t\n", host, IsLoopbackHost(host))
	}
}

func TestLoopbackBypassesProxyAndOthersDoNot(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "::1", "0:0:0:0:0:0:0:1"} {
		if !IsLoopbackHost(host) {
			t.Fatalf("%q should be loopback", host)
		}
	}
	for _, host := range []string{"example.com", "192.168.1.1", "10.0.0.1"} {
		if IsLoopbackHost(host) {
			t.Fatalf("%q should not be loopback", host)
		}
	}
}

func TestFetchClipDecodesAndCaps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != userAgent {
			t.Errorf("unexpected user agent %q", r.Header.Get("User-Agent"))
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("剪藏正文"))
	}))
	defer server.Close()
	page, err := FetchClip(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if page.Text != "剪藏正文" || page.FinalURL != server.URL {
		t.Fatalf("clip page: %+v", page)
	}
}

func TestFetchClipRejectsNonLoopbackHTTP(t *testing.T) {
	if _, err := FetchClip(context.Background(), "http://example.com"); err == nil {
		t.Fatal("non-loopback http accepted")
	}
}

func TestFetchClipFollowsRedirectAndReportsFinalURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/from" {
			http.Redirect(w, r, "/to", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("最终页正文"))
	}))
	defer srv.Close()

	page, err := FetchClip(context.Background(), srv.URL+"/from")
	if err != nil {
		t.Fatal(err)
	}
	if page.Text != "最终页正文" {
		t.Fatalf("正文应来自最终页，实际 %q", page.Text)
	}
	if page.FinalURL != srv.URL+"/to" {
		t.Fatalf("最终地址应为 /to，实际 %q", page.FinalURL)
	}
}

func TestFetchClipStopsAfterFiveRedirects(t *testing.T) {
	// 有限跳转链可以验证准确的边界。无限重定向在上限被改大后仍会报错。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var n int
		if _, err := fmt.Sscanf(r.URL.Path, "/%d", &n); err != nil || n <= 0 {
			_, _ = w.Write([]byte("到了"))
			return
		}
		http.Redirect(w, r, fmt.Sprintf("/%d", n-1), http.StatusFound)
	}))
	defer srv.Close()

	// 6 次跳转超过上限 5 → 必须失败
	_, err := FetchClip(context.Background(), srv.URL+"/6")
	if err == nil {
		t.Fatal("6 次跳转超过了 5 跳上限，应当失败")
	}
	if !strings.Contains(err.Error(), "跳转次数过多") {
		t.Fatalf("错误应来自本包的上限，实际 %v", err)
	}

	// 5 次跳转恰好在上限内 → 必须成功（否则就不是「最多 5 跳」而是「少于 5 跳」）
	page, err := FetchClip(context.Background(), srv.URL+"/5")
	if err != nil {
		t.Fatalf("5 次跳转应当被允许，实际 %v", err)
	}
	if page.Text != "到了" {
		t.Fatalf("应当读到终点正文，实际 %q", page.Text)
	}
}

func TestFetchClipValidatesRedirectScheme(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "ftp://127.0.0.1/resource", http.StatusFound)
	}))
	defer srv.Close()

	_, err := FetchClip(context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "只接受 http 或 https 链接") {
		t.Fatalf("重定向应由 URL 策略拒绝，实际 %v", err)
	}
}

func TestRedactSecrets(t *testing.T) {
	text := "failed with sk-abcdefghijklmnop and token AKIAIOSFODNN7EXAMPLE"
	redacted := RedactSecrets(text)
	if strings.Contains(redacted, "sk-abcdefghijklmnop") || strings.Contains(redacted, "AKIAIOSFODNN7EXAMPLE") {
		t.Fatalf("secret leaked: %s", redacted)
	}
	if !strings.Contains(redacted, "[已隐藏]") {
		t.Fatalf("no redaction marker: %s", redacted)
	}
	if RedactSecrets("普通错误信息") != "普通错误信息" {
		t.Fatal("plain text was modified")
	}
}

func TestWebDAVPutSendsBasicAuthAndBody(t *testing.T) {
	var gotAuth, gotBody, gotType string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method %s", r.Method)
		}
		gotAuth = r.Header.Get("Authorization")
		gotType = r.Header.Get("Content-Type")
		buf := new(strings.Builder)
		_, _ = io.Copy(buf, r.Body)
		gotBody = buf.String()
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	status, _, err := WebDAVPut(context.Background(), server.URL, "user", "pass", []byte("payload"), "application/json")
	if err != nil || status != http.StatusCreated {
		t.Fatalf("status %d err %v", status, err)
	}
	if gotBody != "payload" || gotType != "application/json" {
		t.Fatalf("body %q type %q", gotBody, gotType)
	}
	if !strings.HasPrefix(gotAuth, "Basic ") {
		t.Fatalf("missing basic auth: %q", gotAuth)
	}
}

func TestDecodeBodyHandlesGBK(t *testing.T) {
	// 「中文」的 GBK 编码：D6 D0 CE C4。只按 UTF-8 读会得到乱码。
	gbk := []byte{0xD6, 0xD0, 0xCE, 0xC4}
	if got := decodeBody(gbk, "text/html; charset=gbk"); got != "中文" {
		t.Fatalf("header charset gbk: %q", got)
	}
	// 没有 charset 声明、也没有 meta 标签时按 UTF-8 处理（与 Rust 同）：原始 GBK 字节不猜。
	if got := decodeBody(gbk, "text/html"); got != string(gbk) {
		t.Fatalf("no charset should pass through: %q", got)
	}
	meta := append([]byte("<html><head><meta charset='gbk'></head><body>"), gbk...)
	if got := decodeBody(meta, "text/html"); !strings.Contains(got, "中文") {
		t.Fatalf("meta tag charset not applied: %q", got)
	}
	if got := decodeBody([]byte("普通 UTF-8"), "text/html; charset=utf-8"); got != "普通 UTF-8" {
		t.Fatalf("utf-8 passthrough: %q", got)
	}
	if got := decodeBody([]byte("未知编码保持原样"), "text/html; charset=x-unknown"); got != "未知编码保持原样" {
		t.Fatalf("unknown charset should pass through: %q", got)
	}
}
