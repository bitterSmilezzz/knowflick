package syncback

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/httpx"
)

// ErrNotFound 表示远端没有这个分片。
// 单独一个错误值而不是裸 404：引擎要能区分「远端没有」与「网络坏了」，
// 前者是正常业务态（首次同步），后者要让用户知道。
var ErrNotFound = errors.New("远端没有这个同步分片")

// WebDAV 把 WebDAV 目录当一个扁平命名空间用（P3-2.2）。
//
// 为什么扁平而不是建子目录：分片名本身就带 kind/id/revision，
// 再套目录只会让 MKCOL 与列举的失败模式变多；WebDAV 的 PROPFIND 在深目录上的
// 兼容差异（有些服务端 Depth:1 不返回子目录里的文件）也是已知坑。
type WebDAV struct {
	BaseURL  string
	Username string
	Secret   string
}

func (w WebDAV) objectURL(name string) string {
	base := strings.TrimRight(w.BaseURL, "/")
	// 分片名里可能有以 / 开头的怪值（引擎不该产生，但适配器要能兜住）：
	// 逐个 PathEscape 再拼，避免 ../ 之类的路径穿越。
	parts := strings.Split(strings.Trim(name, "/"), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return base + "/" + strings.Join(parts, "/")
}

// List 用 PROPFIND Depth:1 列出目录下的文件。
// WebDAV 没有服务端游标，所以 Cursor 在这里没有意义：每次都是全量列举。
// 这不是偷懒——增量语义由引擎用 sync_state.revision 承担，
// 适配器只负责「远端现在有哪些对象」。
func (w WebDAV) List(ctx context.Context, cursor string) (Page, error) {
	_ = cursor
	status, payload, err := httpx.WebDAVPropfind(ctx, w.objectURL(""), w.Username, w.Secret)
	if err != nil {
		return Page{}, errtext.Wrap("列举同步目录失败", err)
	}
	switch status {
	case 207, 200:
	case 301, 302:
		return Page{}, errors.New("列举同步目录失败：服务端要求重定向，请在地址末尾补上斜杠后重试")
	case 401, 403:
		return Page{}, errors.New("列举同步目录失败：账号或密码不对，或该账号没有目录权限")
	case 404:
		return Page{}, errors.New("列举同步目录失败：目录不存在，请先在服务器上建好同步目录")
	default:
		return Page{}, fmt.Errorf("列举同步目录失败：HTTP %d", status)
	}
	refs, err := parsePropfind(payload)
	if err != nil {
		return Page{}, errtext.Wrap("列举同步目录失败", err)
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].Name < refs[j].Name })
	return Page{Objects: refs}, nil
}

// Download 取一个分片。404 归为 ErrNotFound，其它状态码是故障。
func (w WebDAV) Download(ctx context.Context, ref ObjectRef) ([]byte, error) {
	status, payload, err := httpx.WebDAVGet(ctx, w.objectURL(ref.Name), w.Username, w.Secret)
	if err != nil {
		return nil, errtext.Wrap("下载同步分片失败", err)
	}
	switch status {
	case 200:
		return payload, nil
	case 404:
		return nil, ErrNotFound
	case 401, 403:
		return nil, errors.New("下载同步分片失败：账号或密码不对，或该账号没有读取权限")
	default:
		return nil, fmt.Errorf("下载同步分片失败：HTTP %d", status)
	}
}

