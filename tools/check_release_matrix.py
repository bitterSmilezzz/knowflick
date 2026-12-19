#!/usr/bin/env python3
"""发布档位一致性守卫（ADR-0044）。

守三件事：
  1. 档位一致：发布矩阵、组装脚本、当前活文案三处对「发布几个平台」的说法必须一致。
  2. 活文案：版本已发过版时，对外文案在下一版草稿里——检查已发布的旧说明等于守历史文件。
  3. 历史不可改：已发布 tag 上的每一行都必须还在（允许追加，不许删改）。

为什么需要：ADR-0044 收窄到 macOS arm64 之后，任一处漏改都有真实后果——
  · 矩阵收窄而 assemble 脚本仍要求四档 → 打 tag 时在组装阶段直接失败（本仓真实发生过）；
  · 矩阵恢复某档而安装冒烟没跟上 → 发布一个从未在 CI 验过的安装包；
  · 改写已发布说明 → 等于伪造用户当初拿到的文案。
"""

from __future__ import annotations

import json
import os
import re
import subprocess
import sys
from pathlib import Path

# Windows 控制台是 cp1252，裸 print 中文会 UnicodeEncodeError（实测打红过门禁）。
from windows_console import emit

ROOT = Path(__file__).resolve().parent.parent
WORKFLOW = ROOT / ".github/workflows/workbench-release.yml"
ASSEMBLE = ROOT / "tools/assemble_workbench_release.sh"
PACKAGE_JSON = ROOT / "apps/workbench/package.json"

OTHER_PLATFORM_MARKERS = [
    ("Intel DMG", ("macos-15-intel", "macos-x64", "dmg-x64")),
    ("Linux DEB", ("ubuntu-24.04", "linux-amd64.deb", "workbench-deb")),
    ("Windows 安装器", ("windows-latest", "windows-x64.exe", "workbench-exe")),
]

problems: list[str] = []


def active_lines(text: str) -> list[str]:
    """去掉 YAML / shell 注释行：被注释掉的档位不算「想发布」。"""
    return [line for line in text.splitlines() if not line.strip().startswith("#")]


def package_version() -> str:
    if not PACKAGE_JSON.exists():
        return "0"
    try:
        return json.loads(PACKAGE_JSON.read_text(encoding="utf-8")).get("version") or "0"
    except (ValueError, OSError):
        return "0"


def release_doc_path() -> Path:
    """当前文案的位置，按 assemble 脚本的演练顺序选择。

    顺序（两边同源，改一处必须改另一处）：
      1. docs/workbench_RELEASE_<版本>.md        —— 已有正式文案时用它；
      2. docs/workbench_RELEASE_<同一版本>-DRAFT.md —— 版本还没 bump 时用草稿。

    不能只偏爱草稿：若守卫查草稿、而 --publish 上传精确名，两边各看一份，
    草稿里那几条真实限制永远进不了 Release——这是本轮真实踩到的坑。
    """
    version = package_version()
    exact = ROOT / f"docs/workbench_RELEASE_{version}.md"
    if exact.exists():
        return exact
    draft = ROOT / f"docs/workbench_RELEASE_{version}-DRAFT.md"
    if draft.exists():
        return draft
    drafts = sorted((ROOT / "docs").glob("workbench_RELEASE_*-DRAFT.md"))
    if drafts:
        return drafts[0]
    return exact


def check_workflow() -> None:
    if not WORKFLOW.exists():
        problems.append(f"找不到发布 workflow：{WORKFLOW.relative_to(ROOT)}")
        return
    live = "\n".join(active_lines(WORKFLOW.read_text(encoding="utf-8")))
    for label, markers in OTHER_PLATFORM_MARKERS:
        for marker in markers:
            if marker in live:
                problems.append(
                    f"发布 workflow 仍在启用 {label} 档（命中 {marker}）。"
                    "ADR-0044 要求只发布 macOS arm64；放开前先改 ADR 并补回安装冒烟。"
                )


