#!/usr/bin/env python3
"""检查 Wails 入口在安装崩溃上报和挂载界面之前设置桌面标记。"""
import re
from pathlib import Path

from windows_console import emit

ROOT = Path(__file__).resolve().parent.parent
HOST = ROOT / "apps" / "workbench" / "go-preview" / "main.tsx"
MARKER = "__TAURI_INTERNALS__"

# 只检查当前入口约定，接受直接赋值和入口现用的 TypeScript 类型转换。
ASSIGNMENT = re.compile(
    r"^[ \t]*(?:window|\(window as [^\n]+?\))\." + MARKER + r"\s*=\s*\{\s*\}\s*;",
    re.MULTILINE,
)
STARTUP_CALLS = (
    ("installFrontendCrashReporter", re.compile(r"^[ \t]*installFrontendCrashReporter\s*\(", re.MULTILINE)),
    ("createRoot", re.compile(r"^[ \t]*(?:if\s*\([^\n]*\)\s*)?createRoot\s*\(", re.MULTILINE)),
)


def check(text: str) -> list[str]:
    source = re.sub(r"/\*.*?\*/|^[ \t]*//[^\n]*", "", text, flags=re.DOTALL | re.MULTILINE)
    marker = ASSIGNMENT.search(source)
    if marker is None:
        return [f"Wails 入口未找到 {MARKER} 的桌面标记赋值"]
    problems = []
    for name, pattern in STARTUP_CALLS:
        call = pattern.search(source)
        if call is None:
            problems.append(f"Wails 入口未找到 {name} 调用，无法核对初始化顺序")
        elif marker.start() > call.start():
            problems.append(f"桌面标记的赋值出现在 {name} 之后")
    return problems


def main() -> int:
    if not HOST.is_file():
        emit(f"::error::找不到 {HOST}")
        return 2
    problems = check(HOST.read_text(encoding="utf-8"))
    if problems:
        for problem in problems:
            emit(f"::error::{problem}")
        return 1
    emit("Wails 入口在安装崩溃上报和挂载界面前设置桌面标记。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
