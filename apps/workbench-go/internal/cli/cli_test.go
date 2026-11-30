package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

// newFixtureLibrary 建一个真实库文件（不是 mock）：CLI 的价值就在于能读真实库。
func newFixtureLibrary(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	ctx := context.Background()
	if err := library.BuildFixtureLibrary(ctx, path); err != nil {
		t.Fatalf("建夹具库: %v", err)
	}
	return path
}

// 只读查询必须在真实库文件上跑通并输出可解析的 JSON。
func TestCLIReadOnlyAgainstFixtureLibrary(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), []string{"notes", "-library", path}, &stdout, &stderr); err != nil {
		t.Fatalf("notes 查询失败: %v（stderr: %s）", err, stderr.String())
	}
	var decoded struct {
		Notes   []map[string]any `json:"notes"`
		HasMore bool             `json:"hasMore"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
		t.Fatalf("输出必须是可解析的 JSON: %v\n%s", err, stdout.String())
	}
	if len(decoded.Notes) == 0 {
		t.Fatalf("夹具库有笔记，查询不该为空: %s", stdout.String())
	}
	// 只读口径：输出里不能带正文——命令行输出会进 shell 历史。
	if strings.Contains(stdout.String(), "bodyMd") || strings.Contains(stdout.String(), "body") {
		t.Fatalf("CLI 不该输出正文字段: %s", stdout.String())
	}
	for _, note := range decoded.Notes {
		if note["id"] == nil || note["title"] == nil {
			t.Fatalf("每条笔记应有 id 与 title: %+v", note)
		}
	}
}

// stats 与 cards 同样要在真实库上跑通。
func TestCLIStatsAndCardsAgainstFixtureLibrary(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	for _, command := range []string{"stats", "cards"} {
		var stdout, stderr bytes.Buffer
		if err := Run(context.Background(), []string{command, "-library", path}, &stdout, &stderr); err != nil {
			t.Fatalf("%s 查询失败: %v（stderr: %s）", command, err, stderr.String())
		}
		var decoded any
		if err := json.Unmarshal(stdout.Bytes(), &decoded); err != nil {
			t.Fatalf("%s 的输出必须是可解析 JSON: %v\n%s", command, err, stdout.String())
		}
	}
}

// 写入必须被拒：本包只读打开库，没有任何写路径。
//
// 规格要求「TestCLIWriteDeniedWithoutGrant」。当前 CLI 根本没有写入命令，
// 所以这条测的是「未知命令不被当成查询执行」，以及「不存在的写子命令一律拒绝」。
// P3-6.2 真正落地时要补一条：给写命令 + 无授权 → 拒。
func TestCLIWriteDeniedWithoutGrant(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	for _, command := range []string{"write", "delete", "edit", "upsert"} {
		if IsCommand(command) {
			t.Fatalf("%q 不该被登记成可执行命令——写入需要显式授权与审计，尚未落地", command)
		}
		var stdout, stderr bytes.Buffer
		err := Run(context.Background(), []string{command, "-library", path}, &stdout, &stderr)
		if err == nil {
			t.Fatalf("%q 应被拒绝，却返回成功", command)
		}
		if stdout.Len() != 0 {
			t.Fatalf("%q 被拒时不该有输出，得到 %s", command, stdout.String())
		}
	}
}

// 缺 -library 要给中文原因，不是静默用默认库。
func TestCLIRequiresLibraryPath(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	err := Run(context.Background(), []string{"notes"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "资料库路径") {
		t.Fatalf("缺路径应给中文原因，得到 %v", err)
	}
}

// 打开真实库后必须**不写**它：跑一次查询，文件内容不能变。
func TestCLILeavesLibraryUnchanged(t *testing.T) {
	t.Parallel()
	path := newFixtureLibrary(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if err := Run(context.Background(), []string{"notes", "-library", path}, &stdout, &stderr); err != nil {
		t.Fatalf("查询失败: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("只读查询不该改动库文件——CLI 一律以只读模式打开")
	}
}