#!/usr/bin/env python3
"""发布档位一致性守卫（ADR-0044）。

守什么：**发布矩阵、组装脚本、发布说明三处对「发布几个平台」的说法必须一致**。

为什么需要：ADR-0044 把范围收窄到 macOS arm64 之后，任一处漏改都会造成真实后果：
  · 矩阵收窄而 assemble 脚本仍要求四档 → **打 tag 时在组装阶段直接失败**（已真实发生过）；
  · 矩阵恢复某档而安装冒烟没跟上 → 发布一个从未在 CI 验过的安装包；
  · 发布说明仍引导用户下载 Intel/EXE/DEB → 用户拿到不存在的产物（404）。

口径：本仓当前只发布 macOS arm64。要放开其他平台，先改 ADR-0044，再同时改这三处。
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

# Windows 控制台是 cp1252，裸 print 中文会 UnicodeEncodeError（实测打红过门禁）。
from windows_console import emit

ROOT = Path(__file__).resolve().parent.parent
WORKFLOW = ROOT / ".github/workflows/workbench-release.yml"
ASSEMBLE = ROOT / "tools/assemble_workbench_release.sh"
PACKAGE_JSON = ROOT / "apps/workbench/package.json"


def release_doc_path() -> Path:
    """按 package.json 的版本推导当前发布说明。

    **不能写死 rc2**：assemble 脚本 --publish 上传的是 docs/workbench_RELEASE_<版本>.md，
    写死的话下一个版本换文件、这份守卫就静默失效——对外文案再没人守。
    版本文件暂缺时退回到「最新一份 workbench_RELEASE_*.md」，并说明用的是哪一份。
    """
    version = "0"
    if PACKAGE_JSON.exists():
        import json

        try:
            version = json.loads(PACKAGE_JSON.read_text(encoding="utf-8")).get("version") or "0"
        except (ValueError, OSError):
            version = "0"
    # **优先待发布草稿**：版本号往往还没 bump，而当前 package.json 的版本（0.9.0-rc2）
    # 早就发过版、那份说明此后不会再变——检查它等于没守活文案。
    drafts = sorted((ROOT / "docs").glob("workbench_RELEASE_*-DRAFT.md"))
    if drafts:
        return drafts[0]
    exact = ROOT / f"docs/workbench_RELEASE_{version}.md"
    if exact.exists():
        return exact
    candidates = sorted(
        (ROOT / "docs").glob("workbench_RELEASE_*.md"),
        key=lambda p: p.stat().st_mtime,
        reverse=True,
    )
    return candidates[0] if candidates else exact

# 非 macOS arm64 的档位标识。出现即视为「想发布这一档」。
OTHER_PLATFORM_MARKERS = [
    ("Intel DMG", ("macos-15-intel", "macos-x64", "dmg-x64")),
    ("Linux DEB", ("ubuntu-24.04", "linux-amd64.deb", "workbench-deb")),
    ("Windows 安装器", ("windows-latest", "windows-x64.exe", "workbench-exe")),
]

problems: list[str] = []


def active_lines(text: str) -> list[str]:
    """去掉 YAML / shell 注释行：被注释掉的档位不算「想发布」。"""
    out = []
    for line in text.splitlines():
        if line.strip().startswith("#"):
            continue
        out.append(line)
    return out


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
    live = "\n".join(active_lines(ASSEMBLE.read_text(encoding="utf-8")))
    for label, markers in OTHER_PLATFORM_MARKERS:
        for marker in markers:
            if marker in live:
                problems.append(
                    f"组装脚本仍在要求 {label} 档产物（命中 {marker}）——"
                    "矩阵已收窄，打 tag 时会因为「缺少安装包」直接失败。"
                )
    # 组装脚本必须真的校验 mac arm64 那一档，否则等于什么都不检查。
    if "macos-arm64.dmg" not in live:
        problems.append("组装脚本没有列出 macos-arm64.dmg——发布档位里少了唯一该发的那一档。")


def check_release_doc() -> None:
    doc = release_doc_path()
    if not doc.exists():
        problems.append(
            f"找不到发布说明：{doc.relative_to(ROOT)}（按 package.json 版本推导；"
            "发新版时必须同时写 docs/workbench_RELEASE_<版本>.md）"
        )
        return
    text = doc.read_text(encoding="utf-8")
    # **只用正向下载指引，不用裸关键词**：
    # 「本次不提供 EXE」这种否定句是真话，拿 `\bEXE\b` 去匹配会把澄清句判成违规——
    # 那是误报，比漏报更糟（会逼着人把话说含糊）。所以只认「叫用户去下载另一档」的句式。
    offering = [
        ("Intel DMG", r"(下载|改用|请用|选).{0,16}(macos-x64|Intel\s*(版|DMG))"),
        ("Linux DEB", r"(下载|安装).{0,20}(linux-amd64\.deb|Ubuntu\s*\d{2}\.\d{2}.{0,10}(DEB|deb))"),
        ("Windows 安装器", r"(下载|安装).{0,20}(windows-x64\.exe|Windows\s*(安装器|版))"),
    ]
    for label, pattern in offering:
        if re.search(pattern, text, flags=re.IGNORECASE):
            problems.append(
                f"发布说明仍在引导用户下载 {label}（命中 /{pattern}/）——"
                "该档暂缓且不再产出，用户会拿到 404。"
            )


def check_published_notes_are_frozen() -> None:
    """已发布说明里的**发布事实**不许事后改写。

    为什么只守「发布事实」而不是整文件逐字相同：本仓惯例是发布记录写 docs/…RELEASE_…，
    之后**可以续写实测记录**——0.1.0 就补过「main CI / 正式发布 / 下载校验」几行，那是对既成事实的补记，不是改写。
    真正不能动的是会被读成「发布时提供了什么」的那些行：首段的范围声明、安装包下载指引、
    首启验收记录、已知限制里的签名与平台条目。把它们改掉，就等于伪造用户当初拿到的文案。
    """
    import subprocess

    docs = ROOT / "docs"
    published = subprocess.run(
        ["git", "tag", "--list", "workbench-v*"],
        capture_output=True, text=True, cwd=str(ROOT),
    )
    if published.returncode != 0:
        return  # 没有 git（例如打包出来的目录）就不判这条。
    for tag in [t.strip() for t in published.stdout.splitlines() if t.strip()]:
        version = tag.removeprefix("workbench-v")
        rel = docs / f"workbench_RELEASE_{version}.md"
        if not rel.exists():
            continue
        shown = subprocess.run(
            ["git", "show", f"{tag}:docs/{rel.name}"],
            capture_output=True, text=True, cwd=str(ROOT),
        )
        if shown.returncode != 0:
            continue  # 该 tag 上本来没有这份文件。
        # 已发布文案里的每一行都必须还在（删改一行即视为改写）；
        # 新增行（续写实测记录）允许。
        current = rel.read_text(encoding="utf-8")
        missing = [
            line for line in shown.stdout.splitlines()
            if line.strip() and line not in current.splitlines()
        ]
        if missing:
            first = missing[0].strip()[:60]
            problems.append(
                f"{rel.relative_to(ROOT)} 改了已发布 tag {tag} 上的内容（{len(missing)} 行不见了，首行：「{first}」）。"
                "已发布的**发布事实**不许事后改写；新事实写进下一个版本（*-DRAFT.md），"
                "续写实测记录请只**追加**行，不要改旧行。"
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
    emit("发布档位一致：workflow 矩阵、组装脚本、发布说明都只面向 macOS arm64（ADR-0044）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
