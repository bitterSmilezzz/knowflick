#!/usr/bin/env python3
"""界面里「去某处点某个入口」的说法，必须指向真实存在的入口。

为什么需要（2026-12-10 实测三处）：
  · 设置页写「关闭主窗口后仍可从**系统托盘**呼出胶囊」——Go 壳根本没有任何托盘实现
    （`grep -in tray apps/workbench-go --include='*.go'` 零命中），
    而主窗口选项是 ApplicationShouldTerminateAfterLastWindowClosed: true，
    关闭主窗口就是退出应用；
  · 同一个提示又说「请从**文件菜单或系统托盘**打开胶囊」——菜单栏 dump 出来的真实菜单是
    Apple / KnowFlick / 文件 / 编辑 / 视图 / 窗口 / 帮助，文件菜单里只有
    记录 / 导入文件… / 导出备份…，没有胶囊项；
  · Go 端 GetShortcutStatus 的报错文案写「请从**应用菜单**打开胶囊」，同样不存在。

这三条都不是排版问题：用户照着做会找不到入口，只会认为应用坏了。
口头说法（「已登记」「记得」「通知」…）不在本守卫范围——它只查**明确让用户去点**的短语。

证明什么：界面/宿主里每一句「从菜单 X / 托盘」的指路，都有真实入口对应。
不能证明什么：不保证入口在安装版里真的可见可点（那是真人验收）；
不覆盖运行时才拼出的字符串（模板拼接的分支会被跳过并计数）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

GO_DIR = ROOT / "apps" / "workbench-go"
FRONT_DIR = ROOT / "apps" / "workbench" / "src"

# 「从 <某菜单> 打开/呼出 <某物>」这类指路短语。
# 只认「菜单」与「托盘」两种容器：它们是用户在系统层面去找的位置，
# 写错了就是找不到；界面内的按钮另有 check_doc_ui_phrases 管。
POINTER = re.compile(r"(?:从|在)(?P<where>[^，。；：、]{0,12}?(?:菜单|托盘))(?P<verb>[^，。；：、]{0,6}?(?:打开|呼出|点开|进入))(?P<what>[^，。；：、]{1,12})")

# 扫描范围：界面文案（.ts/.tsx）与宿主文案（.go）。
SCAN_GLOBS = ("apps/workbench/src/**/*.ts", "apps/workbench/src/**/*.tsx", "apps/workbench-go/**/*.go")

# 「某菜单」→ 该菜单里真实存在的项（由 menu_service.go + shortcut_table.go 决定）。
# 这里不自动解析 Go 结构：自动解析失败时会静默放过，而本守卫的意义正是别放过。
# 改动菜单时必须同时改这里——check_shortcut_parity.py 会盯着表与菜单一致，
# 本守卫盯着「文案指的菜单项在那张表里」。
MENU_ITEMS = {
    "文件": {"记录", "导入文件…", "导出备份…"},
    "编辑": {"Undo", "Redo", "Cut", "Copy", "Paste", "Delete", "Select All", "查找…"},
    "视图": {"搜索…", "收件箱", "全部知识", "知识测验", "显示/隐藏侧栏"},
    "窗口": {"Minimize", "Zoom", "Bring All to Front"},
    "帮助": {"隐私与数据说明", "第三方组件与许可", "关于 KnowFlick"},
    "KnowFlick": {"About KnowFlick", "设置…", "Hide KnowFlick", "Quit KnowFlick"},
    "应用": {"About KnowFlick", "设置…", "Hide KnowFlick", "Quit KnowFlick"},
}

# 「托盘」是否已实现：扫 Go 源码里 Wails 的托盘 API。
TRAY_API = re.compile(r"SystemTray|NewSystemTray|SetSystemTray|systray")


def tray_implemented() -> bool:
    for path in GO_DIR.rglob("*.go"):
        if TRAY_API.search(path.read_text(encoding="utf-8", errors="ignore")):
            return True
    return False


def scan_files() -> tuple[list[tuple[str, int, str]], int]:
    """返回 (命中列表, 因模板拼接而跳过的条数)。"""
    hits: list[tuple[str, int, str]] = []
    skipped = 0
    for pattern in SCAN_GLOBS:
        for path in ROOT.glob(pattern):
            text = path.read_text(encoding="utf-8", errors="ignore")
            if '"${' in text or "${" in text:
                # 含模板拼接的文件整体仍要扫——只是模板片段会被 POINTER 的边界切断，
                # 抓到的是能判定的那部分；这里只记数，不整文件跳过。
                pass
            in_block_comment = False
            for line_no, line in enumerate(text.splitlines(), 1):
                stripped = line.lstrip()
                # 注释里常把旧说法留作对照（本轮的更正就写在那里面），不算指路。
                # 块注释按开闭标记跟踪；单行注释与 Go/JS 的 // 一样跳过。
                if in_block_comment:
                    if "*/" in stripped or "-->" in stripped:
                        in_block_comment = False
                    continue
                if stripped.startswith("/*"):
                    if "*/" not in stripped:
                        in_block_comment = True
                    continue
                if stripped.startswith("//") or stripped.startswith("#") or stripped.startswith("{"):
                    continue
                for match in POINTER.finditer(line):
                    where = match.group("where")
                    what = match.group("what")
                    if "${" in what or "$" in what:
                        skipped += 1
                        continue
                    hits.append((str(path.relative_to(ROOT)), line_no, f"{where} → {what}"))
    return hits, skipped


def problems() -> tuple[list[str], int]:
    hits, skipped = scan_files()
    issues: list[str] = []
    has_tray = tray_implemented()
    for rel, line_no, desc in hits:
        where, what = desc.split(" → ", 1)
        # 1) 托盘：没实现就必须是「没有托盘」的否定句，不能是「从托盘打开」。
        if "托盘" in where and not has_tray:
            issues.append(f"{rel}:{line_no} 指向系统托盘（「{desc}」），但 Go 壳没有任何托盘实现")
            continue
        # 2) 菜单：容器名可辨识时，其后的动作必须在该菜单的真实项里。
        for menu_name, items in MENU_ITEMS.items():
            if menu_name in where:
                if not any(item in what or what in item for item in items):
                    issues.append(
                        f"{rel}:{line_no} 说「{desc}」，但「{menu_name}」菜单里没有这一项"
                        f"（真实项：{' / '.join(sorted(items))}）"
                    )
                break
    return issues, skipped


def main() -> int:
    issues, skipped = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    note = f"（模板拼接跳过 {skipped} 处）" if skipped else ""
    emit(f"界面/宿主的入口指路都指向真实存在的菜单项与托盘状态{note}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
