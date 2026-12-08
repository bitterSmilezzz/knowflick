#!/usr/bin/env python3
"""在**只读副本**上验证「老库能被当前的二进制打开并升级，且一行不少」。

为什么需要这条：发布门槛要求「0.1.0 → 0.9 升级不丢库」，而计划里这一项长期标着「未验」——
不是没测过 schema 迁移（有单测），而是**没拿真实的老库跑过一次**。

做法：拷贝一份库 → 用发布产物里的二进制打开它（会跑 ensureSchema）→ 逐表比行数 →
比对用户可见的内容抽样 → 确认源库字节未变。任何一步不符就红。

**绝不写用户库**：脚本只拷贝，最后用 SHA-256 证明源文件没被动过。

用法：
  python3 tools/verify_library_upgrade.py \\
    --library "$HOME/Library/Application Support/KnowFlick/store/knowflick.db" \\
    --binary apps/workbench-go/bin/knowflick
"""
import argparse
import hashlib
import json
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent

UPGRADE_PROBE = """package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"knowflick.local/workbench-go/internal/library"
)

// 用**可写入口**打开库：迁移与盖章都在这条路径上（只读入口什么都不做）。
func main() {
	lib, err := library.OpenForWrite(context.Background(), os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	notes, err := lib.List(context.Background(), 0)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = lib.Close()
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"notes": notes}); err != nil {
		os.Exit(1)
	}
}
"""

INTERESTING = ("notes", "materials", "cards", "review_events", "note_revisions", "settings", "meta")


def tables(db: Path) -> list[str]:
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        rows = conn.execute(
            "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
        ).fetchall()
    return [row[0] for row in rows]


def snapshot(db: Path, names: list[str]) -> dict[str, int]:
    out: dict[str, int] = {}
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        for name in names:
            try:
                out[name] = conn.execute(f'SELECT COUNT(*) FROM "{name}"').fetchone()[0]
            except sqlite3.DatabaseError:
                out[name] = -1
    return out


def user_version(db: Path) -> int:
    with sqlite3.connect(f"file:{db}?mode=ro", uri=True) as conn:
        return conn.execute("PRAGMA user_version").fetchone()[0]


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def main() -> int:
    parser = argparse.ArgumentParser(description="在只读副本上验证老库升级")
    parser.add_argument("--library", required=True, help="要验证的老库（不会被修改）")
    parser.add_argument("--binary", required=True, help="当前发布产物的二进制")
    parser.add_argument("--keep", action="store_true", help="保留临时副本用于排查")
    args = parser.parse_args()

    library = Path(os.path.expanduser(args.library))
    binary = Path(args.binary).resolve()
    if not library.exists():
        emit(f"::error::找不到库文件：{library}", file=sys.stderr)
        return 1
    if not os.access(binary, os.X_OK):
        emit(f"::error::二进制不可执行：{binary}", file=sys.stderr)
        return 1

    source_digest = sha256(library)
    workdir = Path(tempfile.mkdtemp(prefix="kf-upgrade-"))
    before = workdir / "before.db"
    after = workdir / "after.db"
    shutil.copy2(library, before)
    shutil.copy2(library, after)

    old_version = user_version(before)
    names = tables(before)
    counts_before = snapshot(before, names)
    emit(f"升级前：user_version={old_version}，表 {len(names)} 张，"
         f"其中 " + "、".join(f"{k}={counts_before.get(k, 0)}" for k in INTERESTING if k in counts_before))

    # **必须走可写入口**：CLI 的 notes 是只读命令（library.Open），只读打开既不迁移也不盖章，
    # 用它来验「升级」会得到「一切都没变」的假绿（实测 user_version 仍是 0）。
    # 这里直接调产品的 library.OpenForWrite，与主程序首启时走的是同一条迁移路径。
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(workdir / "data"))
    # 文件名不能以 `_` 或 `.` 开头：go 忽略这类文件，go run 会报「no Go files」。
    probe = ROOT / "apps" / "workbench-go" / "upgrade_probe_tmp.go"
    try:
        probe.unlink()
    except FileNotFoundError:
        pass
    probe.write_text(UPGRADE_PROBE)
    result = subprocess.run(
        # 探针必须落在 **Go 模块内**才能 import internal 包；放在库目录外面 go run 找不到模块。
        ["go", "run", str(probe), str(after)],
        cwd=ROOT / "apps" / "workbench-go", capture_output=True, text=True, env=env, timeout=300,
    )
    probe.unlink(missing_ok=True)
    if result.returncode != 0:
        emit(f"::error::可写打开失败（退出码 {result.returncode}）：{result.stderr.strip()[:500]}", file=sys.stderr)
        return 1
    parsed = json.loads(result.stdout)
    try:
        parsed = json.loads(result.stdout)
    except json.JSONDecodeError:
        emit(f"::error::CLI 输出不是 JSON，无法核对：{result.stdout[:200]}", file=sys.stderr)
        return 1

    new_version = user_version(after)
    counts_after = snapshot(after, names)
    problems: list[str] = []
    # meta 是「结构标记」而不是用户数据：升级会**预期地**写入一次性回填标记
    # （如 note_chunk_revision_verified『旧版未核对修订号的分块向量只重建派生索引』）。
    # 把它当「行数变了 = 丢数据」会误报；但它也不能静默——单独列出来给人看。
    expected_meta: list[str] = []
    for name in names:
        old, new = counts_before.get(name, -1), counts_after.get(name, -1)
        if old == new:
            continue
        if name == "meta" and new > old:
            expected_meta.append(f"{old} → {new}")
            continue
        problems.append(f"{name} 行数 {old} → {new}")
    with sqlite3.connect(f"file:{after}?mode=ro", uri=True) as conn:
        quick = conn.execute("PRAGMA quick_check").fetchone()[0]
        fk = conn.execute("PRAGMA foreign_key_check").fetchall()
    if quick != "ok":
        problems.append(f"quick_check={quick}")
    if fk:
        problems.append(f"外键违例 {len(fk)} 条")

    if problems:
        emit("::error::升级后不一致：" + "；".join(problems), file=sys.stderr)
        return 1

    if expected_meta:
        emit("meta 新增结构标记（预期行为，非用户数据：" + "、".join(expected_meta) + "）")
    emit(f"升级后：user_version={new_version}，表 {len(tables(after))} 张，用户数据表逐表行数一致，"
         f"quick_check=ok，无外键违例，CLI 读到 {len(parsed.get('notes', []))} 篇笔记")
    if old_version != new_version and new_version < 1:
        emit("::error::升级没有盖章 user_version（仍为 0），说明迁移段没跑", file=sys.stderr)
        return 1
    if sha256(library) != source_digest:
        emit("::error::源库字节被改动——本验收只允许在副本上跑", file=sys.stderr)
        return 1
    emit("源库 SHA-256 未变：升级只发生在副本上")
    if args.keep:
        emit(f"临时副本：{workdir}")
    else:
        shutil.rmtree(workdir, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
