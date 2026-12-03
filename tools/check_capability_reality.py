#!/usr/bin/env python3
"""核对「图谱说未开始，但仓库里已经有实现与用例」这类漂移。

为什么需要这条：2026-12-03 的现状复盘查出 13 项能力被图谱标成「未开始」，
而实现与用例早就在仓库里（note_views.go / mathrender / note_types.go / local_graph.go /
internal/cli 等）。读到「P2 尚未落地」的接手人会把这些重做一遍。

设计口径（宁可漏报也不误报，这是仓库硬要求）：
1. 证据判定取「实现文件 **与** 用例文件同时存在」——**缺一个就放行**。
   只认一个就报警的话，任何同名的测试辅助文件都会造成误报，误报的守卫会被直接关掉。
2. 映射表显式登记，不靠文件名猜。没登记的编号一律不判。
3. 白名单只放两类：① 只有子能力缺的（如 C18 已做类型、未做 supertag）；
   ② 依赖外部条件的（A09 需要真实账号）。每条都要写清依据。
4. 一行里状态是「未开始」才判；「有限可用 / 已验收 / 待验」不参与。

退出码 0 = 没有漂移；1 = 有标「未开始」却已实现的能力。
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

MAP = ROOT / "docs" / "product" / "UNIFIED_CAPABILITY_MAP.md"
MAP_ROW = re.compile(r"^\| ([A-N]\d{2}) ([^|]+)\| ([^|]+)\|")

# 编号 -> (实现文件, 用例文件)。两者都要存在才算「已经有实现」。
# 只登记本轮实际核对过的项，扩大范围时要先确认用例确实断言这条能力。
REALITY = {
    "B08": ("apps/workbench-go/internal/library/note_views.go", "apps/workbench-go/internal/library/note_views_test.go"),
    "B14": ("apps/workbench/src/domain/mathRender.ts", "apps/workbench/src/domain/mathRender.test.ts"),
    # B15 的用例在 MarkdownRenderer 的渲染测试里（Mermaid 渲染属该组件的一条路径）。
    "B15": ("apps/workbench/src/ui/workspace/MermaidBlock.tsx", "apps/workbench/src/ui/workspace/MarkdownRenderer.test.tsx"),
    "C15": ("apps/workbench-go/internal/library/local_graph.go", "apps/workbench-go/internal/library/local_graph_test.go"),
    "C18": ("apps/workbench-go/internal/library/note_types.go", "apps/workbench-go/internal/library/note_types_test.go"),
    "C20": ("apps/workbench-go/internal/library/note_aliases.go", "apps/workbench-go/internal/library/note_aliases_test.go"),
    "C13": ("apps/workbench-go/internal/library/note_views.go", "apps/workbench-go/internal/library/note_views_test.go"),
    # G06 的「保存检索」与 C13 是同一份实现；本表按能力分别登记，不合并（合并会让两边的缺口各自失守）。
    "G06": ("apps/workbench-go/internal/library/note_views.go", "apps/workbench-go/internal/library/note_views_test.go"),
    "E03": ("apps/workbench-go/internal/library/sync_engine.go", "apps/workbench-go/internal/library/sync_engine_test.go"),
    "K01": ("apps/workbench-go/internal/library/sync_engine.go", "apps/workbench-go/internal/library/sync_engine_test.go"),
    "K10": ("apps/workbench-go/internal/library/sync_state.go", "apps/workbench-go/internal/library/sync_state_test.go"),
    "M06": ("apps/workbench-go/internal/cli/cli.go", "apps/workbench-go/internal/cli/cli_test.go"),
    "F05": ("apps/workbench-go/internal/cli/cli.go", "apps/workbench-go/internal/cli/cli_test.go"),
}

# 标「未开始」但确实只缺子能力或依赖外部条件：不报警，但必须写明依据。
ALLOWED_NOT_STARTED = {}


def rows() -> list[tuple[str, str]]:
    """返回 (编号, 状态)。只认图谱的能力表格行，域总览的 DM 行不参与。"""
    if not MAP.exists():
        return []
    out = []
    for line in MAP.read_text(encoding="utf-8").splitlines():
        m = MAP_ROW.match(line)
        if m:
            out.append((m.group(1), m.group(3).strip()))
    return out


def main() -> int:
    items = rows()
    if not items:
        emit("统一功能图谱里没解析出任何能力行——文件缺失或表格格式变了")
        return 1
    status = dict(items)
    problems = []
    for cap, (impl, test) in sorted(REALITY.items()):
        state = status.get(cap)
        if state is None:
            problems.append(f"{cap} 在映射表里登记了，但图谱里找不到这一项")
            continue
        if "未开始" not in state:
            continue  # 已经是有限可用/已验收/待验，不判
        if cap in ALLOWED_NOT_STARTED:
            continue
        impl_path = ROOT / impl
        test_path = ROOT / test
        # 两个都在才判红：缺一个就放行（宁可漏报也不误报）。
        if impl_path.exists() and test_path.exists():
            problems.append(
                f"{cap} 图谱标「未开始」，但实现与用例都在：{impl} + {test}"
                "（若只是子能力缺，登记进 ALLOWED_NOT_STARTED 并写明依据）"
            )
    if problems:
        emit("图谱与实现不一致（标「未开始」却已经有实现与用例）：")
        for p in problems:
            emit(f"  {p}")
        return 1
    emit(f"能力图谱与实现一致：{len(REALITY)} 项已核对，没有「标未开始却已实现」的漂移")
    return 0


if __name__ == "__main__":
    sys.exit(main())
