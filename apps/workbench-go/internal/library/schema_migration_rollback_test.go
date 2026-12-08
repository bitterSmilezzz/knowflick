package library

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
)

// 迁移失败必须**整体回退**（2026-12-09）。
//
// 背景：ensureSchema 原先每一步各自自动提交，中途失败会留下「改了一半」的库，
// 而 user_version 还没盖章——下次打开从中间重跑，用户既不知道发生了什么，也退不回去。
// 现在整段迁移在一个事务里：本用例走**真实入口** ensureSchema，注入一条必败的迁移步骤，
// 断言失败后结构与版本都停在迁移前。
//
// **第一版踩过的坑**（留档免得重犯）：先前直接调 migrateSchema 并断言回滚，结果「回滚失效」——
// 那一步本身没有事务，回滚根本无处发生；用例要走的必须是真正开事务的那个入口。
func TestMigrationFailureRollsBackEntirely(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = lib.Close()

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开失败：%v", err)
	}
	defer func() { _ = raw.Close() }()

	// 造一个「老库」：删掉一列并清空版本号，让迁移必须真的跑一遍列补齐。
	for _, statement := range []string{
		"ALTER TABLE notes DROP COLUMN exclude_from_profile",
		"PRAGMA user_version = 0",
	} {
		if _, err := raw.ExecContext(ctx, statement); err != nil {
			t.Fatalf("准备老库失败（%s）：%v", statement, err)
		}
	}

	// 失败点定在「已经成功追加过表/列之后」：否则建表批次是幂等的，看不出回滚与否。
	boom := fmt.Errorf("注入的迁移失败")
	migrationWrap = func(inner execQuerier) execQuerier {
		return &failingQuerier{inner: inner, failAfter: 2, boom: boom}
	}
	defer func() { migrationWrap = nil }()
	if err := ensureSchema(ctx, raw); err == nil {
		t.Fatal("注入失败后 ensureSchema 应当返回错误")
	}

	// 关键断言：列没有补上、版本仍是 0 —— 迁移没有留下任何中间状态。
	var columnExists bool
	if err := raw.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM pragma_table_info('notes') WHERE name = 'exclude_from_profile')").Scan(&columnExists); err != nil {
		t.Fatalf("查列失败：%v", err)
	}
	if columnExists {
		t.Fatal("迁移失败后 exclude_from_profile 却已经存在：说明失败没有整体回退")
	}
	var version int
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("查版本失败：%v", err)
	}
	if version != 0 {
		t.Fatalf("迁移失败后版本应为 0，实际 %d：失败被当成了成功", version)
	}
}

// failingQuerier 在第 failAfter 次 Exec 之后开始失败：模拟迁移中途出错。
// 只被 migrateSchemaWithHook 在测试注入时使用（生产恒不触发）。
type failingQuerier struct {
	inner     execQuerier
	calls     int
	failAfter int
	boom      error
}

func (f *failingQuerier) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	f.calls++
	if f.calls > f.failAfter {
		return nil, f.boom
	}
	return f.inner.ExecContext(ctx, query, args...)
}

func (f *failingQuerier) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return f.inner.QueryContext(ctx, query, args...)
}

func (f *failingQuerier) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return f.inner.QueryRowContext(ctx, query, args...)
}
