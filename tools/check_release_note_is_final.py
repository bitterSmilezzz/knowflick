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

新建 Release 时用 `--require-sections` 强制检查导言区三段。已有 Release 的历史说明
可以按原文保留。三段检查复用 `check_release_notes_sections.py` 的规则。
"""
import argparse
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from check_release_notes_sections import check_text_for_test  # noqa: E402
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


def problems_for(path: Path, *, require_sections: bool = False) -> list[str]:
    issues = []
    text = path.read_text(encoding="utf-8")
    if path.name.endswith("-DRAFT.md"):
        issues.append(f"会被发布的说明是草稿文件名：{path.name}")
    head = "\n".join(text.splitlines()[:20])
    if DRAFT_STATUS in head or "草稿" in text[:600]:
        issues.append(f"说明开头仍带草稿标记（{DRAFT_STATUS} / 「草稿」字样）")
    if not require_sections and "Status: released" in text[:400]:
        return issues
    missing = check_text_for_test(text)
    if missing:
        issues.append(f"待发布文案顶部缺三段：{'、'.join(missing)}")
    return issues


def main() -> int:
    parser = argparse.ArgumentParser(description="发版前确认选中说明不是草稿")
    parser.add_argument("--tag", help="形如 workbench-v0.9.0-rc3；省略时用 package.json 版本")
    parser.add_argument("--require-sections", action="store_true",
                        help="新建 Release 时强制检查导言区，即使正文声称已发布")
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

    issues = problems_for(path, require_sections=args.require_sections)
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        emit("发布前请准备正式说明，并在导言区补齐未签名、校验与回滚提示。", file=sys.stderr)
        return 1
    emit(f"发布说明是正式文案：{path.name}（版本 {version}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
