package library

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/blobstore"
	"knowflick.local/workbench-go/internal/syncbatch"
)

func countRemoteByPrefix(adapter *memAdapter, prefix string) []string {
	var names []string
	for name := range adapter.objects {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	return names
}

func TestSyncV2PushBatchAndPullIntoEmptyLibrary(t *testing.T) {
	t.Parallel()
	source, _ := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	pushed, err := source.PushV2(ctx, adapter, 0, 100)
	if err != nil {
		t.Fatalf("批量推送: %v", err)
	}
	if pushed.Uploaded == 0 || len(pushed.Batches) == 0 {
		t.Fatalf("应打包上传分片: %+v", pushed)
	}
	if _, ok := adapter.objects[SyncProtocolV2Marker]; !ok {
		t.Fatal("v2 推送应写下协议标记对象")
	}
	batches := countRemoteByPrefix(adapter, syncBatchPrefix)
	if len(batches) != len(pushed.Batches) {
		t.Fatalf("批量对象数量不符: remote=%v result=%v", batches, pushed.Batches)
	}
	entriesTotal := 0
	for _, name := range batches {
		if !isSyncBatchName(name) {
			t.Fatalf("批量对象名不合法: %s", name)
		}
		entries, manifest, err := syncbatch.Unpack(adapter.objects[name])
		if err != nil || len(entries) != len(manifest.Entries) {
			t.Fatalf("批量包应可解包校验: %v entries=%d", err, len(entries))
		}
		entriesTotal += len(entries)
	}
	if entriesTotal != pushed.Uploaded {
		t.Fatalf("批量包内条目数 %d != 回执上传数 %d", entriesTotal, pushed.Uploaded)
	}
	// 批量推送不再产生散装分片对象。
	for name := range adapter.objects {
		if name == SyncProtocolV2Marker || isSyncBatchName(name) {
			continue
		}
		if _, _, _, ok := ParseShardName(name); ok {
			t.Fatalf("批量推送不应上传散装分片: %s", name)
		}
	}

	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, adapter, 200)
	if err != nil {
		t.Fatalf("批量拉取: %v", err)
	}
	if pulled.Applied == 0 || pulled.Batches != len(batches) || pulled.Conflicts != 0 {
		t.Fatalf("批量拉取结果: %+v", pulled)
	}
	got, err := target.get(ctx, "note-active")
	if err != nil || got == nil {
		t.Fatalf("目标库缺少 note-active: %v", err)
	}
	if got.Title == "" {
		t.Fatalf("目标库笔记标题为空: %+v", got)
	}
	// 重放同一批量包应幂等：第二次拉取不再应用。
	again, err := target.PullV2(ctx, adapter, 300)
	if err != nil || again.Applied != 0 {
		t.Fatalf("重放应幂等: %+v err=%v", again, err)
	}
	// 再推一次不应产生新对象。
	before := len(adapter.objects)
	second, err := source.PushV2(ctx, adapter, 0, 400)
	if err != nil {
		t.Fatalf("二次批量推送: %v", err)
	}
	if second.Uploaded != 0 || len(adapter.objects) != before {
		t.Fatalf("二次推送不应重传: %+v objects %d -> %d", second, before, len(adapter.objects))
	}
}

func TestSyncV2PullCombinesLegacyAndBatchShards(t *testing.T) {
	t.Parallel()
	source, _ := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	legacy, err := source.Push(ctx, adapter, 0, 100)
	if err != nil || legacy.Uploaded == 0 {
		t.Fatalf("旧版推送: %+v %v", legacy, err)
	}
	note, err := source.get(ctx, "note-active")
	if err != nil || note == nil {
		t.Fatalf("读取笔记: %v", err)
	}
	if _, err := source.Upsert(ctx, Note{ID: "note-active", Title: "批量更新后的标题", Body: "批量更新后的正文"}, note.Revision, 150); err != nil {
		t.Fatalf("更新笔记: %v", err)
	}
	batchPush, err := source.PushV2(ctx, adapter, legacy.Cursor, 200)
	if err != nil || batchPush.Uploaded == 0 || len(batchPush.Batches) == 0 {
		t.Fatalf("v2 追加推送: %+v %v", batchPush, err)
	}

	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullV2(ctx, adapter, 300)
	if err != nil {
		t.Fatalf("混合拉取: %v", err)
	}
	if pulled.Applied == 0 || pulled.Batches != len(batchPush.Batches) {
		t.Fatalf("混合拉取应同时处理散装与批量: %+v", pulled)
	}
	got, err := target.get(ctx, "note-active")
	if err != nil || got == nil || got.Title != "批量更新后的标题" || got.Body != "批量更新后的正文" {
		t.Fatalf("批量包中的新版本应覆盖旧散装分片: %+v err=%v", got, err)
	}
	// 旧客户端 Pull 仍能读散装分片（不会因批量包崩溃），未知对象跳过。
	targetOld, _ := emptyTargetLibrary(t)
	oldPull, err := targetOld.Pull(ctx, adapter, 400)
	if err != nil || oldPull.Applied == 0 {
		t.Fatalf("旧客户端应仍可读取散装分片: %+v err=%v", oldPull, err)
	}
}

