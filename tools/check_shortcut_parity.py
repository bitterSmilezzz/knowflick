#!/usr/bin/env python3
"""快捷键的单一来源检查：Go 菜单表与前端提示表必须逐条对齐。

背景（P1-3）：菜单的加速器（Go 侧）与界面上给用户看的提示（前端侧）原本是**两份东西**。
原先它们各写各的：界面工具栏写着「记录（⌘N）」，菜单里却没有 ⌘N 这一项，
用户按 ⌘N 找不到对应菜单项，只会以为快捷键没生效。

修法是两边都收敛到「同一个 ID 同一份写法」：
- Go：`apps/workbench-go/shortcut_table.go` 的 shortcutTable；
- 前端：`apps/workbench/src/domain/shortcuts.ts` 的 macShortcutHints。

本脚本核对三件事：

1. **菜单里不许出现加速器字面量**——menu_service.go 只能从表里取，
   否则表与菜单又会变成两份独立清单，迟早漂移；
2. Go 表自身自洽：ID 不重复、加速器不重复；
3. **Go 表与前端提示逐条对齐**：同一 ID 在两边的 mac 写法必须相同，
   且两边的 ID 集合完全一致（多一条少一条都要红——多出来的那条界面没提示，
   少掉的那条界面显示的快捷键菜单里没有）。

判定口径：宁可漏报也不误报——解析不出内容就报错退出，不当成「全部通过」。

用法：
    python3 tools/check_shortcut_parity.py
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

TABLE_FILE = ROOT / "apps/workbench-go/shortcut_table.go"
MENU_FILE = ROOT / "apps/workbench-go/menu_service.go"
HINTS_FILE = ROOT / "apps/workbench/src/domain/shortcuts.ts"

# Go 表里的一行：{ID: "x", ..., Accelerator: "a", ..., Display: "d"}
GO_ROW_RE = re.compile(
    r'\{[^{}]*?ID:\s*"(?P<id>[^"]*)"[^{}]*?Accelerator:\s*"(?P<accelerator>[^"]*)"[^{}]*?'
    r'Display:\s*"(?P<display>[^"]*)"[^{}]*?\}',
    re.DOTALL,
)
# 菜单里出现加速器字面量的形态：SetAccelerator("…")
MENU_ACCEL_LITERAL_RE = re.compile(r'SetAccelerator\(\s*"(?P<accelerator>[^"]*)"\s*\)')
# 前端提示表里的一行："id": "⌘X",
TS_ROW_RE = re.compile(r'"(?P<id>[^"]+)"\s*:\s*"(?P<display>[^"]+)"\s*,')


def read(path: Path) -> str:
    if not path.exists():
        emit(f"::error::找不到 {path.relative_to(ROOT)}", file=sys.stderr)
        sys.exit(1)
    return path.read_text(encoding="utf-8")


def parse_go_table(text: str) -> dict[str, tuple[str, str]]:
    table: dict[str, tuple[str, str]] = {}
    for row in GO_ROW_RE.finditer(text):
        table[row.group("id")] = (row.group("accelerator"), row.group("display"))
    return table


def parse_ts_hints(text: str) -> dict[str, str]:
    """只取 macShortcutHints 那一段：后面的 otherShortcutHints 是 Ctrl 写法，不参与比对。"""
    start = text.find("macShortcutHints")
    if start < 0:
        return {}
    end = text.find("otherShortcutHints", start)
    section = text[start:end] if end > start else text[start:]
    return {m.group("id"): m.group("display") for m in TS_ROW_RE.finditer(section)}


def main() -> int:
    go_table = parse_go_table(read(TABLE_FILE))
    if not go_table:
        emit("::error::shortcut_table.go 里一条表项都没解析出来——不能让解析失败看起来像通过", file=sys.stderr)
        return 1

    ts_hints = parse_ts_hints(read(HINTS_FILE))
    if not ts_hints:
        emit("::error::shortcuts.ts 里没解析出 macShortcutHints——不能让解析失败看起来像通过", file=sys.stderr)
        return 1

    problems: list[str] = []

    # 1. 菜单里自己写加速器 = 又多了一份清单。
    for match in MENU_ACCEL_LITERAL_RE.finditer(read(MENU_FILE)):
        problems.append(
            f"menu_service.go 里出现了加速器字面量 {match.group('accelerator')}："
            "加速器只能写在 shortcut_table.go 里"
        )

    # 2. Go 表自洽。
    seen_accels: dict[str, str] = {}
    for entry_id, (accel, _) in go_table.items():
        if accel in seen_accels:
            problems.append(f"Go 表里加速器重复：{accel}（{seen_accels[accel]} 与 {entry_id}）")
        seen_accels[accel] = entry_id

    # 3. Go 表与前端提示逐条对齐。
    for entry_id, (_, display) in go_table.items():
        if entry_id not in ts_hints:
            problems.append(f"Go 表里有 {entry_id}，前端提示表里没有——界面不会告诉用户这个快捷键")
        elif ts_hints[entry_id] != display:
            problems.append(
                f"{entry_id} 的写法两边不一致：Go 表是 {display}，前端是 {ts_hints[entry_id]}"
            )
    for entry_id in ts_hints:
        if entry_id not in go_table:
            problems.append(f"前端提示表里有 {entry_id}，Go 表里没有——菜单里没有对应项")

    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1

    emit(f"快捷键单一来源检查通过：{len(go_table)} 条在 Go 菜单表与前端提示表之间逐条一致")
    return 0


if __name__ == "__main__":
    sys.exit(main())
