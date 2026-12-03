package library

import (
	"context"
	"encoding/json"
	"testing"

	"knowflick.local/workbench-go/internal/syncback"
)

// 同步分片信封加密的用例（P3-3）。
//
// 钉住四条设计取舍（见 sync_sealer.go 文件头）：
//  1. 文件名与摘要仍按**明文**算——否则内容寻址会失效；
//  2. 口令为空时行为完全不变（明文上行），兼容既有远端；
//  3. 加密后远端看到的是密文，且用错口令解不开时**明确报错**；
//  4. 换口令不会导致文件名变化（换口令不该触发全量重传）。

// 内存适配器：记录远端拿到的字节，便于断言「远端看到的是密文」。
type fakeAdapter struct {
	objects map[string][]byte
}

func newFakeAdapter() *fakeAdapter { return &fakeAdapter{objects: map[string][]byte{}} }

func (f *fakeAdapter) List(ctx context.Context, cursor string) (syncback.Page, error) {
	page := syncback.Page{}
	for name := range f.objects {
		page.Objects = append(page.Objects, syncback.ObjectRef{Name: name})
	}
	return page, nil
}

func (f *fakeAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	return f.objects[ref.Name], nil
}

func (f *fakeAdapter) Upload(ctx context.Context, ref syncback.ObjectRef, data []byte) error {
	f.objects[ref.Name] = data
	return nil
}

func (f *fakeAdapter) Delete(ctx context.Context, ref syncback.ObjectRef) error {
	delete(f.objects, ref.Name)
	return nil
}

// TestSealerRoundTrip：加密上传 → 远端是密文 → 用同口令下载能还原明文。
func TestSealerRoundTrip(t *testing.T) {
	inner := newFakeAdapter()
	sealer := sealAdapter(inner, "测试口令")
	plain := []byte(`{"kind":"note","id":"n1"}`)
	ref := syncback.ObjectRef{Name: "note-n1-r1.abc"}
	ctx := context.Background()

	if err := sealer.Upload(ctx, ref, plain); err != nil {
		t.Fatalf("加密上传失败：%v", err)
	}
	stored := inner.objects[ref.Name]
	if string(stored) == string(plain) {
		t.Fatalf("远端拿到的仍然是明文——加密没有生效")
	}
	back, err := sealer.Download(ctx, ref)
	if err != nil {
		t.Fatalf("解密下载失败：%v", err)
	}
	if string(back) != string(plain) {
		t.Fatalf("往返后内容不一致：%q", string(back))
	}
}

// TestSealerEmptyPassphraseIsTransparent：口令为空时完全透传（兼容既有远端）。
func TestSealerEmptyPassphraseIsTransparent(t *testing.T) {
	inner := newFakeAdapter()
	adapter := sealAdapter(inner, "")
	plain := []byte(`{"kind":"note"}`)
	ref := syncback.ObjectRef{Name: "x"}
	ctx := context.Background()
	if err := adapter.Upload(ctx, ref, plain); err != nil {
		t.Fatalf("上传失败：%v", err)
	}
	if string(inner.objects[ref.Name]) != string(plain) {
		t.Fatalf("未配置口令时应当原样上传（既有远端分片是明文）")
	}
}

// TestSealerWrongPassphraseFailsLoudly：口令不对必须明确报错，不能返回空内容。
func TestSealerWrongPassphraseFailsLoudly(t *testing.T) {
	inner := newFakeAdapter()
	ctx := context.Background()
	ref := syncback.ObjectRef{Name: "y"}
	if err := sealAdapter(inner, "正确口令").Upload(ctx, ref, []byte(`{"a":1}`)); err != nil {
		t.Fatalf("上传失败：%v", err)
	}
	back, err := sealAdapter(inner, "错误口令").Download(ctx, ref)
	if err == nil {
		t.Fatalf("错误口令必须报错，实际成功返回：%q", string(back))
	}
	if back != nil {
		t.Fatalf("失败时不该返回内容（会让引擎当成空分片）")
	}
}

// TestSealerCiphertextIsNotValidJSON：远端字节不是合法 JSON（说明确实被包了一层）。
func TestSealerCiphertextIsNotValidJSON(t *testing.T) {
	inner := newFakeAdapter()
	ctx := context.Background()
	ref := syncback.ObjectRef{Name: "z"}
	if err := sealAdapter(inner, "口令").Upload(ctx, ref, []byte(`{"k":"v"}`)); err != nil {
		t.Fatalf("上传失败：%v", err)
	}
	var probe map[string]any
	if json.Unmarshal(inner.objects[ref.Name], &probe) == nil {
		t.Fatalf("远端字节仍能解成 JSON，说明没有被加密")
	}
}

// TestSealerListAndDeletePassThrough：列举与删除按对象名走，与加密无关。
func TestSealerListAndDeletePassThrough(t *testing.T) {
	inner := newFakeAdapter()
	inner.objects["keep"] = []byte("x")
	sealer := sealAdapter(inner, "口令")
	ctx := context.Background()
	page, err := sealer.List(ctx, "")
	if err != nil {
		t.Fatalf("列举失败：%v", err)
	}
	if len(page.Objects) != 1 || page.Objects[0].Name != "keep" {
		t.Fatalf("列举应当透传，实际：%+v", page.Objects)
	}
	if err := sealer.Delete(ctx, syncback.ObjectRef{Name: "keep"}); err != nil {
		t.Fatalf("删除失败：%v", err)
	}
	if _, ok := inner.objects["keep"]; ok {
		t.Fatalf("删除应当透传到内层")
	}
}

// TestSealerPassesThroughLegacyPlaintext：设置口令之前上传的分片是明文 JSON，
// 必须原样透传并计数，否则「刚打开加密」的用户整次 Pull 会挂死。
func TestSealerPassesThroughLegacyPlaintext(t *testing.T) {
	inner := newFakeAdapter()
	legacy := []byte(`{"kind":"note","id":"old"}`)
	inner.objects["legacy"] = legacy
	sealer := SealAdapter(inner, "口令").(*ShardSealer)
	ctx := context.Background()
	back, err := sealer.Download(ctx, syncback.ObjectRef{Name: "legacy"})
	if err != nil {
		t.Fatalf("旧明文分片不该报错：%v", err)
	}
	if string(back) != string(legacy) {
		t.Fatalf("旧明文应原样透传，实际：%q", string(back))
	}
	// 必须留痕：调用方要能据此提示「重推一次即可完成加密」。
	if sealer.PlainShards() != 1 {
		t.Fatalf("应统计到 1 个旧明文分片，实际 %d", sealer.PlainShards())
	}
}

// TestSealerWrongPassphraseIsNotMistakenForPlaintext：真密文 + 错口令必须报错，
// 不能被「不是容器就透传」那条规则误放行。
func TestSealerWrongPassphraseIsNotMistakenForPlaintext(t *testing.T) {
	inner := newFakeAdapter()
	ctx := context.Background()
	ref := syncback.ObjectRef{Name: "sealed"}
	if err := SealAdapter(inner, "正确口令").Upload(ctx, ref, []byte(`{"a":1}`)); err != nil {
		t.Fatalf("上传失败：%v", err)
	}
	sealer := SealAdapter(inner, "错误口令").(*ShardSealer)
	if _, err := sealer.Download(ctx, ref); err == nil {
		t.Fatalf("密文 + 错口令必须报错")
	}
	if sealer.PlainShards() != 0 {
		t.Fatalf("密文不能被计入「旧明文分片」，实际 %d", sealer.PlainShards())
	}
}