func TestSyncV2DetectsTamperingAndSupportsEncryptedAdapter(t *testing.T) {
	t.Parallel()
	source, _ := newDocumentLibrary(t)
	ctx := context.Background()
	adapter := newMemAdapter()
	if _, err := source.BackfillSyncState(ctx, 50); err != nil {
		t.Fatalf("补同步状态: %v", err)
	}
	// 通过 ShardSealer 包装后跑批量通道：批量 zip 整体加密，解密后仍能解包落库。
	sealedSource := SealAdapter(adapter, "同步口令-测试")
	if _, err := source.PushV2(ctx, sealedSource, 0, 100); err != nil {
		t.Fatalf("加密批量推送: %v", err)
	}
	batchName := countRemoteByPrefix(adapter, syncBatchPrefix)[0]
	if bytes.HasPrefix(adapter.objects[batchName], []byte("PK")) {
		t.Fatal("加密后远端批量对象不应是明文 zip")
	}
	sealedTarget, _ := emptyTargetLibrary(t)
	pulled, err := sealedTarget.PullV2(ctx, SealAdapter(adapter, "同步口令-测试"), 200)
	if err != nil || pulled.Applied == 0 {
		t.Fatalf("加密批量拉取: %+v err=%v", pulled, err)
	}
	// 错口令必须明确失败。
	wrongTarget, _ := emptyTargetLibrary(t)
	if _, err := wrongTarget.PullV2(ctx, SealAdapter(adapter, "错误口令"), 300); err == nil {
		t.Fatal("错误口令不应静默成功")
	}
	// 明文批量对象被篡改（zip 损坏）必须报错。
	adapter.objects[batchName] = []byte("not a zip")
	tamperedTarget, _ := emptyTargetLibrary(t)
	if _, err := tamperedTarget.PullV2(ctx, adapter, 400); err == nil || !strings.Contains(err.Error(), "批量分片") {
		t.Fatalf("损坏批量包应明确失败: %v", err)
	}
}