// Upload 写一个分片。父目录不存在时先建（MKCOL 幂等）。
func (w WebDAV) Upload(ctx context.Context, ref ObjectRef, data []byte) error {
	if dir := strings.TrimSuffix(ref.Name, "/"+lastSegment(ref.Name)); dir != ref.Name && dir != "" {
		// 只在分片名真的带子目录时才建父目录；扁平命名空间下这里是空操作。
		if status, _, err := httpx.WebDAVMkcol(ctx, w.objectURL(dir), w.Username, w.Secret); err != nil {
			return errtext.Wrap("创建同步子目录失败", err)
		} else if status != 201 && status != 200 && status != 204 && status != 405 {
			return fmt.Errorf("创建同步子目录失败：HTTP %d", status)
		}
	}
	status, payload, err := httpx.WebDAVPut(ctx, w.objectURL(ref.Name), w.Username, w.Secret, data, "application/octet-stream")
	if err != nil {
		return errtext.Wrap("上传同步分片失败", err)
	}
	switch status {
	case 200, 201, 204:
		return nil
	case 409:
		return errors.New("上传同步分片失败：目标目录不存在，请在服务器上建好同步目录后重试")
	case 401, 403:
		return errors.New("上传同步分片失败：账号或密码不对，或该账号没有写入权限")
	case 412:
		return errors.New("上传同步分片失败：服务端要求条件请求（If-Match），该服务端不支持本应用的同步方式")
	default:
		return fmt.Errorf("上传同步分片失败：HTTP %d %s", status, truncate(payload))
	}
}

// Delete 删一个分片。404 与 410 都算成功：同步重放要幂等。
func (w WebDAV) Delete(ctx context.Context, ref ObjectRef) error {
	status, payload, err := httpx.WebDAVDelete(ctx, w.objectURL(ref.Name), w.Username, w.Secret)
	if err != nil {
		return errtext.Wrap("删除同步分片失败", err)
	}
	switch status {
	case 200, 204, 404, 410:
		return nil
	case 401, 403:
		return errors.New("删除同步分片失败：账号或密码不对，或该账号没有删除权限")
	default:
		return fmt.Errorf("删除同步分片失败：HTTP %d %s", status, truncate(payload))
	}
}

func lastSegment(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func truncate(payload []byte) string {
	if len(payload) > 200 {
		return string(payload[:200])
	}
	return string(payload)
}

// davMultistatus 是 PROPFIND 响应的最小结构：只要 href 与 getcontentlength。
// 只认这两个字段是有意的——多认字段会让兼容性跟着服务端实现漂移。
type davMultistatus struct {
	Responses []struct {
		Href     string `xml:"DAV: href"`
		Propstat []struct {
			Prop struct {
				Length string `xml:"getcontentlength"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
}

// parsePropfind 把 PROPFIND 的 XML 解析成 ObjectRef 列表。
//
// 两条容易错的地方：
//  1. 响应里**包含目录自身**（结尾带斜杠的 href），必须排除，否则第一次同步
//     就会把「目录」当成一个分片去下载；
//  2. href 是 URL 里的一段，可能被百分号转义、也可能带服务端的前缀，
//     所以按「最后一个路径段」反向解码得出分片名——不能用整体前缀裁剪，
//     因为服务端返回的前缀常常与请求路径不一致（实测 Nextcloud 会加 /remote.php/…）。
func parsePropfind(payload []byte) ([]ObjectRef, error) {
	var doc davMultistatus
	if err := xml.Unmarshal(payload, &doc); err != nil {
		return nil, errors.New("列举同步目录失败：服务端返回的不是有效 XML")
	}
	seen := map[string]bool{}
	var refs []ObjectRef
	for _, resp := range doc.Responses {
		href := strings.TrimSpace(resp.Href)
		if href == "" || strings.HasSuffix(href, "/") {
			continue
		}
		segment := lastSegment(strings.TrimSuffix(href, "/"))
		name, err := url.PathUnescape(segment)
		if err != nil {
			continue
		}
		if name == "" || seen[name] {
			continue
		}
		var size int64
		for _, ps := range resp.Propstat {
			if ps.Prop.Length == "" {
				continue
			}
			var n int64
			for _, ch := range ps.Prop.Length {
				if ch < '0' || ch > '9' {
					n = -1
					break
				}
				n = n*10 + int64(ch-'0')
			}
			if n >= 0 {
				size = n
			}
			break
		}
		seen[name] = true
		refs = append(refs, ObjectRef{Name: name, Size: size})
	}
	return refs, nil
}
