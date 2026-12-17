package library

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// TestSQLiteFullKeepsLibraryConsistent 用 PRAGMA max_page_count 注入真实的 SQLITE_FULL
// （数据库层的「磁盘写满」等价故障）：写入必须失败、事务回滚、已有数据保留、库仍可打开；
// 解除页数上限后应能继续写入且 quick_check 正常。
func TestSQLiteFullKeepsLibraryConsistent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	if _, err := lib.Upsert(ctx, Note{ID: "n1", Title: "已有笔记", Body: "保留内容"}, 0, 1000); err != nil {
		t.Fatalf("写入已有笔记失败：%v", err)
	}
	// PRAGMA 是连接级的：钉成单连接，确保上限作用在 Upsert 实际使用的连接上。
	lib.db.SetMaxOpenConns(1)
	lib.db.SetMaxIdleConns(1)
	var pageCount int
	if err := lib.db.QueryRowContext(ctx, "PRAGMA page_count").Scan(&pageCount); err != nil {
		t.Fatalf("读取页数失败：%v", err)
	}
	if _, err := lib.db.ExecContext(ctx, fmt.Sprintf("PRAGMA max_page_count = %d", pageCount)); err != nil {
		t.Fatalf("设置页数上限失败：%v", err)
	}

	huge := strings.Repeat("磁盘满故障注入内容", 200_000)
	_, err = lib.Upsert(ctx, Note{ID: "n2", Title: "超大笔记", Body: huge}, 0, 2000)
	if err == nil {
		t.Fatal("页数上限下写入超大笔记应当失败（SQLITE_FULL）")
	}
	lower := strings.ToLower(err.Error())
	if !strings.Contains(lower, "full") && !strings.Contains(lower, "disk") {
		t.Fatalf("应表现为磁盘满类错误，实际：%v", err)
	}

	if quick, err := lib.QuickCheck(ctx); err != nil || quick != "ok" {
		t.Fatalf("磁盘满故障后 quick_check=%q err=%v", quick, err)
	}
	var title, body string
	if err := lib.db.QueryRowContext(ctx, "SELECT title, body_md FROM notes WHERE id = 'n1'").Scan(&title, &body); err != nil {
		t.Fatalf("已有笔记不可读：%v", err)
	}
	if title != "已有笔记" || body != "保留内容" {
		t.Fatalf("已有笔记被改坏：title=%q body=%q", title, body)
	}
	var count int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes").Scan(&count); err != nil || count != 1 {
		t.Fatalf("失败写入不应留下记录：count=%d err=%v", count, err)
	}

	if _, err := lib.db.ExecContext(ctx, "PRAGMA max_page_count = 1000000"); err != nil {
		t.Fatalf("解除页数上限失败：%v", err)
	}
	if _, err := lib.Upsert(ctx, Note{ID: "n2", Title: "恢复后写入", Body: "正常内容"}, 0, 3000); err != nil {
		t.Fatalf("解除上限后写入失败：%v", err)
	}
	if err := lib.Close(); err != nil {
		t.Fatalf("关闭失败：%v", err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("磁盘满故障后重新打开失败：%v", err)
	}
	defer func() { _ = reopened.Close() }()
	if quick, err := reopened.QuickCheck(ctx); err != nil || quick != "ok" {
		t.Fatalf("重新打开后 quick_check=%q err=%v", quick, err)
	}
	var total int
	if err := reopened.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes").Scan(&total); err != nil || total != 2 {
		t.Fatalf("重新打开后笔记数=%d err=%v，期望 2", total, err)
	}
}
