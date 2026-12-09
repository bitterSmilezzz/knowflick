#!/usr/bin/env python3
"""发布前不许拿「草稿」当正式文案。

为什么需要（2026-12-09 实测）：把版本号 bump 到 rc3、但**没把草稿转成正式文件**时，
两道守卫都放行：
  · check_release_notes_present.py  → 「可选中 workbench_RELEASE_0.9.0-rc3-DRAFT.md」EXIT=0
  · check_release_matrix.py         → 「已检查的待发布文案：…-DRAFT.md」EXIT=0
而组装脚本的 --print-notes 也真的返回那份草稿——也就是说这条链路能一路走到
「把一个顶部写着 Status: not released 的草稿发成正式 Release」。

这不是靠「记得改」能解决的：两个脚本都**有意**容许草稿（版本还没 bump 时它是唯一可选项）。
所以另加一条，只在**真要发版**时判：给定 tag 时，选中项必须是正式文件名，且正文不含
草稿标记（文件名不是 -DRAFT.md，且没有「Status: not released」）。

用法：
  python3 tools/check_release_note_is_final.py --tag workbench-v0.9.0-rc3   # 发版前检查
  python3 tools/check_release_note_is_final.py                             # 用 package.json 版本

**证明什么**：发版时会选中的那份说明不是草稿（文件名与正文都不带草稿标记）。
**不能证明什么**：不证明它的内容正确、也不证明三段齐全（那是 check_release_notes_sections）。
"""
import argparse
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

DRAFT_STATUS = "Status: not released"


def package_version() -> str:
    data = json.loads((ROOT / "apps/workbench/package.json").read_text(encoding="utf-8"))
    return data["version"]


def selected(version: str) -> Path:
    """与 assemble 脚本同一条选择顺序：正式名优先，缺失才用同版本草稿。"""
    exact = ROOT / f"docs/workbench_RELEASE_{version}.md"
    if exact.exists():
        return exact
    draft = ROOT / f"docs/workbench_RELEASE_{version}-DRAFT.md"
    if draft.exists():
        return draft
    raise FileNotFoundError(f"找不到 docs/workbench_RELEASE_{version}.md 或同名 -DRAFT.md")


def problems_for(path: Path) -> list[str]:
    issues = []
    text = path.read_text(encoding="utf-8")
    if path.name.endswith("-DRAFT.md"):
        issues.append(f"会被发布的说明是草稿文件名：{path.name}")
    head = "\n".join(text.splitlines()[:20])
    if DRAFT_STATUS in head or "草稿" in text[:600]:
        issues.append(f"说明开头仍带草稿标记（{DRAFT_STATUS} / 「草稿」字样）")
    # 三段检查的边界要想清：check_release_notes_sections 只查「待发布」（-DRAFT 或带 Status），
    # 正式化之后它把这份当历史跳过——于是「正式文案缺三段」谁都不管。
    # 但**已发布**的说明按仓库规则不许改写，对它报三段缺失是死锁（rc1/rc2 实测就缺回滚段）。
    # 所以只在「这份还没发布过」时补查：正文标 Status: released 的视为历史，跳过。
    if "Status: released" in text[:400]:
        return issues
    try:
        import check_release_notes_sections as sections
    except ImportError:  # pragma: no cover - 只在文件缺失时发生
        return issues
    missing = sections.check(path)
    if missing:
        issues.append(f"待发布文案顶部缺三段：{'、'.join(missing)}")
    return issues


def main() -> int:
    parser = argparse.ArgumentParser(description="发版前确认选中说明不是草稿")
    parser.add_argument("--tag", help="形如 workbench-v0.9.0-rc3；省略时用 package.json 版本")
    args = parser.parse_args()

    version = args.tag[len("workbench-v"):] if args.tag else package_version()
    if args.tag and not re.fullmatch(r"workbench-v[0-9.]+(?:-rc[0-9]+)?", args.tag):
        emit(f"::error::tag 形态不认识：{args.tag}", file=sys.stderr)
        return 2

    try:
        path = selected(version)
    except FileNotFoundError as error:
        emit(f"::error::{error}", file=sys.stderr)
        return 1

    issues = problems_for(path)
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        emit("发版前必须先把它转成正式文案（去掉顶部 Status 并改名去掉 -DRAFT）", file=sys.stderr)
        return 1
    emit(f"发布说明是正式文案：{path.name}（版本 {version}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
