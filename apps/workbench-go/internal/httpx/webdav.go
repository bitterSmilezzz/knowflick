package httpx

import (
	"context"
	"net/http"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

// MaxSyncObjectBytes 是单个同步分片的上限。比剪藏的 4 MiB 大：分片里可能带附件字节。
const MaxSyncObjectBytes = 64 * 1024 * 1024

// webdavDo 是 WebDAV 的四个方法共用的请求骨架：地址校验、Basic 鉴权、
// 不跟随重定向（3xx 交给调用方判断——PROPFIND 的 301 意味着路径少了尾斜杠）。
func webdavDo(ctx context.Context, method, raw, username, password, contentType string, body []byte, depth string) (int, []byte, http.Header, error) {
	target, err := ValidateURL(raw)
	if err != nil {
		return 0, nil, nil, err
	}
	var reader *strings.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return 0, nil, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if depth != "" {
		req.Header.Set("Depth", depth)
	}
	if username != "" {
		req.SetBasicAuth(username, password)
	}
	client := NewClient(target, 120*time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, nil, errtext.Wrap(method+" 请求失败", err)
	}
	defer resp.Body.Close()
	// 分片可能含附件：上限按同步对象算，不按剪藏算。
	payload, readErr := readCapped(resp.Body, MaxSyncObjectBytes)
	if readErr != nil {
		return resp.StatusCode, nil, resp.Header, readErr
	}
	return resp.StatusCode, payload, resp.Header, nil
}

// WebDAVGet 下载一个对象。404 表示远端没有它（调用方据此判断「未上传」而非故障）。
func WebDAVGet(ctx context.Context, raw, username, password string) (int, []byte, error) {
	status, body, _, err := webdavDo(ctx, http.MethodGet, raw, username, password, "", nil, "")
	return status, body, err
}

// WebDAVPropfind 列举目录下的条目，Depth 固定为 1（只列直接子项）。
// 返回原始 XML：解析放在 webdav 适配器里，httpx 只管搬运。
func WebDAVPropfind(ctx context.Context, raw, username, password string) (int, []byte, error) {
	// 这个 body 曾被写成 `<getcontentlength</getcontentlength>`（少一个 '>'），
	// 是无效 XML——假服务端不解析请求体所以没暴露，真实 x/net/webdav 直接回 400。
	// 教训：凡是「我们自己生成的协议报文」，假对端不校验就等于没测。
	const body = `<?xml version="1.0" encoding="utf-8"?>
<propfind xmlns="DAV:"><prop><getcontentlength/><getetag/><resourcetype/></prop></propfind>`
	status, payload, _, err := webdavDo(ctx, "PROPFIND", raw, username, password, "application/xml; charset=utf-8", []byte(body), "1")
	return status, payload, err
}

// WebDAVDelete 删除一个对象。404 视为「已经不在」，不算失败（同步重放要幂等）。
func WebDAVDelete(ctx context.Context, raw, username, password string) (int, []byte, error) {
	status, body, _, err := webdavDo(ctx, http.MethodDelete, raw, username, password, "", nil, "")
	return status, body, err
}

// WebDAVMkcol 建目录。405 表示已存在——幂等，不算失败。
func WebDAVMkcol(ctx context.Context, raw, username, password string) (int, []byte, error) {
	status, body, _, err := webdavDo(ctx, "MKCOL", raw, username, password, "", nil, "")
	return status, body, err
}

// PresignedGet 用预签名链接取字节。
//
// 与 WebDAV 的方法分开：预签名链接**自带鉴权**，不能再塞 Basic 头
// （多塞一个 Authorization 会让签名对不上，服务端直接 403）。
// 地址校验、超时与上限与其它请求同一口径。
func PresignedGet(ctx context.Context, raw string) (int, []byte, error) {
	return presignedDo(ctx, http.MethodGet, raw, nil, "")
}

// PresignedPut 用预签名链接写字节。同上，不带任何额外鉴权头。
func PresignedPut(ctx context.Context, raw string, body []byte, contentType string) (int, []byte, error) {
	return presignedDo(ctx, http.MethodPut, raw, body, contentType)
}

func presignedDo(ctx context.Context, method, raw string, body []byte, contentType string) (int, []byte, error) {
	target, err := ValidateURL(raw)
	if err != nil {
		return 0, nil, err
	}
	var reader *strings.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(ctx, method, target.String(), reader)
	if err != nil {
		return 0, nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	client := NewClient(target, 120*time.Second)
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, errtext.Wrap(method+" 请求失败", err)
	}
	defer resp.Body.Close()
	payload, readErr := readCapped(resp.Body, MaxSyncObjectBytes)
	if readErr != nil {
		return resp.StatusCode, nil, readErr
	}
	return resp.StatusCode, payload, nil
}
