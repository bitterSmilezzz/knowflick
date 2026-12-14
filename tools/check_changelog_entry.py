#!/usr/bin/env python3
"""当前版本在 CHANGELOG 里必须有分节——否则从 Release 页看不到「这版改了什么」。

为什么需要它（2026-12-14 实测）：rc3 有正式发布说明、有 DMG、有 SHA256SUMS，
而 CHANGELOG.md 里一条 rc3 都没有（grep 零命中）。rc1/rc2 都有。
GA_PLAN §7「发布动作」第 3 条明确要求「CHANGELOG 分节」，却没有任何东西守着它——
因为「有没有写」只能靠人去比对两个文件。

判据（刻意窄，避免变成每次改版本号都误报的噪音守卫）：
1. 只对**已有正式发布说明**的版本要求（docs/workbench_RELEASE_<版本>.md，不含 -DRAFT）。
   版本刚 bump、说明还是草稿时，CHANGELOG 分节可以晚一步写——那时发布动作还没开始。
2. 分节标题必须是「## [Workbench <版本>]」，**带 Workbench 前缀**：
   CHANGELOG 里 mac 与 android 是两条独立版本序列，历史上出现过「## [android-v0.9.0]」这类标题，
   裸版本号匹配会把 android 的分节当成 mac 的（0.9.0 与 android-v0.9.0 会互相误中）。
3. 标题允许带日期后缀（现存的「## [Workbench 0.1.0] - 2026-11-24」就是这个形状），
   但**不允许**把版本写成别的号（0.9.0-rc30 不能冒充 0.9.0-rc3）。

退出码：0 = 有分节或无需要求；1 = 缺分节；2 = 读不到文件。
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

MANIFEST = ROOT / "apps" / "workbench" / "package.json"
CHANGELOG = ROOT / "CHANGELOG.md"
NOTES_DIR = ROOT / "docs"


def section_pattern(version: str) -> "re.Pattern[str]":
    """匹配「## [Workbench <版本>]」，可带「 - 日期」后缀。

    收尾要求是「行尾，或空格 + 任意后缀」，所以 0.9.0-rc3 不会匹配 0.9.0-rc30：
    rc30 在版本号之后还有字符，而它们不构成「空格 + 后缀」。
    """
    escaped = re.escape(version)
    return re.compile(r"^## \[Workbench " + escaped + r"\](?:\s+-\s+\S+)?\s*$", re.MULTILINE)


def has_section(text: str, version: str) -> bool:
    return section_pattern(version).search(text) is not None


def check(manifest: dict, changelog: str, notes_dir: Path = NOTES_DIR) -> list:
    """返回问题列表；空列表表示通过。抽成纯函数，反向测试直接喂合成输入。"""
    version = str(manifest.get("version", "")).strip()
    if not version:
        return ["package.json 里读不到 version"]
    formal = notes_dir / ("workbench_RELEASE_" + version + ".md")
    if not formal.is_file():
        # 发布说明还是草稿（或还没写）：此刻不要求 CHANGELOG 分节。
        # 这是刻意的——版本刚 bump 就要写 CHANGELOG，会让每次 bump 都误报。
        return []
    if has_section(changelog, version):
        return []
    return [
        "版本 " + version + " 已有正式发布说明 " + formal.name
        + "，但 CHANGELOG.md 里没有「## [Workbench " + version + "]」分节",
    ]


def main() -> int:
    for path in (MANIFEST, CHANGELOG):
        if not path.is_file():
            emit("::error::读不到 " + str(path), file=sys.stderr)
            return 2
    manifest = json.loads(MANIFEST.read_text(encoding="utf-8"))
    changelog = CHANGELOG.read_text(encoding="utf-8")
    problems = check(manifest, changelog)
    if problems:
        for problem in problems:
            emit("::error::" + problem, file=sys.stderr)
        emit("补一节「## [Workbench <版本>]」+ 几条用户能看懂的变更，照 rc2/rc1 的格式。",
             file=sys.stderr)
        return 1
    version = str(manifest.get("version", "")).strip()
    formal = NOTES_DIR / ("workbench_RELEASE_" + version + ".md")
    if formal.is_file():
        emit("版本 " + version + " 有正式发布说明，CHANGELOG 也有对应分节。")
    else:
        emit("版本 " + version + " 还没有正式发布说明（草稿或未写），不要求 CHANGELOG 分节。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
