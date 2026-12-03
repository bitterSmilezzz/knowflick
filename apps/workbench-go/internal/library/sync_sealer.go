package library

import (
	"context"
	"errors"
	"sync"

	"knowflick.local/workbench-go/internal/e2ee"
	"knowflick.local/workbench-go/internal/syncback"
)

// 同步分片的信封加密（P3-3）。
//
// 设计取舍（写在这里，避免下一次有人「顺手」改成透明加解密）：
//
//  1. **只包一层，不改分片本身**。分片的 JSON 结构与内容寻址文件名都保持原样——
//     文件名里已经含内容摘要（`syncShardName + "." + shardDigest`），若对明文加密后再算摘要，
//     同一内容会因随机盐/nonce 得到不同文件名，去重与「远端永不删除」的语义都会失效。
//     所以**摘要仍按明文计算**，加密只发生在 Upload 的最后一刻。
//
//  2. **口令不参与摘要**：换口令不该导致全库重新上传。
//
//  3. **未配置口令时行为完全不变**（明文上行）。这不是「默认不安全」，而是**兼容性**：
//     已有多设备用户的远端分片是明文，突然强制加密会让它们全部读不出来。
//     是否强制由界面提示决定，引擎只认「有没有 sealer」。
//
//  4. **解密失败必须明确报错**，不能静默当成空分片——那会表现为「同步成功但什么都没拉到」。

// SyncPassphraseCredential 是同步通道加密口令的凭据文件名。
//
// 与 webdav.credential 同一机制：独立文件、0600、不进 settings.json、不进导出。
const SyncPassphraseCredential = "sync-passphrase.credential"

// ShardSealer 包装一个同步适配器，在 Upload 前加密、Download 后解密。
//
// 它实现 syncback.Adapter，因此引擎侧一行都不用改——这正是 P3-2.4「新增后端只写适配器」
// 那条契约的同一种用法：能力叠加也用适配器包装，而不是往引擎里塞分支。
type ShardSealer struct {
	inner      syncback.Adapter
	passphrase string
	// plainShards 统计本次下载到的**旧明文**分片数（见 Download 的注释）。
	plainShards int
	// sealer 是会话级加密器，懒创建（见 Upload 的注释）。
	sealer *e2ee.Sealer
	// mu 保护下面几个懒创建/自增字段：internal/library 在 -race CI job 覆盖范围内。
	mu        sync.Mutex
	decrypter *e2ee.Decrypter
}

// PlainShards 返回本次下载到的旧明文分片数（0 表示全部已是密文）。
func (s *ShardSealer) PlainShards() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.plainShards
}

// sealAdapter 在给定口令下包装适配器；口令为空时原样返回（行为不变）。
// SealAdapter 在给定口令下包装适配器；口令为空时原样返回（行为不变）。
func SealAdapter(inner syncback.Adapter, passphrase string) syncback.Adapter {
	return sealAdapter(inner, passphrase)
}

// ShardsSealerCounter 让调用方能读到「本次拉到了几个旧明文分片」。
//
// 为什么需要：`SealAdapter` 返回接口，调用方取不到 `*ShardSealer` 上的计数。
// 而「旧明文分片」这条信息必须能进回执——否则用户不知道加密只对新分片生效，
// 会以为「开了加密但远端还是明文」。
type ShardsSealerCounter = *ShardSealer

// SealAdapterWithCounter 与 SealAdapter 相同，但把计数句柄一并返回（口令为空时返回 nil）。
func SealAdapterWithCounter(inner syncback.Adapter, passphrase string) (syncback.Adapter, ShardsSealerCounter) {
	if passphrase == "" {
		return inner, nil
	}
	s := &ShardSealer{inner: inner, passphrase: passphrase}
	return s, s
}

func sealAdapter(inner syncback.Adapter, passphrase string) syncback.Adapter {
	if passphrase == "" {
		return inner
	}
	return &ShardSealer{inner: inner, passphrase: passphrase}
}

// List 直接透传：对象名是内容寻址的，加密与否都一样。
func (s *ShardSealer) List(ctx context.Context, cursor string) (syncback.Page, error) {
	return s.inner.List(ctx, cursor)
}

// Upload 先把明文 JSON 加密再上传。
func (s *ShardSealer) Upload(ctx context.Context, ref syncback.ObjectRef, body []byte) error {
	// 会话级加密器：**一次会话只派生一次密钥**（Argon2id 约 40ms，逐片派生会让
	// 上千分片的同步变成分钟级）。每片仍有独立 nonce，头部格式不变。
	s.mu.Lock()
	if s.sealer == nil {
		sealer, err := e2ee.NewSealer(s.passphrase)
		if err != nil {
			s.mu.Unlock()
			return err
		}
		s.sealer = sealer
	}
	sessionSealer := s.sealer
	s.mu.Unlock()
	sealed, err := sessionSealer.Seal(body)
	if err != nil {
		return err
	}
	return s.inner.Upload(ctx, ref, sealed)
}

// Download 先解密再交给引擎；失败时明确报错（绝不返回空内容冒充成功）。
func (s *ShardSealer) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	sealed, err := s.inner.Download(ctx, ref)
	if err != nil {
		return nil, err
	}
	// 既有远端（设置口令之前上传的）是**明文 JSON**。直接解密必然失败，
	// 而那会让「刚打开加密」的用户整次 Pull 挂死。
	//
	// 处理口径：先看是不是本模块的容器格式。不是就原样透传——证明它来自未加密的旧客户端。
	// **但必须留痕**：调用方据此提示「本次拉到 N 个旧明文分片，重新推送一次即可完成加密」。
	if !e2ee.IsEnvelope(sealed) {
		s.mu.Lock()
		s.plainShards++
		s.mu.Unlock()
		return sealed, nil
	}
	// 会话级解密器：同一口令 + 同一盐只派生一次（逐片派生会让上千分片变成分钟级）。
	s.mu.Lock()
	if s.decrypter == nil {
		d, err := e2ee.NewDecrypter(s.passphrase)
		if err != nil {
			s.mu.Unlock()
			return nil, err
		}
		s.decrypter = d
	}
	sessionDecrypter := s.decrypter
	s.mu.Unlock()
	plain, err := sessionDecrypter.Open(sealed)
	if err != nil {
		return nil, errors.New("无法解密远端同步分片：口令可能与此前不一致，或该分片是用别的口令上传的")
	}
	return plain, nil
}

// Delete 直接透传：删除按对象名走，与内容是否加密无关。
//
// 必须实现：`syncback.Adapter` 要求四个方法，少一个就编译不过（下面那行断言会拦住）。
func (s *ShardSealer) Delete(ctx context.Context, ref syncback.ObjectRef) error {
	return s.inner.Delete(ctx, ref)
}

// 确保 ShardSealer 真的实现了适配器接口（编译期断言，比文档可靠）。
var _ syncback.Adapter = (*ShardSealer)(nil)
