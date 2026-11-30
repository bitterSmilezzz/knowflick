// Package syncback 是同步后端的适配器契约（P3-2.1）。
//
// 设计目标：新增一个同步后端只写适配器，**不改引擎**。所以这里只暴露
// 「列举 / 下载 / 上传 / 删除」四件事，分片名的语义由引擎定，适配器只当字节搬运工。
//
// 不解决的问题（避免误以为它承担了）：
//   - 不做冲突判定：那是引擎的事，适配器不知道也不关心两边内容是否相同；
//   - 不做加密：密文由 P3-3 在上传**之前**做好，适配器只搬运已经加密好的字节；
//   - 不做重试与退避：调用方按自己的语义决定重试（同步重放要幂等）。
package syncback

import "context"

// ObjectRef 是远端一个分片的引用。Name 由引擎生成（形如 note/<id>/<revision>），
// 适配器不解释它的语义，只保证「同名读写同一份字节」。
type ObjectRef struct {
	Name string
	// Size 是远端记录的大小（来自列举）。下载前可用来提前拒绝异常大对象。
	// 上传时调用方可留空。
	Size int64
}

// Page 是一次列举的结果：本次看到的对象 + 下次的游标。
type Page struct {
	Objects []ObjectRef
	// Cursor 是不透明字符串；空表示「没有更多」。
	// 引擎只负责把它原样存进 sync_devices.last_cursor 再原样传回来。
	Cursor string
}

// Adapter 是同步后端的统一接口。
//
// 错误口径：远端「没有这个对象」不算错误——List 里不出现、Download 返回
// ErrNotFound 即可；真正的网络或鉴权失败才返回错误，且错误信息必须是中文
// （走 internal/errtext 的 Wrap），带下一步是什么。
type Adapter interface {
	// List 列举自 cursor 以来变化的对象。cursor 为空表示从头开始。
	List(ctx context.Context, cursor string) (Page, error)
	// Download 取一个分片的字节。
	Download(ctx context.Context, ref ObjectRef) ([]byte, error)
	// Upload 写一个分片，同名覆盖（幂等）。
	Upload(ctx context.Context, ref ObjectRef, data []byte) error
	// Delete 删一个分片。对象已不存在时返回 nil——同步重放要幂等。
	Delete(ctx context.Context, ref ObjectRef) error
}
