package library

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/syncback"
)

type flakyAdapter struct {
	inner      *memAdapter
	failMatch  string
	failOnce   bool
	failedCall bool
}

func (f *flakyAdapter) List(ctx context.Context, cursor string) (syncback.Page, error) {
	return f.inner.List(ctx, cursor)
}

func (f *flakyAdapter) Download(ctx context.Context, ref syncback.ObjectRef) ([]byte, error) {
	return f.inner.Download(ctx, ref)
}

func (f *flakyAdapter) Upload(ctx context.Context, ref syncback.ObjectRef, data []byte) error {
	if !f.failedCall && f.failOnce && strings.Contains(ref.Name, f.failMatch) {
		f.failedCall = true
		return errors.New("模拟断网：上传中断")
	}
	return f.inner.Upload(ctx, ref, data)
}

func (f *flakyAdapter) Delete(ctx context.Context, ref syncback.ObjectRef) error {
	return f.inner.Delete(ctx, ref)
}

func TestSyncV2PushRetryAfterUploadFailureIsIdempotent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, _ := newDocumentLibrary(t)
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	inner := newMemAdapter()
	flaky := &flakyAdapter{inner: inner, failMatch: "batch-", failOnce: true}
	if _, err := source.PushV2(ctx, flaky, 0, 100); err == nil {
		t.Fatal("批量上传失败应返回错误")
	}
	if len(countRemoteByPrefix(inner, syncBatchPrefix)) != 0 {
		t.Fatalf("失败批次不应出现在远端：%v", countRemoteByPrefix(inner, syncBatchPrefix))
	}
	// 远端不应把失败分片记为已同步：本地 synced_revision 仍为空。
	var synced int
	if err := source.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sync_state WHERE synced_revision IS NOT NULL").Scan(&synced); err != nil || synced != 0 {
		t.Fatalf("失败后不应确认同步：%d %v", synced, err)
	}
	retried, err := source.PushV2(ctx, flaky, 0, 200)
	if err != nil || retried.Uploaded == 0 || len(retried.Batches) == 0 {
		t.Fatalf("重试应成功：%+v err=%v", retried, err)
	}
	before := len(inner.objects)
	again, err := source.PushV2(ctx, flaky, 0, 300)
	if err != nil || again.Uploaded != 0 || len(inner.objects) != before {
		t.Fatalf("再次推送应幂等：%+v objects %d -> %d err=%v", again, before, len(inner.objects), err)
	}
	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, inner, 400)
	if err != nil || pulled.Applied == 0 {
		t.Fatalf("目标库应能拉取成功重试的批次：%+v err=%v", pulled, err)
	}

	// 媒体 blob 分块上传第二次失败：重试只补剩余分块并最终完整可拉取。
	sourceStore, err := blobstore.New(source.db, source.dir)
	if err != nil {
		t.Fatalf("媒体存储：%v", err)
	}
	data := bytes.Repeat([]byte("fault-injection-blob-"), 600)
	blob, _, err := sourceStore.Put(ctx, "audio", "audio/ogg", data, 500)
	if err != nil {
		t.Fatalf("写 blob：%v", err)
	}
	flakyBlob := &flakyAdapter{inner: inner, failMatch: "-part-00001-", failOnce: true}
	if _, err := source.PushMediaBlobs(ctx, flakyBlob, 2048, 600); err == nil {
		t.Fatal("第二块上传失败应返回错误")
	}
	if _, ok := inner.objects[blobManifestName(blob.SHA256)]; ok {
		t.Fatal("分块未全部上传前不应出现清单")
	}
	resumed, err := source.PushMediaBlobs(ctx, flakyBlob, 2048, 700)
	if err != nil || resumed.UploadedChunks == 0 || len(resumed.Manifests) != 1 || resumed.SkippedChunks == 0 {
		t.Fatalf("断点续传应复用已上传块：%+v err=%v", resumed, err)
	}
	target2, _ := emptyTargetLibrary(t)
	pulledBlobs, err := target2.PullMediaBlobs(ctx, inner, 800)
	if err != nil || pulledBlobs.Applied != 1 || pulledBlobs.TotalBytes != int64(len(data)) {
		t.Fatalf("媒体拉取不符：%+v err=%v", pulledBlobs, err)
	}
	targetStore, _ := blobstore.New(target2.db, target2.dir)
	got, err := targetStore.Get(ctx, blob.SHA256)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("媒体往返不一致：%v", err)
	}
}
