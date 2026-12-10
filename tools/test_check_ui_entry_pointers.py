#!/usr/bin/env python3
"""check_ui_entry_pointers.py 的分辨力自检。

为什么需要：本会话已经修过四个「空扫描仍报通过」的守卫。这个守卫的第一版就把
注释里的旧说法判成了红（误报），第二版又要确认它**真的抓得住**三种缺陷。
三个变异都必须报红，恢复原样必须变绿——否则它只是看起来在守。
"""
import shutil
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_ui_entry_pointers as checker  # noqa: E402

TARGET = ROOT / "apps" / "workbench-go" / "shortcut_server_helper_tmp.go"

MUTATIONS = {
    "指向不存在的菜单项": 'package main\n\nvar capsuleHint = "请从文件菜单打开胶囊。新行不注释。\n"\n',
    "指向未实现的系统托盘": 'package main\n\nvar trayHint = "关闭主窗口后可从系统托盘呼出胶囊。\n"\n',
    "指向不存在的应用菜单项": 'package main\n\nvar appMenuHint = "可从应用菜单打开闪念胶囊。\n"\n',
}


def run_guard() -> int:
    issues, _ = checker.problems()
    return 1 if issues else 0


def main() -> int:
    failures = []
    if TARGET.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{TARGET}")
        report(failures)
        return 1
    try:
        if run_guard() != 0:
            failures.append("基线不干净：修好之前的写法应当无问题")
        for name, body in MUTATIONS.items():
            TARGET.write_text(body, encoding="utf-8")
            if run_guard() == 0:
                failures.append(f"变异「{name}」没有被守卫抓到（守卫形同虚设）")
            TARGET.unlink()
    finally:
        if TARGET.exists():
            TARGET.unlink()
    report(failures)
    return 1 if failures else 0


def report(failures: list[str]) -> None:
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"三个变异全部被抓到（{len(MUTATIONS)} 项），基线干净")


if __name__ == "__main__":
    sys.exit(main())
