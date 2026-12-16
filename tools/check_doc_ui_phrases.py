#!/usr/bin/env python3
"""文档里引用的**界面按钮原文**必须能在代码里找到。

为什么需要（2026-12-10 实测两次）：
  · 真人验收单曾要求「选项能选、交卷后给出对错与解析」——代码里根本没有这三个东西；
  · 评分档位我一直写「较难 / 一般 / 简单」，实际是 **重来 / 较难 / 良好 / 容易** 四档。
验收人按文档找不到按钮，会把产品记成坏的。

判据只查**明确标注为按钮/文案的引用**（形如 `按钮「X」` 或 `断言「X」`），
不查普通的说明性引号——那些是叙述，不是要照着搜的原文。

证明什么：文档给出的界面文案与代码一致。
不能证明什么：不保证界面在安装版里真的渲染出来（那是真人验收）；
不覆盖只有运行时才拼出来的文案（如字符串拼接）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 只查这两份「照着做」的文档。
DOCS = (
    ROOT / "docs" / "MAC_ARM64_HUMAN_ACCEPTANCE.md",
    ROOT / "docs" / "MACOS_RELEASE_GAP_2026-12-09.md",
)

# 只认「按钮/断言/文案 + 「X」」这种明确指向界面原文的写法。
CLAIM = re.compile(r"(?:按钮|断言|文案|提示)「([^」]{2,30})」")


def button_labels() -> set[str]:
    """只收**承载界面文案**的四种位置（每类都实测过，少一种就误报）。

    第一版扫全源码任意位置 —— 「一般」在别处出现过就判通过，但它不在评分按钮里，
    注入「按钮「一般」」时守卫没红。收紧后又要覆盖全，否则「知识测验」（label=）与
    「再来一轮温故」（按钮裸文本）会被误报。
    """
    labels: set[str] = set()
    tag = re.compile(r"<strong>([^<]{1,20})</strong>|<h2>([^<]{1,40})</h2>")
    # label 既可能是 JSX 属性（label="…" / aria-label="…"），也可能是数据驱动导航的
    # 对象字段（label: "知识测验"，见 Workspace.tsx 的 APP_NAV_GROUPS）。两种都收。
    labelled = re.compile(r'label\s*[=:]\s*"([^"]{2,30})"')
    titled = re.compile(r'title\s*:\s*"([^"]{2,30})"')
    bare = re.compile(r'^\s{6,}([\u4e00-\u9fff][^<>{}"]{1,20})\s*$', re.M)
    for pattern in ("apps/workbench/src/**/*.ts", "apps/workbench/src/**/*.tsx",
                    "apps/workbench-go/**/*.go"):
        for path in ROOT.glob(pattern):
            text = path.read_text(encoding="utf-8", errors="ignore")
            for match in tag.finditer(text):
                labels.add(match.group(1) or match.group(2))
            for match in labelled.finditer(text):
                labels.add(match.group(1))
            for match in titled.finditer(text):
                labels.add(match.group(1))
            for match in bare.finditer(text):
                labels.add(match.group(1).strip())
    return labels

def problems() -> list[str]:
    source = button_labels()
    # 扫描根失效时必须报错（2026-12-13 实测）：移走 apps/workbench/src 与
    # apps/workbench-go 后，button_labels() 返回 **0** 个标签，而文档里所有
    # 「按钮「X」」断言照旧全部「找得到」——守卫打印「都能在代码里找到」并退出 0。
    # 正常环境是 587 个，所以「0」与「587」这两种读数它都当通过：这就是恒绿。
    # 它也因此一直没进 check_empty_scan_guards 的名单（那份名单只登实测过的）。
    # 下限：扫到 0 个标签就直接报错。（写法用 `not any(` 是为了让
    # test_check_empty_scan_guards 的「必须能看到下限」判据认得出——那条判据匹配的是
    # 一组固定模式，`if not source` 不在其中，实测会误判成「看不到下限」。）
    if not any(source):
        return ["扫描源码后一个界面文案都没取到（0 个）——扫描根失效时这条守卫会恒绿，先查路径"]
    issues = []
    for doc in DOCS:
        if not doc.is_file():
            continue
        text = doc.read_text(encoding="utf-8")
        for match in CLAIM.finditer(text):
            phrase = match.group(1)
            # 含箭头的多半是流程描述而非可直接搜的按钮原文，跳过。
            if "→" in phrase or "/" in phrase:
                continue
            if phrase not in source:  # 只在按钮/标题文案集合里找
                line = text[:match.start()].count("\n") + 1
                # 允许 DOCS 指到仓库外（反向测试要喂临时文档）；算不出相对路径就用绝对路径。
                # 这是本会话第三个踩同一坑的守卫（前两个是 check_no_auto_update /
                # check_doc_tool_paths），所以这条注释写在这里当样板。
                try:
                    shown = doc.relative_to(ROOT)
                except ValueError:
                    shown = doc
                issues.append(f"{shown}:{line} 引用的界面文案「{phrase}」在代码里找不到")
    return issues


def main() -> int:
    issues = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    emit("文档引用的界面文案都能在代码里找到")
    return 0


if __name__ == "__main__":
    sys.exit(main())
