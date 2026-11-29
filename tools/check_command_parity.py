#!/usr/bin/env python3
"""核对前端桥接命令表与 Go 侧服务方法是否一一对应。

背景：ADR-0042 删掉 Tauri 壳时，连带删掉了「命令 / build.rs / capability 三处
一致」的检查（tools/check_tauri_permissions.py）。Tauri 的 ACL 不存在了，那条检查
确实没有可守的对象——但**桥接命令表必须指向真实存在的后端方法**这件事本身没变：
前端 invoke 命令名后会按命令表转成 Call.ByName(service, method)，表里写错一个
方法名，运行时才炸，而且没有任何静态检查会发现。

所以这里补一条 Go 侧的等价检查：命令表里的每一条，都必须指向 Go 上真实存在的
服务方法。

判定口径（宁可漏报也不误报——误报的守卫会被直接关掉，比没有守卫更糟）：
- 只查命令表里**带 service 与 method 的条目**；null 条目（还没接后端）不查；
- 服务名必须在 Go 侧有对应类型，方法名必须是该类型的导出方法；
- 命令名不得重复；
- 命令表解析不出任何条目时报错——不能让「解析失败」看起来像「全部通过」。

反方向不查：Go 上有些导出方法是给宿主生命周期用的（ServiceShutdown 之类），
本来就不该暴露给前端；把它们算成缺失会制造永久误报。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

TS_TABLE = ROOT / "apps/workbench/src/shell/bridge/commandTable.ts"
GO_ROOT = ROOT / "apps/workbench-go"

# 命令表条目："命令名": {"service": "X","method": "Y", ...}
TS_ENTRY_RE = re.compile(
    r'"([A-Za-z0-9_]+)"\s*:\s*\{[^{}]*"service"\s*:\s*"([A-Za-z0-9_]+)"\s*,\s*"method"\s*:\s*"([A-Za-z0-9_]+)"'
)

# Go 方法定义：func (s *PreviewService) Method(...)
GO_METHOD_RE = re.compile(
    r"func\s*\(\s*\w+\s+\*?([A-Za-z0-9_]+)\s*\)\s*([A-Za-z0-9_]+)\s*\("
)


def parse_ts_entries(text: str) -> list[tuple[str, str, str]]:
    """取出命令表里的 (命令名, 服务名, 方法名)。null 条目自然被排除。"""
    return TS_ENTRY_RE.findall(text)


def parse_go_methods(root: Path) -> dict[str, set[str]]:
    """扫描 Go 源码，得出 {服务类型: {导出方法名}}。"""
    methods: dict[str, set[str]] = {}
    for path in sorted(root.rglob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        for service, method in GO_METHOD_RE.findall(text):
            methods.setdefault(service, set()).add(method)
    return methods


def collect_problems(
    entries: list[tuple[str, str, str]],
    go_methods: dict[str, set[str]],
) -> list[str]:
    problems: list[str] = []
    if not entries:
        problems.append("命令表里一条带 service/method 的条目都没解析出来——解析口径坏了，或命令表被清空")
    seen: dict[str, str] = {}
    for command, service, method in entries:
        if command in seen:
            problems.append(f"命令名重复：{command}（{seen[command]} 与 {service}.{method}）")
        seen[command] = f"{service}.{method}"
        if service not in go_methods:
            problems.append(f"{command}：Go 侧没有服务类型 {service}")
        elif method not in go_methods[service]:
            problems.append(f"{command}：{service} 上没有方法 {method}")
    return problems


def main() -> int:
    try:
        text = TS_TABLE.read_text(encoding="utf-8")
    except OSError as err:
        emit(f"读不到命令表：{err}")
        return 1
    entries = parse_ts_entries(text)
    go_methods = parse_go_methods(GO_ROOT)
    problems = collect_problems(entries, go_methods)
    if not problems:
        emit(f"命令表与 Go 服务方法一致：{len(entries)} 条命令全部指向真实存在的方法。")
        return 0
    emit(f"命令表有 {len(problems)} 处指向不存在的后端方法：")
    for problem in problems:
        emit(f"  {problem}")
    emit("修法：改命令表里的 service/method，或在 Go 侧补上对应方法。")
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
