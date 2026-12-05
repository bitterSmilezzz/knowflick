#!/usr/bin/env python3
"""守卫：workflow 里用 ./ 直接执行的脚本，必须有可执行位。

为什么需要：`./tools/xxx.sh` 在 git 里是 100644 时，Runner 上直接 `Permission denied`
（退出码 126）。这类问题**本地发现不了**——本机文件系统上可能恰好有 x 位，
只有真正跑到那条 job 才会炸。2026-12-06 的发布演练就是这样暴露出
`assemble_workbench_release.sh` 缺 x 位，而它只在打 tag 时才跑，平时从不触发。

口径：只查 `.sh`（`.py`/`.mjs` 通过解释器调用，不依赖 x 位）。

**查的是 git 索引，不是工作树权限**——这不是偷懒：2026-12-06 实测，本机某次运行后
`assemble_workbench_release.sh` 的工作树权限退回了 100644，而 git 里仍是 100755。
Runner 检出的是 git 的内容（模式跟着来），所以**本地文件系统权限不代表 CI 的行为**。
反过来也成立：本地 `chmod +x` 但没 `git update-index --chmod=+x`，CI 照样会 126——
这正是第一次演练失败的原因。
退出码 0 = 一致；1 = 有脚本被 ./ 调用但 git 模式不是 100755。
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
WORKFLOWS = ROOT / ".github" / "workflows"
CALL = re.compile(r"./tools/[a-z0-9_./-]+[.]sh")


def modes(paths: list[str]) -> dict[str, str]:
    out = subprocess.run(["git", "ls-files", "-s", *paths], cwd=str(ROOT), capture_output=True, text=True)
    result: dict[str, str] = {}
    for line in out.stdout.splitlines():
        # git ls-files -s 的格式是 "<mode> <sha> <stage>\t<path>"：
        # 前两段用空格分隔，**路径前是制表符**。按空格切成 4 段永远拿不到路径
        # （第一版就这么错的：全部判成「未入库」）。
        head, _, path = line.partition("\t")
        if not path:
            continue
        fields = head.split(" ")
        if len(fields) < 2:
            continue
        result[path.strip()] = fields[0]
    return result


def main() -> int:
    called: set[str] = set()
    for wf in WORKFLOWS.glob("*.yml"):
        called.update(CALL.findall(wf.read_text(encoding="utf-8")))
    if not called:
        emit("workflow 里没有以 ./ 直接执行的 .sh，无事可查")
        return 0
    # 传给 git 的路径必须先去掉 ./ 前缀，否则 git 认为它们不是仓库内路径。
    found = modes(sorted(p[2:] if p.startswith("./") else p for p in called))
    problems: list[tuple[str, str]] = []
    for path in sorted(called):
        # git 里的路径不带 ./ 前缀；直接用会全部判成「未入库」（第一版就这么错了）。
        key = path[2:] if path.startswith("./") else path
        mode = found.get(key)
        if mode is None:
            problems.append((path, "未入库"))
            continue
        if mode != "100755":
            problems.append((path, mode))
    if problems:
        emit("以下脚本被 workflow 以 ./ 调用，但 git 模式不是 100755：")
        for path, mode in problems:
            emit(f"  - {path}（{mode}）")
        emit("修法：chmod +x <脚本> && git update-index --chmod=+x <脚本>")
        return 1
    emit(f"workflow 直接执行的 {len(called)} 个 .sh 都有可执行位")
    return 0


if __name__ == "__main__":
    sys.exit(main())
