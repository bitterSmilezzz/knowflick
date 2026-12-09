#!/usr/bin/env python3
"""提交前自查：工作树里改了、但没进这次提交的文件。

为什么需要（2026-12-10 实测两次）：我常用「脚本改文件 + 手写 git add 列表」这套组合，
两次漏掉了脚本改过的文档——44175227 那次漏了差距表，云端前端守卫直接红
（本地门禁读工作树、是绿的；云端读提交、是红的）。

这类漏法不会自己暴露：git status 里看得见 M，但它不进提交，而本地门禁仍然通过。
所以要在提交前做一次显式比对。

用法：
  python3 tools/check_staged_completeness.py

证明什么：当前暂存区与工作树的差异被显式列出，不会静默漏文件。
不能证明什么：不判断该不该一起提交（那是任务范围的决定）；
不覆盖未跟踪文件是否应入库；不替代 rebase 与 CI。
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402


def git(*args: str) -> str:
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True).stdout


def changed_paths() -> list[str]:
    out = git('diff', '--name-only')
    return [line for line in out.splitlines() if line.strip()]


def staged_paths() -> list[str]:
    out = git('diff', '--cached', '--name-only')
    return [line for line in out.splitlines() if line.strip()]


def leftovers() -> list[str]:
    return [path for path in changed_paths() if path not in staged_paths()]


def untracked_paths() -> list[str]:
    out = git("ls-files", "--others", "--exclude-standard")
    return [line for line in out.splitlines() if line.strip()]


def main() -> int:
    staged = staged_paths()
    left = leftovers()
    untracked: list[str] = []
    if "--include-untracked" in sys.argv[1:]:
        untracked = untracked_paths()
    # 早退条件必须同时看未跟踪：只看 left 会让 --include-untracked 永远走不到
    # （实测踩过：加了参数却没生效，因为这里先 return 了）。
    if not left and not untracked:
        suffix = "（未跟踪文件也已检查）" if "--include-untracked" in sys.argv[1:] else ""
        emit(f"暂存区与工作树一致：{len(staged)} 个文件已暂存，没有漏下的改动{suffix}")
        return 0

    emit(f"::warning::有 {len(left) + len(untracked)} 个文件不在这份提交里（暂存区 {len(staged)} 个）：")
    for path in left:
        emit(f"  {path}（已跟踪，改了没暂存）")
    for path in untracked:
        emit(f"  {path}（未跟踪，尚未入库）")
    emit("")
    emit("如果这些属于本次任务范围，用显式路径加进暂存区；不属于就说明是有意留下。")
    return 1


if __name__ == "__main__":
    sys.exit(main())
