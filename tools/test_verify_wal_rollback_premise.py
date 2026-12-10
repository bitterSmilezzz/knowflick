#!/usr/bin/env python3
"""verify_wal_rollback_premise.py 的分辨力自检（真·对照组）。

主探针断言「只换主库、WAL 仍在 → 读回新值」。要证明这个断言依赖 WAL，必须找到
**同一操作在 WAL 缺席时读到旧值**的情形。2026-12-10 实测到的正确对照是：

  ① 建库(WAL) → 写 old → checkpoint(TRUNCATE) → 拷快照 → 写 new（仍在 WAL）
     只换主库、WAL 原位 → 读回 **new**（WAL 覆盖了快照）
  ② 同上，但在写 new 之前把连接关掉（关闭时自动 checkpoint 并删 WAL）
     再只换主库（此时没有 WAL） → 读回 **old**（快照生效）

两情形读到不同的值，才说明 ① 观察的确是 WAL 的效果。
"""
import shutil
import sqlite3
import sys
import tempfile
from pathlib import Path


def scenario(keep_wal: bool) -> str:
    d = Path(tempfile.mkdtemp(prefix="kf-wal-res-"))
    db = d / "knowflick.db"
    conn = sqlite3.connect(str(db))
    try:
        conn.execute("PRAGMA journal_mode=WAL")
        conn.execute("CREATE TABLE IF NOT EXISTS t (v TEXT)")
        conn.execute("INSERT INTO t VALUES ('old')")
        conn.commit()
        conn.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        snap = d / "snap.db"
        shutil.copy2(db, snap)          # 干净快照（old）
        conn.execute("UPDATE t SET v = 'new'")
        conn.commit()                    # new 此刻只在 WAL 里
        if not keep_wal:
            conn.close()                 # 关闭 → checkpoint 并删 WAL
        shutil.copy2(snap, db)          # 只换主库
        probe = sqlite3.connect(str(db))
        try:
            return probe.execute("SELECT v FROM t").fetchone()[0]
        finally:
            probe.close()
    finally:
        try:
            conn.close()
        except Exception:
            pass
        shutil.rmtree(d, ignore_errors=True)


def main() -> int:
    failures = []
    with_wal = scenario(keep_wal=True)
    without = scenario(keep_wal=False)
    if with_wal != "new":
        failures.append(f"WAL 在时读到 {with_wal!r}，期望 'new'（主探针前提不成立）")
    if without != "old":
        failures.append(f"WAL 缺席时读到 {without!r}，期望 'old'（对照组不成立）")
    if with_wal == without:
        failures.append(f"两种情形都读到 {with_wal!r}——主探针没有分辨力")
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
        return 1
    print(f"对照组成立：WAL 覆盖期 → {with_wal!r}；无 WAL → {without!r}（主探针确有分辨力）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
