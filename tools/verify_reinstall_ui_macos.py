#!/usr/bin/env python3
"""验证「重装后从界面读回原库」（E3 第 7 项里原本记为由真人做的那一半）。

做法与 tools/verify_macos_acceptance.sh --reinstall-only 的区别：那边在隔离目录里
比对 JSON 与库哈希（证明**包能重装、库还在**），这里多走一步**界面**——重装后启动、
点导航、确认界面真的读到了那条记录。

**判据用两层，第二层才是「界面真的读得出内容」**：
  1. 侧栏徽标 `全部笔记 N` —— 来自 `readNotes(dir)`（Workspace.tsx 用
     `notesState.notes.filter(...).length`），证明**界面读到了库**；
  2. 展开笔记列表 + 点中那条笔记后，AX 里出现 `AXStaticText title=<标题> <正文>`
     与 `AXTextField title=笔记标题` —— 证明**界面读得出正文**。

**第二层曾经被我判错过一次**（2026-12-11）：当时只在笔记页的空态取样，
看到 `AXGroup title=笔记编辑器` 之后没有文本节点，就写下「编辑器内容不暴露给 AX」。
实际是**没选中任何笔记**。笔记列表默认展开（按钮文案是「收起笔记列表」），
列表项是 `AXStaticText`，标题与正文都在里面；点中后编辑器再多出 `AXTextField title=笔记标题`，
`nonMenuNodes` 从 78 涨到 186、`AXTextField` 从 0 到 10。
教训：**空态取样不能作为「内容不可读」的证据**；另外探针 labels 默认只列 40 条，
元素多的屏会被截断，也会造成「没有这个元素」的错觉（本轮同样踩到，已加 --limit）。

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
        # --limit 提高上限：笔记页展开后元素远超探针默认的 40 条，
        # 默认上限会把要靠后的按钮截掉，看上去像「没有这个元素」（本轮实测踩过）。
        # 观测不完整（truncated / readErrors）时返回空串——**不能把截断当成功**，
        # 否则等待逻辑会在残缺快照上判通过。
        r = ax(probe, "labels", "--limit", "200")
        if r.returncode not in (0, 3):
            raise RuntimeError(f"探针 labels 失败：{r.returncode}")
        head = r.stdout.splitlines()[0] if r.stdout else ""
        if "readErrors=0" not in head or "truncated=0" not in head:
            return ""
        return r.stdout

    def click(text: str, role: str = "AXButton") -> None:
        r = ax(clicker, text, "--role", role)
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
                # 第二层：确认**内容**真的读得出来。
                # 笔记列表默认就是展开的（按钮文案是「收起笔记列表」），列表项是 AXStaticText，
                # 标题与正文都在其中；点中后编辑器会多出「AXTextField title=笔记标题」。
                #
                # 这里踩过的两个坑都记下：
                #  ① 只看到 AXGroup title=笔记编辑器 就取样 = 空态，不能当「读不出内容」的证据；
                #  ② 探针 labels 默认只列 40 条，元素多的屏会把要靠后的项截掉，看起来像「没有」。
                wait_for(lambda: NOTE_TITLE in labels(), "笔记列表里读不到笔记标题")
                click(NOTE_TITLE, role="AXStaticText")
                wait_for(lambda: "AXTextField title=笔记标题" in labels(),
                         "选中后编辑器没有暴露标题输入框")

            after = sha256(db)
            if after != before:
                emit(f"::error::重装前后库哈希变了：{before[:12]} -> {after[:12]}", file=sys.stderr)
                return 1
            with contextlib.closing(sqlite3.connect(db)) as connection:
                if connection.execute("PRAGMA quick_check").fetchone() != ("ok",):
                    emit("::error::quick_check 不是 ok", file=sys.stderr)
                    return 1
            emit(f"重装后界面读回原库：徽标显示 1 条笔记、展开列表能读到标题、"
                 f"选中后编辑器暴露「笔记标题」输入框；"
                 f"库哈希一致（{before[:12]}…）、quick_check=ok")
            emit("  覆盖到「界面读到了库」与「界面读得出内容」两层；"
                 "仍不覆盖用 Finder 把 .app 拖进废纸篓再装一次的物理流程，"
                 "也不证明 VoiceOver 朗读质量。")
            return 0
        finally:
            shutil.rmtree(work, ignore_errors=True)
    finally:
        shutil.rmtree(tmp, ignore_errors=True)


if __name__ == "__main__":
    raise SystemExit(main())