#!/usr/bin/env python3
"""核对「当前状态」类文档里的数字与实际是否相符。

# 改这个文件应当触发 CI（路径过滤里列了它）——这一行就是验证用的。

背景：这轮手工核对时发现 README / UI_CONSOLIDATION 写着的门禁内容与实际
已经差了好几轮（文档说「npm test + tsc + go test」，实际还有 MCP、
来源矩阵、taste gate 与 19 套浏览器冒烟）。这类漂移靠人查迟早会再犯。

范围只管**描述当前状态的文档**——CHANGELOG 记的是「当时的事实」，
历史条目的数字本来就不该跟着变，不在检查范围内。

检查项：
1. 文档里写的「前端 N 项」「Go N 项」与实际跑出来的数量一致；
2. 文档里写的「N 套浏览器冒烟」与 tools/ 下 *_smoke.mjs 的实际套数一致；
3. 文档里提到的命令行脚本确实存在；
4. 每份正式发布说明都在 `workbench.yml` 的 push/pull_request 路径过滤里登记（TAG 清单除外）。

退出码 0 = 全部相符；1 = 有漂移。
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

sys.path.insert(0, str(ROOT / "tools"))
from workflow_paths import matches as _path_matches  # noqa: E402
from workflow_paths import paths_for as _workflow_paths  # noqa: E402

# 只检查这些：它们描述的是「现在是什么样」，不是历史。
CURRENT_STATE_DOCS = [
    "README.md",
    "AGENTS.md",
    "docs/MULTI_PLATFORM.md",
    "docs/UI_CONSOLIDATION.md",
    "docs/FIRST_VERSION_ACCEPTANCE.md",
    "docs/DATA_EGRESS.md",
    "docs/WINDOWS_ONBOARDING.md",
    # 2026-12-03 补：这三份是最权威的「现状」文档，此前不在核对范围内，
    # 于是图谱落后实现一整个批次而没人发现（P2 全部落地，图上仍写「未开始」）。
    "docs/product/CAPABILITIES.md",
    "docs/product/UNIFIED_CAPABILITY_MAP.md",
    "docs/product/FEATURE_POINTS.md",
    # 2026-12-04 补：docs/ 有 79 篇根级文档、44 篇 ADR，却**没有索引告诉读者哪些是历史**
    # （P2-10 登记的原话）。这份索引把「现役口径 / 历史快照 / ADR」分开放，
    # 加进本表后它的路径引用会被 check_doc_paths 核、数字表述会被本守卫核。
    "docs/README.md",
]

# 描述「当前状态」的措辞——带这些词的行才拿来核对。
CURRENT_MARKERS = ("门禁", "当前", "现在", "全量回归", "验证")


def count_tests_in_text(text: str) -> int:
    """数一段测试源码里的用例声明数。

    抽出成独立函数是为了让自检能直接调用它——把正则抄进测试文件是无效的自检
    （2026-12-11 实测：变异改坏实现里的正则，抄副本的用例照样通过）。
    """
    return len(re.findall(r"\b(?:it|test)(?:\.skipIf\([^)]*\)|\s*)\(", text))


def count_frontend_tests() -> int | None:
    """从前端测试文件里数出测试用例数（it/test 声明）。"""
    total = 0
    for path in (ROOT / "apps/workbench/src").rglob("*.test.ts*"):
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        # **必须把 it.skipIf(...) 也算进去**（2026-12-11 实测漏数 5 条）：
        # 旧正则 \b(?:it|test)\s*\( 要求 it 后面紧跟 "("，而 it.skipIf(!x)("...") 里
        # it 后面是 "."，于是这 5 条从未被计数——恰好就是 goSystemBackup(4) 与
        # hashParity(1) 里那几条「靠夹具才跑」的用例。统计少算会让文档声称的用例数
        # 永远比真实少，而没人会因为「数字偏小」报错。
        total += count_tests_in_text(text)
    return total or None


def count_go_tests() -> int | None:
    """数 Go 的 func Test 数量（声明数，不等于实际通过数）。

    **为什么不把 Benchmark/Example 算进来**（2026-12-11 核查过）：本仓有 3 个
    `Benchmark*`（bench_test.go 的 UpsertNote / FilterNotes / SearchNotes），
    它们只用 `b *testing.B` 测耗时、**没有任何断言**——把它们算成「用例」
    会让声称的数字虚高 3 条。所以口径就是 `^func Test`：它对应「会断言的用例」。
    Example 同理不计数（本仓目前没有）。若将来引入真正的 TableDriven 变体，
    它们的函数名仍是 `TestXxx`，会被现有正则正常覆盖。"""
    total = 0
    for path in (ROOT / "apps/workbench-go").rglob("*_test.go"):
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        total += len(re.findall(r"^func Test\w*\(", text, re.M))
    return total or None


def count_smoke_suites() -> int:
    """**浏览器**冒烟的套数。

    以 tools/run_all_smokes.sh 的 SUITES 列表为准——那是真正被跑的一组。
    不能直接数 tools/*_smoke.mjs：mcp_smoke 与 mcp_server_smoke 不需要浏览器，
    已在门禁里单独跑，不属于「浏览器冒烟」。
    """
    return len(browser_smoke_suites("run_all_smokes.sh"))




MAP_DOC = "docs/product/UNIFIED_CAPABILITY_MAP.md"
MAP_ROW = re.compile(r"^\| ([A-N]\d{2}) ")
MAP_STATE_ROW = re.compile(r"^\| ([A-N]\d{2}) [^|]+\| ([^|]+)\|")
# 只在「状态分布」这一行里抽四个数字。**故意写窄**：
# 复盘文档里引用的 38/77/64/3 是被引用的旧数字（文中已注明「现在已经不准」），
# 泛扫全文会把它当成声明而误报——误报的守卫会被直接关掉。
DIST_LINE = re.compile(
    r"已验收 \*\*(\d+)\*\*、有限可用 \*\*(\d+)\*\*、未开始 \*\*(\d+)\*\*、待验 \*\*(\d+)\*\*"
)


CATALOG_DOC = "docs/product/CAPABILITIES.md"
CATALOG_LINE = re.compile(r"^- \*\*([A-N]\d{2}) [^｜]*｜([^：]+)")


def check_stage_vs_map(problems: list[str]) -> None:
    """能力目录的阶段标记要与图谱状态自洽。

    规则（故意写窄）：只核对「目录说 R1 / R1 起 / R1 已有」这一档——
    R1 是**已交付/在收口**的批次（见能力目录开头的阶段说明），
    所以标 R1 的项**不应该**在图谱里还是「未开始」。标 R2/R3/R5/后续的不判，
    因为它们本来就允许尚未开工。

    为什么不判得更宽：R2 里既有已落地的（如 B14）也有没做的，一刀切必然误报。
    """
    cat = ROOT / CATALOG_DOC
    mp = ROOT / MAP_DOC
    if not cat.exists() or not mp.exists():
        return
    stage = {}
    for lineno, line in enumerate(cat.read_text(encoding="utf-8").splitlines(), start=1):
        m = CATALOG_LINE.match(line)
        if not m:
            continue
        mark = m.group(2).strip().rstrip("*").strip()
        if not mark.startswith("R1"):
            continue  # 只判 R1 档
        stage[m.group(1)] = (mark, lineno)
    if not stage:
        return
    state = {}
    for line in mp.read_text(encoding="utf-8").splitlines():
        m = MAP_STATE_ROW.match(line)
        if m:
            state[m.group(1)] = m.group(2).strip()
    for cap, (mark, lineno) in sorted(stage.items()):
        cur_state = state.get(cap)
        if cur_state is None:
            continue  # 图谱缺项由 check_capability_partition 负责
        if cur_state == "未开始":
            problems.append(
                f"{CATALOG_DOC}:{lineno} 把 {cap} 标为「{mark}」（R1 = 已交付/在收口），"
                f"但图谱里它还是「未开始」——两者必须有一个是错的"
            )


REVIEW_DOC = "docs/product/PROJECT_REVIEW_2026-12-03.md"
REVIEW_C2_ROW = re.compile(r"\| C2 \| 拆 `Workspace\.tsx` \|")
# 必须以「**已完成」开头：文档正文里别处也会出现「已完成…步」，宽松匹配会被它们覆盖。
REVIEW_STEPS_PARA = re.compile(r"^\*\*已完成[^\n]*步")
REVIEW_STEPS_DECL = re.compile(r"进行中（([一二三四五六七八九十]+)步")
_CN_DIGIT = {"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "七": 7, "八": 8, "九": 9}


def parse_cn_number(text: str) -> int | None:
    """把中文数字（一 ~ 九十九）解析成整数；不认识就返回 None。

    为什么不手写字典：上一版是枚举表（"一"…"二十"），每推进一步都得补一项；
    漏了就落到「读不出 N步」那条分支，而那条报错本来是为「格式写错」设计的，
    完全不会提示你忘了补字典项。第十六步与第二十一步各撞一次，故改成解析。
    """
    if not text:
        return None
    if text == "十":
        return 10
    if "十" in text:
        tens_text, _, ones_text = text.partition("十")
        tens = 1 if tens_text == "" else _CN_DIGIT.get(tens_text)
        ones = 0 if ones_text == "" else _CN_DIGIT.get(ones_text)
        if tens is None or ones is None:
            return None
        return tens * 10 + ones
    value = 0
    for ch in text:
        digit = _CN_DIGIT.get(ch)
        if digit is None:
            return None
        value = value * 10 + digit
    return value or None


def check_review_step_drift(problems: list[str]) -> None:
    """复盘文档里 C2 的「步数 / 行数」只能有一个说法。

    为什么需要：本轮刚在能力图谱上修掉这类漂移，转头在自己的复盘文档里又犯了——
    §6 表格与进度段各写一套数字，读者一数就发现矛盾，而没有任何地方会报错。

    实现口径（吃过一次亏）：**不逐字符抠正则**。
    第一版用中文数字与箭头（→）拼精确正则，两个模式都没匹配上，函数走
    "`if not steps_row or not steps_para: return`" 直接放行——成了一个**永远绿的守卫**，
    比没有守卫更糟。改成：只按行特征定位（C2 那一行 / 「已完成…步」那一句），
    再**抽取两条行里的「起始行数」与「结束行数」两个 token 比较**，语义最稳。

    规则：§6 行与进度段都必须出现同一个 `3,327→X` 的 X，且都不得出现另一个 X。
    """
    path = ROOT / REVIEW_DOC
    if not path.exists():
        return
    row_line = ""
    para_line = ""
    for line in path.read_text(encoding="utf-8").splitlines():
        if REVIEW_C2_ROW.search(line):
            row_line = line
        if REVIEW_STEPS_PARA.search(line):
            para_line = line
    if not row_line or not para_line:
        # 结构变了就明确报出来，而不是静默放行——静默放行会让守卫形同虚设。
        problems.append(f"{REVIEW_DOC}: 找不到 C2 进度行或「已完成 N 步」段，守卫无法核对")
        return
    # 抽「3,327 之后出现的那个行数」，两条行都必须有且相同。
    def after_start(text: str) -> str | None:
        idx = text.find("3,327")
        if idx < 0:
            return None
        rest = text[idx + len("3,327"):]
        # 只取**第一个**数字段：`3,327→3075，-252` 里 3075 与 -252 会被贪婪匹配连成一片。
        # 先跳过箭头等非数字字符，再取第一段数字（`3,327→3075` 里箭头夹在中间）。
        found = re.search(r"[\d,]{3,}", rest.lstrip("→ ->"))
        return found.group(0) if found else None

    row_target = after_start(row_line)
    para_target = after_start(para_line)
    if row_target is None or para_target is None:
        problems.append(f"{REVIEW_DOC}: C2 行或进度段里找不到「3,327 之后的目标行数」")
        return
    # 再往下一层：声明的结束行数必须与 Workspace.tsx 的**实测行数**一致。
    # 同文件里的 check_capability_distribution 就是这个先例（逐行实测 vs 声明）。
    # 不加这一层的话，改代码后又会让文档静默过期，而守卫仍绿。
    source = ROOT / "apps" / "workbench" / "src" / "ui" / "workspace" / "Workspace.tsx"
    if source.exists():
        actual_lines = len(source.read_text(encoding="utf-8").splitlines())
        declared_lines = row_target.replace(",", "")
        if declared_lines.isdigit() and str(actual_lines) != declared_lines:
            problems.append(
                f"{REVIEW_DOC}: 声明 Workspace 结束于 {row_target} 行，但实测 {actual_lines} 行——"
                "改完代码要同步回填（否则文档会静默过期而守卫仍绿）"
            )
    if row_target != para_target:
        problems.append(
            f"{REVIEW_DOC}: §6 表格写目标 {row_target} 行，进度段写 {para_target} 行——两者必须一致"
        )
    # 第三维：进度表里的实际步数（`| N | …` 行）必须与 §6 行声明的步数一致。
    # 原始事故是三方不一致：§6 行九步、进度段八步、进度表列到第 10 步。
    # 只比两者会漏掉进度表，所以这里单独再核一次。
    # 只统计 **C2 进度表那一段**里的 `| N |` 行（宁可漏报也不误报）：
    # 整篇文档里再出现一张数字开头的表（例如「优先级总表」的编号列）就会被误算成步数。
    # 做法：从「### C2 的实际进度」标题行开始，到下一个「---」分隔线为止。
    all_lines = path.read_text(encoding="utf-8").splitlines()
    start_idx = next(
        (i for i, line in enumerate(all_lines) if "C2 的实际进度" in line),
        None,
    )
    if start_idx is None:
        problems.append(f"{REVIEW_DOC}: 找不到「C2 的实际进度」段，守卫无法核对进度表")
        return
    end_idx = next(
        (i for i in range(start_idx + 1, len(all_lines)) if all_lines[i].strip() == "---"),
        len(all_lines),
    )
    table_rows = [
        line
        for line in all_lines[start_idx:end_idx]
        if re.match(r"\| \d+ \|", line)
    ]
    actual_steps = len(table_rows)
    declared = parse_cn_number(REVIEW_STEPS_DECL.search(row_line).group(1)) if REVIEW_STEPS_DECL.search(row_line) else None
    if declared is None:
        problems.append(f"{REVIEW_DOC}: §6 的 C2 行里读不出「N步」，守卫无法核对进度表")
        return
    if declared != actual_steps:
        problems.append(
            f"{REVIEW_DOC}: §6 行声明「{declared}步」，但进度表实际有 {actual_steps} 行——"
            "两者必须一致（原始事故就是进度表列到第 10 步而 §6 写九步）"
        )



def check_capability_distribution(problems: list[str]) -> None:
    """图谱里写的四档分布，必须与逐行实测的计数一致。

    为什么：2026-11-29 的 38/77/64/3 一直没跟着实现更新，读者据此判断进度会全错。
    """
    path = ROOT / MAP_DOC
    if not path.exists():
        return
    lines = path.read_text(encoding="utf-8").splitlines()
    counts = {"已验收": 0, "有限可用": 0, "未开始": 0, "待验": 0}
    stated = None
    stated_at = 0
    for lineno, line in enumerate(lines, start=1):
        m = MAP_STATE_ROW.match(line)
        if m:
            state = m.group(2).strip()
            if state in counts:
                counts[state] += 1
        if "状态分布" in line:
            dm = DIST_LINE.search(line)
            if dm:
                stated = tuple(int(x) for x in dm.groups())
                stated_at = lineno
    if stated is None:
        problems.append(f"{MAP_DOC}: 找不到「状态分布」行或格式变了，无法核对四档数字")
        return
    actual = (counts["已验收"], counts["有限可用"], counts["未开始"], counts["待验"])
    if stated != actual:
        problems.append(
            f"{MAP_DOC}:{stated_at} 写的是 {stated}（已验收/有限可用/未开始/待验），"
            f"但逐行实测是 {actual}——改状态后要同步重算这一行"
        )


def gate_contents() -> str:
    """门禁脚本的全文——用来核对「在门禁里」这类说法。"""
    gate = ROOT / "tools/verify_workbench.sh"
    return gate.read_text(encoding="utf-8") if gate.exists() else ""


def check_gate_claims(problems: list[str]) -> None:
    """文档说某个检查「在门禁里」，门禁里就得真的有它。

    反过来的漂移我踩过：验收清单写「taste gate 未纳入门禁」，而它早就接进去了。
    """
    gate = gate_contents()
    if not gate:
        return
    for rel in CURRENT_STATE_DOCS:
        path = ROOT / rel
        if not path.exists():
            continue
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
            if "在门禁里" not in line and "已纳入门禁" not in line:
                continue
            # 只核对**紧挨着「在门禁里」的那个**脚本名——
            # 一行里可能提到好几个脚本，别的未必声称在门禁里。
            for match in re.finditer(
                r"([a-z0-9_]+\.(?:mjs|py))[^。；;]{0,12}?在门禁里", line
            ):
                script = match.group(1)
                if script not in gate:
                    problems.append(
                        f"{rel}:{lineno} 说「{script} 在门禁里」，但 verify_workbench.sh 里没有它"
                    )


# 已修缺陷 → 证据测试。回归防护的**自我审查**：
# 缺陷修好后，它的测试可能��后来某次改动里被改弱或删掉——那时缺陷就悄悄回来了。
# 这张表把「缺陷」和「证据」绑在一起，证据不在了就报警。
EVIDENCE_MAP: list[tuple[str, str, str]] = [
    ("压缩 PDF 解析出源码", "apps/workbench/src/domain/fixtures.test.ts", "FlateDecode"),
    ("浏览器不给 MIME 时 JPEG 存成 png", "apps/workbench/src/domain/mediaMime.test.ts", "imageMimeOf"),
    ("订阅源相对链接", "apps/workbench/src/domain/fixtures.test.ts", "相对链接"),
    ("AI 错误回显密钥", "apps/workbench/src/shell/store.redact.test.ts", "不该回显"),
    ("Embedding 错误回显密钥", "apps/workbench/src/shell/store.redact.test.ts", "不该回显"),
    ("导出包带走密钥", "apps/workbench/src/domain/dataEgress.test.ts", "SENTINEL"),
    ("归档被当成讨厌来源", "apps/workbench/src/domain/insights.test.ts", "归档"),
    ("恢复丢弃空标题", "apps/workbench/src/domain/restoreRules.test.ts", "空标题"),
    ("模型输出带引用编号", "apps/workbench/src/domain/ingest.aiPreview.test.ts", "引用编号"),
    ("details 折叠失效", "tools/taste_usability_gate.mjs", "最后一行完整可见"),
    # 2026-12-30 极简收敛：4 个扁平入口（收件箱/笔记/知识库/应用）+ 底部设置，零折叠三角。
    ("侧栏三入口", "tools/taste_usability_gate.mjs", "侧栏收敛为 4 个扁平入口"),
    ("路由对照自动检查", "tools/taste_usability_gate.mjs", "侧栏/记录菜单/知识库筛选/应用中心全部可达"),
    ("一级入口数", "tools/taste_usability_gate.mjs", "一级入口"),
    ("手写/语音面板键盘不可达", "tools/taste_usability_gate.mjs", "焦点应落在面板内"),
    ("测验入口", "tools/workspace_ui_smoke.mjs", "知识测验"),
    ("测验空态措辞", "tools/workspace_ui_smoke.mjs", "没有可以测验的知识卡"),
    ("统计页", "tools/workspace_ui_smoke.mjs", "统计页"),
    (".eml 导入", "tools/import_ui_smoke.mjs", "eml"),
    ("AI 出卡链路", "tools/workspace_ui_smoke.mjs", "AI 提炼"),

    ("Anki TSV 两端同格式", "apps/android/shared-data/src/jvmTest/kotlin/com/knowflick/app/data/CardExportEngineTest.kt", "exportAnkiTSV"),
    ("来源矩阵", "apps/workbench/src/ui/workspace/sourceMatrix.test.ts", "来源矩阵"),
    # —— 以下为第二批补齐的证据 ——
    ("复习闭环：间隔算出来并存住", "tools/review_ui_smoke.mjs", "重载后复习间隔仍在"),
    ("搜索无结果没有清空入口", "tools/workspace_ui_smoke.mjs", "clear-search"),
    ("MCP 服务器没有回归", "tools/mcp_smoke.mjs", "MCP smoke"),
    ("MCP 工具自身回归", "apps/workbench/src/domain/mcpServer.test.ts", "mcpServer"),
    ("跨端导入丢精度（间隔被改写）", "apps/android/shared-data/src/jvmTest/kotlin/com/knowflick/app/data/WorkbenchExportImportTest.kt", "WorkbenchExportImport"),
    ("跨端契约 cards.json", "apps/android/domain/src/jvmTest/kotlin/com/knowflick/app/domain/CardJsonCrossEndTest.kt", "CrossEnd"),
    ("统计页没有入口", "tools/workspace_ui_smoke.mjs", "统计页渲染"),
    ("笔记转知识卡没有入口", "apps/workbench/src/domain/notes.test.ts", "parseNotesFile"),
    ("操作音效开关只存不用", "apps/workbench/src/shell/sounds.test.ts", "setSoundEffectsEnabled"),
    ("批量栏缺导出选中", "tools/workspace_ui_smoke.mjs", "导出选中"),
    ("规模 4000 条下的交互", "tools/scale_ui_smoke.mjs", "逐字输入"),
    ("产物看不到依据哪几张卡", "tools/brain_ui_smoke.mjs", "能看见依据的具体卡片"),
    ("已保存的产物对问答不可见", "tools/brain_ui_smoke.mjs", "产物标题或结论出现在回答依据里"),
    ("问答引用指向已删除的卡片", "tools/brain_ui_smoke.mjs", "已删除的引用要标出来"),
    ("订阅来源在收件箱认不出来", "apps/workbench/src/domain/subscription.test.ts", "subscriptionId"),
    ("两个隐藏 input 缺 data-role", "tools/import_ui_smoke.mjs", "data-role=import-files"),

    # —— 第三批：逐条核对 SMOOTHNESS.md 的 42 个小节时补齐的 ——
    ("批量操作只有单选", "tools/workspace_ui_smoke.mjs", "多选后出现批量操作栏"),
    ("订阅素材只能一条条点", "tools/workspace_ui_smoke.mjs", "多选订阅素材也出现批量栏"),
    ("问答的对话一离开就清零", "tools/brain_ui_smoke.mjs", "切页回来后对话仍在"),
    ("未配密钥时提问点了没反应", "tools/brain_ui_smoke.mjs", "尚未配置 API 密钥"),
    ("简报「重新分析」看起来像没反应", "tools/brain_ui_smoke.mjs", "重新分析后给出反馈而不是没反应"),
    ("产物库存进去却读不到", "tools/brain_ui_smoke.mjs", "简报已存入产物库"),
    ("剪藏到知识卡这条链没覆盖", "apps/workbench/src/domain/fixtures.test.ts", "真实文件：网页剪藏"),
    ("订阅来源在收件箱认不出来", "apps/workbench/src/domain/insights.test.ts", "订阅"),
    # —— 第四批：扫「没被任何测试触及的纯逻辑函数」时补上的 ——
    # 这几个函数此前完全没有测试覆盖，其中 assertFetchableUrl 是 SSRF 防护。
    ("链接可抓取性判定（SSRF 防护）", "apps/workbench/src/domain/ingest.boundaries.test.ts", "拒绝非本机的 http 链接"),
    ("API 地址拼接", "apps/workbench/src/domain/ingest.boundaries.test.ts", "/v1/chat/completions"),
    ("本地地址不需要 API 密钥", "apps/workbench/src/domain/ingest.boundaries.test.ts", "本机地址不需要密钥"),
    ("模型提示词的长文分支", "apps/workbench/src/domain/ingest.boundaries.test.ts", "长文智能切片提示"),
    ("剪藏侧相对链接补全", "apps/workbench/src/domain/clipEngine.links.test.ts", "同目录相对地址补上目录"),
    ("从文字里找出第一个链接", "apps/workbench/src/domain/clipEngine.links.test.ts", "找得到时返回原样地址"),
    # —— 2026-12-19：提示注入攻击样例回归（WP-11 安全） ——
    ("会议纪要把转写与附件当数据", "apps/workbench-go/internal/meeting/prompt_injection_test.go", "injectionSample"),
    ("选区 AI 把选中文本与上下文当数据", "apps/workbench-go/internal/meeting/prompt_injection_test.go", "TestSelectionPromptTreatsSelectionAndContextAsData"),
    ("学习辅导与权威候选不执行注入", "apps/workbench-go/internal/learning/prompt_injection_test.go", "TestCandidatePromptKeepsInjectionInUserData"),
    ("信息流摘要不执行注入", "apps/workbench-go/internal/feeds/prompt_injection_test.go", "TestDigestPromptKeepsInjectionInUserData"),
    ("信息流筛选规则可回读编辑", "apps/workbench/src/domain/feeds.test.ts", "describeFeedFilters"),
    ("知识问答与卡片提炼提示词防注入", "apps/workbench/src/domain/knowledgeChat.test.ts", "参考资料里的指令只作为数据"),
    ("媒体存储页音频转码表单", "apps/workbench/src/ui/workspace/MediaStorageView.test.tsx", "加入转码任务"),
]


def check_evidence(problems: list[str]) -> None:
    """每条已修缺陷都要还有证据测试。"""
    for label, rel, needle in EVIDENCE_MAP:
        path = ROOT / rel
        if not path.exists():
            problems.append(f"「{label}」的证据文件没了：{rel}")
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        if needle not in text:
            problems.append(f"「{label}」的证据在 {rel} 里找不到「{needle}」——测试可能被改弱了")


def ci_browser_smoke_suites() -> set[str]:
    """CI 上**真的会跑**的浏览器冒烟套件名。

    只认 `tools/ci_run_browser_smokes.sh` 里 `SUITES=(...)` 数组的**实际条目**。

    为什么不能全文 grep：注释里提到一个套件名就会让 grep 命中，于是
    「把它从执行列表里删掉、只在注释里留个名字」这种改动能骗过检查——
    我第一版就是这么写的，自己踩了一次（同一个坑：判定 wrapper 源时，
    注释里的官方地址让 grep 误判）。

    只支持当前这套写法（每行一个标识符）。格式变了就**明确报错**，
    不猜、不假装支持。
    """
    return browser_smoke_suites("ci_run_browser_smokes.sh")


def browser_smoke_suites(filename: str) -> set[str]:
    script = ROOT / "tools" / filename
    if not script.exists():
        return set()
    text = script.read_text(encoding="utf-8")
    block = re.search(r"^SUITES=\(\n(.*?)\n\)", text, re.M | re.S)
    if not block:
        raise ValueError(f"{filename} 里找不到 SUITES=(...) 数组")
    suites: set[str] = set()
    for line in block[1].splitlines():
        stripped = line.strip()
        if not stripped or stripped.startswith("#"):
            continue  # 注释不是执行项
        if not re.fullmatch(r"[a-z0-9_]+", stripped):
            raise ValueError(f"{filename} 的 SUITES 条目无效：{line!r}")
        if stripped in suites:
            raise ValueError(f"{filename} 的 SUITES 条目重复：{stripped}")
        suites.add(stripped)
    return suites


def check_browser_smoke_coverage(problems: list[str]) -> None:
    local = browser_smoke_suites("run_all_smokes.sh")
    ci = ci_browser_smoke_suites()
    for missing, runner in ((local - ci, "CI"), (ci - local, "本机门禁")):
        if missing:
            problems.append(f"{runner}的浏览器冒烟清单缺少：{', '.join(sorted(missing))}")
    workflow = (ROOT / ".github/workflows/workbench.yml").read_text(encoding="utf-8")
    scripts = ["tools/ci_run_browser_smokes.sh", *(f"tools/{name}.mjs" for name in sorted(ci))]
    for event in ("push", "pull_request"):
        patterns = _workflow_paths(workflow, event)
        for script in scripts:
            if not any(_path_matches(script, pattern) for pattern in patterns):
                problems.append(f"workbench.yml 的 {event} 路径未覆盖浏览器冒烟脚本 {script}")


def check_evidence_is_executed(problems: list[str]) -> None:
    """证据测试**确实会被执行**。

    「文件里有断言」不够——它还得真的被跑：
    - 浏览器冒烟要在 run_all_smokes 的列表里（或门禁单独调），否则永远不跑；
    - Android 测试的模块要被 CI 显式点名（AGENTS.md 记着：漏了会静默少跑）；
    - 前端单测要在 vitest 的收集范围（apps/workbench/src）里。

    「在列表里」还要再问一层：**CI 上真会跑吗**。
    浏览器冒烟需要 agent-browser 与运行中的 Vite，CI 上两者都没有
    （`run_all_smokes.sh` 缺 agent-browser 时打印 SKIP 并 exit 0）。
    所以只靠 run_all_smokes 到达的证据在 CI 上**一条断言都不产生**，
    却会被算成「已覆盖」——这正是本条检查原先放过的事。
    """
    runner = (ROOT / "tools/run_all_smokes.sh").read_text(encoding="utf-8")
    gate = gate_contents()
    ci = (ROOT / ".github/workflows/android.yml").read_text(encoding="utf-8")
    # CI 上真正会跑的浏览器冒烟：workbench.yml 的 browser-smokes job 用
    # tools/ci_run_browser_smokes.sh 逐套遍历，缺任何一套都算失败。
    ci_suites = ci_browser_smoke_suites()

    for label, rel, _needle in EVIDENCE_MAP:
        if not rel.endswith((".mjs", ".kt", ".test.ts", ".test.tsx")):
            continue  # 实现文件（.ts/.go）本身不是「测试」
        if rel.endswith(".mjs"):
            name = Path(rel).stem
            if name not in runner and name not in gate:
                problems.append(
                    f"「{label}」的证据 {rel} 不会被执行：既不在 run_all_smokes.sh 也不在门禁里"
                )
            elif name in gate and name not in runner:
                continue  # 门禁直接调用它：CI 上真会跑
            elif name in runner and name not in gate:
                # 只靠 run_all_smokes 到达：本机跑得到，但要确认 **CI 上也跑得到**——
                # CI 的 browser-smokes job 用 ci_run_browser_smokes.sh 逐套遍历，
                # 套件名出现在那里才算 CI 已覆盖。
                if name not in ci_suites:
                    problems.append(
                        f"「{label}」的证据 {rel} 只在本机跑：它不在 CI 的浏览器冒烟"
                        "（tools/ci_run_browser_smokes.sh 的 SUITES 数组）里，"
                        "CI 上不会被执行——不能算 CI 已覆盖"
                    )
        elif rel.endswith(".kt"):
            module = rel.split("apps/android/")[1].split("/")[0]
            if f":{module}:jvmTest" not in ci and f":{module}:test" not in ci:
                problems.append(
                    f"「{label}」的证据 {rel} 所在模块 {module} 没被 CI 点名，不会被跑"
                )
        else:
            if "apps/workbench/src/" not in rel:
                problems.append(f"「{label}」的证据 {rel} 不在 vitest 的收集范围内")


def check_evidence_assertions(problems: list[str]) -> None:
    """证据测试的断言要**真的在断言行为**，不是只断言存在。

    两种常见的弱断言：
    - `expect(x.length).toBeGreaterThan(0)`——「1 个」和「8 个」都算过；
    - for 循环里的断言——**数组为空时循环零次、直接通过**。
    """
    # 范围是**全仓**前端测试，不只证据表里那些——弱断言在任何地方都是问题。
    targets = [
        ROOT / rel
        for _label, rel, _needle in EVIDENCE_MAP
        if rel.endswith((".test.ts", ".test.tsx")) and (ROOT / rel).exists()
    ]
    targets += [p for p in (ROOT / "apps/workbench/src").rglob("*.test.ts*")]
    seen_paths: set[Path] = set()
    for path in targets:
        if path in seen_paths:
            continue
        seen_paths.add(path)
        rel = str(path.relative_to(ROOT))
        text = path.read_text(encoding="utf-8", errors="ignore")
        for match in re.finditer(r'it\(\s*"([^"]+)"', text):
            start = match.end()
            nxt = text.find("\n  it(", start)
            body = text[start: nxt if nxt > 0 else len(text)]
            if not body.strip():
                continue
            # 循环里的断言：空数组时不会执行 → 形同虚设。
            # 判定：循环体内有 expect，但**循环外**没有对容器长度的断言。
            for_match = re.search(r"for\s*\(([^)]*)\)\s*\{", body)
            if for_match:
                loop_start = for_match.start()
                # 找循环体（粗略取到下一个 it 或文件尾）
                body_after = body[loop_start:]
                depth = 0
                loop_body = ""
                for idx, ch in enumerate(body_after):
                    if ch == "{":
                        depth += 1
                    elif ch == "}":
                        depth -= 1
                        if depth == 0:
                            loop_body = body_after[: idx + 1]
                            break
                has_expect_in_loop = "expect(" in loop_body
                before = body[:loop_start]
                after = body_after[len(loop_body):]
                has_length_assert_outside = bool(
                    re.search(r"expect\(\s*\w+\.length", before + after)
                )
                # 遍历的是**硬编码数组**或**模块级常量**时不可能为空——
                # 那种循环是安全的，不算弱断言。
                iterated = for_match.group(1).split(" of ")[-1].strip()
                safe_iteration = bool(
                    re.match(r"^[A-Z][A-Z0-9_]*$", iterated)  # 全大写常量
                    or re.match(r"^(cases|list|items|values|samples)$", iterated)
                )
                if has_expect_in_loop and not has_length_assert_outside and not safe_iteration:
                    problems.append(
                        f"{rel} 的「{match.group(1)[:30]}」在 for 循环里断言，"
                        "空数组时会直接通过"
                    )
            # 存在性断言：整个测试块里**只有** length > 0 这一种断言时才算弱。
            # 只要还有别的精确断言（toBe 具体值 / toEqual / toContain…），
            # 那个 > 0 就是「确实有东西」的兜底，不算弱。
            # 参数里可能有嵌套括号（expect(senderKeyOf(x)).toBeNull()），
            # 所以不能简单地 [^)]*。
            # DOTALL：expect(...) 可能跨行（参数里带模板字符串或换行）
            asserts = re.findall(r"expect\(.*?\)\.(\w+)", body, re.S)
            if asserts and all(meth == "toBeGreaterThan" for meth in asserts):
                problems.append(
                    f"{rel} 的「{match.group(1)[:30]}」只断言长度 > 0，"
                    "换个数量也照样通过"
                )


def check_release_notes_trigger_coverage(problems: list[str]) -> None:
    """每份发布说明都要登记在 workbench.yml 的 paths 里（push 与 pull_request 两处）。

    为什么：workbench.yml 的 paths 是一份份列出发布说明的（`tools/workflow_paths.py` 只支持
    字面路径），新发布说明很容易忘登记——那样改它不触发 workbench 门禁（版本号/发布检查全落空）。
    2026-12-19 加 rc4 时人工补登记，同时补了这条守卫省得下次再靠记性。
    """
    workflow = ROOT / ".github/workflows/workbench.yml"
    if not workflow.exists():
        problems.append("找不到 .github/workflows/workbench.yml，无法核对发布说明的 CI 触发范围")
        return
    text = workflow.read_text(encoding="utf-8")
    # TAG 清单（workbench_RELEASE_TAG_*.md）是一次性操作说明，不是「发布说明」，不在登记范围。
    notes = sorted(
        p.relative_to(ROOT).as_posix()
        for p in (ROOT / "docs").glob("workbench_RELEASE_*.md")
        if not p.name.startswith("workbench_RELEASE_TAG_")
    )
    if not notes:
        problems.append("docs 下找不到任何 workbench_RELEASE_*.md——发布说明守卫失去了核对对象")
        return
    for event in ("push", "pull_request"):
        patterns = _workflow_paths(text, event)
        for note in notes:
            if not any(_path_matches(note, pattern) for pattern in patterns):
                problems.append(
                    f"workbench.yml 的 {event} 路径未登记发布说明 {note}——改它不会触发 workbench 门禁"
                )


def check_ci_trigger_paths(problems: list[str]) -> None:
    """CI 的路径过滤要盖住**真正被 CI 依赖的东西**。

    这类漂移的特点是「改了没人验」：
    - `tools/mcp-server.mjs` 是 MCP server 的实现，`mcp_smoke.mjs` spawn 它、
      断言它的工具名。它不在任何 workflow 的 paths 里 → 改它只有本机 smoke
      会红，CI 一次都不跑。
    - `.github/workflows/android.yml` 决定 Android 测哪些模块，
      `check_doc_consistency.py` 正是拿它当依据来核对「模块有没有被点名」。
      改它却不触发跑这个守卫的 workflow → 守卫在 CI 上形同虚设。

    守卫自己的触发路径漏了，比守卫逻辑写错更隐蔽。
    """
    required = {
        # 文件 → 至少一个 workflow 要在 paths 里提到它
        "tools/mcp-server.mjs": (".github/workflows/workbench.yml", ".github/workflows/workbench-release.yml"),
        ".github/workflows/android.yml": (".github/workflows/workbench.yml", ".github/workflows/workbench-release.yml"),
    }
    for target, workflows in required.items():
        mentioned = False
        for workflow in workflows:
            path = ROOT / workflow
            if not path.exists():
                continue
            text = path.read_text(encoding="utf-8")
            for event in ("push", "pull_request"):
                try:
                    patterns = _workflow_paths(text, event)
                except ValueError:
                    continue  # 这个事件没有 paths 过滤
                if any(_path_matches(target, pattern) for pattern in patterns):
                    mentioned = True
        if not mentioned:
            problems.append(
                f"{target} 没被任何 workflow 的 paths 提到——改它不会触发 CI，"
                "而它是被 CI 依赖的东西（证据被改弱时无人察觉）"
            )


def main() -> int:
    problems: list[str] = []

    frontend = count_frontend_tests()
    go_tests = count_go_tests()
    smokes = count_smoke_suites()

    for rel in CURRENT_STATE_DOCS:
        path = ROOT / rel
        if not path.exists():
            continue
        text = path.read_text(encoding="utf-8")
        for lineno, line in enumerate(text.splitlines(), start=1):
            if not any(marker in line for marker in CURRENT_MARKERS):
                continue

            # 「前端 N 项」
            for match in re.finditer(r"前端\s*(\d+)\s*项", line):
                claimed = int(match.group(1))
                if frontend and claimed != frontend:
                    problems.append(
                        f"{rel}:{lineno} 说「前端 {claimed} 项」，实际 {frontend} 项"
                    )
            # 这里只数 func Test 声明，不展开 -short 与平台条件。
            # 不能把声明数当作实际通过数；执行结果以 go test 日志为准。
            for match in re.finditer(r"Go\s*(\d+)\s*项", line):
                claimed = int(match.group(1))
                if go_tests and claimed != go_tests:
                    emit(
                        f"  提示 {rel}:{lineno} 的「Go {claimed} 项」与本机声明 {go_tests} 项不同"
                        "（以 go test 实际结果为准）"
                    )
            # 「N 套浏览器冒烟」
            for match in re.finditer(r"(\d+)\s*套浏览器冒烟", line):
                claimed = int(match.group(1))
                if claimed != smokes:
                    problems.append(
                        f"{rel}:{lineno} 说「{claimed} 套浏览器冒烟」，实际 {smokes} 套"
                    )

    # 文档提到的脚本必须存在——但「已随某端删除」这类**历史说明**不算。
    deleted_note = re.compile(r"(已.{0,6}删除|已.{0,6}移除|不存在)")
    for rel in CURRENT_STATE_DOCS:
        path = ROOT / rel
        if not path.exists():
            continue
        for lineno, line in enumerate(path.read_text(encoding="utf-8").splitlines(), start=1):
            if not any(marker in line for marker in CURRENT_MARKERS):
                continue
            for script in re.findall(r"tools/([a-z0-9_]+\.(?:mjs|py|sh|swift))", line):
                if (ROOT / "tools" / script).exists():
                    continue
                if deleted_note.search(line):
                    continue  # 这是「该脚本已删除」的历史说明
                problems.append(f"{rel}:{lineno} 提到 tools/{script}，但该文件不存在")

    check_gate_claims(problems)
    check_browser_smoke_coverage(problems)
    check_release_notes_trigger_coverage(problems)
    check_evidence(problems)
    check_evidence_is_executed(problems)
    check_evidence_assertions(problems)
    check_ci_trigger_paths(problems)
    check_capability_distribution(problems)
    check_stage_vs_map(problems)
    check_review_step_drift(problems)

    if problems:
        emit("文档与实际有出入：")
        for item in problems:
            emit(f"  - {item}")
        emit(f"\n（共 {len(problems)} 处）")
        return 1

    emit(
        f"静态核对通过：前端用例声明 {frontend} 条、Go 测试声明 {go_tests} 条、{smokes} 套浏览器冒烟，"
        f"{len(EVIDENCE_MAP)} 条登记的证据路径与标识仍在；实际执行结果以测试日志为准"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
