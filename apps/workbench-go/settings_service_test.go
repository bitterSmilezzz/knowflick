package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/libfiles"
	"knowflick.local/workbench-go/internal/library"

	"knowflick.local/workbench-go/internal/creds"
)

// openFixtureLibrary 造一个「已播种」的 KnowFlick 库并以只读方式打开。
//
// 它造的库夹具也没了；原来靠环境变量指向那个夹具——夹具没了，这批服务层用例
// 就永远跳过，看起来在守东西，实际一行都没跑过。
func openFixtureLibrary(t *testing.T) (*PreviewService, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	if err := library.BuildFixtureLibrary(t.Context(), path); err != nil {
		t.Fatal(err)
	}
	service := &PreviewService{initialPath: path, path: path}
	t.Cleanup(func() { _ = service.ServiceShutdown() })
	if _, err := service.OpenInitialLibrary(context.Background()); err != nil {
		t.Fatal(err)
	}
	return service, dir
}

func TestSettingsSearchHistoryAndImportReportRoundTrip(t *testing.T) {
	service, _ := openFixtureLibrary(t)
	ctx := context.Background()
	generation := 1
	settings, err := service.ReadSettings(ctx, generation)
	if err != nil || settings != "" {
		t.Fatalf("empty settings: %q, %v", settings, err)
	}
	if err := service.SaveSettings(ctx, generation, "{\"soundEffectsEnabled\":false}"); err != nil {
		t.Fatal(err)
	}
	if settings, err = service.ReadSettings(ctx, generation); err != nil || !strings.Contains(settings, "soundEffectsEnabled") {
		t.Fatalf("settings round trip: %q, %v", settings, err)
	}
	if history, err := service.ReadSearchHistory(ctx, generation); err != nil || history != "" {
		t.Fatalf("empty history: %q, %v", history, err)
	}
	if err := service.SaveSearchHistory(ctx, generation, "[\"向量检索\"]"); err != nil {
		t.Fatal(err)
	}
	if history, err := service.ReadSearchHistory(ctx, generation); err != nil || !strings.Contains(history, "向量检索") {
		t.Fatalf("history round trip: %q, %v", history, err)
	}
	if report, err := service.ReadImportReport(ctx, generation); err != nil || report != nil {
		t.Fatalf("missing report: %v, %v", report, err)
	}
	if err := service.SaveImportReport(ctx, generation, "{\"imported\":3}"); err != nil {
		t.Fatal(err)
	}
	report, err := service.ReadImportReport(ctx, generation)
	if err != nil || report == nil || !strings.Contains(*report, "imported") {
		t.Fatalf("report round trip: %v, %v", report, err)
	}
	if _, err := service.ReadSettings(ctx, 999); err == nil {
		t.Fatal("stale generation accepted")
	}
}

func TestAPIKeyIsPrivateAndSignatureTracksContent(t *testing.T) {
	service, dir := openFixtureLibrary(t)
	ctx := context.Background()
	generation := 1
	if key, err := service.ReadAPIKey(ctx, generation); err != nil || key != "" {
		t.Fatalf("empty key: %q, %v", key, err)
	}
	if err := service.WriteAPIKey(ctx, generation, "sk-demo"); err != nil {
		t.Fatal(err)
	}
	if key, err := service.ReadAPIKey(ctx, generation); err != nil || key != "sk-demo" {
		t.Fatalf("key round trip: %q, %v", key, err)
	}
	info, err := os.Stat(creds.APIKey(dir))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		t.Fatalf("api key permissions too open: %o", perm)
	}
	first, err := service.LibrarySignature(ctx, generation)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(first, "|")
	if len(parts) != 3 || !strings.HasPrefix(parts[0], "knowflick.db:") || len(strings.SplitN(parts[0], ":", 2)[1]) != 16 {
		t.Fatalf("signature: %q", first)
	}
	if !strings.HasSuffix(parts[1], ":-") || !strings.HasSuffix(parts[2], ":-") {
		t.Fatalf("missing files should be '-': %q", first)
	}
	if err := service.SaveSettings(ctx, generation, "{}"); err != nil {
		t.Fatal(err)
	}
	second, err := service.LibrarySignature(ctx, generation)
	if err != nil || second == first {
		t.Fatalf("signature did not change with settings: %q -> %q, %v", first, second, err)
	}
	if strings.Split(second, "|")[2] == "settings.json:-" {
		t.Fatalf("settings fingerprint missing: %q", second)
	}
}

// 保存设置时不能把窗口几何回滚成「前端读到那一刻」的旧值。
//
// 2026-12-14（独立审查发现的竞态）：前端 encodeSettings 会把从磁盘读到的整份 raw
// 展开再覆盖已知字段，所以它传来的 text 里带着旧的 window 节；而窗口几何是 600ms
// 防抖异步落盘的。用户拖动窗口后立刻改主题并保存，就会把刚拖好的位置写回旧值。
//
// 修法：PreviewService.SaveSettings 写入前用**磁盘上的** window 节替换 incoming 里那份。
func TestSaveSettingsPreservesDiskWindowSection(t *testing.T) {
	dir := t.TempDir()
	// 磁盘上先有一份「窗口已拖到新位置」的设置。
	if err := libfiles.SaveSettings(dir, `{"paperTheme":"light","window":{"x":700,"y":400,"width":1200,"height":800}}`); err != nil {
		t.Fatal(err)
	}
	// 前端带着旧的窗口位置来保存主题。
	incoming := `{"paperTheme":"dark","window":{"x":10,"y":20,"width":800,"height":600}}`
	merged, err := preserveWindowSection(dir, incoming)
	if err != nil {
		t.Fatalf("合并失败：%v", err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal([]byte(merged), &got); err != nil {
		t.Fatalf("合并结果不是合法 JSON：%v", err)
	}
	var window struct{ X, Y, Width, Height int }
	if err := json.Unmarshal(got["window"], &window); err != nil {
		t.Fatal(err)
	}
	if window.X != 700 || window.Y != 400 {
		t.Fatalf("窗口位置被回滚了：得到 x=%d y=%d，磁盘上是 700/400", window.X, window.Y)
	}
	// 前端编辑的字段仍要生效。
	if string(got["paperTheme"]) != `"dark"` {
		t.Fatalf("用户改的主题没写进去：%s", got["paperTheme"])
	}
}

// 磁盘上没有 window 节时，不能凭空造一个，也不能改坏传入内容。
func TestSaveSettingsWithoutDiskWindowKeepsIncoming(t *testing.T) {
	dir := t.TempDir()
	if err := libfiles.SaveSettings(dir, `{"paperTheme":"light"}`); err != nil {
		t.Fatal(err)
	}
	incoming := `{"paperTheme":"dark"}`
	merged, err := preserveWindowSection(dir, incoming)
	if err != nil {
		t.Fatalf("合并失败：%v", err)
	}
	if strings.Contains(merged, "window") {
		t.Fatalf("磁盘上没有 window 节，不该凭空造一个：%s", merged)
	}
}
