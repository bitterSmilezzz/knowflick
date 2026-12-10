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


def test_menu_parsing_is_not_empty() -> list[str]:
    """解析结果必须真的读到东西——空字典会让下面每条指路都成误报。"""
    issues = []
    items = checker.menu_items()
    if not items:
        issues.append("menu_items() 解析为空：菜单源读不到，守卫无法判定")
    total = sum(len(v) for v in items.values())
    if total < 8:
        issues.append(f"menu_items() 只解析到 {total} 项，明显偏少（源码结构可能变了）")
    for name in ("文件", "视图", "帮助"):
        if name not in items:
            issues.append(f"解析结果里缺「{name}」菜单")
    if "记录" not in items.get("文件", set()):
        issues.append("「文件」菜单里没解析到「记录」——解析规则可能失效")
    return issues


def test_menu_source_removal_is_reported() -> list[str]:
    """把菜单源临时移走：必须报红（解析不出菜单 != 菜单里什么都没有）。"""
    issues = []
    table = checker.GO_DIR / "shortcut_table.go"
    service = checker.GO_DIR / "menu_service.go"
    backups = []
    try:
        for path in (table, service):
            if path.exists():
                dst = path.with_suffix(".go.bak")
                path.rename(dst)
                backups.append((path, dst))
        found, _ = checker.problems()
        if not found:
            issues.append("菜单源被移走后仍报通过——解析失败被当成「菜单里没有这一项」放过了")
    finally:
        for path, dst in backups:
            if dst.exists():
                dst.rename(path)
    return issues


def main() -> int:
    failures = []
    if TARGET.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{TARGET}")
        report(failures)
        return 1
    try:
        if run_guard() != 0:
            failures.append("基线不干净：修好之前的写法应当无问题")
        failures.extend(test_menu_parsing_is_not_empty())
        failures.extend(test_menu_source_removal_is_reported())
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
