#!/usr/bin/env python3
"""核对「CI 跑的东西」是不是都能在本地门禁里跑到同一份。

为什么需要这条：CI = web-checks + go-checks + browser-smokes 三个 job，
本地 all = 串联三者 + 两套真机专有冒烟。这类差异**已经咬过一次**——
go-preview 的 tsconfig 检查在 CI 的 build_workbench_go.sh 里跑，本地门禁没有，
于是「本地绿、CI 红」，靠人发现才补进门禁。
test_workflow_paths.py / test_desktop_ci_triggers.py 守的是**触发路径**，不守**命令一致性**。

口径（宁可漏报也不误报）：
1. 只看 workflow 里 `run:` 后面的命令行——`paths:` 里的文件名是触发过滤，不是调用，
   把它们当调用会立刻误报几十条。
2. 只查一个方向：**CI 直接调用的脚本，本地门禁里也得有**。反方向不查——
   CI 本身就是调 `verify_workbench.sh web|go`，本地 all 自然覆盖 web+go 两段，
   逐一比对会把「同一脚本被两个分片共用」误判成缺口。
3. 允许的差异必须显式登记在 ALLOWED_CI_ONLY 里，每条写清依据。
4. workflow 解析不到 `run:` 时直接放行并说明，不把「解析失败」说成「没有缺口」。

退出码 0 = 一致；1 = 有未登记的 CI-only 脚本。
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

LOCAL_GATE = ROOT / "tools" / "verify_workbench.sh"
CI_WORKFLOW = ROOT / ".github" / "workflows" / "workbench.yml"

SCRIPT_REF = re.compile(r"tools\/[a-z0-9_./-]+\.(?:py|mjs|sh)")

# 只在 CI 里跑的东西：需要 Linux 专属环境或额外安装步骤。
ALLOWED_CI_ONLY = {
    "tools/ci_run_browser_smokes.sh": "CI 专用入口：装 agent-browser、起 Vite、逐套跑并收集断言现场",
}


def ci_commands(path: Path) -> list[str]:
    """抽出 workflow 里所有 `run:` 的命令行（含 `run: |` 的多行块）。"""
    if not path.exists():
        return []
    lines: list[str] = []
    text = path.read_text(encoding="utf-8").splitlines()
    i = 0
    while i < len(text):
        line = text[i]
        m = re.match(r"^\s*(?:-\s*)?run:\s*(.*)$", line)
        if not m:
            i += 1
            continue
        inline = m.group(1).strip()
        if inline and inline not in ("|", ">", "|-", ">-"):
            lines.append(inline)
            i += 1
            continue
        # 多行块：收集到下一个同级或更浅缩进的行为止。
        base = len(line) - len(line.lstrip())
        i += 1
        while i < len(text):
            nxt = text[i]
            if nxt.strip() and (len(nxt) - len(nxt.lstrip())) <= base:
                break
            lines.append(nxt)
            i += 1
    return lines


def scripts(texts: list[str]) -> set[str]:
    found: set[str] = set()
    for line in texts:
        if line.strip().startswith("#"):
            continue
        for m in SCRIPT_REF.finditer(line):
            found.add(m.group(0))
    return found


def main() -> int:
    if not LOCAL_GATE.exists():
        emit("找不到 tools/verify_workbench.sh——本地门禁入口缺失")
        return 1
    if not CI_WORKFLOW.exists():
        emit("找不到 .github/workflows/workbench.yml——CI 口径缺失")
        return 1

    ci = scripts(ci_commands(CI_WORKFLOW))
    if not ci:
        emit("workflow 里没有解析出任何 run: 命令调用的脚本——解析口径可能坏了，先核对再谈一致性")
        return 1
    local_text = LOCAL_GATE.read_text(encoding="utf-8").splitlines()
    local = scripts(local_text)
    # 门禁脚本自己就是 CI 的调用对象，不算缺口。
    local.add("tools/verify_workbench.sh")

    problems: list[str] = []
    for name in sorted(ci - local):
        if name in ALLOWED_CI_ONLY:
            continue
        problems.append(
            f"{name} 只在 CI 里跑，本地门禁没有——这正是「本地绿、CI 红」的来源"
            "（若确实只能在 CI 跑，登记进 ALLOWED_CI_ONLY 并写明依据）"
        )

    if problems:
        emit("CI 与本地门禁口径不一致：")
        for item in problems:
            emit(f"  - {item}")
        return 1
    emit(
        f"CI 与本地门禁口径一致：CI 直接调用 {len(ci)} 个脚本，本地门禁都覆盖；"
        f"CI 专属 {len(ALLOWED_CI_ONLY)} 项已登记依据"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
