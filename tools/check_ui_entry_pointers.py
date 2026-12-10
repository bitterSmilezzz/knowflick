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

# 「某菜单」→ 该菜单里真实存在的项：**从 Go 源码解析，不手写清单**。
#
# 2026-12-10 采纳复核意见改了这里。原先是一份手写字典，问题是它会在菜单改名/换措辞后
# 与源码脱节——而本守卫的语义正是「文案指的菜单项真的存在」，清单一旦过期它就静默误判
# （要么放过不存在的项，要么把存在的判成不存在）。
# 现在解析 shortcut_table.go 的 Label + Menu 分组，以及 menu_service.go 的
# AddSubmenu("…") / XxxMenu.Add("…")。
# 解析不出任何菜单时由调用方报红，不能当成「菜单里什么都没有」——
# 那会让各处指路全部变成误报，反而掩盖真正的问题。
MENU_GROUP_TO_NAME = {
    "menuApp": "KnowFlick",
    "menuFile": "文件",
    "menuEdit": "编辑",
    "menuView": "视图",
}


def menu_items() -> dict[str, set[str]]:
    """从 Go 源码解析每个子菜单下的真实项。"""
    items: dict[str, set[str]] = {}
    table = GO_DIR / "shortcut_table.go"
    if table.is_file():
        label_re = re.compile(r'Label:\s*"([^"]+)"')
        group_re = re.compile(r"Menu:\s*(menu[A-Za-z]+)")
        for line in table.read_text(encoding="utf-8").splitlines():
            label = label_re.search(line)
            group = group_re.search(line)
            if label and group:
                name = MENU_GROUP_TO_NAME.get(group.group(1))
                if name:
                    items.setdefault(name, set()).add(label.group(1))
    service = GO_DIR / "menu_service.go"
    if service.is_file():
        text = service.read_text(encoding="utf-8")
        declared: dict[str, str] = {}
        submenu_re = re.compile(r'([A-Za-z_][A-Za-z0-9_]*)\s*:?=\s*[A-Za-z_][A-Za-z0-9_]*\.AddSubmenu\("(.*?)"\)')
        for m in submenu_re.finditer(text):
            declared[m.group(1)] = m.group(2)
        add_re = re.compile(r'([A-Za-z_][A-Za-z0-9_]*)\s*\.\s*Add\("(.*?)"\)')
        for m in add_re.finditer(text):
            var = m.group(1)
            if var in declared:
                items.setdefault(declared[var], set()).add(m.group(2))

        # 系统角色项（AddRole）也要收：它们是菜单里真实存在、用户能点的东西。
        # 漏掉会让「从编辑菜单点 Undo」这类说法被判成不存在（误报），
        # 也会让 windowMenu 这类只用角色的子菜单在解析结果里整个消失（实测就是如此）。
        role_labels = {
            "About": "About",
            "ServicesMenu": "Services",
            "Hide": "Hide",
            "HideOthers": "Hide Others",
            "UnHide": "Show All",
            "Quit": "Quit",
            "Undo": "Undo",
            "Redo": "Redo",
            "Cut": "Cut",
            "Copy": "Copy",
            "Paste": "Paste",
            "Delete": "Delete",
            "SelectAll": "Select All",
            "Minimise": "Minimize",
            "Zoom": "Zoom",
            "Front": "Bring All to Front",
        }
        role_re = re.compile(r'([A-Za-z_][A-Za-z0-9_]*)\s*\.\s*AddRole\(application\.([A-Za-z]+)\)')
        for m in role_re.finditer(text):
            var, role = m.group(1), m.group(2)
            if var in declared and role in role_labels:
                items.setdefault(declared[var], set()).add(role_labels[role])

        # 链式写法 `windowMenu := menu.AddSubmenu("窗口")` 也要认（原先只认带空格的 `= `）。
        chained = re.compile(r'([A-Za-z_][A-Za-z0-9_]*)\s*:?=\s*[A-Za-z_][A-Za-z0-9_]*\.AddSubmenu\("(.*?)"\)')
        for m in chained.finditer(text):
            declared.setdefault(m.group(1), m.group(2))
    return items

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
    known_menus = menu_items()
    # 解析不出菜单时立刻报红：空清单会让下面每条「从 X 菜单…」都判成不存在，
    # 满屏误报比漏报更容易被无视——所以这里显式区分「解析失败」与「菜单里真没有」。
    if not known_menus:
        issues.append(
            "从 apps/workbench-go 解析不出任何菜单项（shortcut_table.go / menu_service.go 都被搬走或改名了？）"
            "——本守卫无法判定菜单指路，按失败处理"
        )
        return issues, skipped
    # 「应用菜单」这类说法指的就是 macOS 那个 KnowFlick 应用菜单：容器名不在解析结果里，
    # 但语义上是它。这里登记别名，否则「请从应用菜单打开胶囊」这种错话会被静默放过
    # （2026-12-10 反向自检实测：不做别名时，该变异没有被抓到）。
    aliases = {"应用": "KnowFlick", "App": "KnowFlick", "应用菜单": "KnowFlick"}
    for alias, real in aliases.items():
        if real in known_menus:
            known_menus.setdefault(alias, known_menus[real])
    for rel, line_no, desc in hits:
        where, what = desc.split(" → ", 1)
        # 1) 托盘：没实现就必须是「没有托盘」的否定句，不能是「从托盘打开」。
        if "托盘" in where and not has_tray:
            issues.append(f"{rel}:{line_no} 指向系统托盘（「{desc}」），但 Go 壳没有任何托盘实现")
            continue
        # 2) 菜单：容器名可辨识时，其后的动作必须在该菜单的真实项里。
        for menu_name, items in known_menus.items():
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
