package cli

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"knowflick.local/workbench-go/internal/library"
	"knowflick.local/workbench-go/internal/mcpgrants"
)

// 写入默认拒绝：没有令牌时连库都不该被改动。
//
// 这条是 P3-6.2 的核心口径——规格写的就是「默认拒绝，授权后记审计」。
func TestCLIWriteDeniedWithoutGrant(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	writeErr := Run(context.Background(),
		[]string{"set-note", "-library", path, "-id", "note-active", "-title", "不该被写进去"}, &stdout, &stderr)
	if writeErr == nil {
		t.Fatal("没有授权令牌时写入必须被拒")
	}
	if !strings.Contains(writeErr.Error(), "授权") {
		t.Fatalf("拒绝要说明是授权问题，得到 %v", writeErr)
	}
	if stdout.Len() != 0 {
		t.Fatalf("被拒时不该有输出，得到 %s", stdout.String())
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("没有授权时库文件不该被改动——令牌缺失要在打开可写库之前就拒绝")
	}
}

// 令牌无效（库里查不到）同样拒绝。
func TestCLIWriteDeniedWithUnknownToken(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(),
		[]string{"set-note", "-library", path, "-id", "note-active", "-title", "x", "-grant", "deadbeef"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "授权") {
		t.Fatalf("未知令牌应被拒，得到 %v", err)
	}
}

// 有授权且带 card_write 权限时写入成功，并且审计里留下 allowed。
func TestCLIWriteAllowedWithGrant(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	ctx := context.Background()
	lib, err := library.OpenForWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := lib.CreateMcpGrant(ctx, mcpgrants.Request{
		ClientLabel: "CLI 测试",
		Scope:       "library",
		CardWrite:   true,
	}, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("创建授权: %v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(),
		[]string{"set-note", "-library", path, "-id", "note-active", "-title", "改过的标题", "-grant", created.Token}, &stdout, &stderr); err != nil {
		t.Fatalf("有授权时写入应成功: %v（stderr: %s）", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "改过的标题") {
		t.Fatalf("输出应回显新标题，得到 %s", stdout.String())
	}

	// 审计要留下 allowed。
	check, err := library.OpenForWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = check.Close() }()
	entries, err := check.ListAuditEntries(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 || entries[0].Outcome != "allowed" {
		t.Fatalf("成功写入必须在审计里留 allowed，得到 %+v", entries)
	}
	if entries[0].Operation != mcpgrants.OpCardWrite {
		t.Fatalf("审计操作应为 card_write，得到 %s", entries[0].Operation)
	}
}

// 撤销后必须拒绝。这条与「未授权拒绝」是两回事：
// 前者从来没有权利，后者是曾经有、已被收回——撤销若无效，撤销功能就是假的。
func TestCLIWriteDeniedAfterRevoke(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	ctx := context.Background()
	lib, err := library.OpenForWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := lib.CreateMcpGrant(ctx, mcpgrants.Request{
		ClientLabel: "会被撤销的授权",
		Scope:       "library",
		CardWrite:   true,
	}, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("创建授权: %v", err)
	}
	if _, err := lib.RevokeMcpGrant(ctx, created.Grant.ID, time.Now().UnixMilli()); err != nil {
		t.Fatalf("撤销授权: %v", err)
	}
	_ = lib.Close()

	var stdout, stderr bytes.Buffer
	err = Run(context.Background(),
		[]string{"set-note", "-library", path, "-id", "note-active", "-title", "不该被写进去", "-grant", created.Token}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "撤销") {
		t.Fatalf("撤销后的令牌必须被拒并说明已撤销，得到 %v", err)
	}
}

// 只有读权限的授权不能写：权限位不足也必须拒绝。
func TestCLIWriteDeniedWhenGrantLacksPermission(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	ctx := context.Background()
	lib, err := library.OpenForWrite(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	created, err := lib.CreateMcpGrant(ctx, mcpgrants.Request{
		ClientLabel: "只读授权",
		Scope:       "library",
		LibraryRead: true, // 只给读，不给写
	}, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("创建授权: %v", err)
	}
	_ = lib.Close()

	var stdout, stderr bytes.Buffer
	err = Run(context.Background(),
		[]string{"set-note", "-library", path, "-id", "note-active", "-title", "x", "-grant", created.Token}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "权限") {
		t.Fatalf("只有读权限时写入应被拒并说明缺哪个权限，得到 %v", err)
	}
}
