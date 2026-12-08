package library

import (
	"context"
	"database/sql"
	"fmt"
)

// 库结构版本（批 2-C4）。
//
// 为什么要有：此前 ensureSchema 是「跑一遍 SchemaSQL + 一串 ensureColumn」，
// 靠**幂等**来兼容老库——看起来能用，但没有任何地方能回答「这个库是第几版」：
// 迁移失败时无法回滚到中间状态，也没法在打开时就判断「这是未来版本的库」。
// 全仓 PRAGMA user_version 的使用数是 0（2026-12-03 实测）。
//
// 口径：
//  1. SchemaSQL 仍然整段执行——它是 `CREATE TABLE IF NOT EXISTS`，对老库无害，
//     对空库一步到位。这让「基线」这一档不需要逐版重放。
//  2. user_version 只记录**基线之后**的增量迁移（目前为 1）。
//  3. 版本**高于**本程序认识的版本时明确拒绝，不静默按老版本跑——
//     未来版本可能改过列语义，按老语义跑会悄悄写坏数据。
const schemaBaselineVersion = 1

// tooNewError 构造「库比本程序新」的统一错误。
//
// 为什么做成函数而不是导出的 var：版本号是**每次检查时**的真实值，
// 写死在包级变量里只能填占位（之前那版就填了 0），错误消息会误导用户。
// 也不导出：没有外部调用方，导出未使用的符号会让人以为别处在用它。
func tooNewError(dbVersion int) error {
	return fmt.Errorf("资料库由更新版本的应用创建（结构版本 %d，本程序支持到 %d），请升级后再打开", dbVersion, schemaBaselineVersion)
}

// schemaNeedsMigration 判断这次可写打开是否真的会跑迁移。
//
// 只有「版本低于基线」才需要：版本已等于基线时 ensureSchema 什么也不做，
// 每次启动都拷一份副本只会把磁盘堆满，而绝大多数启动并不迁移。
func schemaNeedsMigration(ctx context.Context, db execQuerier) (bool, error) {
	v, err := schemaVersion(ctx, db)
	if err != nil {
		return false, err
	}
	return v < schemaBaselineVersion, nil
}

// schemaVersion 读当前 user_version。
func schemaVersion(ctx context.Context, db execQuerier) (int, error) {
	var v int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

// readSchemaVersionForTest 暴露给同包用例（不改生产语义）。
func readSchemaVersionForTest(ctx context.Context, db *sql.DB) (int, error) {
	return schemaVersion(ctx, db)
}

// stampSchemaVersion 写入 user_version。
//
// PRAGMA user_version 不能用参数绑定（它是编译期常量语法），只能拼整数——
// 这里的值来自本包常量，不接受调用方传入，避免注入面。
func stampSchemaVersion(ctx context.Context, db execQuerier, version int) error {
	if version < 0 {
		return fmt.Errorf("结构版本不能为负：%d", version)
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version))
	return err
}

// checkSchemaVersion 在迁移前判断库是不是「未来版本」。
//
// 未来版本必须**拒绝**而不是硬跑：以后某版可能改过列的语义（例如把 is_deleted
// 从 0/1 改成三态），按老语义写会静默写坏用户数据。**只读打开不检查**——
// 看数据本身不写库，不该因为版本新就拒绝浏览。
func checkSchemaVersion(ctx context.Context, db execQuerier) error {
	v, err := schemaVersion(ctx, db)
	if err != nil {
		return err
	}
	if v > schemaBaselineVersion {
		return tooNewError(v)
	}
	return nil
}
