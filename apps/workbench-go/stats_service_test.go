package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

func TestPreviewStatsOnSeededLibrary(t *testing.T) {
	// 夹具由 Go 自己造：Rust 壳随 ADR-0042 删除后，它造的库夹具也没了。
	// 原来靠环境变量指向那个夹具——夹具没了，这批用例就永远跳过，
	// 看起来在守服务层，实际一行都没跑过。
	fixture := t.TempDir()
	if err := library.BuildFixtureLibrary(t.Context(), filepath.Join(fixture, "knowflick.db")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	data, err := os.ReadFile(filepath.Join(fixture, "knowflick.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	service := &PreviewService{initialPath: path}
	t.Cleanup(func() { _ = service.ServiceShutdown() })
	ctx := context.Background()
	opened, err := service.OpenInitialLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, err := service.GetStats(ctx, opened.Generation)
	if err != nil {
		t.Fatal(err)
	}
	// 夹具里那张卡还没学过：收藏/已学/待复习都应为 0。
	if got.TotalCards != 1 || got.TotalMaterials != 1 || got.InboxMaterials != 1 || got.SeenCards != 0 || got.DueCards != 0 {
		t.Fatalf("fixture stats: %+v", got)
	}
}
