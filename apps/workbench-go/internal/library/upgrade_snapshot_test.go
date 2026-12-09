package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 升级前自动快照（2026-12-09）：迁移前必须留下原样副本，失败提示里必须带出它的路径。
//
// 为什么值得钉：迁移失败虽已整体回滚，但覆盖不了「迁移把数据写坏却提交成功」；
// 而用户侧没有任何回退手段（库已被抬到更高 user_version，装回旧版会被直接拒绝）。
// 没有副本时，「请升级后再打开」等于把用户堵在门外。
func TestPreUpgradeSnapshotIsWrittenBeforeMigration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "store", "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = lib.Close()

	// 造一个待迁移的老库：删掉一列、清空版本号。
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开失败：%v", err)
	}
	for _, statement := range []string{
		"ALTER TABLE notes DROP COLUMN exclude_from_profile",
		"PRAGMA user_version = 0",
	} {
		if _, err := raw.ExecContext(ctx, statement); err != nil {
			t.Fatalf("准备老库失败（%s）：%v", statement, err)
		}
	}
	_ = raw.Close()

	// 可写打开会跑迁移，因此必须先留副本。
	if _, err := OpenForWrite(ctx, path); err != nil {
		t.Fatalf("迁移打开失败：%v", err)
	}
	// 副本落在**库目录**（db 文件所在目录）下的 backups/，不是库目录的父目录。
	entries, err := os.ReadDir(filepath.Join(dir, "store", "backups"))
	if err != nil {
		t.Fatalf("没有生成升级前副本目录：%v", err)
	}
	found := 0
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), PreUpgradeSnapshotPrefix) && strings.HasSuffix(entry.Name(), ".db") {
			found++
			info, err := entry.Info()
			if err != nil || info.Size() == 0 {
				t.Fatalf("副本为空或不可读：%v", err)
			}
		}
	}
	if found != 1 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("应当留下恰好 1 份升级前副本，实际 %d 份：%v", found, names)
	}
}

func TestPreUpgradeSnapshotRequiresCompletedWALCheckpoint(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "knowflick.db")
	writer, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	writer.SetMaxOpenConns(1)
	for _, statement := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA busy_timeout=0",
		"CREATE TABLE fixture (body TEXT NOT NULL)",
		"INSERT INTO fixture VALUES ('初始正文')",
	} {
		if _, err := writer.ExecContext(ctx, statement); err != nil {
			t.Fatalf("准备 WAL 夹具失败（%s）：%v", statement, err)
		}
	}

	reader, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	readTx, err := reader.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer readTx.Rollback()
	var body string
	if err := readTx.QueryRowContext(ctx, "SELECT body FROM fixture").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.ExecContext(ctx, "UPDATE fixture SET body = '已提交的正文'"); err != nil {
		t.Fatal(err)
	}

	// 这个读事务读的是更新前的结果，检查点无法截断含有新正文的 WAL。
	if backup, err := snapshotBeforeMigration(ctx, writer, path, dir, true); err == nil || !strings.Contains(err.Error(), "请关闭正在使用这份资料库的进程") {
		t.Fatalf("WAL 检查点未完成时应提示关闭占用进程，快照 %q，错误 %v", backup, err)
	}
	backups, err := filepath.Glob(filepath.Join(preUpgradeDir(dir), PreUpgradeSnapshotPrefix+"*.db"))
	if err != nil || len(backups) != 0 {
		t.Fatalf("检查点失败后不应留下快照：%v，%v", backups, err)
	}

	if err := readTx.Rollback(); err != nil {
		t.Fatal(err)
	}
	backup, err := snapshotBeforeMigration(ctx, writer, path, dir, true)
	if err != nil {
		t.Fatalf("读事务结束后应能生成快照：%v", err)
	}
	snapshotDB, err := sql.Open("sqlite", backup)
	if err != nil {
		t.Fatal(err)
	}
	defer snapshotDB.Close()
	if err := snapshotDB.QueryRowContext(ctx, "SELECT body FROM fixture").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if body != "已提交的正文" {
		t.Fatalf("独立快照未包含已提交的正文：%q", body)
	}
}

// 迁移失败时，错误文案必须带出副本路径——只说「失败」等于让用户自己去找退路。
func TestMigrationFailureMessageCarriesSnapshotPath(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "store", "knowflick.db")
	lib, err := Create(ctx, path)
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	_ = lib.Close()

	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("打开失败：%v", err)
	}
	for _, statement := range []string{
		"ALTER TABLE notes DROP COLUMN exclude_from_profile",
		"PRAGMA user_version = 0",
	} {
		if _, err := raw.ExecContext(ctx, statement); err != nil {
			t.Fatalf("准备老库失败（%s）：%v", statement, err)
		}
	}
	_ = raw.Close()

	boom := fmt.Errorf("注入的迁移失败")
	migrationWrap = func(inner execQuerier) execQuerier {
		return &failingQuerier{inner: inner, failAfter: 2, boom: boom}
	}
	defer func() { migrationWrap = nil }()
	_, err = OpenForWrite(ctx, path)
	if err == nil {
		t.Fatal("注入失败后 OpenForWrite 应当返回错误")
	}
	message := err.Error()
	if !strings.Contains(message, "已保留升级前的副本") {
		t.Fatalf("失败提示没有带出副本路径：%s", message)
	}
	if !strings.Contains(message, PreUpgradeSnapshotPrefix) {
		t.Fatalf("失败提示里没有副本文件名：%s", message)
	}
}

// 升级前副本必须轮转（2026-12-09）：这份副本是**整个库的字节拷贝**，
// 用户库上千兆时不轮转就会在每次「降级再升级」后多堆一份，最终吃光磁盘。
func TestPreUpgradeSnapshotsArePrunedToRetention(t *testing.T) {
	dir := t.TempDir()
	// 造出比上限多 2 份的假副本。
	for index := 0; index < PreUpgradeSnapshotRetention+2; index++ {
		name := fmt.Sprintf("%s20260101-0000%02d.db", PreUpgradeSnapshotPrefix, index)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatalf("造副本失败：%v", err)
		}
	}
	if err := prunePreUpgradeSnapshots(dir, PreUpgradeSnapshotRetention); err != nil {
		t.Fatalf("轮转失败：%v", err)
	}
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("读取目录失败：%v", err)
	}
	if len(left) != PreUpgradeSnapshotRetention {
		t.Fatalf("应保留 %d 份，实际 %d 份", PreUpgradeSnapshotRetention, len(left))
	}
	// **保留最新**：被删的应当是最早的那两份。
	for _, entry := range left {
		if entry.Name() == fmt.Sprintf("%s20260101-000000.db", PreUpgradeSnapshotPrefix) {
			t.Fatalf("最早的一份没有被裁掉：%s", entry.Name())
		}
	}
}
