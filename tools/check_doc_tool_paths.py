#!/usr/bin/env python3
"""文档里的**命令**必须写出完整工具路径（tools/…），不能只写裸文件名。

为什么需要（2026-12-10 实测）：验收索引正文把 `verify_backup_restore.py` 等 4 个脚本
写成没有 tools/ 前缀的裸名，照抄的人 cd 到仓库根跑会得到 no such file。
这和我写 check_no_auto_update.py 时犯的错是同一类。

判据只针对**命令上下文**（紧跟 python3 / bash / node / sh 的那个名字）：
正文里随文提到「由 check_doc_paths.py 守着」是正常文风，一律要求全路径会很啰嗦。

证明什么：文档给出的命令能直接照抄执行。
不能证明什么：不检查命令参数是否正确、不检查命令是否已跑通（那是门禁与证据表的事）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 覆盖「描述当前状态」的文档；ADR 与历史验收记录按仓库规则不改写，不在此列。
DOCS = (
    ROOT / "AGENTS.md",
    ROOT / "README.md",
    ROOT / "CONTEXT.md",
    ROOT / "THIRD_PARTY_NOTICES.md",
    ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md",
    ROOT / "docs" / "MACOS_RELEASE_GAP_2026-12-09.md",
    ROOT / "docs" / "INSTALL_UNSIGNED.md",
    ROOT / "docs" / "PRIVACY.md",
)

# 命令词后紧跟**不含 / 的**裸工具名才算违规（含 tools/ 前缀的是正确写法）。
BARE = re.compile(r"(?:python3|bash|node|sh)\s+`?([a-z0-9_]+[.](?:py|sh|mjs))`?(?![a-z0-9_./-])")


def problems() -> list[str]:
    issues = []
    for path in DOCS:
        if not path.is_file():
            continue
        text = path.read_text(encoding="utf-8")
        for match in BARE.finditer(text):
            name = match.group(1)
            # 只有「库里真实存在的工具」才谈得上写错路径；其余是示例占位名。
            if not (ROOT / 'tools' / name).exists():
                continue
            line = text[:match.start()].count("\n") + 1
            # 允许把 DOCS 指到仓库外（反向测试要喂临时文件）：算不出相对路径就用绝对路径。
            try:
                shown = path.relative_to(ROOT)
            except ValueError:
                shown = path
            issues.append(f"{shown}:{line} 命令里写裸名 {name}——照抄会 no such file，应写 tools/{name}")
    return issues


def main() -> int:
    issues = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    emit(f"文档命令都写了完整路径：查了 {sum(1 for p in DOCS if p.is_file())} 份文档，没有裸工具名")
    return 0


if __name__ == "__main__":
    sys.exit(main())
