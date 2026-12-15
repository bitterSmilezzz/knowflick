#!/usr/bin/env python3
"""把发布说明里的相对链接归一化，让 GitHub Release 页能解析。

GitHub 的 Release 正文按**仓库根**解析相对链接，而 docs/workbench_RELEASE_*.md 的
链接大多按 docs/ 写（如 [安装指南](INSTALL_UNSIGNED.md)）→ Release 页 404
（2026-12-15 实测 rc3：Release 页 6 个链接有 5 个 404）。这里只在「上传正文」这一步
做链接归一化，仓库里那份已发布说明原样不动。

规则（按序）:
  1. http(s) URL / #anchor / mailto → 原样
  2. 仓库根存在该路径 → 原样
  3. docs/<path> 存在 → 前缀 docs/
  4. ../<path> 且 root/<path> 存在 → 去掉 ../
  5. 其它 → 原样，并向 stderr 打 warning

用法: python3 tools/github_release_notes.py --notes docs/workbench_RELEASE_0.9.0-rc3.md > out.md
"""
from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

from windows_console import emit

ROOT = Path(__file__).resolve().parent.parent
LINK = re.compile(r"\[([^\]]*)\]\(([^)\s]+)\)")


def _resolve(path: str, root: Path) -> str | None:
    if (root / path).exists():
        return path
    if path.startswith("../") and (root / path[3:]).exists():
        return path[3:]
    if (root / "docs" / path).exists():
        return "docs/" + path
    return None


def github_body(text: str, root: Path = ROOT) -> str:
    def repl(m: re.Match[str]) -> str:
        label, href = m.group(1), m.group(2)
        if href.startswith(("http://", "https://", "#", "mailto:")):
            return m.group(0)
        path, sep, anchor = href.partition("#")
        resolved = _resolve(path, root)
        if resolved is None:
            emit(f"warning: 链接在仓库根与 docs/ 下都不存在：{href}", file=sys.stderr)
            return m.group(0)
        return f"[{label}]({resolved}{sep}{anchor})"
    return LINK.sub(repl, text)


def main() -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--notes", required=True)
    args = ap.parse_args()
    text = Path(args.notes).read_text(encoding="utf-8")
    emit(github_body(text), end="")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
