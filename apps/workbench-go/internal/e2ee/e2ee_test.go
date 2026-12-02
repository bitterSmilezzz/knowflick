package e2ee

// 说明：这条探针原本拿 Rust 手写的产物做「Go 读 Rust 输出」的对照。
// Rust 壳已随 ADR-0042 删除，且 Rust 版从未对外发布（首个 workbench 版本
// workbench-v0.1.0 已经是 Go 版），参照物永远拿不到了——留着只会永远跳过，
// 等于给一段根本不存在的覆盖背书。对应的格式契约改由本包自己的用例守住。

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"os"
	"strings"
	"testing"
)

func TestRoundTripAndTamperDetection(t *testing.T) {
	plaintext := []byte("PK\x03\x04 backup archive bytes")
	blob, err := Encrypt("correct horse", plaintext)
	if err != nil {
		t.Fatal(err)
	}
	// 只比魔数 6 字节：版本位（第 7 字节）不属于魔数，
	// 否则新版本密文会被误报成「不是加密文件」。
	if !bytes.HasPrefix(blob, header[:6]) {
		t.Fatal("blob must start with the KFENC magic")
	}
	restored, err := Decrypt("correct horse", blob)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(restored, plaintext) {
		t.Fatalf("round trip: %q", restored)
	}
	// 错误口令 → 明确说「口令不对」，不是静默坏数据。
	if _, err := Decrypt("wrong", blob); err == nil || !strings.Contains(err.Error(), "口令不对") {
		t.Fatalf("wrong passphrase: %v", err)
	}
	// 服务端篡改一个字节 → GCM 认证失败（同样是那条错误）。
	tampered := append([]byte(nil), blob...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := Decrypt("correct horse", tampered); err == nil || !strings.Contains(err.Error(), "口令不对") {
		t.Fatalf("tampered blob accepted: %v", err)
	}
	// 不是加密文件 / 头不完整。
	// 与 Rust 同口径：短文件先被「头不完整」拦下，但两条错误都必须明确说
	// 「不是 KnowFlick 加密备份」——不能只说「长度不对」，那会让用户以为文件损坏了。
	if _, err := Decrypt("x", []byte("PK-plain-zip")); err == nil || !strings.Contains(err.Error(), "不是 KnowFlick 加密备份") {
		t.Fatalf("plain file accepted: %v", err)
	}
	if _, err := Decrypt("x", blob[:10]); err == nil || !strings.Contains(err.Error(), "头都不完整") {
		t.Fatalf("truncated header: %v", err)
	}
	// 空口令拒绝。
	if _, err := Encrypt("", plaintext); !errors.Is(err, ErrEmptyPassphrase) {
		t.Fatalf("empty passphrase: %v", err)
	}
	// 同一口令两次加密产生不同密文（盐与 nonce 都随机）。
	again, err := Encrypt("correct horse", plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(blob, again) {
		t.Fatal("two encryptions produced identical ciphertext")
	}
}

func TestFutureVersionIsRejectedWithClearMessage(t *testing.T) {
	blob, err := Encrypt("p", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	// 用**尚未定义**的版本号：版本 2 现在是合法版本，拿它当「未来版本」会假绿。
	blob[6] = 3
	if _, err := Decrypt("p", blob); err == nil || !strings.Contains(err.Error(), "版本 3 不认识") {
		t.Fatalf("future version: %v", err)
	}
}

// 新加密写**版本 2**，头里的参数必须与常量一致。
func TestNewEncryptionWritesVersion2Params(t *testing.T) {
	blob, err := Encrypt("p", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	if got := blob[6]; got != VersionArgon2id {
		t.Fatalf("新加密应写版本 2，得到 %d", got)
	}
	if got := binary.LittleEndian.Uint32(blob[8:12]); got != argonTime {
		t.Fatalf("头里的 t: %d，应为 %d", got, argonTime)
	}
	if got := binary.LittleEndian.Uint32(blob[12:16]); got != argonMemory {
		t.Fatalf("头里的 memory: %d，应为 %d", got, argonMemory)
	}
	if got := binary.LittleEndian.Uint32(blob[16:20]); got != uint32(argonThreads) {
		t.Fatalf("头里的 threads: %d，应为 %d", got, argonThreads)
	}
}

// **版本 1 的历史备份必须仍能解开**——这是 ADR-0043 方案 B 的核心承诺。
//
// 手工构造一份版本 1 密文（自研 SHA-256 迭代链 + 头写版本 1），确认 Decrypt 认它。
// 这条用例守的是「换 KDF 不能让老用户已加密的备份永久打不开」。
func TestLegacyVersion1StillDecrypts(t *testing.T) {
	salt := []byte("0123456789abcdef")
	nonce := []byte("0123456789ab")
	key := deriveKeyLegacy("p", salt, 5)
	block, err := aes.NewCipher(key[:])
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("short iteration")
	sealed := gcm.Seal(nil, nonce, plaintext, nil)
	custom := make([]byte, 0, len(header)+4+saltSize+nonceSize+len(sealed))
	custom = append(custom, header[:]...)
	custom[6] = VersionLegacy
	custom = binary.LittleEndian.AppendUint32(custom, 5)
	custom = append(custom, salt...)
	custom = append(custom, nonce...)
	custom = append(custom, sealed...)
	restored, err := Decrypt("p", custom)
	if err != nil {
		t.Fatalf("版本 1 的历史密文必须仍能解开：%v", err)
	}
	if !bytes.Equal(restored, plaintext) {
		t.Fatalf("解出来的内容不对：%q", restored)
	}
}

// 版本 2 的头部参数被改坏时，要明确报「参数不合理」而不是拿离谱的内存量去跑。
func TestCorruptArgon2ParamsAreRejected(t *testing.T) {
	blob, err := Encrypt("p", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	// 把 memory 改成一个离谱的小值。
	binary.LittleEndian.PutUint32(blob[12:16], 0)
	if _, err := Decrypt("p", blob); err == nil {
		t.Fatal("坏参数必须被拒绝")
	}
}

const fixturePassphrase = "correct horse"

// TestExportE2EEFixture 导出 Go 加密的密文，供 Rust 用同一口令解开。
// 两个方向都测：只要有一边的密钥派生或 GCM 参数对不上，对方就解不开。
func TestExportE2EEFixture(t *testing.T) {
	target := os.Getenv("KF_GO_E2EE_FIXTURE")
	if target == "" {
		t.Skip("set KF_GO_E2EE_FIXTURE to export the encrypted fixture")
	}
	plaintext := []byte("PK\x03\x04 端到端加密的备份包内容")
	blob, err := Encrypt(fixturePassphrase, plaintext)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, blob, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target+".plain", plaintext, 0644); err != nil {
		t.Fatal(err)
	}
}

// TestDecryptRustFixture 读 Rust 加密的密文并解密。
