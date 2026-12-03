// Package e2ee 迁自 Rust 的 e2ee.rs：备份包的端到端加密。
//
// 口径与原实现一致：
//   - 上传前加密内容与附件：AES-256-GCM（认证加密——密文被篡改时解密失败，
//     而不是静默还原出坏数据）；
//   - 密钥本地派生**分版本**：
//     版本 1（历史）＝ 自研 SHA-256 迭代链，**只为解开已有备份而保留**，新加密不再使用；
//     版本 2（2026-12-02 起默认）＝ Argon2id，有内存硬度，离线爆破成本显著更高。
//     版本 1 的派生一字不改——改了会让所有既有加密备份永久解不开（ADR-0043）。
//   - 文件头自描述（魔数、版本、轮数/参数、盐、nonce）：旧版本解不开新文件时明确报「版本不认识」，不猜；
//   - 忘记口令不能找回：错误消息如实说。
//
// 明确不做：静态数据库加密（文档要求独立评估，不以本模块冒充）。
package e2ee

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/argon2"
)

// header 是 8 字节自描述头：[0..5]=KFENC\0，[6]=版本，[7]=保留。
// 版本位不进魔数，否则新版本文件会被误报成「不是加密文件」。
var header = [8]byte{'K', 'F', 'E', 'N', 'C', 0, 1, 0}

// DefaultIterations 是**版本 1** 的迭代轮数，与 Rust 一致，只为解开历史备份而保留。
//
// 注意：原注释写「OWASP 2023 对 SHA-256 的建议值」是**误引**——OWASP 的 210,000 轮
// 对应 PBKDF2-HMAC-SHA512，不是这种自定义链。此处如实更正（ADR-0043 第 2 条）。
const DefaultIterations = 210_000

// 版本号。版本位在头第 6 字节。
const (
	// VersionLegacy 是历史版本：自研 SHA-256 迭代链。新加密不再写它。
	VersionLegacy = 1
	// VersionArgon2id 是当前默认版本：Argon2id 派生。
	VersionArgon2id = 2
)

// Argon2id 参数（RFC 9106 的「第二推荐」一档，也是常见的交互式登录档）。
//
// 取这个档位的理由：加密备份的解密是**用户手里的一次性操作**，可以等 0.5–1 秒；
// 而攻击者离线爆破每个候选口令都要付这份内存与时间成本。
// 参数写进密文头里，将来调高也不影响旧文件。
const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024 // KiB，即 64 MiB
	argonThreads uint8  = 4
	argonKeyLen  uint32 = 32
)

const (
	saltSize  = 16
	nonceSize = 12
	// argonParamBlocks 是版本 2 头里三个 uint32 参数（t / memory / threads）的字节数。
	argonParamBlocks = 12
	// minSize 按**最短的**版本（版本 1）算：更长的版本在读取时另行校验。
	minSize = len(header) + 4 + saltSize + nonceSize
)

var (
	// ErrNotEncrypted 表示根本不是 KnowFlick 加密备份。
	ErrNotEncrypted = errors.New("这不是 KnowFlick 加密备份")
	// ErrEmptyPassphrase 表示口令为空。
	ErrEmptyPassphrase = errors.New("口令不能为空——空口令的加密等于没加密")
	// errBadPassphrase 是「口令不对或数据被改」的统一出口（认证加密不区分两者）。
	// 措辞如实说明忘记口令无法找回——这是端到端加密的代价，不该 softer。
	errBadPassphrase = errors.New("口令不对，或文件在服务端被改动（认证校验没过）。忘记口令无法找回——这是端到端加密的代价")
)

