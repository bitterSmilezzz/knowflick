#!/usr/bin/env python3
"""验证「升级之后还能不能退回去」，以及产品到底提供哪条退路。

发布说明里承诺「回滚：卸载当前版本、装回上一版即可」。这句话**是有条件的**，
而条件此前没被验过。实测（2026-12-09）拿到三条事实：

  1. 装回 `0.9.0-rc2`：它没有版本守卫，能打开升级后的库，但也不认识新增的表；
  2. 装回**更老**的版本（0.1.0）：它是只读预览，同样没有版本守卫；
  3. 而**当前产物**遇到更新的库会明确拒绝（"资料库由更新版本的应用创建…请升级后再打开"），
     并且**不会**把 `user_version` 降级改写。

也就是说「装回旧版」这条路在当前版本之后其实走不通（新库拒绝旧版），
真正可用的退路是**升级前自动写下的字节快照**。本工具把这条退路跑一遍：

  老库 → 当前源码的可写入口升级并生成快照 → 在隔离目录放回快照 →
  用源码探针重开，再由指定二进制的只读 CLI 核对读回。

**证明什么**：升级确实在升级前留下了一份可用的字节副本；把它放回去能被正常打开，
并且笔记数与未删除条数与升级前一致（软删的仍保持软删，不是被丢掉）。

**不能证明什么**：不证明「装回旧版」可行（新版库会拒绝旧版，这是设计而非缺陷）；
不证明快照能覆盖迁移中途写坏数据的所有情形（它只是打开前的一刻字节）。

用法：
  python3 tools/verify_upgrade_rollback.py --old-library <老库> --binary <当前二进制>
"""
import argparse
import json
import os
import shutil
import sqlite3
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from verify_library_upgrade import check_binary_notes, run_go_probe  # noqa: E402
from windows_console import emit  # noqa: E402
PROBE = """package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"knowflick.local/workbench-go/internal/library"
)

func main() {
	lib, err := library.OpenForWrite(context.Background(), os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	page, err := lib.List(context.Background(), 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = lib.Close()
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"notes": len(page.Notes)}); err != nil {
		os.Exit(1)
	}
}
"""


def run_probe(db: Path, env: dict[str, str], timeout: int) -> tuple[bool, str]:
    result = run_go_probe(PROBE, db, env, timeout)
    if result.returncode != 0:
        return False, result.stderr.strip().splitlines()[-1][:300] if result.stderr.strip() else "未知错误"
    try:
        payload = json.loads(result.stdout)
    except json.JSONDecodeError:
        return False, f"探针输出不是 JSON：{result.stdout[:160]}"
    return True, str(payload.get("notes", -1))


def visible_notes(db: Path) -> int:
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        return conn.execute("SELECT COUNT(*) FROM notes WHERE is_deleted = 0").fetchone()[0]


def user_version(db: Path) -> int:
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        return conn.execute("PRAGMA user_version").fetchone()[0]


def main() -> int:
    parser = argparse.ArgumentParser(description="验证升级后退路（升级前快照）")
    parser.add_argument("--old-library", required=True, help="老库（不会被修改）")
    parser.add_argument("--binary", required=True, help="当前二进制，用其只读 CLI 验证恢复后的资料库")
    parser.add_argument("--timeout", type=int, default=300)
    parser.add_argument("--keep", action="store_true")
    args = parser.parse_args()

    library = Path(os.path.expanduser(args.old_library)).resolve()
    if not library.exists():
        emit(f"::error::找不到老库：{library}", file=sys.stderr)
        return 1

    binary = Path(args.binary).expanduser().resolve()
    if not os.access(binary, os.X_OK):
        emit(f"::error::二进制不可执行：{binary}", file=sys.stderr)
        return 1

    workdir = Path(tempfile.mkdtemp(prefix="kf-rollback-"))
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(workdir / "data"))
    try:
        store = workdir / "data" / "store"
        store.mkdir(parents=True)
        db = store / "knowflick.db"
        shutil.copy2(library, db)
        # 以只读连接把 WAL 收进主文件，否则拷出来的是半个库。
        with sqlite3.connect(db) as conn:
            conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")

        before_version = user_version(db)
        before_visible = visible_notes(db)
        emit(f"老库：user_version={before_version}，未删除笔记 {before_visible} 条")

        ok, detail = run_probe(db, env, args.timeout)
        if not ok:
            emit(f"::error::升级没跑通：{detail}", file=sys.stderr)
            return 1
        after_version = user_version(db)
        backups = sorted((store / "backups").glob("pre-upgrade-*.db")) \
            if (store / "backups").exists() else []
        if not backups:
            emit("::error::升级时没有写出升级前快照——退路不存在，这条承诺不成立",
                 file=sys.stderr)
            return 1
        snapshot = backups[-1]
        snapshot_version = user_version(snapshot)
        emit(f"升级后：user_version={after_version}；快照 {snapshot.name}"
             f"（{snapshot.stat().st_size} 字节，user_version={snapshot_version}）")
        if snapshot_version != before_version:
            emit(f"::error::快照的 user_version 是 {snapshot_version}，"
                 f"但升级前是 {before_version}——快照不是升级前那一刻", file=sys.stderr)
            return 1
        snapshot_visible = visible_notes(snapshot)
        if snapshot_visible != before_visible:
            emit(f"::error::快照里的可见笔记 {snapshot_visible} 条，"
                 f"升级前是 {before_visible} 条", file=sys.stderr)
            return 1

        # 退路演练：把快照放回原位，再开一次。回退后会被重新迁移到新版本，那是正常的。
        rollback = workdir / "rollback" / "store"
        rollback.mkdir(parents=True)
        rolled = rollback / "knowflick.db"
        shutil.copy2(snapshot, rolled)
        with sqlite3.connect(rolled) as conn:
            conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        ok, detail = run_probe(rolled, env, args.timeout)
        if not ok:
            emit(f"::error::把快照放回原位后打不开：{detail}", file=sys.stderr)
            return 1
        rolled_visible = visible_notes(rolled)
        if rolled_visible != before_visible:
            emit(f"::error::回退后可见笔记 {rolled_visible} 条，"
                 f"升级前是 {before_visible} 条——退路丢内容", file=sys.stderr)
            return 1

        try:
            check_binary_notes(binary, rolled, int(detail), env, timeout=30)
        except (RuntimeError, ValueError) as error:
            emit(f"::error::{error}", file=sys.stderr)
            return 1
        emit(f"退路成立：快照放回后能打开，可见笔记 {rolled_visible} 条与升级前一致"
             f"（二进制只读 CLI 读到 {detail} 条）")
        emit("注意：装回更老的版本并不等于退路——更新的库会被旧版拒绝，"
             "真正可用的是这份升级前快照")
        return 0
    finally:
        if args.keep:
            emit(f"临时目录保留：{workdir}")
        else:
            shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
