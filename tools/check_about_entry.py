#!/usr/bin/env python3
"""WP9 验收「应用内『关于/隐私』入口可打开对应说明」的静态守卫。

为什么需要静态检查：这个入口在**宿主**（`apps/workbench/go-preview/main.tsx` 的 WorkbenchAbout 折叠区）里，
而浏览器冒烟跑的是共享工作台，看不到它——所以这条此前没有任何覆盖。它能静默坏掉的方式很具体：
把链接改到一个仓库里不存在的文件，用户点开就是 404，而界面看起来一切正常。

判据（只认「入口存在 + 目标真在仓库里」，不比对文案措辞）：
1. 宿主里存在「版本与隐私」折叠区的 summary 文案；
2. 该折叠区里的每个 GitHub 文档链接，对应的仓库文件必须存在（按 origin/main 与工作树检查）。
"""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

HOST = ROOT / "apps" / "workbench" / "go-preview" / "main.tsx"
MARKER = "版本与隐私"
# 形如 https://github.com/bitterSmilezzz/knowflick/blob/main/<path>
DOC_LINK = re.compile(r"https://github\.com/bitterSmilezzz/knowflick/blob/main/([^\"\s]+)")


def repo_has(path: str) -> bool:
    if (ROOT / path).exists():
        return True
    result = subprocess.run(["git", "cat-file", "-e", f"origin/main:{path}"],
                            cwd=ROOT, capture_output=True, text=True)
    return result.returncode == 0


def main() -> int:
    if not HOST.exists():
        emit(f"::error::找不到宿主文件：{HOST}", file=sys.stderr)
        return 1
    text = HOST.read_text(encoding="utf-8")
    if MARKER not in text:
        emit(f"::error::宿主里找不到「{MARKER}」入口——应用内就没有关于/隐私入口了", file=sys.stderr)
        return 1
    links = DOC_LINK.findall(text)
    if not links:
        emit("::error::「版本与隐私」里没有任何指向仓库文档的链接", file=sys.stderr)
        return 1
    missing = [path for path in links if not repo_has(path)]
    if missing:
        for path in missing:
            emit(f"::error::「版本与隐私」链接到仓库里不存在的文件：{path}", file=sys.stderr)
        return 1
    emit(f"「版本与隐私」入口存在，{len(links)} 个文档链接都指向真实文件：{'、'.join(links)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
