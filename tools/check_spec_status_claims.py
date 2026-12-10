#!/usr/bin/env python3
"""规格开头的「整体状态」不能与代码事实相反。

为什么需要（2026-12-10 实测）：
  · `docs/product/specs/P2-STRUCTURE-SPEC.md` 开头写「代码里除已有基础外**都还没有做**」，
    但 P2 的七个 WP 全都有实现与用例：`note_properties`/`note_views`/`note_aliases`/`tags`/
    `note_types`/`content_verifications` 等表都在 `schema.go`，library 层 42 个用例；
  · 同一份规格的**正文**里却写着「已落地」「部分落地」——开头与正文自相矛盾。
  上一轮已踩过同类（P3-3 写「尚未开工」而实际早已落地），两处都导致同一个后果：
  **读规格的人会把已完成的工作当成待开工，也会把本该开工的当成阻塞**。

判据（宁可漏报也不误报）：
  · 只认「整体否定」的说法（都还没有做 / 尚未实现 / 尚未开工 / 未落地…），
    且必须出现在**文件开头 40 行**（整体状态通常写在那里）；
  · 只有当同一份规格的 **WP 编号**（如 P2-1、P3-3）能在代码里找到对应实现线索时才算矛盾——
    线索是一张与该 WP 主题相关的表名，或一个同名服务文件；
  · 找不到线索时不报红：那可能是真的没做，或线索命名不同。

证明什么：规格开头的整体否定语与代码里可辨识的实现不同时成立。
不能证明什么：不判断实现是否真的可用（那是用例与验收的事）；
不覆盖正文中间零散写错的状态句。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

SPECS = ROOT / "docs" / "product" / "specs"
SCHEMA = ROOT / "apps" / "workbench-go" / "internal" / "library" / "schema.go"
GO_DIR = ROOT / "apps" / "workbench-go"

# 整体否定的说法。
BLANKET = (
    "都还没有做",
    "都还没有实现",
    "尚未实现",
    "尚未开工",
    "全部未实现",
    "均未实现",
)

# WP 主题词 → 该主题在代码里的线索（表名片段或服务文件名片段）。
# 只登记「确实能对应上」的，不追求覆盖全部。
THEME_CLUES = {
    "属性": ("note_properties", "property_service"),
    "视图": ("note_views", "view_service"),
    "别名": ("note_aliases",),
    "标签": ("tags", "tag_service"),
    "类型": ("note_types", "type_service"),
    "图谱": ("graph_service", "local_graph"),
    "核实": ("content_verifications", "verification_service"),
    "过期": ("content_verifications", "verification_service"),
    "同步": ("sync_state", "sync_conflicts"),
    "加密": ("sync_sealer", "e2ee"),
    "OCR": ("ocr_texts", "ocr_service"),
    "快照": ("source_snapshots",),
    "CLI": ("internal/cli",),
}

WP_HEADING = re.compile(r"^##\s*(?:\d+\.\s*)?(P(\d)-(\d))", re.M)


def code_corpus() -> str:
    """把所有表名与服务文件名拼成一段可搜索的语料。"""
    parts = []
    if SCHEMA.is_file():
        parts.append(SCHEMA.read_text(encoding="utf-8", errors="ignore"))
    for path in GO_DIR.rglob("*.go"):
        parts.append(path.name)
        rel = path.relative_to(GO_DIR).as_posix()
        parts.append(rel)
    return "\n".join(parts)


def wp_themes(text: str) -> list[str]:
    """从规格里抽出各 WP 标题行，返回出现过的主题词。"""
    themes: list[str] = []
    for line in text.splitlines():
        if not re.match(r"^##\s*(?:\d+\.\s*)?P\d-\d", line):
            continue
        for theme in THEME_CLUES:
            if theme in line:
                themes.append(theme)
    return themes


def problems() -> tuple[list[str], int]:
    issues: list[str] = []
    corpus = code_corpus()
    checked = 0
    if not corpus:
        return ["读不到 apps/workbench-go 的源码语料——守卫无法判定，按失败处理"], 0
    for spec in sorted(SPECS.glob("*.md")):
        text = spec.read_text(encoding="utf-8", errors="ignore")
        lines = text.splitlines()[:40]
        head = "\n".join(lines)
        # **引用旧说法不算声称**（2026-12-10 实测）：更正句常写成
        # 「不能再说『都还没有做』」「原写『尚未实现』已过期」——那是在指出旧说法错了，
        # 不是仍在声称。判据：该否定语所在的行里若出现「更正 / 原写 / 不能再说 / 已过期 / 旧」等
        # 字样，视为引用，跳过。只做行级判断，宁可漏报。
        blanket_hit = None
        for w in BLANKET:
            for line in lines:
                if w not in line:
                    continue
                if any(marker in line for marker in ("更正", "原写", "不能再说", "已过期", "旧口径", "那句")):
                    continue
                blanket_hit = w
                break
            if blanket_hit:
                break
        if not blanket_hit:
            continue
        checked += 1
        themes = wp_themes(text)
        landed = [
            theme
            for theme in themes
            if any(clue in corpus for clue in THEME_CLUES[theme])
        ]
        if landed:
            try:
                shown = spec.relative_to(ROOT)
            except ValueError:
                shown = spec
            issues.append(
                f"{shown}:1-40 说「{blanket_hit}」，但代码里已有这些主题的实现线索："
                f"{'、'.join(landed)}——规格开头与代码事实相反"
            )
    return issues, checked


def main() -> int:
    issues, checked = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    # 「核了 0 份」必须说清它意味着什么，否则读者会以为守卫失效（2026-12-10 自查）：
    # 三份规格里现在只有 P2/P3 有整体状态声明，且都已改准；P1 用删除线逐条标已做、
    # 没有整体声明。所以 0 份是**正确结果**，不是空转——但只有配套的自检
    # （test_check_spec_status_claims.py 的三个变异）能证明它还会红。
    if checked == 0:
        emit(
            "规格开头的整体状态语与代码事实一致（当前没有整体否定声明可核："
            "P2/P3 的状态句已改准、P1 逐条用删除线标注——本守卫仍能报红，见配套自检）"
        )
    else:
        emit(f"规格开头的整体状态语与代码事实一致（核了 {checked} 份含整体状态声明的规格）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