func TestSyncV2BlobChannelResumeAndIdempotent(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, _ := newDocumentLibrary(t)
	sourceStore, err := blobstore.New(source.db, source.dir)
	if err != nil {
		t.Fatalf("源媒体存储: %v", err)
	}
	audio := bytes.Repeat([]byte("audio-bytes-0123456789"), 700) // 15400 字节 → 4 块（4096）
	image := []byte("png-image-bytes-small")
	audioBlob, _, err := sourceStore.Put(ctx, "audio", "audio/ogg", audio, 100)
	if err != nil {
		t.Fatalf("写音频 blob: %v", err)
	}
	imageBlob, _, err := sourceStore.Put(ctx, "image", "image/png", image, 110)
	if err != nil {
		t.Fatalf("写图片 blob: %v", err)
	}
	adapter := newMemAdapter()
	pushed, err := source.PushMediaBlobs(ctx, adapter, 4096, 200)
	if err != nil {
		t.Fatalf("推送媒体 blob: %v", err)
	}
	if pushed.Blobs != 2 || pushed.UploadedChunks != 5 || len(pushed.Manifests) != 2 {
		t.Fatalf("首推应上传 5 块与 2 份清单: %+v", pushed)
	}
	// 再推：全部跳过，不重复上传。
	again, err := source.PushMediaBlobs(ctx, adapter, 4096, 300)
	if err != nil || again.UploadedChunks != 0 || again.SkippedChunks != 5 || len(again.Manifests) != 0 {
		t.Fatalf("重复推送应全部跳过: %+v err=%v", again, err)
	}

	// 断点续传：删掉音频清单与其中一个分块，重推只补缺的那一块。
	audioManifest := blobManifestName(audioBlob.SHA256)
	delete(adapter.objects, audioManifest)
	var removedPart string
	for name := range adapter.objects {
		if strings.HasPrefix(name, blobObjectPrefix+audioBlob.SHA256+blobPartMarker) {
			removedPart = name
			break
		}
	}
	if removedPart == "" {
		t.Fatal("找不到音频分块对象")
	}
	delete(adapter.objects, removedPart)
	resumed, err := source.PushMediaBlobs(ctx, adapter, 4096, 400)
	if err != nil || resumed.UploadedChunks != 1 || resumed.SkippedChunks != 4 || len(resumed.Manifests) != 1 {
		t.Fatalf("断点续传应只补 1 块与 1 份清单: %+v err=%v", resumed, err)
	}

	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullMediaBlobs(ctx, adapter, 500)
	if err != nil {
		t.Fatalf("拉取媒体 blob: %v", err)
	}
	if pulled.Applied != 2 || pulled.Skipped != 0 || pulled.DownloadedChunks != 5 {
		t.Fatalf("拉取回执: %+v", pulled)
	}
	targetStore, err := blobstore.New(target.db, target.dir)
	if err != nil {
		t.Fatalf("目标媒体存储: %v", err)
	}
	gotAudio, err := targetStore.Get(ctx, audioBlob.SHA256)
	if err != nil || !bytes.Equal(gotAudio, audio) {
		t.Fatalf("音频内容往返不一致: err=%v len=%d", err, len(gotAudio))
	}
	gotImage, err := targetStore.Get(ctx, imageBlob.SHA256)
	if err != nil || !bytes.Equal(gotImage, image) {
		t.Fatalf("图片内容往返不一致: err=%v", err)
	}
	// 已存在则跳过下载。
	secondPull, err := target.PullMediaBlobs(ctx, adapter, 600)
	if err != nil || secondPull.Applied != 0 || secondPull.Skipped != 2 || secondPull.DownloadedChunks != 0 {
		t.Fatalf("二次拉取应跳过: %+v err=%v", secondPull, err)
	}

	// 损坏分块必须被校验检出，且不会写进目标库。
	partName := ""
	for name := range adapter.objects {
		if strings.HasPrefix(name, blobObjectPrefix+audioBlob.SHA256+blobPartMarker) {
			partName = name
			break
		}
	}
	adapter.objects[partName] = bytes.Repeat([]byte("X"), 4096)
	fresh, _ := emptyTargetLibrary(t)
	if _, err := fresh.PullMediaBlobs(ctx, adapter, 700); err == nil || !strings.Contains(err.Error(), "重组远端媒体失败") {
		t.Fatalf("损坏分块应被检出: %v", err)
	}
	freshStore, _ := blobstore.New(fresh.db, fresh.dir)
	if stat, _ := freshStore.Stat(ctx, audioBlob.SHA256); stat != nil {
		t.Fatalf("校验失败时不应写入媒体: %+v", stat)
	}
	// 缺块同样明确失败。
	delete(adapter.objects, partName)
	missingTarget, _ := emptyTargetLibrary(t)
	if _, err := missingTarget.PullMediaBlobs(ctx, adapter, 800); err == nil || !strings.Contains(err.Error(), "缺少分块") {
		t.Fatalf("缺块应明确失败: %v", err)
	}
}

func TestSyncV2BlobChannelThroughEncryptedAdapter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	source, _ := newDocumentLibrary(t)
	sourceStore, _ := blobstore.New(source.db, source.dir)
	data := bytes.Repeat([]byte("encrypted-blob"), 600)
	blob, _, err := sourceStore.Put(ctx, "audio", "audio/ogg", data, 100)
	if err != nil {
		t.Fatalf("写 blob: %v", err)
	}
	adapter := newMemAdapter()
	if _, err := source.PushMediaBlobs(ctx, SealAdapter(adapter, "媒体口令"), 2048, 200); err != nil {
		t.Fatalf("加密推送媒体: %v", err)
	}
	for name, raw := range adapter.objects {
		if bytes.Contains(raw, []byte("encrypted-blob")) {
			t.Fatalf("加密后远端对象 %s 不应包含明文", name)
		}
	}
	target, _ := emptyTargetLibrary(t)
	pulled, err := target.PullMediaBlobs(ctx, SealAdapter(adapter, "媒体口令"), 300)
	if err != nil || pulled.Applied != 1 {
		t.Fatalf("加密拉取媒体: %+v err=%v", pulled, err)
	}
	targetStore, _ := blobstore.New(target.db, target.dir)
	got, err := targetStore.Get(ctx, blob.SHA256)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("加密媒体往返不一致: %v", err)
	}
	if _, err := target.PullMediaBlobs(ctx, SealAdapter(adapter, "错口令"), 400); err == nil {
		// 所有 blob 已在本地时可能直接跳过清单内容（不下载分块），但清单下载仍需解密 → 必须失败。
		t.Fatal("错误口令不应静默成功")
	}
}