def check_assemble() -> None:
    if not ASSEMBLE.exists():
        problems.append(f"找不到组装脚本：{ASSEMBLE.relative_to(ROOT)}")
        return
    text = ASSEMBLE.read_text(encoding="utf-8")
    live = "\n".join(active_lines(text))
    for label, markers in OTHER_PLATFORM_MARKERS:
        for marker in markers:
            if marker in live:
                problems.append(
                    f"组装脚本仍在要求 {label} 档产物（命中 {marker}）——"
                    "矩阵已收窄，打 tag 时会因为「缺少安装包」直接失败。"
                )
    if "macos-arm64.dmg" not in live:
        problems.append("组装脚本没有列出 macos-arm64.dmg——发布档位里少了唯一该发的那一档。")
    if "DRAFT" not in text:
        problems.append("组装演练没有同版本的草稿回落路径。")


# 「已发布」用**显式状态标记**判，不用散文关键词。
#
# 为什么不用关键词（踩过）：早先拿「公测 / 候选版 / 已发布」判已发布，结果是
# 下一版说明只要沿用 rc2 的体例（正文就含「候选版」），在**打 tag 之前**——
# 正是最该检查的窗口——它就被当成已发布文案，档位规则静默跳过。反向漏报。
# 显式标记没有这个歧义：草稿写 "Status: not released"，正式文件写 "Status: released"。
RELEASED_STATUS = "Status: released"
DRAFT_STATUS = "Status: not released"


def published_versions() -> set[str]:
    """已经发布过的版本集合。

    判据按**优先级**来，任一条成立即算已发布：
      1. 说明里写着 "Status: released"（显式标记，最可靠）；
      2. 存在同名 git tag（取不到 tag 时忽略，不影响其余两条）；
      3. 文件名以 -DRAFT.md 结尾的**一律不算**（草稿）。

    反过来，写着 "Status: not released" 的**一律不算**，哪怕它没有 -DRAFT 后缀、
    哪怕正文含「候选版」——因为那正是「还没发版、最该被档位规则检查」的窗口。
    """
    versions: set[str] = set()
    tags = subprocess.run(
        ["git", "tag", "--list", "workbench-v*"],
        capture_output=True, text=True, cwd=str(ROOT),
    )
    tagged = set()
    if tags.returncode == 0:
        tagged = {t.strip().removeprefix("workbench-v") for t in tags.stdout.splitlines() if t.strip()}
    versions |= tagged
    for note in (ROOT / "docs").glob("workbench_RELEASE_*.md"):
        if note.name.endswith("-DRAFT.md"):
            continue
        # TAG 清单（workbench_RELEASE_TAG_*.md）是一次性操作说明，不是对外发布说明：
        # 不参与「已发布/待发布」判定，也不该被档位规则当活文案检查。
        if note.name.startswith("workbench_RELEASE_TAG_"):
            continue
        text = note.read_text(encoding="utf-8")
        version = note.stem.removeprefix("workbench_RELEASE_")
        if DRAFT_STATUS in text:
            versions.discard(version)
            continue
        if RELEASED_STATUS in text or version in tagged:
            versions.add(version)
    return versions


def check_release_doc() -> None:
    live_doc = release_doc_path()
    if not live_doc.exists():
        problems.append(
            f"找不到对外文案：{live_doc.relative_to(ROOT)}（按 package.json 版本推导）——"
            "发新版时必须写 docs/workbench_RELEASE_<版本>.md 或同名 -DRAFT.md。"
        )
        return
    # **档位检查只作用于「未发布」的文案**：
    # 已发布说明是历史事实（rc2 就写着四档），它归「冻结规则」管，不归档位规则管。
    # 早先把 rc2 当活文案查过一次——只因正向指引正则没匹配上「选对应 DMG；Windows x64 用 EXE」
    # 才侥幸绿，那是伪证据。历史文档说「当时发了四档」是**对的**，不该被要求改成单档。
    published = published_versions()
    targets = [d for d in ROOT.glob("docs/workbench_RELEASE_*.md")
               if not d.name.endswith("-DRAFT.md")
               and not d.name.startswith("workbench_RELEASE_TAG_")
               and d.stem.removeprefix("workbench_RELEASE_") not in published]
    for draft in sorted((ROOT / "docs").glob("workbench_RELEASE_*-DRAFT.md")):
        targets.append(draft)
    if live_doc not in targets:
        # 活文案本身就是已发布说明（版本没 bump），那这一轮没有「待发布文案」可查。
        targets = [t for t in targets if t != live_doc]
    for doc in sorted(set(targets)):
        check_one_doc(doc)


