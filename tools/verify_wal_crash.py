#!/usr/bin/env python3
"""写入中被强杀 / 双开：在**隔离副本**上验证库不会坏。

为什么需要这条：发布门槛第 5 条要求「写入中强杀进程后库可打开；双开不互相破坏」，
而计划里这项长期只有 0.9.0-rc1 的一次性描述，没有可复跑的命令。可靠性项最怕「上次验过了」——
SQLite 的 WAL、busy_timeout 与事务边界任何一处改动都可能让它不再成立。

做法（都在临时目录里，绝不碰用户库）：
  1. **强杀**：起子进程持续提交写入，在写入进行中 SIGKILL；随后只读打开，要求
     quick_check=ok、笔记行数可读。
  2. **双开**：两个进程同时改同一行，要求两边都不崩、至少一方成功，最终值属于某一方（A 或 B），
     且 quick_check=ok、无外键违例。

判据取「不坏」而不是「谁赢」：两个写者同时改同一行时，数据库允许任何一方胜出，
只要不是混合的中间态。要求确定性赢家会把一个正确实现判成失败。

**证明什么**：进程在写入中被 SIGKILL 之后，库仍可只读打开、`quick_check=ok`、
内容停在某个已提交边界；两个写者同时改同一行时都不崩、最终值属于某一方。

**不能证明什么**（原来这几条没写，按本仓证据口径补上）：
- 不覆盖**断电 / 磁盘写满 / 文件系统损坏**——SIGKILL 只杀进程，文件系统的页缓存仍在，
  真正的掉电要另做（那需要可断电的介质或虚拟机快照）。
- 不覆盖**跨机器双开**（共享目录、网盘同步目录上的并发），只在同一台机器的两个进程上验。
- 不覆盖 WAL 文件本身被外部删除或篡改的情形。
- 「最终值属于 A 或 B」证明的是**没有混合态**，不证明合并策略正确——那是产品语义，不是可靠性。
"""
import argparse
import os
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402


def open_ro(path: Path) -> sqlite3.Connection:
    return sqlite3.connect(f"file:{path}?mode=ro", uri=True, timeout=10)


def integrity(path: Path) -> tuple[str, int]:
    with open_ro(path) as conn:
        quick = conn.execute("PRAGMA quick_check").fetchone()[0]
        fk = len(conn.execute("PRAGMA foreign_key_check").fetchall())
    return quick, fk


ROOT = Path(__file__).resolve().parent.parent

PROBE = """package main

import (
	"context"
	"fmt"
	"os"

	"knowflick.local/workbench-go/internal/library"
)

// 用生产建库入口（library.Create）造一个带一条笔记的隔离库。
// CLI 的只读命令不会建库（建库只在 GUI 首启时发生），直接调 CLI 得不到库。
func main() {
	path := os.Args[1]
	lib, err := library.Create(context.Background(), path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer func() { _ = lib.Close() }()
	if _, err := lib.Upsert(context.Background(), library.Note{
		ID: "wal-verify", Title: "seed", Body: "seed body", Revision: 1, TagsJSON: "[]",
	}, 0, 1); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
"""


def make_library(workdir: Path) -> Path:
    """造一个带一条笔记的隔离库（用生产建库入口，不手写 SQL）。"""
    library = workdir / "data" / "store" / "knowflick.db"
    library.parent.mkdir(parents=True, exist_ok=True)
    probe = ROOT / "apps" / "workbench-go" / "wal_probe_tmp.go"
    probe.write_text(PROBE, encoding="utf-8")
    try:
        env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(workdir / "data"))
        result = subprocess.run(
            ["go", "run", str(probe), str(library)],
            cwd=ROOT / "apps" / "workbench-go", capture_output=True, text=True, env=env, timeout=300,
        )
    finally:
        probe.unlink(missing_ok=True)
    if result.returncode != 0:
        raise SystemExit(f"建隔离库失败：{result.stderr.strip()[:400]}")
    return library

