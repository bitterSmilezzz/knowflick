#!/usr/bin/env python3
"""WP9 验收「应用内『关于/隐私』入口可打开对应说明」的静态守卫。

2026-12-15 旧壳（go-preview 的 Preview 界面）移除后，「版本与隐私」折叠区不再在宿主顶栏，
改到共享工作台的设置页「关于 KnowFlick」一节（WorkspaceSettings.tsx）——位置是设置页的
标准做法，不再常驻顶栏右上角。

判据（只认「入口存在 + 目标真在仓库里」，不比对文案措辞）：
1. WorkspaceSettings.tsx 里存在「关于 KnowFlick」一节；
2. 该节里的每个 GitHub 文档链接，对应的仓库文件必须存在（按工作树与 origin/main 检查）。
"""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

HOST = ROOT / "apps" / "workbench" / "src" / "ui" / "workspace" / "WorkspaceSettings.tsx"
MARKER = "关于 KnowFlick"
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
        emit(f"::error::找不到设置页文件：{HOST}", file=sys.stderr)
        return 1
    text = HOST.read_text(encoding="utf-8")
    if MARKER not in text:
        emit(f"::error::设置页里找不到「{MARKER}」入口——应用内就没有关于/隐私入口了", file=sys.stderr)
        return 1
    links = DOC_LINK.findall(text)
    if not links:
        emit("::error::「关于 KnowFlick」里没有任何指向仓库文档的链接", file=sys.stderr)
        return 1
    missing = [path for path in links if not repo_has(path)]
    if missing:
        for path in missing:
            emit(f"::error::「关于 KnowFlick」链接到仓库里不存在的文件：{path}", file=sys.stderr)
        return 1
    emit(f"「关于 KnowFlick」入口存在（设置页），{len(links)} 个文档链接都指向真实文件：{'、'.join(links)}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
