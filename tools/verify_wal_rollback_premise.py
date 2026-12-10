#!/usr/bin/env python3
"""验证「只替换主库文件、残留 WAL 仍会读回新内容」这条回滚前提。

为什么需要（2026-12-10）：安装指南的回滚一节要求用户把 `-wal`/`-shm`/`-journal`
**整组**移走。这不是洁癖——实测：主库换成旧字节、WAL 仍在时，SQLite 查询返回的是
**新**内容，而且 `PRAGMA integrity_check` 依然返回 `ok`。
也就是说「只拷主库」不是「可能失败」，是**必然失败且完整性检查看不出来**。
这条结论本来只写在文档里，没有任何东西在它失效时报警——所以固化成工具。

判据：
  1. WAL 模式下写入旧值、再写入新值（不 checkpoint）；
  2. 只把主库文件换回旧字节，WAL 保持原位；
  3. 打开并查询：**必须读到新值**（若读到旧值，说明前提变了，这条工具要重写）；
  4. `integrity_check` 必须仍是 `ok`（若变成非 ok，那条「检查看不出来」的说法要改）。

**证明什么**：当前 SQLite 的 WAL 语义与文档写的一致。
**不能证明什么**：不覆盖断电、跨机器、-journal 模式（rollback journal）的行为。
"""
import shutil
import sqlite3
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402


def main() -> int:
    d = Path(tempfile.mkdtemp(prefix="kf-wal-rollback-"))
    db = d / "knowflick.db"
    problems = []
    try:
        conn = sqlite3.connect(str(db))
        conn.execute("PRAGMA journal_mode=WAL")
        conn.execute("CREATE TABLE IF NOT EXISTS t (v TEXT)")
        conn.execute("INSERT INTO t VALUES ('old')")
        conn.commit()
        old_bytes = d / "old-copy.db"
        shutil.copy2(db, old_bytes)

        # 模拟「升级后」写入新值：仍在 WAL 里，尚未 checkpoint。
        conn.execute("UPDATE t SET v = 'new'")
        conn.commit()
        wal = Path(str(db) + "-wal")
        if not wal.exists() or wal.stat().st_size == 0:
            problems.append("WAL 文件不存在或为空——这条前提在当前 SQLite 上不成立，工具需要重写")
            wal = None

        # 只替换主库文件，WAL 保持原位。
        shutil.copy2(old_bytes, db)
        probe = sqlite3.connect(str(db))
        try:
            value = probe.execute("SELECT v FROM t").fetchone()[0]
            check = probe.execute("PRAGMA integrity_check").fetchone()[0]
        finally:
            probe.close()
        conn.close()

        if value != "new":
            problems.append(
                f"只换主库后读到 {value!r}（期望 'new'）——文档里「必然读回新内容」的说法已失效，要改文档"
            )
        if check != "ok":
            problems.append(f"integrity_check 返回 {check!r}（期望 ok）——「检查看不出来」这条要改")
    finally:
        shutil.rmtree(d, ignore_errors=True)

    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    emit("回滚前提成立：只换主库 + 残留 WAL 会读回新内容，而 integrity_check 仍是 ok（必须整组移走）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
