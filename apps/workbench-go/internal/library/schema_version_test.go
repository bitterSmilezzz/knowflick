package library

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// 库结构版本化的用例（批 2-C4）。

// 新建库必须盖章：没有版本号的库，日后无法回答「这是第几版」。
// 退化验证：把 ensureSchema 末尾的 stampSchemaVersion 去掉，本用例变红。
func TestCreateStampsSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(context.Background(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	v, err := readSchemaVersionForTest(context.Background(), lib.db)
	if err != nil {
		t.Fatalf("读版本失败：%v", err)
	}
	if v != schemaBaselineVersion {
		t.Fatalf("新建库的版本应为 %d，实际 %d", schemaBaselineVersion, v)
	}
}

// 重复打开必须幂等：版本不变、迁移不重复、库仍可用。
func TestReopenKeepsVersionIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowflick.db")
	first, err := Create(context.Background(), path)
	if err != nil {
		t.Fatalf("首次建库失败：%v", err)
	}
	_ = first.Close()
	second, err := OpenForWrite(context.Background(), path)
	if err != nil {
		t.Fatalf("再次打开失败：%v", err)
	}
	v, err := readSchemaVersionForTest(context.Background(), second.db)
	_ = second.Close()
	if err != nil {
		t.Fatalf("读版本失败：%v", err)
	}
	if v != schemaBaselineVersion {
		t.Fatalf("重复打开后版本不应变化，实际 %d", v)
	}
}

// 未来版本的库必须拒绝打开（写入路径），且错误里要说明「请升级」。
// 退化验证：把 checkSchemaVersion 的 v > baseline 判断改成恒 false，本用例变红。
func TestFutureSchemaVersionIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(context.Background(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	// 人为把版本抬到未来。
	if err := stampSchemaVersion(context.Background(), lib.db, schemaBaselineVersion+5); err != nil {
		t.Fatalf("抬版本失败：%v", err)
	}
	_ = lib.Close()

	if _, err := OpenForWrite(context.Background(), path); err == nil {
		t.Fatalf("未来版本的库不该被可写打开")
	} else {
		message := err.Error()
		if !strings.Contains(message, "请升级") {
			t.Fatalf("错误里要告诉用户怎么办，实际：%v", err)
		}
		// 版本号必须是**读到的真实值**，不能是占位 0——写死 0 会让用户以为
		// 自己的库是第 0 版，反而更难判断该不该升级。
		want := fmt.Sprintf("结构版本 %d", schemaBaselineVersion+5)
		if !strings.Contains(message, want) {
			t.Fatalf("错误消息应包含真实版本号 %q，实际：%v", want, err)
		}
	}
}

// 只读打开不检查版本：看数据本身不写库，不该因为版本新就拒绝浏览。
// 这条不是「宽松」，是**边界**：只读路径永远不改库，硬拦反而让用户连导出备份都做不到。
func TestReadOnlyOpenToleratesFutureVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "knowflick.db")
	lib, err := Create(context.Background(), path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	if err := stampSchemaVersion(context.Background(), lib.db, schemaBaselineVersion+5); err != nil {
		t.Fatalf("抬版本失败：%v", err)
	}
	_ = lib.Close()
	if _, err := Open(context.Background(), path); err != nil {
		t.Fatalf("只读打开不该因为版本新而失败：%v", err)
	}
}
