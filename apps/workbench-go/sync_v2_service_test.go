package main

import (
	"context"
	"strings"
	"testing"
)

// 真实 WebDAV 上的同步 v2 服务层往返：批量打包分片 + 媒体 blob 通道。
func TestRunSyncV2RoundTripOverWebDAV(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	remote := newServiceWebDAV(t)
	source, sourceGen := newServiceWith(t, true, true)
	pushed, err := source.RunSyncV2(ctx, sourceGen, "", remote, "user", "pass")
	if err != nil {
		t.Fatalf("v2 推送: %v", err)
	}
	if pushed.Pushed.Uploaded == 0 || len(pushed.Pushed.Batches) == 0 {
		t.Fatalf("v2 推送应产生批量包: %+v", pushed)
	}
	target, targetGen := newServiceWith(t, true, false)
	pulled, err := target.RunSyncV2(ctx, targetGen, "", remote, "user", "pass")
	if err != nil {
		t.Fatalf("v2 拉取: %v", err)
	}
	if pulled.Pulled.Applied == 0 || pulled.Pulled.Batches == 0 {
		t.Fatalf("v2 拉取应应用批量包: %+v", pulled)
	}
	// 二次同步幂等：不再重复上传/应用。
	again, err := source.RunSyncV2(ctx, sourceGen, "", remote, "user", "pass")
	if err != nil {
		t.Fatalf("v2 二次同步: %v", err)
	}
	if again.Pushed.Uploaded != 0 {
		t.Fatalf("二次同步不应重传分片: %+v", again.Pushed)
	}
	readonly, roGen := newServiceWith(t, false, false)
	if _, err := readonly.RunSyncV2(ctx, roGen, "", remote, "u", "p"); err == nil || !strings.Contains(err.Error(), "编辑") {
		t.Fatalf("只读库应拒绝 v2 同步: %v", err)
	}
}