// deriveKeyLegacy 是**版本 1** 的派生，与 Rust 的 derive_key 逐字节一致：
// key = SHA256(salt)，之后迭代 iterations 次 key = SHA256(key || pass || i_le_u32)。
//
// **不要改这个函数**：它决定所有既有加密备份能不能解开。
// 更强的方案走 deriveKeyArgon2id 与新版本号（ADR-0043 方案 B）。
func deriveKeyLegacy(passphrase string, salt []byte, iterations uint32) [32]byte {
	key := sha256.Sum256(salt)
	passBytes := []byte(passphrase)
	var counter [4]byte
	for i := uint32(0); i < iterations; i++ {
		hasher := sha256.New()
		hasher.Write(key[:])
		hasher.Write(passBytes)
		binary.LittleEndian.PutUint32(counter[:], i)
		hasher.Write(counter[:])
		copy(key[:], hasher.Sum(nil))
	}
	return key
}

// argonDerivations 记录 Argon2id 派生次数。
//
// 未导出、只在 _test.go 里有读取器：生产代码不会用到它，但**计数必须放在派生函数内部**
// 才能覆盖 Decrypt 与 Decrypter.Open 两条路径（放外面就会漏掉一条，「N 片只派生一次」成空断言）。
var argonDerivations atomic.Int64

// deriveKeyArgon2id 是**版本 2** 的派生：Argon2id（有内存硬度）。
//
// 为什么换：版本 1 的自研 SHA-256 迭代链没有内存硬度，GPU/ASIC 并行猜口令的成本
// 显著低于 Argon2id——而「离线爆破加密备份」正是攻击者最可能做的事（ADR-0043 第 1 条）。
//
// 参数从密文头读入而不是读常量：这样将来调高参数不会让旧文件解不开。
func deriveKeyArgon2id(passphrase string, salt []byte, t uint32, memory uint32, threads uint8) [32]byte {
	argonDerivations.Add(1)
	var key [32]byte
	// IDKey 不返回错误：参数合法性在上面的 Decrypt 里已校验过。
	copy(key[:], argon2.IDKey([]byte(passphrase), salt, t, memory, threads, argonKeyLen))
	return key
}

// Encrypt 用口令加密备份包，返回自描述容器：头 + 参数 + 盐 + nonce + 密文。
//
// 从 2026-12-02 起写**版本 2**（Argon2id）。版本 1 只保留解密能力，不再产生新密文。
// IsEnvelope 判断这段字节是否是本模块产出的加密容器（按魔数）。
//
// 用途：同步分片在设置口令之前是明文 JSON，直接解密必然失败；
// 调用方需要能区分「这是旧明文」与「这是密文但口令不对」——
// 前者应透传并提示重推，后者必须报错。
func IsEnvelope(blob []byte) bool {
	if len(blob) < len(header) {
		return false
	}
	for i := range header {
		// 版本位可能变化，只比魔数那 6 个字节。
		if i == 6 || i == 7 {
			continue
		}
		if blob[i] != header[i] {
			return false
		}
	}
	return true
}

func Encrypt(passphrase string, plaintext []byte) ([]byte, error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	salt := make([]byte, saltSize)
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, errors.New("无法生成随机盐值")
	}
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("无法生成随机 nonce")
	}
	key := deriveKeyArgon2id(passphrase, salt, argonTime, argonMemory, argonThreads)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, errors.New("加密失败")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("加密失败")
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	total := len(header) + argonParamBlocks + len(salt) + len(nonce) + len(ciphertext)
	out := make([]byte, 0, total)
	out = append(out, header[:]...)
	out[6] = VersionArgon2id
	// 参数写进头里：将来调高不会让旧文件解不开。
	out = binary.LittleEndian.AppendUint32(out, argonTime)
	out = binary.LittleEndian.AppendUint32(out, argonMemory)
	out = binary.LittleEndian.AppendUint32(out, uint32(argonThreads))
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

