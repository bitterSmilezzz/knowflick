package library

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSQLiteCrashRecoveryKeepsCommittedWrite 用子进程 + SIGKILL 模拟写入中途崩溃：
// 每次提交一篇大笔记，父进程收到首条提交回执后强杀子进程。重新打开数据库必须
// quick_check=ok、已有笔记完好，且每个 crash-* 记录都要么完整要么不存在（无半截写入）。
func TestSQLiteCrashRecoveryKeepsCommittedWrite(t *testing.T) {
	if os.Getenv("KF_CRASH_HELPER") == "1" {
		runCrashWriter()
		return
	}
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "seed", Title: "崩溃前笔记", Body: "完整保留"}, 0, 1000); err != nil {
		t.Fatalf("写入种子笔记失败：%v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatalf("关闭种子库失败：%v", err)
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteCrashRecoveryKeepsCommittedWrite$")
	cmd.Env = append(os.Environ(), "KF_CRASH_HELPER=1", "KF_CRASH_DB="+path)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("获取子进程输出失败：%v", err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动崩溃写入子进程失败：%v", err)
	}
	lines := make(chan string, 8)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
		close(lines)
	}()

	select {
	case line, ok := <-lines:
		if !ok || !strings.HasPrefix(line, "committed=") {
			_ = cmd.Wait()
			t.Fatalf("子进程未报告首次提交：line=%q ok=%v", line, ok)
		}
	case <-time.After(20 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("等待子进程首次提交超时")
	}
	// 让写入继续跑一会儿，然后在它循环写大笔记的途中强杀。
	time.Sleep(40 * time.Millisecond)
	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("强杀子进程失败：%v", err)
	}
	_ = cmd.Wait()

	reopened, err := OpenForWrite(ctx, path)
	if err != nil {
		t.Fatalf("崩溃后重新打开失败：%v", err)
	}
	defer func() { _ = reopened.Close() }()
	if quick, err := reopened.QuickCheck(ctx); err != nil || quick != "ok" {
		t.Fatalf("崩溃后 quick_check=%q err=%v", quick, err)
	}
	var seedBody string
	if err := reopened.db.QueryRowContext(ctx, "SELECT body_md FROM notes WHERE id = 'seed'").Scan(&seedBody); err != nil || seedBody != "完整保留" {
		t.Fatalf("种子笔记受损：body=%q err=%v", seedBody, err)
	}
	rows, err := reopened.db.QueryContext(ctx, "SELECT id, body_md FROM notes WHERE id LIKE 'crash-%' ORDER BY id")
	if err != nil {
		t.Fatalf("读取崩溃记录失败：%v", err)
	}
	defer func() { _ = rows.Close() }()
	count := 0
	for rows.Next() {
		var id, body string
		if err := rows.Scan(&id, &body); err != nil {
			t.Fatalf("扫描记录失败：%v", err)
		}
		var index int
		if _, err := fmt.Sscanf(id, "crash-%06d", &index); err != nil {
			t.Fatalf("异常记录 id=%q：%v", id, err)
		}
		if expected := crashPayload(index); body != expected {
			t.Fatalf("记录 %s 出现半截写入：len=%d 期望=%d", id, len(body), len(expected))
		}
		count++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("遍历记录失败：%v", err)
	}
	if count == 0 {
		t.Fatal("至少应保留一条崩溃前已提交的 crash-* 记录")
	}
}

func runCrashWriter() {
	path := os.Getenv("KF_CRASH_DB")
	ctx := context.Background()
	lib, err := OpenForWrite(ctx, path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "崩溃写入子进程打开失败：%v\n", err)
		os.Exit(2)
	}
	for i := 0; ; i++ {
		_, err := lib.Upsert(ctx, Note{
			ID:    fmt.Sprintf("crash-%06d", i),
			Title: "崩溃恢复",
			Body:  crashPayload(i),
		}, 0, int64(2000+i))
		if err != nil {
			fmt.Fprintf(os.Stderr, "崩溃写入第 %d 次失败：%v\n", i, err)
			os.Exit(3)
		}
		fmt.Printf("committed=%d\n", i)
		_ = os.Stdout.Sync()
	}
}

func crashPayload(index int) string {
	return strings.Repeat(fmt.Sprintf("崩溃轮次%06d|", index), 80_000)
}
