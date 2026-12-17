package e2ee

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

// TestDecryptAndroidE2EEVector 读 Kotlin 侧生成的 v2 密文并解密：
// 只要 Android 的 Argon2id 参数、头布局或 GCM 参数与 Go 不一致，这一条就会红。
func TestDecryptAndroidE2EEVector(t *testing.T) {
	raw, err := os.ReadFile("../../../../apps/android/shared-data/src/jvmTest/resources/sync-e2ee-vectors.json")
	if err != nil {
		t.Fatalf("读取跨端 E2EE 夹具失败：%v", err)
	}
	var fixture struct {
		Passphrase       string `json:"passphrase"`
		Plaintext        string `json:"plaintext"`
		KotlinCiphertext string `json:"kotlinCiphertext"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("解析跨端 E2EE 夹具失败：%v", err)
	}
	plaintext, err := base64.StdEncoding.DecodeString(fixture.Plaintext)
	if err != nil {
		t.Fatal(err)
	}
	blob, err := base64.StdEncoding.DecodeString(fixture.KotlinCiphertext)
	if err != nil {
		t.Fatal(err)
	}
	if !IsEnvelope(blob) {
		t.Fatal("Kotlin 密文应以 KFENC 魔数开头")
	}
	restored, err := Decrypt(fixture.Passphrase, blob)
	if err != nil {
		t.Fatalf("Go 无法解开 Kotlin 密文：%v", err)
	}
	if string(restored) != string(plaintext) {
		t.Fatalf("解密内容不一致：%q", restored)
	}
	dec, err := NewDecrypter(fixture.Passphrase)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := dec.Open(blob)
	if err != nil || string(opened) != string(plaintext) {
		t.Fatalf("会话解密器无法解开 Kotlin 密文：%v", err)
	}
}
