#!/usr/bin/env python3
"""核对文档里引用的能力编号是否真实存在于能力目录。

背景：能力目录（docs/product/CAPABILITIES.md）是编号的唯一权威，其他文档会引用 `A15`、`B28`
这类编号。编号被改名、被删、或写错一个数字，读者按图索骥就找不到东西——这和「文档引用不存在的
文件」是同一类伪证据，只是对象从路径换成了编号。

判定口径（宁可漏报也不误报）：
- 只认**完整编号**（一位组字母 + 两位数字，如 A01 / M12），且必须落在 A–N 十四个组内；
- 编号后面紧跟数字或字母的不算（避免把 A150 误认成 A15）；
- 能力目录自身不查（它就是定义处）；本轮之前的进度/验收文档也跳过——它们是历史记录。
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

CATALOG = ROOT / "docs" / "product" / "CAPABILITIES.md"
GROUPS = "ABCDEFGHIJKLMN"
ID_RE = re.compile(r"(?<![A-Za-z0-9])([A-N])(\d{2})(?![0-9A-Za-z])")

# 历史文档：记录的是当时的事实，编号体系当时不同，不改写。
SKIP = (
    "docs/product/CAPABILITIES.md",
    "docs/product/ACCEPTANCE_RUN.md",
    "docs/product/R1_PROGRESS.md",
    "docs/product/R2_PROGRESS.md",
    "docs/product/R3_PROGRESS.md",
    "docs/product/R4_PROGRESS.md",
    "docs/product/UI_SPEC.md",
    "docs/adr/",
    "docs/audits/",
)


def declared_ids() -> set[str]:
    ids = set()
    for line in CATALOG.read_text(encoding="utf-8").splitlines():
        m = re.match(r"^- \*\*([A-N]\d{2})\b", line)
        if m:
            ids.add(m.group(1))
    return ids


def scanned_files() -> list[Path]:
    files = [ROOT / "README.md", ROOT / "CONTEXT.md"]
    files.extend(sorted((ROOT / "docs" / "product").rglob("*.md")))
    out = []
    for path in files:
        try:
            rel = path.relative_to(ROOT).as_posix()
        except ValueError:
            continue
        if any(rel.startswith(p) or p in rel for p in SKIP):
            continue
        out.append((path, rel))
    return out


def main() -> int:
    declared = declared_ids()
    if not declared:
        emit("能力目录里一条编号都没解析出来——解析口径坏了")
        return 1
    problems = []
    for path, rel in scanned_files():
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            for match in ID_RE.finditer(line):
                cap = match.group(1) + match.group(2)
                if match.group(1) not in GROUPS:
                    continue
                if cap not in declared:
                    problems.append((rel, lineno, cap))
    if not problems:
        emit(f"能力编号引用核对通过：{len(declared)} 项已定义，文档里的引用全部存在。")
        return 0
    emit(f"有 {len(problems)} 处引用了能力目录里不存在的编号：")
    for rel, lineno, cap in problems:
        emit(f"  {rel}:{lineno}  {cap}")
    emit("修法：改引用，或在能力目录里补上该编号（补编号要同时写阶段与边界）。")
    return 1


if __name__ == "__main__":
    raise SystemExit(main())