#!/usr/bin/env python3
"""核对「统一功能图谱」是否恰好覆盖能力目录里的每一项（划分不重不漏）。

为什么需要这条：能力目录是定义处，图谱是**按用户视角重排的视图**。如果图谱漏了某项，
读者会以为它不重要；如果某项出现两次，两个域的「做完了没有」会永远说不清。
这两种漂移都不会让别的东西报错，所以单独守一条。

口径：只认图谱里以 `| A01 ` 开头的表格首列（域总览表的 DM 行天然不参与）。
"""

import re
import sys
from collections import Counter
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

CATALOG = ROOT / "docs" / "product" / "CAPABILITIES.md"
MAP = ROOT / "docs" / "product" / "UNIFIED_CAPABILITY_MAP.md"
ID_LINE = re.compile(r"^- \*\*([A-N]\d{2})\b")
MAP_ROW = re.compile(r"^\| ([A-N]\d{2})\b")


def declared() -> list[str]:
    return [m.group(1) for line in CATALOG.read_text(encoding="utf-8").splitlines() if (m := ID_LINE.match(line))]


def listed() -> list[str]:
    if not MAP.exists():
        return []
    out = []
    for line in MAP.read_text(encoding="utf-8").splitlines():
        m = MAP_ROW.match(line)
        if m:
            out.append(m.group(1))
    return out



DOMAIN_MAP = ROOT / "docs" / "product" / "SYSTEM_DESIGN.md"
DOMAIN_ROW = re.compile(r"^\| (DM\d+) ", re.M)


def domain_map_problems(total_domains: int) -> list[str]:
    """系统设计的域映射表必须把 DM1..DMn 各恰好列一次（漏域=架构没覆盖，重域=两个归属）。"""
    if not DOMAIN_MAP.exists():
        return ["SYSTEM_DESIGN.md 不存在——域→层归属没有着落"]
    rows = DOMAIN_ROW.findall(DOMAIN_MAP.read_text(encoding="utf-8"))
    counts = Counter(rows)
    problems = []
    for n in range(1, total_domains + 1):
        key = f"DM{n}"
        c = counts.get(key, 0)
        if c == 0:
            problems.append(f"{key} 没有出现在系统设计的域映射里")
        elif c > 1:
            problems.append(f"{key} 在域映射里出现 {c} 次")
    extra = [k for k in counts if k not in {f"DM{n}" for n in range(1, total_domains + 1)}]
    for k in sorted(extra):
        problems.append(f"域映射里出现未知域 {k}")
    return problems

def main() -> int:
    ids = declared()
    rows = listed()
    if not ids:
        emit("能力目录里一条编号都没解析出来——解析口径坏了")
        return 1
    if not rows:
        emit("统一功能图谱里没找到任何能力行——文件缺失或表格格式变了")
        return 1
    counts = Counter(rows)
    problems = []
    dups = {k: v for k, v in counts.items() if v > 1}
    missing = [i for i in ids if i not in counts]
    extra = [k for k in counts if k not in set(ids)]
    for k, v in sorted(dups.items()):
        problems.append(f"{k} 出现了 {v} 次（每项必须只属于一个域）")
    for i in missing:
        problems.append(f"{i} 没有出现在任何域里")
    for k in sorted(extra):
        problems.append(f"{k} 不在能力目录里")
    domain_total = len({i[0] for i in ids})
    problems.extend(domain_map_problems(domain_total))
    if problems:
        emit(f"统一功能图谱与能力目录不一致，共 {len(problems)} 处：")
        for p in problems:
            emit(f"  {p}")
        return 1
    emit(f"统一功能图谱划分核对通过：{len(ids)} 项能力各自恰好属于一个域。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())