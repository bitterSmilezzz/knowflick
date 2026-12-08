#!/usr/bin/env python3
"""门禁实际调用的脚本，改了必须能触发云端门禁——否则「改完没人验」。

为什么需要（2026-12-09 实测）：`workbench.yml` 的 `paths` 是**一份手写清单**，
门禁里新增一道 `check_*.py` 时，没人会记得同步它。我加了六道新守卫、又挪过一道，
结果其中五道根本不在触发路径里——**只改它们时云端门禁不会启动**，
而本机门禁照样绿（它不看 paths），于是「本机绿、云端没跑」这件事没有任何东西会报。

判据：`tools/verify_workbench.sh` 里出现的每个 `tools/(check|test|verify)_*.{py,sh,mjs}`
脚本，必须被 `workbench.yml` 的 `push.paths` **或** `pull_request.paths` 覆盖；
两者都不覆盖就报红并点名。

两类例外，各自要写理由（写在 `EXEMPT` 里，不许静默跳过）：
  · 该脚本在门禁里是**显式开关**调用的（默认 skip），云端从来不会执行它；
  · 该脚本只在 macOS 本机可用，云端即使触发了也跑不了（本机验收类）。

不写 `tools/**` 是刻意的：那会让任何工具改动都烧这条 workflow 的额度。
所以这条守卫是「清单」与「门禁」之间的对账，不是诱惑大家偷懒放宽过滤。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from workflow_paths import matches, paths_for  # noqa: E402
from windows_console import emit  # noqa: E402

GATE = ROOT / "tools" / "verify_workbench.sh"
WORKFLOW = ROOT / ".github" / "workflows" / "workbench.yml"
SCRIPT = re.compile(r"tools/(?:check|test|verify)_[A-Za-z0-9_]+[.]?(?:py|sh|mjs)")

EXEMPT = {
    "tools/verify_unsigned_install.py":
        "门禁里由 KF_UNSIGNED_INSTALL=1 显式请求（默认 skip，要一次真实 GUI 启动）",
}

# 这些前缀说明脚本只在 macOS 本机可用：云端触发了也跑不了，靠本机验收。
LOCAL_ONLY = (
    "tools/verify_macos_acceptance.sh",
    "tools/verify_single_instance_macos.sh",
    "tools/verify_firstrun_five_steps.sh",
)


def gate_scripts() -> list[str]:
    text = GATE.read_text(encoding="utf-8")
    return sorted({match for match in SCRIPT.findall(text) if (ROOT / match).exists()})


def uncovered(scripts, patterns) -> list[str]:
    return [name for name in scripts if not any(matches(name, pattern) for pattern in patterns)]


def main() -> int:
    if not GATE.exists() or not WORKFLOW.exists():
        emit("::error::找不到门禁入口或 workflow——先确认路径", file=sys.stderr)
        return 1
    text = WORKFLOW.read_text(encoding="utf-8")
    try:
        push = paths_for(text, "push")
        pull = paths_for(text, "pull_request")
    except ValueError as error:
        emit(f"::error::解析 workflow 的 paths 失败：{error}", file=sys.stderr)
        return 1

    scripts = gate_scripts()
    if not scripts:
        emit("::error::门禁里没解析出任何脚本——解析口径可能坏了", file=sys.stderr)
        return 1

    problems = []
    for name in uncovered(scripts, push + pull):
        if name in EXEMPT:
            continue
        if name in LOCAL_ONLY:
            continue
        if name in EXEMPT:
            continue
        problems.append(name)

    if problems:
        for name in problems:
            emit(f"::error::{name} 被门禁实际调用，但改了它不会触发云端门禁"
                 f"（既不在 push.paths 也不在 pull_request.paths）。"
                 f"加进 workbench.yml 的 paths，或在 EXEMPT 里写明理由", file=sys.stderr)
        return 1

    covered = [n for n in scripts if n not in EXEMPT and n not in LOCAL_ONLY]
    emit(f"触发路径覆盖完整：门禁调用 {len(scripts)} 个脚本，"
         f"{len(covered)} 个已登记在 paths 里，{len(EXEMPT)} 个显式豁免、"
         f"{len(LOCAL_ONLY)} 个仅本机可用")
    return 0


if __name__ == "__main__":
    sys.exit(main())
