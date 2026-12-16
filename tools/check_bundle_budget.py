#!/usr/bin/env python3
"""守前端包体预算：入口 JS gzip 与全部 JS gzip 不超过登记上限。

为什么需要（WP-05）：懒加载守的是「组件进了产物」，没人守「产物不再膨胀」；
本仓 Mermaid/ELK 等懒加载 chunk 较大，若主入口继续涨，会拖慢首屏。
口径：只算 .js（gzip 压缩后字节），不把图片/字体算进去；入口指 index-*.js。
这个守卫必须在 go 分片、`tools/build_workbench_go.sh` 之后运行（产物由它产出）。
"""
import gzip
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

DIST_ASSETS = ROOT / "apps" / "workbench-go" / "assets" / "dist" / "assets"
# 2026-12-16 实测：入口 ~330 KiB gzip，全部 JS ~1.92 MiB gzip；留 ~20-30% 余量。
ENTRY_BUDGET_GZIP = 400 * 1024
TOTAL_BUDGET_GZIP = int(2.5 * 1024 * 1024)


def measure(assets_dir: Path) -> tuple[dict, list[str]]:
    problems: list[str] = []
    if not assets_dir.is_dir():
        return {}, ["缺少前端构建产物：先运行 tools/build_workbench_go.sh（目录不存在）"]
    files = sorted(assets_dir.glob("*.js"))
    if not files:
        return {}, ["前端构建产物里没有任何 .js 文件——预算无法核对"]
    entry_name = ""
    entry_gzip = 0
    total_gzip = 0
    for path in files:
        data = path.read_bytes()
        size = len(gzip.compress(data, 6))
        total_gzip += size
        if path.name.startswith("index-"):
            entry_name = path.name
            entry_gzip = size
    if not entry_name:
        problems.append("找不到入口 bundle（index-*.js）——构建配置可能变了")
    stats = {
        "files": len(files),
        "entry": entry_name,
        "entryGzip": entry_gzip,
        "totalGzip": total_gzip,
    }
    if entry_gzip > ENTRY_BUDGET_GZIP:
        problems.append(
            f"入口 bundle {entry_name} gzip {entry_gzip / 1024:.1f} KiB 超过预算 {ENTRY_BUDGET_GZIP / 1024:.0f} KiB"
        )
    if total_gzip > TOTAL_BUDGET_GZIP:
        problems.append(
            f"全部 JS gzip {total_gzip / 1024 / 1024:.2f} MiB 超过预算 {TOTAL_BUDGET_GZIP / 1024 / 1024:.1f} MiB"
        )
    return stats, problems


def main() -> int:
    stats, issues = measure(DIST_ASSETS)
    if issues:
        for issue in issues:
            emit("::error::" + issue, file=sys.stderr)
        return 1
    emit(
        f"前端包体预算通过：{stats['files']} 个 JS，入口 {stats['entry']} gzip {stats['entryGzip'] / 1024:.1f} KiB"
        f"（预算 {ENTRY_BUDGET_GZIP / 1024:.0f} KiB）；全部 gzip {stats['totalGzip'] / 1024 / 1024:.2f} MiB"
        f"（预算 {TOTAL_BUDGET_GZIP / 1024 / 1024:.1f} MiB）"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