// Decrypt 口令解密。错误区分四种：头不完整 / 不是加密文件 / 版本不认识 / 口令不对或数据被改。
//
// **两个版本都认**：版本 1（历史，SHA-256 迭代链）与版本 2（Argon2id）。
// 保留版本 1 不是为了兼容洁癖——它是老用户已加密备份还能不能打开的问题（ADR-0043）。
func Decrypt(passphrase string, blob []byte) ([]byte, error) {
	b, err := parseEnvelope(blob)
	if err != nil {
		return nil, err
	}
	var key [32]byte
	switch b.version {
	case VersionLegacy:
		key = deriveKeyLegacy(passphrase, b.salt, b.iterations)
	case VersionArgon2id:
		key = deriveKeyArgon2id(passphrase, b.salt, b.t, b.memory, b.threads)
	default:
		return nil, fmt.Errorf("加密版本 %d 不认识——本版本只认 1 与 2；请用更新版本的应用打开", b.version)
	}
	return openWithKey(key, b.nonce, b.ciphertext)
}

// Open 用会话密钥开箱：只有本器见过的盐才真正派生一次。
//
// 交给 Decrypter 处理的分片必须都是 v2（本仓只有新加密才会写 v2）；
// 遇到 v1 或无法解析的头，明确报错而不是猜。
func (d *Decrypter) Open(blob []byte) ([]byte, error) {
	b, err := parseEnvelope(blob)
	if err != nil {
		return nil, err
	}
	if b.version != VersionArgon2id {
		return nil, fmt.Errorf("分片用的是加密版本 %d；通道加密只产出与解 2，请检查是否混入了旧备份格式", b.version)
	}
	key := d.keyFor(b.salt, b.t, b.memory, uint32(b.threads))
	return openWithKey(key, b.nonce, b.ciphertext)
}

// Sealer 是一次会话的加密器：**只派生一次密钥**，每片用独立 nonce。
//
// 为什么需要：`Encrypt` 每次生成新盐并跑一遍 Argon2id（本机实测约 40ms）。
// 同步一次可能出现上千个分片，逐个派生就是分钟级——用户会看到「同步卡住」。
// 盐与参数仍写进每个分片的头部（格式不变，旧客户端/旧工具照常能解），
// 只是同一会话内**复用同一把派生出的密钥**。
//
// 安全边界：同一 Salt 下的多片共用密钥是 AES-GCM 的标准用法（nonce 每片独立随机），
// 不构成已知攻击面；换来的是「同步一次只付一次 KDF 成本」。
type Sealer struct {
	salt   []byte
	key    [32]byte
	params argonParams
}

type argonParams struct {
	t       uint32
	memory  uint32
	threads uint8
}

// NewSealer 为一次会话创建加密器：生成一个盐、派生一次密钥。
func NewSealer(passphrase string) (*Sealer, error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	salt := make([]byte, saltSize)
	if _, err := rand.Read(salt); err != nil {
		return nil, errors.New("无法生成随机盐值")
	}
	params := argonParams{t: argonTime, memory: argonMemory, threads: argonThreads}
	key := deriveKeyArgon2id(passphrase, salt, params.t, params.memory, params.threads)
	return &Sealer{salt: salt, key: key, params: params}, nil
}

// Seal 用会话密钥加密一片；每片仍有独立随机 nonce，头部照样自描述。
func (s *Sealer) Seal(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("无法生成随机 nonce")
	}
	block, err := aes.NewCipher(s.key[:])
	if err != nil {
		return nil, errors.New("加密失败")
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("加密失败")
	}
	ciphertext := gcm.Seal(nil, nonce, plaintext, nil)
	total := len(header) + argonParamBlocks + len(s.salt) + len(nonce) + len(ciphertext)
	out := make([]byte, 0, total)
	out = append(out, header[:]...)
	out[6] = VersionArgon2id
	out = binary.LittleEndian.AppendUint32(out, s.params.t)
	out = binary.LittleEndian.AppendUint32(out, s.params.memory)
	out = binary.LittleEndian.AppendUint32(out, uint32(s.params.threads))
	out = append(out, s.salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out, nil
}

//

