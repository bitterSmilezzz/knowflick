#!/usr/bin/env python3
"""核对「当前状态」类文档里引用的仓库文件路径是否真实存在。

背景：Rust 壳在 ADR-0042 整体删除之后，一批「描述当前状态」的文档仍把
`notes.rs`、`db.rs`、`src-tauri/src/backup_r4.rs` 当作**现行实现的证据**引用。
读者按它去仓库里找，什么都找不到——这是**伪证据**：不是「过时」，是**假的**。
证据分级是本仓的硬规则（见 docs/product/POST_MIGRATION_CHARTER.md 第一节第 2 条），
所以这类漂移必须有人守。

比「扫关键词找 Rust」更结实的口径是**存在性**：文档引用的仓库文件必须真的在仓库里。
这样任何一次删除、搬移、改名造成的引用腐化都会当场报红，不限于 Rust 这一种。

判定口径（宁可漏报也不误报——误报的守卫会被直接关掉，等于没有）：
1. 只取**反引号**包裹、以仓库顶层目录开头（apps/ tools/ docs/ shared/ .github/
   packaging/）且带**文件后缀**的片段。像 `domain/note.ts`、`tools/list` 这种
   相对简写与协议方法名不查——它们的口径不唯一，判不准。
2. 依次相对仓库根、相对文档所在目录、相对已知子根解析；任一命中即通过。
3. 解析不到、且不在「已知确实不存在」白名单里的，报红。白名单每条都要写明依据。

范围只管**描述当前状态的文档**。ADR 是决策记录、验收与发布记录是「当时的事实」，
里面出现已删除的路径是对的——改写它们等于篡改历史。

退出码 0 = 全部可解析；1 = 有解析不到的引用。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent

sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 仓库顶层目录。只有以这些开头的片段才当路径候选——相对简写（domain/note.ts）
# 与协议方法名（tools/list）口径不唯一，判不准就不判。
TOP_DIRS = ("apps/", "tools/", "docs/", "shared/", ".github/", "packaging/")

# Rust 壳时代的目录名：ADR-0042 已整棵删除。它不在仓库顶层，但文档里
# 「src-tauri/src/db.rs」这种写法正是把已删实现当现行证据——必须查。
DELETED_TREE_PREFIXES = ("src-tauri/",)

# 根级的 Rust 构建文件（ADR-0042 已删）。同样要查。
ROOT_RUST_FILES = ("Cargo.toml", "Cargo.lock")

# 文件后缀。目录（无后缀）不查：文档里常写 apps/mac/ 这类路径，
# 目录的删除与改名的判重不如文件可靠，白名单噪音大。
FILE_SUFFIXES = (
    ".ts", ".tsx", ".go", ".md", ".sh", ".py", ".mjs", ".cjs", ".json", ".yml",
    ".yaml", ".css", ".html", ".rs", ".kt", ".kts", ".toml", ".plist", ".icns",
    ".ico", ".png", ".webp", ".jpg", ".zip", ".txt", ".db", ".sqlite", ".lock",
    ".xml", ".eml", ".pdf", ".sql", ".mod", ".sum", ".config", ".swift", ".js",
)

# 相对路径的候选解析根。
SUBROOTS = ("", "apps/workbench", "apps/workbench-go", "apps/android", "docs")

# 确实不存在、且文档以历史口吻提及的路径。白名单必须写清依据，不接受「大概」。
ALLOWED_ABSENT = (
    # ADR-0002：Swift/macOS 桌面端已删，不恢复。
    ("apps/mac/", "ADR-0002 已删除 Swift 桌面端，不恢复"),
    # 计划中才写、此刻尚未落地的文档（发布动作里点名的目标文件）。
    ("docs/workbench_RELEASE_0.9.0.md", "GA_PLAN 发布动作里计划待写的发布记录"),
)

# 不检查的文档：纯历史记录。它们讲的是「当时的事实」，
# 里面的路径当时存在，现在不存在是对的——改写它们等于篡改历史。
SKIP_DOCS = (
    "docs/adr/",
    "docs/audits/",
    "docs/code-review/",
    "docs/windows-route/",
    "docs/product/ACCEPTANCE_RUN.md",
    "docs/SMOOTHNESS.md",
    "docs/PRODUCT_REDIRECT_2026-10-18.md",
    "docs/FULL_SWEEP_2026-09-11.md",
    "docs/PROJECT_ANALYSIS.md",
    "docs/PROJECT_REVALIDATION_2026-09-09.md",
    "docs/PROJECT_HEALTH_2026-09-22.md",
    "docs/NOTES_HANDWRITING_VOICE.md",
    "docs/EMAIL_INTEGRATION.md",
    "docs/CLIP_INGEST_DESIGN_2026-10.md",
    "docs/KNOWLEDGE_SYSTEM_ROADMAP_2026-09.md",
    "docs/ROADMAP_M1_TO_M4.md",
    "docs/WORKBENCH_VALIDATION_ROUND",
    "docs/WORKBENCH_CI_VALIDATION_",
    "docs/MAC_",
    "docs/ANDROID_",
    "docs/workbench_RELEASE_0.1.0.md",
    "docs/WORKSPACE_UI_REPAIR_2026-10-19.md",
    "docs/UI_DESIGN_SPEC_2026-10-19.md",
    "docs/UI_REDESIGN_RESULT_2026-10-19.md",
    "docs/UI_REFINEMENT.md",
    "docs/MAC_INTERACTION_SIMPLIFICATION.md",
    "docs/OPTIMIZATION_",
    "docs/DEEP_REFINEMENT.md",
    "docs/FEATURE_COMPLETION_TRACKER_2026-10-19.md",
    "docs/LEARNING_WORKSPACE.md",
    "docs/DATA_MODEL_SECOND_BRAIN.md",
    "docs/SOURCE_INSIGHTS.md",
    "docs/I18N_GLOSSARY.md",
    "docs/PLUGIN_SPECIFICATION.md",
    "docs/STATUS_2026-09-14.md",
    "docs/TECH_SELECTION_MEMORY_2026-10.md",
    "docs/UI_TASTE_USABILITY_2026-10-20.md",
)


def scanned_files() -> list[Path]:
    files = [ROOT / "README.md", ROOT / "CONTEXT.md", ROOT / "AGENTS.md"]
    for path in sorted((ROOT / "docs").rglob("*.md")):
        rel = path.relative_to(ROOT).as_posix()
        if any(rel.startswith(prefix) or prefix in rel for prefix in SKIP_DOCS):
            continue
        files.append(path)
    return files


CODE_FENCE = re.compile(r"```.*?```", re.S)
BACKTICK = re.compile(r"`([^`\n]+)`")
# 片段里出现这些字符就不是路径（是命令、占位符或带参说明）。
NOT_A_PATH = re.compile(r"""[\s<>{}()|=$#*?!^~,;'"]""")


def is_path_candidate(token: str) -> bool:
    if NOT_A_PATH.search(token):
        return False
    if token.startswith(("http://", "https://", "mailto:", "/")):
        return False
    if ":" in token:  # C:\... 或 go:embed
        return False
    if "…" in token or "..." in token:  # 省略号占位
        return False
    if token in ROOT_RUST_FILES:
        return True
    if "/" not in token:
        # 裸文件名只查 .rs：Rust 迁走后，现状类文档里任何 .rs 引用都是历史残留。
        return token.endswith(".rs")
    if not (token.startswith(TOP_DIRS) or token.startswith(DELETED_TREE_PREFIXES)):
        return False
    if not token.endswith(FILE_SUFFIXES):
        return False
    return True


def resolves(token: str, doc_dir: Path) -> bool:
    if token in ROOT_RUST_FILES or "/" not in token:
        return (ROOT / token).exists()
    for root in SUBROOTS:
        base = ROOT / root if root else ROOT
        if (base / token).exists():
            return True
    return (doc_dir / token).exists()


# 同一句里声明「这东西已经没了」的，指向不存在的路径是对的——
# 例如「不再有 src-tauri/tauri.conf.json」。放行它，但**不**放行
# 「Rust 的 db.rs 已有素材、卡片、产物」这种把已删实现当现行证据的写法。
DELETED_MARKERS = ("已删除", "不再有", "已随", "已移除", "已废弃", "ADR-0042", "ADR-0002", "不恢复")


def stated_deleted(context: str) -> bool:
    return any(marker in context for marker in DELETED_MARKERS)


def allowed_absent(token: str) -> str | None:
    for prefix, reason in ALLOWED_ABSENT:
        if token == prefix.rstrip("/") or token.startswith(prefix):
            return reason
    return None


def collect_problems(files: list[Path]) -> list[tuple[str, int, str]]:
    problems: list[tuple[str, int, str]] = []
    for path in files:
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        try:
            rel = path.relative_to(ROOT).as_posix()
        except ValueError:
            # 仓库外的临时文件（反向测试用）：按绝对路径标记即可。
            rel = path.as_posix()
        stripped = CODE_FENCE.sub("", text)
        for match in BACKTICK.finditer(stripped):
            token = match.group(1).strip()
            if not is_path_candidate(token):
                continue
            if resolves(token, path.parent):
                continue
            if allowed_absent(token):
                continue
            start = stripped.rfind("\n", 0, match.start()) + 1
            end = stripped.find("\n", match.end())
            if end == -1:
                end = len(stripped)
            context = stripped[start:end]
            if stated_deleted(context):
                continue
            line = stripped[: match.start()].count("\n") + 1
            problems.append((rel, line, token))
    return problems


def main() -> int:
    files = scanned_files()
    problems = collect_problems(files)
    if not problems:
        emit(f"文档路径核对通过：{len(files)} 份文档，引用的仓库路径全部可解析。")
        return 0
    emit(f"文档里有 {len(problems)} 处引用指向仓库中不存在的文件：")
    for rel, line, token in problems:
        emit(f"  {rel}:{line}  {token}")
    emit("修法：改成真实路径；若确实是被删除的历史实现，改写措辞或在白名单登记依据。")
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
