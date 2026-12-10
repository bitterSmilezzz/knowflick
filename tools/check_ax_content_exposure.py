#!/usr/bin/env python3
"""把「VoiceOver 读不到界面」这条已知限制钉成可复跑的判据。

为什么需要（2026-12-10）：GA_PLAN 的建议门槛要求这一项「修，或明确列为已知限制」。
此前只有一句结论、没有任何东西在它变化时报警——若哪天真修好了（比如换壳或升级 Wails），
文档却仍写着「已知限制」，那是另一种失真。

判据（先用对照证明探针有分辨力，再判被测对象）：
  1. 找一个**有窗口内容**的系统应用做对照（Finder）；它的 AX 树里必须出现
     `AXRadioButton`/`AXScrollArea`/`AXGroup` 之类内容节点——否则说明探针/权限失效，
     这时不能对被测对象下结论，记 SKIP 而不是通过；
  2. 读 KnowFlick：若它的内容节点数 > 0，说明已经暴露，**文档要改**（报红）；
     若仍为 0，与「已知限制」一致，通过。

需要 macOS + 已构建的 .app + 辅助功能权限；其它平台/缺件时 SKIP（exit 2），
不能记成通过。
"""
import os
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

PROBE_SRC = ROOT / "tools" / "ax_probe_macos.swift"
APP = ROOT / ".scratch" / "head-package-2" / "KnowFlick.app"
# 这些角色属于「界面内容」，菜单类（AXMenuItem/AXMenu/AXMenuBar/AXMenuBarItem）不算。
CONTENT_ROLES = ("AXRadioButton", "AXScrollArea", "AXGroup", "AXButton", "AXStaticText", "AXWebArea", "AXLink")


def compile_probe() -> Path | None:
    out = Path(tempfile.mkdtemp(prefix="kf-ax-")) / "ax_probe"
    env = dict(os.environ, TMPDIR="/tmp")
    proc = subprocess.run(["swiftc", "-O", str(PROBE_SRC), "-o", str(out)], capture_output=True, env=env)
    return out if proc.returncode == 0 and out.exists() else None


def axtree(probe: Path, bundle: str) -> dict[str, int] | None:
    proc = subprocess.run([str(probe), bundle, "axtree"], capture_output=True)
    text = (proc.stdout or b"").decode("utf-8", "ignore")
    if proc.returncode != 0 or "visited=" not in text:
        return None
    counts = {}
    for line in text.splitlines():
        if "=" in line and not line.startswith("visited="):
            role, _, value = line.strip().partition("=")
            try:
                counts[role.strip()] = int(value)
            except ValueError:
                continue
    return counts


def content_total(counts: dict[str, int]) -> int:
    return sum(v for r, v in counts.items() if r in CONTENT_ROLES)


def main() -> int:
    if sys.platform != "darwin":
        emit("跳过：这条判据只适用于 macOS（需要 AX 与已构建的 .app）")
        return 2
    if not PROBE_SRC.is_file():
        emit("::error::找不到 AX 探针 tools/ax_probe_macos.swift", file=sys.stderr)
        return 1
    probe = compile_probe()
    if probe is None:
        emit("跳过：AX 探针编译失败（缺 swiftc），无法判定")
        return 2

    # 对照：系统应用必须能读到内容节点，否则探针/权限不可信。
    control = axtree(probe, "com.apple.finder")
    if control is None or content_total(control) == 0:
        emit("跳过：对照应用 Finder 也读不到内容节点——探针或辅助功能权限失效，不能据此判定")
        return 2

    if not APP.exists():
        emit(f"跳过：没有已构建的 {APP}（先跑 tools/package_workbench_go.sh）")
        return 2

    # 启动隔离实例并读取。
    work = Path(tempfile.mkdtemp(prefix="kf-ax-data-"))
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(work))
    proc = subprocess.Popen([str(APP / "Contents" / "MacOS" / "KnowFlick")], env=env,
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        import time
        time.sleep(6)
        bundle = "app.knowflick.workbench"
        counts = axtree(probe, bundle)
        if counts is None:
            emit("::error::读不到 KnowFlick 的 AX 树（进程可能在启动中崩了）", file=sys.stderr)
            return 1
        exposed = content_total(counts)
        if exposed > 0:
            emit(f"::error::KnowFlick 的 AX 树里出现了 {exposed} 个内容节点（对照 {content_total(control)}）——"
                 "说明界面已对辅助功能暴露，文档里「VoiceOver 读不到界面」这条已知限制应立即删除或改写",
                 file=sys.stderr)
            return 1
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()

    emit(f"已知限制成立：KnowFlick 的内容节点为 0（对照 Finder 为 {content_total(control)}），与文档一致")
    return 0


if __name__ == "__main__":
    sys.exit(main())
