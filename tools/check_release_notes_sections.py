#!/usr/bin/env python3
"""待发布的 Release 说明必须固定带三段：未签名说明、校验方法、回滚。

为什么：0.9 是**未签名**的公开测试版，用户拿到的第一屏必须同时看到「为什么会被拦」「怎么校验」
「出问题怎么退回去」。这三段此前只是发布计划里的承诺（WP11），没有东西守着——
换一版说明、或从别处拷来一份模板，很容易整段丢掉，而丢掉的后果是用户被 Gatekeeper 拦住后
既不知道原因，也不知道能不能退回旧版。

判据：
1. 只查**待发布**的说明（`Status: not released` 或文件名带 `-DRAFT`）；已发布说明是历史，不改写也不检查。
2. 三段各自认一组关键词，命中即算——不比对整句，避免措辞一变就误报。
3. 找不到待发布说明时如实报「没有待发布说明」，不当成通过。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 三段的关键词组：同一组内任一命中即算有。
REQUIRED = [
    ("未签名说明", ["未签名", "ad-hoc", "adhoc", "未经 Apple 公证"]),
    ("校验方法", ["SHA256SUMS", "shasum"]),
    ("回滚", ["回滚", "装回上一版"]),
]


def is_unreleased(path: Path, text: str) -> bool:
    if path.name.endswith("-DRAFT.md"):
        return True
    head = "\n".join(text.splitlines()[:12])
    return "Status: not released" in head


def unreleased_release_notes() -> list[Path]:
    notes = []
    for path in sorted((ROOT / "docs").glob("workbench_RELEASE_*.md")):
        text = path.read_text(encoding="utf-8")
        if is_unreleased(path, text):
            notes.append(path)
    return notes


def check_text_for_test(text: str) -> list[str]:
    """按与 check 相同的口径判定一段文本（供反向测试用，不改生产语义）。

    「顶部」的口径是**文件名之后、第一个二级标题之前**的导言区，而不是固定 30 行：
    说明开头的状态声明本来就可能占十几行，按行数截会把导言截断，也会让「挪到正文深处」漏判
    （反向测试实测过：把三段整体挪到第一个 `##` 之后，按 30 行截断仍然判为齐备）。
    """
    lines = text.splitlines()
    stop = len(lines)
    for index, line in enumerate(lines):
        if line.startswith("## "):
            stop = index
            break
    head = "\n".join(lines[:stop])
    missing = []
    for label, needles in REQUIRED:
        if not any(needle in head for needle in needles):
            missing.append(label)
    return missing


def check(path: Path) -> list[str]:
    return check_text_for_test(path.read_text(encoding="utf-8"))


def main() -> int:
    notes = unreleased_release_notes()
    if not notes:
        emit("没有待发布的说明（已发布说明是历史，不检查）")
        return 0
    problems = []
    for path in notes:
        missing = check(path)
        if missing:
            problems.append(f"{path.name} 顶部缺：{'、'.join(missing)}")
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    emit(f"待发布说明的三段齐全（未签名 / 校验 / 回滚）：{'、'.join(p.name for p in notes)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
