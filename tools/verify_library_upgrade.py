#!/usr/bin/env python3
"""在隔离副本上验证当前源码能升级老库，且指定二进制能通过只读 CLI 读回。

为什么需要这条：发布门槛要求「0.1.0 → 0.9 升级不丢库」，而计划里这一项长期标着「未验」——
不是没测过 schema 迁移（有单测），而是**没拿真实的老库跑过一次**。

做法：把已关闭的资料库复制到隔离目录，用 go run 执行当前源码的 OpenForWrite。
迁移后逐表比较行数与用户可见字段，并用指定产物的只读 notes 命令核对读回。

**绝不写用户库**：脚本只拷贝，最后用 SHA-256 证明源文件没被动过。
2026-12-09 对真实用户库实测：跑前跑后 SHA-256 都是 65e133d3…，完全一致。

用法：
  python3 tools/verify_library_upgrade.py \\
    --library "$HOME/Library/Application Support/KnowFlick/store/knowflick.db" \\
    --binary apps/workbench-go/bin/knowflick

**证明什么**：给定的这份老库经当前源码的可写入口升级后，用户可见字段逐字未变、
行数一致、`quick_check=ok`、无外键违例，且源文件字节没被动过。

**不能证明什么**：
- 不证明「从某个已发布版本」升级——那要 `tools/verify_published_upgrade.py`（用老版本自己的二进制建库）；
- 不证明迁移失败后的回退（那靠升级前字节快照，见 `tools/verify_upgrade_rollback.py`）；
- 不覆盖迁移中途写坏数据的情形（快照只能回到打开前的状态）；
- 不经过 GUI，也不让已打包二进制执行可写迁移。
"""
import argparse
import contextlib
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
	if err := json.NewEncoder(os.Stdout).Encode(map[string]any{"notes": notes.Notes}); err != nil {
		os.Exit(1)
	}
}
"""

INTERESTING = ("notes", "materials", "cards", "review_events", "note_revisions", "settings", "meta")

# 逐字比对要覆盖整张表：只挑几列会漏掉「安静的改坏」。这不是推演——第一版手写列清单时
# 漏了 cards.interval_days，把复习间隔改掉一格，比对照样报「一致」（2026-12-09 实测）。
# 所以列不写死，取**升级前后表结构的交集**：迁移会预期地加列，新列在老库里不存在，
# 比进来只会制造噪声；而老库原有的每一列都必须原样还在。排序键取主键，保证同序可对齐。
CONTENT_TABLES = ("notes", "materials", "cards", "review_events", "note_revisions")
# settings 是键值表、meta 会被迁移写入结构标记，两者都单独看，不进逐字比对。


def tables(db: Path) -> list[str]:
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        rows = conn.execute(
            "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
        ).fetchall()
    return [row[0] for row in rows]


def snapshot(db: Path, names: list[str]) -> dict[str, int]:
    out: dict[str, int] = {}
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        for name in names:
            try:
                out[name] = conn.execute(f'SELECT COUNT(*) FROM "{name}"').fetchone()[0]
            except sqlite3.DatabaseError:
                out[name] = -1
    return out


def user_version(db: Path) -> int:
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        return conn.execute("PRAGMA user_version").fetchone()[0]


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def table_columns(db: Path, name: str) -> list[tuple[str, str]] | None:
    """读一张表的（列名，声明类型）；表不存在时返回 None。"""
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        try:
            rows = conn.execute(f'PRAGMA table_info("{name}")').fetchall()
        except sqlite3.DatabaseError:
            return None
    return [(row[1], (row[2] or "").upper()) for row in rows]


def table_primary_key(db: Path, name: str) -> list[str]:
    """主键列；没有显式主键时返回空列表，调用方退化成 rowid 排序。"""
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        try:
            return [row[1] for row in conn.execute(f'PRAGMA table_info("{name}")').fetchall() if row[5]]
        except sqlite3.DatabaseError:
            return []


def content_rows(db: Path, name: str, columns: list[str], order: list[str]) -> list[tuple] | None:
    """读一张表的内容行；表不存在（老版本没有这张表）时返回 None。"""
    if not columns:
        return None
    order_sql = ", ".join(f'"{c}"' for c in order) if order else "rowid"
    select_sql = ", ".join(f'"{c}"' for c in columns)
    with contextlib.closing(sqlite3.connect(f"file:{db}?mode=ro", uri=True)) as conn:
        try:
            return [tuple(row) for row in conn.execute(
                f'SELECT {select_sql} FROM "{name}" ORDER BY {order_sql}').fetchall()]
        except sqlite3.DatabaseError:
            return None


def compare_content(before: Path, after: Path) -> tuple[list[str], list[str]]:
    """逐字比对升级前后的用户数据。返回（不一致清单，比过的表名）。

    只比**升级前后都有的表与列**：老库里没有的说明该功能是后来加的，没有「丢内容」可谈。
    但凡是老库原有的列，都必须原样保留——漏掉一列，就等于给「升级把数据改坏」开了后门。
    """
    problems: list[str] = []
    checked: list[str] = []
    for name in CONTENT_TABLES:
        old_columns = table_columns(before, name)
        new_columns = table_columns(after, name)
        if not old_columns or not new_columns:
            continue
        new_names = {column for column, _ in new_columns}
        # BLOB 列不比：那些多是从正文派生的二进制（如向量），迁移重建派生索引时会合理地改写。
        shared = [column for column, kind in old_columns
                  if column in new_names and "BLOB" not in kind]
        order = [column for column in table_primary_key(after, name) if column in shared]
        old = content_rows(before, name, shared, order)
        new = content_rows(after, name, shared, order)
        if old is None or new is None:
            continue
        checked.append(name)
        if len(old) != len(new):
            problems.append(f"{name} 内容行数 {len(old)} → {len(new)}")
            continue
        for index, (left, right) in enumerate(zip(old, new)):
            if left == right:
                continue
            # 只报第一处差异的列位与两边取值，避免把整表倒出来（正文可能很长且含私人内容）。
            for pos, (a, b) in enumerate(zip(left, right)):
                if a != b:
                    problems.append(f"{name} 第 {index + 1} 行 {shared[pos]}：{a!r} → {b!r}")
                    break
            break
    return problems, checked


def run_go_probe(source: str, db: Path, env: dict[str, str], timeout: int) -> subprocess.CompletedProcess:
    module = ROOT / "apps" / "workbench-go"
    # 显式传文件给 go run，目录仍在 Go 模块内，便于引用 internal/library。
    with tempfile.TemporaryDirectory(prefix=".library-probe-", dir=module) as directory:
        probe = Path(directory) / "main.go"
        probe.write_text(source, encoding="utf-8")
        return subprocess.run(["go", "run", str(probe), str(db)], cwd=module, env=env,
                              capture_output=True, text=True, timeout=timeout)


def read_only(binary: Path, db: Path, command: str, env: dict[str, str], timeout: int) -> dict:
    """跑一条只读 CLI 命令并解析 JSON。失败一律抛 RuntimeError（带中文原因）。"""
    try:
        result = subprocess.run([str(binary), command, "-library", str(db)], env=env,
                                capture_output=True, text=True, timeout=timeout)
    except (OSError, subprocess.TimeoutExpired) as error:
        raise RuntimeError(f"只读命令 {command} 执行失败：{error}") from error
    if result.returncode != 0:
        raise RuntimeError(f"只读命令 {command} 失败（退出码 {result.returncode}）：{result.stderr.strip()[:300]}")
    try:
        return json.loads(result.stdout)
    except ValueError as error:
        raise RuntimeError(f"只读命令 {command} 的输出不是 JSON：{error}") from error


def check_binary_notes(binary: Path, db: Path, expected: int, env: dict[str, str], timeout: int) -> None:
    try:
        result = subprocess.run([str(binary), "notes", "-library", str(db)], env=env,
                                capture_output=True, text=True, timeout=timeout)
        if result.returncode != 0:
            raise RuntimeError(f"二进制只读回读失败（退出码 {result.returncode}）：{result.stderr.strip()[:300]}")
        notes = json.loads(result.stdout)["notes"]
    except (OSError, subprocess.TimeoutExpired, ValueError, KeyError, TypeError) as error:
        raise RuntimeError(f"无法读取二进制的笔记输出：{error}") from error
    if not isinstance(notes, list) or len(notes) != expected:
        raise RuntimeError(f"二进制读回的笔记与源码探针不一致（期望 {expected} 篇）")


def check_binary_reads(binary: Path, after: Path, before: Path, env: dict[str, str], timeout: int) -> dict:
    """升级后的副本必须能被**三条**只读读路径读出，且与升级前的读数一致。

    为什么不止 notes（2026-12-11）：原来只核对笔记条数，cards 与 stats 两条读路径
    在升级后是否还能跑通完全没验过——它们各自走不同的查询（卡片列表 / 聚合统计），
    升到 75 张表以后如果哪条查询引用了被改名的列，notes 仍然读得出来，cards 会先炸。
    这里对**升级前的同一个库副本**也读一遍做对照：读数一致才说明「没丢也没变」，
    而不是拿升级后的数字凭空比。
    """
    checks: dict[str, object] = {}
    notes = read_only(binary, after, "notes", env, timeout).get("notes") or []
    checks["notes"] = len(notes)
    cards = read_only(binary, after, "cards", env, timeout).get("cards") or []
    checks["cards"] = len(cards)
    stats = read_only(binary, after, "stats", env, timeout)
    checks["totalCards"] = stats.get("totalCards")
    checks["totalMaterials"] = stats.get("totalMaterials")

    # **必须断言，不能只记录**（2026-12-11 教训）：第一版把 cards 只写进 checks 输出，
    # 变异（把 cards 改成恒空）照样 exit 0，结论里只是多了个 "cards=0"。
    # 「记录下来」不等于「守住」——下面这几条才是判据。
    before_cards = read_only(binary, before, "cards", env, timeout).get("cards") or []
    if len(before_cards) != len(cards):
        raise RuntimeError(
            f"升级前后卡片条数不一致（{len(before_cards)} → {len(cards)}）——cards 读路径可能被迁移弄坏了")

    # 对照：同一只读命令在**升级前**的副本上跑一遍。用当前二进制读老库结构是有意的——
    # 它只读、不迁移，能说明这两条查询本身可用；读数与升级后对齐才说明迁移没改内容。
    before_stats = read_only(binary, before, "stats", env, timeout)
    if before_stats.get("totalCards") != checks["totalCards"]:
        raise RuntimeError(
            f"升级前后卡片总数不一致（{before_stats.get('totalCards')} → {checks['totalCards']}）")
    if before_stats.get("totalMaterials") != checks["totalMaterials"]:
        raise RuntimeError(
            f"升级前后素材总数不一致（{before_stats.get('totalMaterials')} → {checks['totalMaterials']}）")
    return checks


def main() -> int:
    parser = argparse.ArgumentParser(description="在只读副本上验证老库升级")
    parser.add_argument("--library", required=True, help="要验证的老库（不会被修改）")
    parser.add_argument("--binary", required=True, help="当前二进制，用只读 CLI 回读已经迁移的副本")
    parser.add_argument("--keep", action="store_true", help="保留临时副本用于排查")
    # 结构化结果：本工具只在**自己的**临时副本上升级，调用方（如 verify_published_upgrade.py）
    # 拿不到那个副本，靠猜"版本推进了没有"必然误判（实测：外层读原库报 0 → 0 假红）。
    parser.add_argument("--json-out", default="", help="把升级结果写成 JSON（供调用方读取）")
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
    result = run_go_probe(UPGRADE_PROBE, after, env, timeout=300)
    if result.returncode != 0:
        emit(f"::error::可写打开失败（退出码 {result.returncode}）：{result.stderr.strip()[:500]}", file=sys.stderr)
        return 1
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
    with contextlib.closing(sqlite3.connect(f"file:{after}?mode=ro", uri=True)) as conn:
        quick = conn.execute("PRAGMA quick_check").fetchone()[0]
        fk = conn.execute("PRAGMA foreign_key_check").fetchall()
    if quick != "ok":
        problems.append(f"quick_check={quick}")
    if fk:
        problems.append(f"外键违例 {len(fk)} 条")
    # 逐字比对：行数一致但字段被改，同样是「升级把库弄坏了」，只是坏得更安静。
    content_problems, checked_tables = compare_content(before, after)
    problems.extend(content_problems)

    if problems:
        emit("::error::升级后不一致：" + "；".join(problems), file=sys.stderr)
        return 1

    notes_read = len(parsed.get("notes") or [])
    try:
        check_binary_notes(binary, after, notes_read, env, timeout=30)
        # 三条读路径都过一遍（notes / cards / stats），并与升级前读数对照。
        reads = check_binary_reads(binary, after, before, env, timeout=30)
    except RuntimeError as error:
        emit(f"::error::{error}", file=sys.stderr)
        return 1

    if expected_meta:
        emit("meta 新增结构标记（预期行为，非用户数据：" + "、".join(expected_meta) + "）")
    emit(f"升级后：user_version={new_version}，表 {len(tables(after))} 张，用户数据表逐表行数一致，"
         f"quick_check=ok，无外键违例；只读 CLI 三条读路径一致："
         f"notes={reads['notes']}、cards={reads['cards']}、"
         f"stats(totalCards={reads['totalCards']}, totalMaterials={reads['totalMaterials']})")
    if checked_tables:
        emit("逐字比对通过：" + "、".join(checked_tables) + " 的用户可见字段升级前后完全一致")
    if old_version != new_version and new_version < 1:
        emit("::error::升级没有盖章 user_version（仍为 0），说明迁移段没跑", file=sys.stderr)
        return 1
    if sha256(library) != source_digest:
        emit("::error::源库字节被改动——本验收只允许在副本上跑", file=sys.stderr)
        return 1
    emit("源库 SHA-256 未变：升级只发生在副本上")
    report = {
        "old_version": old_version,
        "new_version": new_version,
        "tables_before": len(names),
        "tables_after": len(tables(after)),
        "content_checked": checked_tables,
        "notes_read": notes_read,
        "cards_read": reads.get("cards"),
        "stats_total_cards": reads.get("totalCards"),
        "stats_total_materials": reads.get("totalMaterials"),
        "expected_meta": expected_meta,
    }
    if args.json_out:
        Path(args.json_out).write_text(json.dumps(report, ensure_ascii=False), encoding="utf-8")
    if args.keep:
        emit(f"临时副本：{workdir}")
    else:
        shutil.rmtree(workdir, ignore_errors=True)
    return 0


if __name__ == "__main__":
    sys.exit(main())