def check_one_doc(doc: Path) -> None:
    text = doc.read_text(encoding="utf-8")
    # 只用正向下载指引，不用裸关键词：「本次不提供 EXE」是真话，
    # 拿裸关键词去匹配会把澄清句判成违规——那是误报，比漏报更糟。
    offering = [
        ("Intel DMG", r"(下载|改用|请用|选).{0,16}(macos-x64|Intel\s*(版|DMG))"),
        ("Linux DEB", r"(下载|安装).{0,20}(linux-amd64\.deb|Ubuntu\s*\d{2}\.\d{2}.{0,10}(DEB|deb))"),
        ("Windows 安装器", r"(下载|安装).{0,20}(windows-x64\.exe|Windows\s*(安装器|版))"),
    ]
    for label, pattern in offering:
        if re.search(pattern, text, flags=re.IGNORECASE):
            problems.append(
                f"{doc.name} 仍在引导用户下载 {label}（命中 /{pattern}/）——"
                "该档暂缓且不再产出，用户会拿到 404。"
            )


def check_published_notes_are_frozen() -> None:
    """已发布说明里的发布事实不许事后改写。

    只守「每一行都还在」而不是整文件逐字相同：本仓惯例是发布记录可续写实测
    （0.1.0 就补过几行），但删改旧行等于伪造用户当初拿到的文案。

    GitHub Actions 必须检出发布 tag，缺少基线时直接报错。
    """
    tags = subprocess.run(
        ["git", "tag", "--list", "workbench-v*"],
        capture_output=True, text=True, cwd=str(ROOT),
    )
    release_tags = tags.stdout.split() if tags.returncode == 0 else []
    if not release_tags and os.environ.get("GITHUB_ACTIONS") == "true":
        problems.append("GitHub Actions 没有检出 workbench-v* 发布 tag，无法核对已发布说明。请检查 checkout 的 fetch-depth。")
        return
    for tag in release_tags:
        version = tag.removeprefix("workbench-v")
        rel = ROOT / "docs" / f"workbench_RELEASE_{version}.md"
        if not rel.exists():
            continue
        shown = subprocess.run(
            ["git", "show", f"{tag}:docs/{rel.name}"],
            capture_output=True, text=True, cwd=str(ROOT),
        )
        if shown.returncode != 0:
            continue  # 该 tag 上本来没有这份文件。
        current_lines = rel.read_text(encoding="utf-8").splitlines()
        missing = [
            line for line in shown.stdout.splitlines()
            if line.strip() and line not in current_lines
        ]
        if missing:
            problems.append(
                f"{rel.relative_to(ROOT)} 改了已发布 tag {tag} 上的内容"
                f"（{len(missing)} 行不见了，首行：「{missing[0].strip()[:60]}」）。"
                "已发布的发布事实不许事后改写；新事实写进下一版（*-DRAFT.md），"
                "续写实测记录请只追加，不要改旧行。"
            )


def main() -> int:
    check_published_notes_are_frozen()
    check_workflow()
    check_assemble()
    check_release_doc()
    if problems:
        for p in problems:
            emit(f"::error::{p}", file=sys.stderr)
        emit(f"发布档位核对失败：{len(problems)} 处不一致", file=sys.stderr)
        return 1
    checked_notes = sorted(
        d.name for d in ROOT.glob("docs/workbench_RELEASE_*.md")
        if not d.name.startswith("workbench_RELEASE_TAG_")
        and (
            d.name.endswith("-DRAFT.md")
            or d.stem.removeprefix("workbench_RELEASE_") not in published_versions()
        )
    )
    emit(
        "发布档位一致：矩阵与组装脚本只面向 macOS arm64（ADR-0044）；"
        f"已检查的待发布文案：{'、'.join(checked_notes) if checked_notes else '（无）'}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
