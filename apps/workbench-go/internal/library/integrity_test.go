package library

import (
	"context"
	"path/filepath"
	"testing"
)

// QuickCheck 的用例：健康库必须通过，被写坏 rootpage 的库必须被报出来。
//
// 为什么在 library 包内：造损坏要动 sqlite_schema，那是包内私有能力，
// 不该在生产二进制里留下任何「把库写坏」的导出方法。
func TestQuickCheckHealthy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowflick.db")
	created, err := Create(context.Background(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	result, err := created.QuickCheck(context.Background())
	if err != nil {
		t.Fatalf("健康库检查失败：%v", err)
	}
	if result != "ok" {
		t.Fatalf("健康库应报 ok，实际：%s", result)
	}
	_ = created.Close()
}

// 「打得开但 quick_check 非 ok」这条分支在这里造不出来：2026-12-03 实测，
// 把 sqlite_schema 的 rootpage 写坏后 library.Open 会直接失败（它探测 notes 表结构），
// 走不到 quick_check 这一层。判定逻辑改由主包的 integrityVerdict 纯函数覆盖
// （apps/workbench-go/crash_report_test.go 的 TestIntegrityVerdict），
// 「真损坏不会被判成通过」由 TestCheckLibraryIntegrityCorruptedFile 覆盖。
