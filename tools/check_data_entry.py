#!/usr/bin/env python3
"""守「桥接门面」与「领域组合层」的职责边界（批 2-C3）。

为什么需要这条：界面层有两个数据入口——
  `shell/store.ts`（198 个导出）是**命令级桥接门面**，与 Go 服务方法一一对应；
  `ui/workspace/repository.ts`（47 个导出）是**领域组合层**，把多个命令拼成一次业务动作。
实测 60 个界面文件直接 import store、13 个走 repository。两者各有其位，不是重复实现
（同名导出重叠 0），但**没有任何守卫**防住「同一个业务动作两边各写一份」。

口径（宁可漏报也不误报）：
1. 只查一件事：界面层有没有**直接**调用「组合级」命令——即那些在 repository 里
   已被包装成业务动作的底层命令。直接调它们等于绕开领域层，读/写规则会分叉。
2. 只认 REPOSITORY_ONLY 里显式登记的符号，不靠文件名或正则猜语义。
3. 允许的例外必须显式登记并写明依据。

退出码 0 = 没有绕开；1 = 有界面文件直接调用了领域层已包装的命令。
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

SRC = ROOT / "apps" / "workbench" / "src"
UI_DIR = SRC / "ui"
STORE_MODULE = SRC / "shell" / "store.ts"

# 这些底层命令已经被 repository 包装成业务动作，界面**不应该**再直接调用。
# 只登记有明确业务语义的（读/写配对、必须成套使用的那种）。
REPOSITORY_ONLY = {
    "dbSaveMaterial": "storeMaterial 负责「落盘 + 派生索引」成套语义",
    "dbUpsertCard": "storeCard 负责版本与冲突处理，直接调会跳过版本检查",
    "noteUpsert": "repository 的写入路径统一处理修订与冲突，直接调会绕过",
    "kbAddNote": "知识库成员关系要成套维护（含恢复），见 kbRestoreMembership",
    "noteDelete": "删除要与墓碑/索引同步，repository 里是一步业务动作",
}

# 允许直接调用的界面文件（每处写明依据）。
ALLOWED = {
    "ui/workspace/repository/workspace.ts": "领域仓储层（工作台/卡片/素材/产物）",
    "ui/workspace/repository/notes.ts": "领域仓储层（笔记/知识库/成员关系）",
    "ui/workspace/Workspace.tsx": "壳层聚合入口；后续步骤会逐步收敛（见 C3 计划）",
}
# 仍从 shell/store 取 inShell 的文件：**应当为空**。加一条等于承认有人又把平台判定
# 塞回命令门面，必须写明为什么暂时不能改。基线 0——C3 第一批已把 30 个文件迁到 shell/platform。
INSHELL_FROM_STORE_ALLOWED: dict[str, str] = {}

# 已搬到 `shell/platform.ts` 的**平台能力**（不是数据访问）——界面不许再从命令门面取。
# 加符号时同时问：它是「平台事实/能力」还是「读写数据」？只有前者该在这里。
PLATFORM_ONLY_SYMBOLS: tuple[str, ...] = ("inShell", "openExternalUrl")

# 仍直接 import store 的**生产**界面文件（不含 *.test.*）。
#
# 用逐文件白名单而不是只记一个数字：只记总数的话，「删掉一个合规文件、同时加一个违规文件」
# 总数不变，守卫照样绿——白名单才能指认是谁新增的，并且每迁一批就实际缩短一条。
# 这批 43 个里含 repository.ts / model.ts 这类**本来就该直连**的领域层文件；
# 真正待迁的是那些为了问一句「是不是壳里」或调一两个底层命令而 import 整个门面的视图组件。
STORE_IMPORT_ALLOWED: dict[str, str] = {
    "ui/BrainViews.tsx": "待迁（C3 后续批次）",
    "ui/workspace/ArtifactsView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/AsrModelPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/AttachmentIndexPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/CreativeView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/DisplacedRevisionsPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/EntryInspector.tsx": "待迁（C3 后续批次）",
    "ui/workspace/GoalsView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/LocalEmbedPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/LocalGraphPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/MailDigestSources.tsx": "待迁（C3 后续批次）",
    "ui/workspace/MailboxView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/McpGrantPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/NoteAliasesPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/NoteFilterPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/NoteTypesPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/NotesView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/OCRBackfillPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/OCRPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/ProfileGovernanceView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/ProjectsView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/PropertySchemaPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/PropertyValuesPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/ReviewFactsView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/SettingsPage.tsx": "待迁（C3 后续批次）",
    "ui/workspace/SnapshotPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/SnapshotUsagePanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/SourceInsightPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/StatsView.tsx": "待迁（C3 后续批次）",
    "ui/workspace/TagTreePanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/VerificationPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/ViewsPanel.tsx": "待迁（C3 后续批次）",
    "ui/workspace/Workspace.tsx": "待迁（C3 后续批次）",
    "ui/workspace/WorkspaceSettings.tsx": "待迁（C3 后续批次）",
    "ui/workspace/attachment.ts": "待迁（C3 后续批次）",
    "ui/workspace/backupCollect.ts": "待迁（C3 后续批次）",
    "ui/workspace/backupRestore.ts": "待迁（C3 后续批次）",
    "ui/workspace/batchArchive.ts": "待迁（C3 后续批次）",
    "ui/workspace/model.ts": "待迁（C3 后续批次）",
    "ui/workspace/repository/workspace.ts": "领域仓储层（工作台/卡片/素材/产物）",
    "ui/workspace/repository/notes.ts": "领域仓储层（笔记/知识库/成员关系）",
    "ui/workspace/repository/feeds.ts": "领域仓储层（信息流）",
    "ui/workspace/repository/learning.ts": "领域仓储层（备考/题库/模考）",
    "ui/workspace/repository/media.ts": "领域仓储层（会议/媒体/录音/碎片）",
    "ui/workspace/useAttachmentMatch.ts": "待迁（C3 后续批次）",
    "ui/workspace/useSearchHistory.ts": "待迁（C3 后续批次）",
}
# 基线数字必须等于白名单条数——两者不一致说明有人改了其中一边。
STORE_IMPORT_BASELINE = len(STORE_IMPORT_ALLOWED)



def ui_production_files() -> list[Path]:
    """界面层里参与运行的文件（不含测试）。"""
    out: list[Path] = []
    for pattern in ("*.ts", "*.tsx"):
        for path in sorted(UI_DIR.rglob(pattern)):
            if path.name.endswith(".test.ts") or path.name.endswith(".test.tsx"):
                continue
            out.append(path)
    return out


def check_inshell_from_store() -> list[str]:
    # inShell() 是平台事实（是否跑在桌面壳里），已搬到 shell/platform。
    # 再从命令门面取它，等于把 C3 刚理顺的边界又糊回去。
    #
    # **范围是整个 src，不只是 ui/**：第一版只扫 ui/，于是 domain/embeddingEngine.ts 与
    # shell/crashReporter.ts 两处回流全靠 tsc 撞出来（它们一个在多行 import 块里、
    # 一个写 "./store"，按路径字面量 grep 都查不到）。
    # 两种写法都要认："./store"（同目录）与 "../shell/store"（跨目录）。
    found: list[str] = []
    store_import = re.compile(
        r'import\s+\{([^}]*)\}\s+from\s+"(\./store|\.\./(?:\.\./)*shell/store)"', re.S,
    )
    for path in sorted(SRC.rglob("*.ts")) + sorted(SRC.rglob("*.tsx")):
        if ".test." in path.name:
            continue
        rel = path.relative_to(SRC).as_posix()
        if rel in INSHELL_FROM_STORE_ALLOWED:
            continue
        text = path.read_text(encoding="utf-8")
        for m in store_import.finditer(text):
            names = [n.strip() for n in m.group(1).split(",")]
            hit = [s for s in PLATFORM_ONLY_SYMBOLS if s in names]
            if hit:
                found.append(
                    rel
                    + " 从 shell/store 取 "
                    + "/".join(hit)
                    + "——它们是平台事实/能力，请改成 from shell/platform"
                )
    return found


def check_store_import_baseline() -> list[str]:
    # 直接 import store 的生产文件只能减少：新增的那个必须报红并点名。
    pattern = re.compile(r'from\s+"(?:\.\./)+shell/store"')
    actual = [
        p.relative_to(ROOT / "apps" / "workbench" / "src").as_posix()
        for p in ui_production_files()
        if pattern.search(p.read_text(encoding="utf-8"))
    ]
    extra = [f for f in actual if f not in STORE_IMPORT_ALLOWED]
    gone = [f for f in STORE_IMPORT_ALLOWED if f not in actual]
    problems: list[str] = []
    if extra:
        problems.append(
            "新增了直接 import store 的生产界面文件（只允许走 repository）："
            + "、".join(extra[:6])
        )
    if gone:
        problems.append(
            "这些文件已不再 import store，白名单要同步删掉（基线只能缩短）："
            + "、".join(gone[:6])
        )
    return problems

def main() -> int:
    if not UI_DIR.exists():
        emit("找不到 apps/workbench/src/ui——路径变了，先修守卫")
        return 1
    problems: list[str] = []
    for path in sorted(UI_DIR.rglob("*.ts")) + sorted(UI_DIR.rglob("*.tsx")):
        if path.name.endswith(".test.ts") or path.name.endswith(".test.tsx"):
            continue
        rel = path.relative_to(ROOT / "apps" / "workbench" / "src").as_posix()
        if rel in ALLOWED:
            continue
        text = path.read_text(encoding="utf-8")
        # 只认「直接调用」形态：symbol(  —— import 本身不算。
        for symbol, why in REPOSITORY_ONLY.items():
            if re.search(rf"\b{symbol}\s*\(", text):
                problems.append(f"{rel} 直接调用了 {symbol}，绕开领域层（{why}）")
    problems.extend(check_inshell_from_store())
    problems.extend(check_store_import_baseline())
    if problems:
        emit("界面绕过领域层（同一个业务动作两边各写一份，规则会分叉）：")
        for item in problems:
            emit(f"  - {item}")
        return 1
    emit(f"界面层没有绕开领域层：{len(REPOSITORY_ONLY)} 条已包装命令都没有被直接调用")
    emit(f"平台能力（{"/".join(PLATFORM_ONLY_SYMBOLS)}）已全部从 shell/platform 取；仍直接 import store 的生产文件 = {len(STORE_IMPORT_ALLOWED)}（只能降）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
