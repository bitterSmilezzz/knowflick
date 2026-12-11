#!/usr/bin/env python3
"""验证「重装后从界面读回原库」（E3 第 7 项里原本记为由真人做的那一半）。

做法与 tools/verify_macos_acceptance.sh --reinstall-only 的区别：那边在隔离目录里
比对 JSON 与库哈希（证明**包能重装、库还在**），这里多走一步**界面**——重装后启动、
点导航、确认界面真的读到了那条记录。

**判据为什么不是笔记标题**：实测笔记编辑器里的正文与标题**不暴露给 AX**
（`AXGroup title=笔记编辑器` 之后没有可读文本节点）。拿标题当判据会得到假阴性，
所以用侧栏徽标 `全部笔记 N` —— 它来自 `readNotes(dir)`，是真从库里读出来的数
（Workspace.tsx 用 `notesState.notes.filter(...).length`）。

**这个缺口本身要如实记录**：笔记页在 AX 里只呈现 AXGroup 结构、没有 AXStaticText/AXTextField，
对 VoiceOver 意味着「读不出正文」。本轮只观测到这一点，是否影响朗读体验要真人确认。

用法：python3 tools/verify_reinstall_ui_macos.py --app <解出的 .app>
退出码：0 通过；1 失败；2 环境不满足（非 macOS / 缺探针 / 已有实例在跑）。
"""
import argparse
import contextlib
import hashlib
import os
from pathlib import Path
import re
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

NOTE_TITLE = "重装读回验证笔记"
WAIT_SECONDS = 24


def platform_supported() -> bool:
    """只在 macOS 有意义。抽成函数是为了自检能打桩（CI 跑在 Linux）。"""
    return sys.platform == "darwin"


def sha256(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def compile_probe(tmp: Path, source: str) -> Path | None:
    src = ROOT / "tools" / source
    if not src.is_file():
        return None
    out = tmp / source.replace("_macos.swift", "")
    env = dict(os.environ, TMPDIR=str(tmp))
    r = subprocess.run(["swiftc", "-O", str(src), "-o", str(out)], env=env,
                       capture_output=True, text=True)
    return out if r.returncode == 0 and out.is_file() else None


def wait_for(check, what: str):
    deadline = time.monotonic() + WAIT_SECONDS
    while time.monotonic() < deadline:
        value = check()
        if value:
            return value
        time.sleep(0.25)
    raise RuntimeError(what)


def notes_badge(snapshot: str) -> int | None:
    found = re.search(r"AXButton title=全部笔记 (\d+)", snapshot)
    return int(found.group(1)) if found else None


@contextlib.contextmanager
def launch(app: Path, data_root: Path, probe: Path, clicker: Path):
    """只看自己起的这个进程（按 PID），退出时确保它真的没了。"""
    exe = app / "Contents" / "MacOS" / "KnowFlick"
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(data_root))
    proc = subprocess.Popen([str(exe)], env=env,
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    # 探针的 labels 拒绝在非隔离环境运行，所以探针进程自己也要带隔离根。
    def ax(tool: Path, *args: str):
        if proc.poll() is not None:
            raise RuntimeError(f"被测应用已退出：{proc.returncode}")
        return subprocess.run([str(tool), f"pid:{proc.pid}", *args], env=env,
                              capture_output=True, text=True, timeout=10)

    def labels() -> str:
        r = ax(probe, "labels")
        if r.returncode not in (0, 3):
            raise RuntimeError(f"探针 labels 失败：{r.returncode}")
        if "readErrors=0" not in r.stdout.splitlines()[0]:
            return ""
        return r.stdout

    def click(text: str) -> None:
        r = ax(clicker, text, "--role", "AXButton")
        if r.returncode:
            raise RuntimeError(f"点击「{text}」失败：{r.returncode} {r.stderr}")

    try:
        yield labels, click
    finally:
        if proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=5)


def has_table(db: Path, table: str) -> bool:
    try:
        with contextlib.closing(sqlite3.connect(db)) as connection:
            rows = connection.execute("SELECT 1 FROM sqlite_schema WHERE name=?", (table,))
            return rows.fetchone() is not None
    except sqlite3.OperationalError:
        return False


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="重装后从界面读回原库")
    parser.add_argument("--app", required=False, help="被测 .app")
    args = parser.parse_args(argv)

    if not platform_supported():
        emit("跳过：这条判据只适用于 macOS")
        return 2
    if not args.app:
        emit("::error::必须给 --app", file=sys.stderr)
        return 2
    app = Path(args.app).resolve()
    if not (app / "Contents" / "MacOS" / "KnowFlick").is_file():
        emit(f"::error::{app} 里没有可执行文件", file=sys.stderr)
        return 2
    running = subprocess.run(["pgrep", "-x", "KnowFlick"], capture_output=True)
    if running.returncode == 0:
        emit("::error::已有 KnowFlick 在跑，先退出（会混入进程计数）", file=sys.stderr)
        return 2

    tmp = Path(tempfile.mkdtemp(prefix="kf-reinstall-ui-"))
    try:
        probe = compile_probe(tmp, "ax_probe_macos.swift")
        clicker = compile_probe(tmp, "ax_click_macos.swift")
        if probe is None or clicker is None:
            emit("跳过：探针编译失败（缺 swiftc 或源码缺失）")
            return 2

        work = Path(tempfile.mkdtemp(prefix="kf-reinstall-data-"))
        try:
            root = work / "data"
            installed = work / "Applications" / "KnowFlick.app"
            installed.parent.mkdir(parents=True)
            shutil.copytree(app, installed)
            db = root / "store" / "knowflick.db"

            with launch(installed, root, probe, clicker):
                wait_for(lambda: db.is_file() and has_table(db, "notes"), "首启没有建出 notes 表")
            with contextlib.closing(sqlite3.connect(db)) as connection, connection:
                now = time.time_ns() // 1_000_000
                connection.execute(
                    "INSERT INTO notes (id,title,body_md,created_at,updated_at) VALUES (?,?,?,?,?)",
                    ("reinstall-note", NOTE_TITLE, "隔离合成正文", now, now),
                )
            before = sha256(db)

            # 覆盖式重装：模拟「在 Finder 里换掉 .app」，用户库目录不动。
            shutil.rmtree(installed)
            shutil.copytree(app, installed)

            with launch(installed, root, probe, clicker) as (labels, click):
                wait_for(lambda: "AXGroup title=知识库导航" in labels(), "导航没出现")
                badge = wait_for(lambda: notes_badge(labels()), "读不到「全部笔记」徽标")
                if badge != 1:
                    emit(f"::error::重装后徽标显示 {badge} 条笔记，期望 1（原库没读回来）",
                         file=sys.stderr)
                    return 1
                click("全部笔记")
                wait_for(labels, "笔记页没打开")

            after = sha256(db)
            if after != before:
                emit(f"::error::重装前后库哈希变了：{before[:12]} -> {after[:12]}", file=sys.stderr)
                return 1
            with contextlib.closing(sqlite3.connect(db)) as connection:
                if connection.execute("PRAGMA quick_check").fetchone() != ("ok",):
                    emit("::error::quick_check 不是 ok", file=sys.stderr)
                    return 1
            emit(f"重装后界面读回原库：徽标显示 1 条笔记、笔记页可打开；"
                 f"库哈希一致（{before[:12]}…）、quick_check=ok")
            emit("  注意：笔记编辑器内容本身不暴露给 AX（只有 AXGroup 结构），"
                 "所以这里判的是「界面读到了库」，不是「界面读得出正文」。")
            return 0
        finally:
            shutil.rmtree(work, ignore_errors=True)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())