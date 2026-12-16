#!/usr/bin/env python3
"""守住「门禁分片的归属」：守 Go 代码的检查必须在 go 分片里跑。

为什么需要：这条规律我已经犯过**三次**（2026-12-09 逐一记下）：

1. `check_go_error_messages.py` 当初只挂在 web 分片，于是「只改 Go 代码、只跑 go 分片」时
   漏检，直到云端 web job 才被拦下；
2. `check_backup_no_walk.py` 与 `check_no_telemetry.py` 又是同一件事——我把它们放进
   web 分片，而它们扫的正是 Go 代码；
3. **最隐蔽的一次**：`check_command_parity` / `check_shortcut_parity` /
   `check_dependency_hygiene` / `check_source_labels` 这几道**原本就在** web 分片，
   它们一直绿着、没人怀疑过归属，直到我按「哪些守卫真的读 Go 代码」重扫才发现。

前两次是我新加守卫时放错，第三次是**存量守卫**一直错着——后者更难发现，因为绿就是绿。

**放错分片不会报错，只会静默不执行**，比检查本身写错更难发现：
本地全量跑（`all`）时它照样执行，所以「本机绿」证明不了分片正确。

判据：这些「守 Go 代码」的脚本，必须出现在 `verify_workbench.sh` 的
`if [ "$SCOPE" != web ]` 块内（即 go 分片）。

**证明什么**：给定的 Go 侧守卫确实挂在 go 分片里。

**不能证明什么**（三条，都实际存在）：
- 不覆盖**将来新增**、但没登记进本清单的守卫——新加守卫时要记得同时加到这里；
- 不检查 web 侧守卫（如 `check_release_notes_present.py`）是否留在 web 分片。
  那类守卫守的是文档与发布文案，放错分片的后果是"多跑一次"而不是"漏检"，
  危害小一个数量级，所以这里不覆盖，免得清单变成第二个需要维护的真相源；
- 不证明分片边界标记没被改坏（它靠 `if [ "$SCOPE" != web ]` 与 `!= go ]` 两个字面量定位，
  改写法就会报告找不到边界——那是显式失败，不是静默通过）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

SCRIPT = ROOT / "tools" / "verify_workbench.sh"
# 守 Go 代码的守卫：它们扫 .go 文件，必须能在 go 分片里拦住。
GO_SCOPE_GUARDS = (
    "check_go_error_messages.py",
    "check_backup_no_walk.py",
    "check_no_telemetry.py",
    "check_no_cookie_jar.py",
    # 跨端一致性：这几道同时对照 Go 表与前端表，改任一端都该跑。
    # 它们原先只在 web 分片里，于是「只改 Go 的 shortcut_table.go / 服务方法名」
    # 时不会被执行——与上面四道同类。实测耗时 0.02–0.03s，放进 go 分片几乎无成本。
    "check_command_parity.py",
    "check_shortcut_parity.py",
    # 这两道也直接读 Go 侧：go.mod（依赖卫生）与 Go 的 source_type 写入（来源标签）。
    "check_dependency_hygiene.py",
    "check_source_labels.py",
    # 这两道也守 Go 源码本身：占位符/坏转义污染、以及会落进 Material/KnowledgeCard 的英文字面量。
    "check_source_pollution.py",
    "check_user_facing_content.py",
    # 它扫 apps/workbench-go 里 Go 文件头部的注释，核对注释引用的 tools/*.py 是否存在。
    # 原先只在 web 分片跑——「只改 Go 注释」时不会被执行，与上面几道同类。
    "check_comment_tool_refs.py",
    # 它读 dist 里刚构建出的 bundle（在 go 分片的构建入口之后跑），
    # 判据依赖 go 分片产出的 assets/dist——放 go 分片是唯一的正确位置。
    "check_lazy_chunks_present.py",
    # 同样读 go 分片构建产出的 assets/dist，必须在构建之后跑。
    "check_bundle_budget.py",
)
# 有意**不**放进来的（判断依据写在上面那段注释里，避免以后有人凭直觉补）：
#   check_clip_parity       —— Kotlin ↔ TypeScript 规则表，改它由 shared/clip 触发，不由 Go 分片触发
#   check_doc_consistency   —— 文档与门禁文案一致，属 web 分片
#   check_doc_paths         —— 文档引用的仓库路径存在，属 web 分片
#   check_capability_reality—— 文档声称 vs 实现存在，属 web 分片


def main() -> int:
    text = SCRIPT.read_text(encoding="utf-8")
    # 文件里 **web 分片在前、go 分片在后**（2026-12-09 实测：web 块 125–136 行，
    # go 块从 139 行到文件尾）。第一版定位写成"取 != web 与 != go 之间"，
    # 那个区间在真实文件里是空的/错的——它能通过只是因为区间恰好覆盖了那些行。
    # 现在按真实结构取：go 分片 = 从 `if [ "$SCOPE" != web ]` 到**文件末尾**。
    go_start = text.find('if [ "$SCOPE" != web ]')
    web_start = text.find('if [ "$SCOPE" != go ]')
    if go_start < 0 or web_start < 0:
        emit("::error::在 verify_workbench.sh 里找不到 go / web 分片的边界标记",
             file=sys.stderr)
        return 1
    # 期望顺序：web 块在前、go 块在后（即 go_start > web_start）。
    # 若反过来，说明文件结构动过——本守卫按"go 分片延伸到文件尾"取范围，那时就不成立。
    if go_start < web_start:
        emit("::error::分片顺序变了：go 分片现在位于 web 分片之前。"
             "本守卫按\"go 分片延伸到文件尾\"取范围，该假设已不成立，请先核对结构。",
             file=sys.stderr)
        return 1
    # go 分片**不延伸到文件尾**：它在自己的 `fi` 处结束（2026-12-09 实测：139–204 行），
    # 之后还有 web 分片的其它段落（例如 check_go_error_messages 在 371 行也跑一次）。
    # 上一版取 text[go_start:] 到文件尾，于是"移除 go 分片里那一行"仍能通过——
    # 因为 371 行那处把名字又补了回来。这个反向验证救了这条守卫。
    # **按嵌套深度找顶层 fi**，不能遇到第一个 fi 就停（2026-12-10 实测踩到）：
    # go 分片里有 /\`if [ "\${KF_SKIP_BENCH}" = "1" ]; then … fi\` 这类内层块，
    # 第一版见 fi 即 break，于是 go 块只覆盖到第 209 行（内层 fi），
    # 后面 210–248 行（含数据竞争、回环对拍、构建入口、备份/强杀、懒加载）全被排除在外。
    # 症状是「明明写在 go 分片里，守卫却说没出现」——判据坏了，不是守卫没放对。
    go_end = 0
    depth = 0
    for line in text[go_start:].splitlines(keepends=True):
        go_end += len(line)
        stripped = line.strip()
        if stripped.startswith("if ") or stripped.startswith("if["):
            depth += 1
        elif stripped == "fi":
            depth -= 1
            if depth <= 0:
                break
    if go_end <= 0:
        emit("::error::找不到 go 分片结尾的 fi", file=sys.stderr)
        return 1
    go_block = text[go_start:go_start + go_end]
    web_block = text[web_start:go_start]
    problems = []
    for guard in GO_SCOPE_GUARDS:
        if guard not in go_block:
            problems.append(f"{guard} 没有出现在 go 分片里")
        elif guard in web_block:
            # 同时出现在 web 分片里说明跑了两遍。不报红（无害），但要提示。
            emit(f"注意：{guard} 也在 web 分片里执行了一次", file=sys.stderr)
    if problems:
        for problem in problems:
            emit(f"::error::{problem}——它守的是 Go 代码，只跑 go 分片时必须能拦住",
                 file=sys.stderr)
        return 1
    emit(f"分片归属正确：{len(GO_SCOPE_GUARDS)} 道 Go 侧守卫都在 go 分片里"
         f"（{', '.join(GO_SCOPE_GUARDS)}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
