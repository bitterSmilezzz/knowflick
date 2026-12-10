#!/usr/bin/env python3
"""在隔离的 SQLite 夹具中验证 macOS 安装指南的回滚与撤回步骤。"""
import shutil
import sqlite3
import sys
import tempfile
from contextlib import closing
from pathlib import Path

from windows_console import emit

ROOT = Path(__file__).resolve().parent.parent
DB_NAME = "knowflick.db"
DB_FILES = (DB_NAME, DB_NAME + "-wal", DB_NAME + "-shm", DB_NAME + "-journal")


def make_library(work: Path, store: Path) -> Path:
    """从同一个库取得干净的升级前快照和含已提交 WAL 的升级后文件组。"""
    source = work / "source.db"
    backups = store / "backups"
    backups.mkdir(parents=True)
    snapshot = backups / "pre-upgrade-1700000000.db"
    with closing(sqlite3.connect(source)) as writer:
        if writer.execute("PRAGMA journal_mode=WAL").fetchone()[0] != "wal":
            raise ValueError("夹具无法启用 WAL")
        writer.execute("PRAGMA wal_autocheckpoint=0")
        writer.execute("CREATE TABLE notes (body TEXT NOT NULL)")
        writer.execute("INSERT INTO notes VALUES ('before')")
        writer.commit()
        if writer.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone() != (0, 0, 0):
            raise ValueError("夹具的升级前检查点未完成")
        shutil.copy2(source, snapshot)
        writer.execute("UPDATE notes SET body = 'before+upgraded'")
        writer.commit()

        # 写入已提交，此后仅复制源文件。后续操作只在无活动连接的副本上进行。
        source_wal = source.with_name(source.name + "-wal")
        if not source_wal.is_file() or source_wal.stat().st_size <= 32:
            raise ValueError("夹具缺少已提交的 WAL 帧")
        shutil.copy2(source, store / DB_NAME)
        shutil.copy2(source_wal, store / (DB_NAME + "-wal"))
        # SHM 为 SQLite 维护的索引；复制 SQLite 实际创建的文件，不造占位文件。
        source_shm = source.with_name(source.name + "-shm")
        if source_shm.is_file():
            shutil.copy2(source_shm, store / (DB_NAME + "-shm"))
    return snapshot


def move_database(store: Path, keep: Path) -> tuple[str, ...]:
    keep.mkdir()
    names = tuple(name for name in DB_FILES if (store / name).exists())
    for name in names:
        (store / name).rename(keep / name)
    return names


def check_database(db: Path, expected: str) -> None:
    with closing(sqlite3.connect(db.as_uri() + "?mode=ro", uri=True)) as reader:
        body = reader.execute("SELECT body FROM notes").fetchone()
        integrity = reader.execute("PRAGMA integrity_check").fetchall()
    if body != (expected,) or integrity != [("ok",)]:
        raise ValueError(f"期望正文 {expected!r} 且完整性为 ok，实得 {body!r} / {integrity!r}")


def verify(work: Path) -> None:
    store = work / "store"
    db = store / DB_NAME
    snapshot = make_library(work, store)
    snapshot_bytes = snapshot.read_bytes()

    keep_upgraded = store / "keep-upgraded"
    saved = move_database(store, keep_upgraded)
    if DB_NAME not in saved or DB_NAME + "-wal" not in saved:
        raise ValueError("整组留底缺少升级后的主库或 WAL")

    try:
        shutil.copy2(snapshot, db)
        check_database(db, "before")
    except (OSError, sqlite3.Error, ValueError) as error:
        raise ValueError(f"复制升级前快照后未能读回原数据：{error}") from error

    move_database(store, store / "keep-restored")
    try:
        for name in saved:
            shutil.copy2(keep_upgraded / name, store / name)
        check_database(db, "before+upgraded")
    except (OSError, sqlite3.Error, ValueError) as error:
        raise ValueError(f"复制留底文件后未能读回升级后的数据：{error}") from error

    if snapshot.read_bytes() != snapshot_bytes:
        raise ValueError("升级前快照原件被修改")


def main() -> int:
    try:
        scratch = ROOT / ".scratch"
        scratch.mkdir(exist_ok=True)
        with tempfile.TemporaryDirectory(prefix="rollback-steps-", dir=scratch) as directory:
            verify(Path(directory))
    except (OSError, sqlite3.Error, ValueError) as error:
        emit(f"::error::{error}", file=sys.stderr)
        return 1
    emit("隔离库回滚通过：整组移走主库和 WAL 后读回旧正文，复制留底文件后读回升级正文，两次完整性检查均为 ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