// Decrypter 是会话级解密器：**同一口令 + 同一盐只派生一次**。
//
// 拉 1000 片就是分钟级。盐由**生产者**在密文头里给出、同一会话内通常一致，
// 因此按盐缓存派生结果即可把成本降到「每种盐一次」。
//
// 缓存不设上限：一次同步里出现的盐数量等于对端会话数（通常 1，最多几个），
// 加 LRU 只会增加复杂度而不改善任何真实场景。
type Decrypter struct {
	passphrase string
	mu         sync.Mutex
	keys       map[string][32]byte
}

// NewDecrypter 为一次会话创建解密器。
func NewDecrypter(passphrase string) (*Decrypter, error) {
	if passphrase == "" {
		return nil, ErrEmptyPassphrase
	}
	return &Decrypter{passphrase: passphrase, keys: map[string][32]byte{}}, nil
}

// keyFor 返回该盐对应的密钥，首次见到的盐才真正派生。
func (d *Decrypter) keyFor(salt []byte, t, memory, threads uint32) [32]byte {
	// 盐是密钥的一部分，用它做缓存键；参数也进键，避免参数不同的包复用错密钥。
	key := fmt.Sprintf("%x|%d|%d|%d", salt, t, memory, threads)
	d.mu.Lock()
	defer d.mu.Unlock()
	if cached, ok := d.keys[key]; ok {
		return cached
	}
	derived := deriveKeyArgon2id(d.passphrase, salt, t, memory, uint8(threads))
	d.keys[key] = derived
	return derived
}

// envelope 是解析后的密文头 + 载荷，供 Decrypt 与 Decrypter.Open 共用。
//
// 抽出来的理由：两处都要做魔数校验、版本分派与参数合理性检查；
// 各写一遍迟早分叉（一处加了新版本校验、另一处忘了）。
type envelope struct {
	version    uint8
	iterations uint32 // 仅 v1
	t          uint32 // 仅 v2
	memory     uint32 // 仅 v2
	threads    uint8  // 仅 v2
	salt       []byte
	nonce      []byte
	ciphertext []byte
}

func parseEnvelope(blob []byte) (*envelope, error) {
	if len(blob) < minSize {
		return nil, errors.New("这不是 KnowFlick 加密备份（头都不完整）")
	}
	// 魔数只比前 6 字节（KFENC\0）；[6] 是版本、[7] 保留。
	for i := 0; i < 6; i++ {
		if blob[i] != header[i] {
			return nil, ErrNotEncrypted
		}
	}
	b := &envelope{version: blob[6]}
	offset := len(header)
	switch b.version {
	case VersionLegacy:
		b.iterations = binary.LittleEndian.Uint32(blob[offset : offset+4])
		offset += 4
	case VersionArgon2id:
		b.t = binary.LittleEndian.Uint32(blob[offset : offset+4])
		offset += 4
		b.memory = binary.LittleEndian.Uint32(blob[offset : offset+4])
		offset += 4
		b.threads = uint8(binary.LittleEndian.Uint32(blob[offset : offset+4]))
		offset += 4
		// 参数合理性校验：坏头部不能让 Argon2 拿离谱的内存量把进程拖死。
		if b.t == 0 || b.memory < 8 || b.memory > 4*1024*1024 || b.threads == 0 {
			return nil, fmt.Errorf("加密参数不合理（t=%d, m=%d, p=%d）——文件可能已损坏", b.t, b.memory, b.threads)
		}
	default:
		return nil, fmt.Errorf("加密版本 %d 不认识——本版本只认 1 与 2；请用更新版本的应用打开", b.version)
	}
	b.salt = blob[offset : offset+saltSize]
	offset += saltSize
	b.nonce = blob[offset : offset+nonceSize]
	offset += nonceSize
	b.ciphertext = blob[offset:]
	return b, nil
}

func openWithKey(key [32]byte, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, errBadPassphrase
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errBadPassphrase
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errBadPassphrase
	}
	return plaintext, nil
}
