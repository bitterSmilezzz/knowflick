package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"database/sql"
	"knowflick.local/workbench-go/internal/errtext"
)

// 升级前自动快照（2026-12-09）。
//
// 为什么必须有：迁移失败虽已「整体回滚」（见 ensureSchema），但那只覆盖「迁移本身出错」，
// 覆盖不了「迁移把数据写坏了却提交成功」这种更糟的情形。而用户侧没有任何回退手段——
// 库已被抬到更高的 user_version，装回旧版会被「资料库由更新版本的应用创建」直接拒绝。
//
// **为什么按字节拷贝而不是写 .kfbackup**：此刻库正是「待迁移」的老结构，用产品自己的
// WriteSystemBackupV4 去读它，等于让可能还不认识新列的代码去做逻辑导出；拷贝字节才是
// 唯一与「当前代码是否正确」无关的做法。副本连同 -wal / -shm 一起拷，保证能原样打开。

// PreUpgradeSnapshotPrefix 是升级前副本的文件名前缀（放库目录下的 backups/）。
const PreUpgradeSnapshotPrefix = "pre-upgrade-"

// preUpgradeDir 是升级前副本的存放目录。
func preUpgradeDir(libDir string) string { return filepath.Join(libDir, "backups") }

// snapshotBeforeMigration 在**迁移之前**把库文件原样拷一份，返回副本路径。
//
// 触发条件：只有真的会跑迁移（可写打开且 user_version 低于当前基线）才拷；
// 每次启动都拷会让磁盘迅速堆满，而绝大多数启动并不迁移。
func snapshotBeforeMigration(ctx context.Context, db *sql.DB, path, libDir string, needsMigration bool) (string, error) {
	if !needsMigration {
		return "", nil
	}
	// **新建库不拷贝**：`Create` 也走同一条 openWith（migrate=true），但那时库文件还不存在，
	// 拷一份空库没有意义，反而让「首次启动就多出一个 backups/」显得像异常。
	// 实测踩到的坑：先前只判 needsMigration，「同一次测试里出现 2 份副本」——
	// 一份来自 Create、一份来自 OpenForWrite，正是这个原因。真正的判据是「打开前库是否已存在且有内容」。
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return "", nil
	}
	dir := preUpgradeDir(libDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errtext.Wrap("创建升级前副本目录失败", err)
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	target := filepath.Join(dir, fmt.Sprintf("%s%s.db", PreUpgradeSnapshotPrefix, stamp))
	// 同一秒重复启动会撞名：撞了就加序号，绝不覆盖已有副本。
	for index := 2; ; index++ {
		if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
			break
		}
		target = filepath.Join(dir, fmt.Sprintf("%s%s-%d.db", PreUpgradeSnapshotPrefix, stamp, index))
	}
	// 先 WAL checkpoint，让 .db 自身包含已提交的数据；否则只拷 .db 会丢 WAL 里的部分。
	if _, err := db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return "", errtext.Wrap("升级前整理预写日志失败", err)
	}
	if err := copyFile(path, target); err != nil {
		_ = os.Remove(target)
		return "", errtext.Wrap("拷贝升级前副本失败", err)
	}
	return target, nil
}

// copyFile 按字节复制并落盘（0600：副本里是用户的全部数据）。
func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
