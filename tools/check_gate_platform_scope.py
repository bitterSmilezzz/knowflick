#!/usr/bin/env python3
"""守住「门槛段落里提到暂缓平台时必须带暂缓标注」。

为什么需要：GA_PLAN 第 3 条原来写着「配一页无签名安装指南（macOS Gatekeeper、
Windows SmartScreen 的具体放行步骤）」，而 ADR-0044 早已把 Windows 暂缓——
两条门槛里第 4 条标了、第 3 条没标，**读起来像 Windows 仍在门槛内**。
这类不一致单看每份文档都没错，只有交叉对照才暴露，最容易误导新接手的人
照着清单去准备 Windows 验收。

判据：在 GA_PLAN 的「硬门槛」段里，任何提到 Windows / Linux 的行，
同段或本行必须出现「暂缓」字样（含删除线写法）。

**证明什么**：门槛段落里不再出现"无条件要求 Windows/Linux"的表述。
**不能证明什么**：不检查其它文档（那要靠 check_doc_consistency 与人工评审）；
不判断"暂缓"是否与 ADR-0044 的最新口径一致（那要看 ADR 本身）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

GA = ROOT / "docs" / "product" / "GA_PLAN.md"


def gate_section(text: str) -> str:
    """取「硬门槛」到「建议门槛」之间的段落。"""
    start = text.find("**硬门槛")
    end = text.find("**建议门槛")
    if start < 0 or end < 0 or end <= start:
        return ""
    return text[start:end]


def main() -> int:
    text = GA.read_text(encoding="utf-8")
    section = gate_section(text)
    if not section:
        emit("::error::在 GA_PLAN 里找不到「硬门槛」到「建议门槛」的段落", file=sys.stderr)
        return 1
    problems = []
    for line in section.splitlines():
        if not re.search(r"Windows|Linux", line):
            continue
        if "暂缓" in line:
            continue
        problems.append(line.strip()[:80])
    if problems:
        for line in problems:
            emit(f"::error::硬门槛里提到 Windows/Linux 却没有暂缓标注：{line}",
                 file=sys.stderr)
        return 1
    hits = [ln.strip()[:60] for ln in section.splitlines() if re.search(r"Windows|Linux", ln)]
    emit(f"暂缓标注完整：硬门槛段里 {len(hits)} 处提到 Windows/Linux，都注明了暂缓")
    return 0


if __name__ == "__main__":
    sys.exit(main())