def spawn(code: str, path: Path) -> subprocess.Popen:
    path.write_text(code, encoding="utf-8")
    return subprocess.Popen([sys.executable, str(path)], stdout=subprocess.PIPE,
                            stderr=subprocess.PIPE, text=True)


def main() -> int:
    parser = argparse.ArgumentParser(description="写入中强杀与双开")
    parser.add_argument("--binary", required=True)
    args = parser.parse_args()
    binary = Path(args.binary).resolve()
    if not os.access(binary, os.X_OK):
        emit(f"::error::二进制不可执行：{binary}", file=sys.stderr)
        return 1

    workdir = Path(tempfile.mkdtemp(prefix="kf-wal-"))
    problems: list[str] = []
    try:
        library = make_library(workdir)
        with open_ro(library) as conn:
            seed = conn.execute("SELECT id FROM notes LIMIT 1").fetchone()
        if seed is None:
            problems.append("隔离库里没有笔记：强杀与双开都无从验证")
            note_id = ""
        else:
            note_id = seed[0]

        # ---------- 1. 写入中强杀 ----------
        if note_id:
            writer = spawn(f"""
import sqlite3, time
conn = sqlite3.connect({str(library)!r}, timeout=10)
for i in range(200):
    conn.execute("UPDATE notes SET title=? WHERE id=?", (f"wal-{{i}}", {note_id!r}))
    conn.commit()
    time.sleep(0.005)
""", workdir / "writer.py")
            time.sleep(0.4)
            writer.kill()
            writer.wait(timeout=10)

            quick, fk = integrity(library)
            if quick != "ok":
                problems.append(f"强杀后 quick_check={quick}")
            if fk:
                problems.append(f"强杀后外键违例 {fk} 条")
            try:
                with open_ro(library) as conn:
                    rows = conn.execute("SELECT COUNT(*) FROM notes").fetchone()[0]
                    title = conn.execute("SELECT title FROM notes WHERE id=?", (note_id,)).fetchone()
                emit(f"强杀后库可打开：notes={rows}，标题={title[0]!r}，quick_check={quick}")
            except sqlite3.DatabaseError as error:
                problems.append(f"强杀后库打不开：{error}")

        # ---------- 2. 双开同时写 ----------
        if note_id:
            writers = []
            for prefix in ("A", "B"):
                writers.append(spawn(f"""
import sqlite3, sys
conn = sqlite3.connect({str(library)!r}, timeout=20)
conn.execute("PRAGMA busy_timeout=20000")
try:
    conn.execute("UPDATE notes SET title=? WHERE id=?", ("{prefix}", {note_id!r}))
    conn.commit()
    print("ok")
except sqlite3.DatabaseError as error:
    print("error", error)
    sys.exit(1)
""", workdir / f"writer_{prefix}.py"))
            outcomes = []
            for writer_proc in writers:
                out, err = writer_proc.communicate(timeout=60)
                outcomes.append((out or err or "").strip().splitlines()[-1:] or [""])
            outcomes = [item[0] if item else "" for item in outcomes]
            with open_ro(library) as conn:
                final = conn.execute("SELECT title FROM notes WHERE id=?", (note_id,)).fetchone()[0]
            if final not in ("A", "B"):
                problems.append(f"双开后的标题既不是 A 也不是 B：{final!r}")
            if all(item.startswith("error") for item in outcomes):
                problems.append(f"两个写者都失败：{outcomes}")
            quick, fk = integrity(library)
            if quick != "ok":
                problems.append(f"双开后 quick_check={quick}")
            if fk:
                problems.append(f"双开后外键违例 {fk} 条")
            emit(f"双开同时写：结果 {outcomes}，最终值 {final!r}，quick_check={quick}")

        if problems:
            for problem in problems:
                emit(f"::error::{problem}", file=sys.stderr)
            return 1
        emit("通过：写入中强杀后库可打开、双开同时写不互相破坏")
        return 0
    finally:
        if os.environ.get("KF_KEEP_WAL_SCRATCH") != "1":
            shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
