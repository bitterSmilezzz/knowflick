#!/usr/bin/env python3
"""验收工具索引不能指向不存在的工具。

为什么：`docs/MACOS_ACCEPTANCE_INDEX.md` 是「哪些验收能自己跑、哪些要外部条件」的唯一入口。
工具改名或删除后索引不跟着改，接手的人会照着一条跑不了的命令折腾——
这和「文档引用不存在的文件」是同一类伪证据，只是对象换成了工具名。

判据：索引里出现的每个 `tools/<name>` 都必须是真实存在的文件；找不到就报红并点名。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

INDEX = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"
TOOL_REF = re.compile(r"tools/[A-Za-z0-9_./-]+")


def main() -> int:
    if not INDEX.exists():
        emit(f"::error::找不到验收工具索引：{INDEX}", file=sys.stderr)
        return 1
    refs = sorted(set(TOOL_REF.findall(INDEX.read_text(encoding="utf-8"))))
    if not refs:
        emit("::error::索引里没有列出任何工具", file=sys.stderr)
        return 1
    missing = [ref for ref in refs if not (ROOT / ref).exists()]
    if missing:
        for ref in missing:
            emit(f"::error::索引引用了不存在的工具：{ref}", file=sys.stderr)
        return 1
    emit(f"验收工具索引引用的 {len(refs)} 个工具都存在：{'、'.join(refs)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
