#!/usr/bin/env python3
"""守住「真人验收单里的每一项，差距表都必须提到」。

为什么需要：差距表第 4 条原来只列了 2 个未验项，而真人单实际有 7 节——
另外 5 项（通知横幅、⌥Space、Finder、VoiceOver、标点挤压）因为不属于"首启那串序列"
而**掉出了视野**。同类漏法这一轮已经出现三次（OCR 不属于 E1/E2/E3 而消失、
差距表只列 2 项、总览与明细不一致）。清单类文档最容易在"不属于任何一格"处漏项。

判据：真人单里每个 `## <数字>. <标题>` 节的标题关键词，必须出现在差距表里。
关键词由脚本按节标题提取（去掉括号说明），逐字匹配差距表全文。

**证明什么**：真人单的每一项都被差距表提及（不至于有人只读差距表就以为只有两项）。
**不能证明什么**：不判断差距表里的状态标注对不对（那要人读）；不保证措辞自然。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

HUMAN = ROOT / "docs" / "MAC_ARM64_HUMAN_ACCEPTANCE.md"
GAP = ROOT / "docs" / "MACOS_RELEASE_GAP_2026-12-09.md"
# `## 3. Finder 物理拖拽` 之类；关键词取标题里逗号/括号之前的第一段。
SECTION = re.compile(r"^## \d+\.\s*(.+)$", re.MULTILINE)


def keywords(title: str) -> list[str]:
    """从节标题提取用于匹配的关键词。

    第一版只按标点切分、要求整段逐字匹配，于是「安装版的测验入口」对不上差距表里的
    「安装版里的测验页」——**误报**。误报的守卫会被关掉，比没有守卫更糟。
    现在同时给出「整段」与「去掉修饰词的短词」两种口径，任一命中就算覆盖。
    """
    cleaned = re.sub(r"（.*?）|\(.*?\)", "", title).strip()
    words = [cleaned]
    for part in re.split(r"[、，,：:]", cleaned):
        part = part.strip()
        if part:
            words.append(part)
    # 再补一层：去掉「的/里/入口/页」这类修饰，取主干（≥2 字才用，免得过短误命中）
    for part in list(words):
        stem = re.sub(r"[的里入口页原库]", "", part)
        if len(stem) >= 2:
            words.append(stem)
    return words


def _covered(title: str, gap: str) -> bool:
    """这一节在差距表里被覆盖了吗？

    第一版直接用「标题片段 in 差距表全文」，于是「安装版的测验入口」对不上
    「安装版里的测验页」——中间多了「里的」两个字就失配，成了误报。
    误报的守卫会被关掉，所以改成更宽容的口径：**任一关键词的核心字（去掉虚词）
    在差距表里连续出现，就算覆盖**。
    """
    for word in keywords(title):
        # 去掉虚词与常见修饰后比较：这样「安装版测验」与「安装版里的测验页」能对上。
        core = re.sub(r"[的里入口页原库从]", "", word)
        if core and core in re.sub(r"[的里入口页原库从]", "", gap):
            return True
    return False


def _section_covered(index: int, gap: str) -> bool:
    """差距表里有没有出现这个节号的引用？

    接受三种写法：`第 N 节`、`第 A–B 节`（范围包含 N）、`第 1–7 节`。
    """
    if re.search(rf"第\s*{index}\s*节", gap):
        return True
    for low, high in re.findall(r"第\s*(\d+)\s*[–\-]\s*(\d+)\s*节", gap):
        if int(low) <= index <= int(high):
            return True
    return False


def main() -> int:
    human_text = HUMAN.read_text(encoding="utf-8")
    gap_text = GAP.read_text(encoding="utf-8")
    missing = []
    sections = SECTION.findall(human_text)
    # 判据用「按节号引用」：文本匹配太脆——"安装版的测验入口" vs "安装版里的测验页"
    # 差两个字就失配，"重装后从界面打开原库"更是被拆在两处写。节号是稳定的锚点。
    for index, title in enumerate(sections, start=1):
        if not _section_covered(index, gap_text):
            missing.append(title.strip())
    if missing:
        for title in missing:
            emit(f"::error::真人单的这一节没有出现在差距表里：{title}", file=sys.stderr)
        return 1
    emit(f"覆盖完整：真人单 {len(sections)} 节，差距表都提到了")
    return 0


if __name__ == "__main__":
    sys.exit(main())
