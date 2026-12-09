package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
// 与应用的逻辑导出无关。完成 WAL 检查点后只复制主库文件，生成可独立打开的副本。

// PreUpgradeSnapshotPrefix 是升级前副本的文件名前缀（放库目录下的 backups/）。
const PreUpgradeSnapshotPrefix = "pre-upgrade-"

// PreUpgradeSnapshotRetention 是升级前副本的保留份数上限。
//
// 为什么必须有：这份副本是**整个库的字节拷贝**，不是逻辑备份；用户库上千兆时，
// 不轮转就会在每次「降级再升级」之后多堆一份，最终吃光磁盘——而没人会去翻第 20 份。
// 5 份足够覆盖「最近几次升级搞坏了」的情形；老副本留再多也只是占地方。
const PreUpgradeSnapshotRetention = 5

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
	// SQLite 以检查点结果的首列报告忙碌，执行本身可能没有返回错误。
	var busy, logFrames, checkpointed int
	if err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logFrames, &checkpointed); err != nil {
		return "", errtext.Wrap("升级前整理预写日志失败", err)
	}
	if busy != 0 || logFrames > checkpointed {
		return "", errors.New("升级前无法整理预写日志，请关闭正在使用这份资料库的进程后重试")
	}
	if err := copyFile(path, target); err != nil {
		_ = os.Remove(target)
		return "", errtext.Wrap("拷贝升级前副本失败", err)
	}
	// 轮转：**拷贝成功之后**才裁剪旧副本。反过来的话，拷贝失败会把有用的旧副本先删掉。
	// 裁剪失败不影响本次升级：副本已写好，多留几份只是占地方。
	_ = prunePreUpgradeSnapshots(dir, PreUpgradeSnapshotRetention)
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

// prunePreUpgradeSnapshots 按份数轮转，**最新的 retention 份保留**。
// 文件名带时间戳（同秒撞名时带序号），字典序即时间序。
func prunePreUpgradeSnapshots(dir string, retention int) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, PreUpgradeSnapshotPrefix) && strings.HasSuffix(name, ".db") {
			names = append(names, name)
		}
	}
	if len(names) <= retention {
		return nil
	}
	sort.Strings(names)
	for _, name := range names[:len(names)-retention] {
		_ = os.Remove(filepath.Join(dir, name))
	}
	return nil
}
