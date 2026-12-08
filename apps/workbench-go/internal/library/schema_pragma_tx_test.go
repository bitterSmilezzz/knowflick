package library

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// 事务里 PRAGMA table_info 必须能看到「本事务里刚加的列」（2026-12-09）。
//
// 为什么值得单独钉住：把整段迁移包进事务之后，`ensureColumn` 的「先查再加」变成了
// 「在事务里查、在事务里加」。如果 SQLite 的事务内 PRAGMA 看不到自己刚改的结构，
// 每一步都会重复 ALTER、或以为列没加上而反复重试——而这类误判不会报错，只会变慢或写坏结构。
// 这条用例把那个隐含假设变成显式断言：改动 execQuerier 抽象时若破坏了它，这里会红。
func TestPragmaTableInfoInsideTransaction(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "kf.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = raw.Close() }()
	if _, err := raw.ExecContext(ctx, "CREATE TABLE t(a)"); err != nil {
		t.Fatal(err)
	}
	tx, err := raw.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "ALTER TABLE t ADD COLUMN b INTEGER"); err != nil {
		t.Fatal(err)
	}
	ok, err := hasColumn(ctx, tx, "t", "b")
	if err != nil {
		t.Fatalf("事务里查列失败：%v", err)
	}
	if !ok {
		t.Fatal("事务里看不到本事务刚加的列 b")
	}
	// 反向：没加过的列仍然查不到（不能因为「事务里什么都可见」而恒真）。
	if hasMissing, err := hasColumn(ctx, tx, "t", "not_there"); err != nil || hasMissing {
		t.Fatalf("不存在的列被误判为存在：ok=%v err=%v", hasMissing, err)
	}
}
