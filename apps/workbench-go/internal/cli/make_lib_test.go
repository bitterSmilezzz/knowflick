package cli

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

// TestZZGenerateRealLibraryForManualCLI 只用于生成一个真实库文件给手工验证二进制用。
// 平时跳过；设 KF_CLI_MAKE_LIB 时写出到该路径。
func TestZZGenerateRealLibraryForManualCLI(t *testing.T) {
	dest := os.Getenv("KF_CLI_MAKE_LIB")
	if dest == "" {
		t.Skip("set KF_CLI_MAKE_LIB to write a real library for manual CLI checks")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(dest)
	if err := library.BuildFixtureLibrary(context.Background(), dest); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s", dest)
}
