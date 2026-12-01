package syncback

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/httpx"
)

// S3Presigned 是 S3 兼容后端的**降级模式**（P3-2.3）：只支持预签名 URL。
//
// 为什么降级而不是手写 SigV4：签名要逐字节对上才有意义，而本仓本机没有
// S3/MinIO 端点，手写的 SigV4 无从复算——没有外部锚点的「看起来对」不能算验证。
// 规格 §2.3 已写明「若三步内跑不通就降级为只支持预签名 URL 模式并如实写进限制」，
// 这条就是那个降级。
//
// 代价必须说清（界面与文档都照此写）：
//   - **不能列举**：预签名 URL 是逐对象的，服务端不会给出「还有哪些分片」，
//     所以 [List] 只返回调用方登记的这份清单，不做增量；
//   - 每个对象要单独签发 URL，分片多时配置量大；
//   - URL 有有效期，过期要重新签发。
//
// 不做的事与其它适配器一致：不判冲突、不加密、不重试。
type S3Presigned struct {
	// Prefix 是分片名映射到 URL 时使用的前缀（通常形如 https://bucket.s3.../dir/），
	// 仅在用 [S3Presigned.WithObjectURLs] 自动拼出 URL 时使用。
	Prefix string
	// ObjectURLs 是「分片名 → 预签名 URL」的映射。
	ObjectURLs map[string]string
}

// WithObjectURLs 用前缀为每个名单里的分片拼出一个预签名 URL。
//
// 仅在调用方已经持有「一份前缀型预签名策略」时有用；前缀策略下每个对象的
// 签名各不相同，实际使用时通常是逐条登记更可靠——这里提供它只是为了让
// 「一次性配置」有个入口，并不假装它能覆盖全部签名场景。
func (s S3Presigned) WithObjectURLs(names []string) S3Presigned {
	if s.Prefix == "" {
		return s
	}
	next := make(map[string]string, len(s.ObjectURLs)+len(names))
	for k, v := range s.ObjectURLs {
		next[k] = v
	}
	for _, name := range names {
		if _, ok := next[name]; ok {
			continue
		}
		next[name] = strings.TrimRight(s.Prefix, "/") + "/" + url.PathEscape(name)
	}
	s.ObjectURLs = next
	return s
}

// List 返回登记过的对象。
//
// 预签名模式没有服务端游标，所以这里**不是增量列举**，只是把配置里的清单给出去。
// 必须如实返回这个限制而不是假装做到了增量：引擎据此算出的「远端有哪些分片」
// 只覆盖配置过的对象，没配置的会被当成「远端没有」。
func (s S3Presigned) List(ctx context.Context, cursor string) (Page, error) {
	_ = cursor
	if len(s.ObjectURLs) == 0 {
		return Page{}, nil
	}
	names := make([]string, 0, len(s.ObjectURLs))
	for name := range s.ObjectURLs {
		names = append(names, name)
	}
	sort.Strings(names)
	refs := make([]ObjectRef, 0, len(names))
	for _, name := range names {
		refs = append(refs, ObjectRef{Name: name})
	}
	return Page{Objects: refs}, nil
}

// Download 用登记过的预签名 URL 取字节。
//
// 没登记的对象返回 [ErrNotFound]：这是正常业务态（本机没配置这一份），
// 不是故障——与 WebDAV 同一口径。
func (s S3Presigned) Download(ctx context.Context, ref ObjectRef) ([]byte, error) {
	link, ok := s.ObjectURLs[ref.Name]
	if !ok || link == "" {
		return nil, ErrNotFound
	}
	status, payload, err := httpx.PresignedGet(ctx, link)
	if err != nil {
		return nil, errtext.Wrap("下载 S3 分片失败", err)
	}
	switch status {
	case 200:
		return payload, nil
	case 403, 401:
		// 预签名 URL 过期最常见的表现就是 403：必须说清怎么修，而不是只说状态码。
		return nil, errors.New("下载 S3 分片失败：预签名链接已过期或无效，请重新签发后更新配置")
	case 404:
		return nil, ErrNotFound
	default:
		return nil, fmt.Errorf("下载 S3 分片失败：HTTP %d", status)
	}
}

// Upload 用登记过的预签名 URL 写字节。
//
// 预签名 PUT 的签名覆盖请求内容，所以**不能**在客户端改字节；同名覆盖是否成立
// 也由签发时的动作决定，适配器不猜。
func (s S3Presigned) Upload(ctx context.Context, ref ObjectRef, data []byte) error {
	link, ok := s.ObjectURLs[ref.Name]
	if !ok || link == "" {
		return errors.New("上传 S3 分片失败：这个分片没有配置预签名链接，请先在同步设置里登记")
	}
	status, payload, err := httpx.PresignedPut(ctx, link, data, "application/octet-stream")
	if err != nil {
		return errtext.Wrap("上传 S3 分片失败", err)
	}
	switch status {
	case 200, 201, 204:
		return nil
	case 403, 401:
		return errors.New("上传 S3 分片失败：预签名链接已过期或权限不足，请重新签发后更新配置")
	case 404:
		return errors.New("上传 S3 分片失败：预签名链接指向的目录不存在，请先在存储端建好目录")
	default:
		return fmt.Errorf("上传 S3 分片失败：HTTP %d %s", status, truncate(payload))
	}
}

// Delete 在预签名模式里**做不到**：常规预签名只覆盖 GET / PUT。
//
// 返回明确的错误而不是 nil：静默「删除成功」会让引擎以为墓碑已经清掉，
// 而远端其实还在——那会让已删内容在下一次同步里复活。
func (s S3Presigned) Delete(ctx context.Context, ref ObjectRef) error {
	_ = ctx
	_ = ref
	return errors.New("预签名模式不支持删除：墓碑只会停止推送，不会清理远端已有分片；如需清理请到存储端手动删除")
}
