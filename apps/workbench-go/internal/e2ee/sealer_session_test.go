package e2ee

import "testing"

// 会话级加密器只派生一次密钥（P3-3 的性能承诺）。
//
// 为什么在 e2ee 包内测：跨包导出测试 API（ArgonDerivationsForTest）会把仅测试用的
// 符号带进生产二进制；本包自测则完全不需要导出。
func TestSealerDerivesOnceForManyPieces(t *testing.T) {
	resetArgonDerivationsForTest()
	sealer, err := NewSealer("会话口令")
	if err != nil {
		t.Fatalf("创建加密器失败：%v", err)
	}
	const pieces = 8
	blobs := make([][]byte, 0, pieces)
	for i := 0; i < pieces; i++ {
		scaled, err := sealer.Seal([]byte("piece"))
		if err != nil {
			t.Fatalf("加密第 %d 片失败：%v", i, err)
		}
		blobs = append(blobs, scaled)
	}
	if got := argonDerivationsForTest(); got != 1 {
		t.Fatalf("加密 %d 片应只派生 1 次，实际 %d 次", pieces, got)
	}

	// 解密同理：同一盐只派生一次。
	resetArgonDerivationsForTest()
	decrypter, err := NewDecrypter("会话口令")
	if err != nil {
		t.Fatalf("创建解密器失败：%v", err)
	}
	for i, blob := range blobs {
		if _, err := decrypter.Open(blob); err != nil {
			t.Fatalf("解密第 %d 片失败：%v", i, err)
		}
	}
	if got := argonDerivationsForTest(); got != 1 {
		t.Fatalf("解密 %d 片应只派生 1 次，实际 %d 次", pieces, got)
	}
}
