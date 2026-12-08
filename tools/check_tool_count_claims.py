#!/usr/bin/env python3
"""守住「文档里写的工具数量必须与索引实际列出一致」。

为什么需要：差距表里写"18 个工具"，而索引实际已列到 20 个——因为我后来新增了两个守卫，
数字没跟着更新。这类**硬编码计数**最容易过期：没人会因为"数字不对"而报错，
读者却会拿它做判断（"只有 18 个，够用吗"）。

判据：扫描文档里形如「（N 个工具」或「N 个工具，索引」的表述，与
check_acceptance_index.py 实际解析出的工具数比对，不一致就报红。

**证明什么**：文档里声明的工具数与索引实际内容一致。
**不能证明什么**：不检查其它形式的计数（如"33 道守卫"这类，由 check_go_guard_coverage 自己报）；
不判断工具本身是否有效。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

INDEX = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"
CLAIM_FILES = (
    ROOT / "docs" / "MACOS_RELEASE_GAP_2026-12-09.md",
)
TOOL_REF = re.compile(r"tools/[A-Za-z0-9_./-]+")
CLAIM = re.compile(r"(\d+)\s*个工具")


def actual_count() -> int:
    refs = sorted(set(TOOL_REF.findall(INDEX.read_text(encoding="utf-8"))))
    return len(refs)


def main() -> int:
    actual = actual_count()
    problems = []
    for path in CLAIM_FILES:
        if not path.exists():
            continue
        text = path.read_text(encoding="utf-8")
        for match in CLAIM.finditer(text):
            claimed = int(match.group(1))
            if claimed != actual:
                line_no = text[:match.start()].count("\n") + 1
                problems.append(f"{path.name}:{line_no} 写 {claimed} 个工具，实际 {actual} 个")
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    emit(f"工具数量声明一致：索引实际 {actual} 个，文档里的计数都对得上")
    return 0


if __name__ == "__main__":
    sys.exit(main())
