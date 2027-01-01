package library

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveMcpServerPathsChecksMacBundleResources(t *testing.T) {
	root := t.TempDir()
	exePath := filepath.Join(root, "KnowFlick.app", "Contents", "MacOS", "KnowFlick")
	toolsDir := filepath.Join(root, "KnowFlick.app", "Contents", "Resources", "tools")
	if err := os.MkdirAll(filepath.Dir(exePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(toolsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	server := filepath.Join(toolsDir, "mcp-server.mjs")
	access := filepath.Join(toolsDir, "mcp-access.mjs")
	if err := os.WriteFile(server, []byte("// server\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(access, []byte("// access\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	emptyWork := t.TempDir()
	libDir := t.TempDir()
	got := resolveMcpServerPathsFrom(exePath, emptyWork, libDir)
	if !got.ScriptExists {
		t.Fatalf("expected ScriptExists=true for macOS Resources bundle, got %+v", got)
	}
	if got.ScriptPath != server {
		t.Fatalf("expected %q, got %q", server, got.ScriptPath)
	}
	if got.LibraryDir != libDir {
		t.Fatalf("expected LibraryDir %q, got %q", libDir, got.LibraryDir)
	}

	// 缺少 mcp-access.mjs 时必须报 false，不能返回不可启动的半套入口。
	if err := os.Remove(access); err != nil {
		t.Fatal(err)
	}
	gotMissing := resolveMcpServerPathsFrom(exePath, emptyWork, libDir)
	if gotMissing.ScriptExists {
		t.Fatalf("expected ScriptExists=false without mcp-access.mjs, got %+v", gotMissing)
	}
}
