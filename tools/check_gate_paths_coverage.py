#!/usr/bin/env python3
"""门禁与 workflow 的 paths 必须互相对账——两个方向都要。

**方向一：门禁调用的脚本，改了要能触发云端门禁。**
为什么需要（2026-12-09 实测）：`workbench.yml` 的 `paths` 是一份手写清单，
门禁里新增一道 `check_*.py` 时没人会记得同步它。我加了六道新守卫、又挪过一道，
结果 61 个里 26 个根本不在触发路径里——**只改它们时云端门禁不会启动**，
而本机门禁照样绿（它不看 paths），于是「本机绿、云端没跑」没有任何东西会报。

**方向二：`tools/` 下的守卫与它们的测试，必须真被门禁执行。**
这是同一类漏检的另一半：`test_check_go_error_messages.py`、`test_check_go_guard_coverage.py`、
`test_check_no_cookie_jar.py` 三道**已经登记在 paths 里**，却从没被任何门禁步骤调用——
登记了却不跑，比没登记更容易骗人（看到 paths 里有点头就走）。
方向一只能看「门禁里出现了哪些脚本」，看不到「哪些脚本没进门禁」，所以两个方向都要。

两类例外各自写理由（`EXEMPT`），不许静默跳过：该脚本在门禁里由显式开关调用、
或只在 macOS 本机可用（云端触发了也跑不了）。

不写 `tools/**` 是刻意的：那会让任何工具改动都烧这条 workflow 的额度。
这条守卫是清单与门禁之间的对账，不是放宽过滤的许可。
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
SCRIPT = re.compile(r"tools/[A-Za-z0-9_]+[.](?:py|sh|mjs)")
# 方向二看守卫与其测试。**test_verify_*.py 也必须在内**：2026-12-09 实测过一道漏洞——
# 放一个从不被门禁调用的 `test_verify_*.py` 进去，守卫照样报「全部被门禁执行」，
# 而它的结论句正是这么写的。`verify_*.py` 本体多数只能本机跑，不在此列。
GUARD_GLOB = ("check_*.py", "test_check_*.py", "test_verify_*.py")

EXEMPT = {
    "tools/verify_unsigned_install.py":
        "门禁里由 KF_UNSIGNED_INSTALL=1 显式请求（默认 skip，要一次真实 GUI 启动）",
    "tools/check_ax_content_exposure.py":
        "要 macOS + 已构建的 .app + 辅助功能权限（真起进程读 AX 树），云端触发了也跑不了；"
        "判据逻辑由 test_check_ax_content_exposure.py 的离线用例守住（打桩探针，钉住 SKIP/报红/通过五种结局），"
        "真机那条要 --app 与辅助功能权限，写进验收索引手动跑",
    "tools/check_evidence_runs.py":
        "要 gh 已登录与网络（读各 run 的 headSha），只在基准机跑；"
        "判据逻辑由 test_check_evidence_runs.py 的 16 条用例守住",
    "tools/check_tmp_artifacts.py":
        "本机维护用：报 /tmp 下本仓验收副本的存量。门禁里的 /tmp 与本地无关，"
        "接进去只会报与代码无关的红；判据由 test_check_tmp_artifacts.py 的 4 条用例守",
    "tools/check_staged_completeness.py":
        "提交前自查工具，由人/agent 在提交前手动跑：门禁运行时工作树本来就带着改动，"
        "把它接进门禁必然报红。判据由 test_check_staged_completeness.py 的 6 条用例守",
}

# 只在 macOS 本机可跑的验收脚本：云端触发了也跑不了。
# **这张表当前是空转的**（这 3 个脚本从不出现在门禁里，所以 local_used 恒为 0）。
# 保留它是因为下面第 102/112 行要按它跳过；由 test_check_gate_paths_coverage.py
# 的一条用例校验「表里每一项确实不在门禁里」——哪天某个脚本被接进门禁，测试会红，
# 逼着同步这张表和计数口径，而不是留着一条永远不生效的分支。
LOCAL_ONLY = (
    "tools/verify_macos_acceptance.sh",
    "tools/verify_single_instance_macos.sh",
    "tools/verify_firstrun_five_steps.sh",
)


def gate_scripts() -> list[str]:
    text = GATE.read_text(encoding="utf-8")
    return sorted({match for match in SCRIPT.findall(text) if (ROOT / match).exists()})


def guards_on_disk() -> list[str]:
    """tools/ 下所有守卫与其测试（相对仓库根的路径）。"""
    found = []
    for pattern in GUARD_GLOB:
        for path in sorted((ROOT / "tools").glob(pattern)):
            found.append(f"tools/{path.name}")
    return found


def uncovered(scripts, patterns) -> list[str]:
    return [name for name in scripts if not any(matches(name, pattern) for pattern in patterns)]


def unreferenced(candidates, referenced) -> list[str]:
    """在磁盘上、却不被门禁引用的守卫/测试。"""
    return [name for name in candidates if name not in referenced]


def invoked(name: str, text: str) -> bool:
    """脚本**本身**被门禁调用过（不是「名字出现在别人的文件名里」）。

    为什么不用子串：`check_evidence_runs.py` 是 `test_check_evidence_runs.py` 的子串，
    而门禁里只有后者（守卫本体要 gh 与网络，只在基准机跑）。子串匹配会把前者判成
    「已执行」——那正是这道守卫要防的假绿，却出现在它自己身上（2026-12-09 自查）。
    判据：名字两侧不能紧邻字母/数字/下划线，这样 test_ 前缀、.py 后缀都不会误判。
    """
    base = Path(name).name
    # `unittest discover -p <文件名>` 只是间接写法，文件名照样是独立 token，下面的
    # 边界正则已经认它——**不要再加一条按 `-p` 特判的分支**：那样写等于给判据开后门，
    # 而且实测它加不加都不影响结果（2026-12-09 变异验证：删掉后用例仍全绿）。
    pattern = re.compile(r"(?<![A-Za-z0-9_])" + re.escape(base) + r"(?![A-Za-z0-9_])")
    return bool(pattern.search(text))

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
        if name in EXEMPT or name in LOCAL_ONLY:
            continue
        problems.append(f"{name} 被门禁实际调用，但改了它不会触发云端门禁"
                        f"（既不在 push.paths 也不在 pull_request.paths）。"
                        f"加进 workbench.yml 的 paths，或在 EXEMPT 里写明理由")

    # 方向二：磁盘上的守卫必须真被门禁执行过——登记在 paths 里不等于跑过。
    guard_text = GATE.read_text(encoding="utf-8")
    for name in unreferenced(guards_on_disk(), scripts):
        if name in EXEMPT or name in LOCAL_ONLY:
            continue
        if invoked(name, guard_text):
            continue
        problems.append(f"{name} 没有被任何门禁步骤调用——登记在 paths 里不等于跑过，"
                        f"接进 verify_workbench.sh 或在 EXEMPT 里写明理由")

    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1

    covered = [n for n in scripts if n not in EXEMPT and n not in LOCAL_ONLY]
    exempt_used = [n for n in scripts if n in EXEMPT]
    local_used = [n for n in scripts if n in LOCAL_ONLY]
    emit(f"门禁与 paths 双向对账通过：门禁调用 {len(scripts)} 个脚本，"
         f"{len(covered)} 个已登记、{len(exempt_used)} 个显式豁免、{len(local_used)} 个仅本机；"
         f"磁盘上 {len(guards_on_disk())} 道守卫与其测试全部被门禁执行")
    return 0


if __name__ == "__main__":
    sys.exit(main())
