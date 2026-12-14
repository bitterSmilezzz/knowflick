#!/usr/bin/env python3
"""发布 workflow 在上传之前必须真的核对版本与 CHANGELOG。

为什么需要（2026-12-14）：打 tag 走的是 `workbench-release.yml`，**不是** PR 门禁那条。
那条发布 workflow 此前只跑 `check_release_matrix.py`——于是「版本号没同步」「CHANGELOG 缺本版分节」
这两件事在打 tag 时都不会被拦，要到用户打开 Release 页才发现（rc3 就是这样：CHANGELOG 一条都没有）。

PR 门禁里守着这两条不等于发布时守着：**两条 workflow 的步骤是各自写的**，
改了这边不会自动带上那边。这条守卫把「发布链路必须自查」钉住。

判据（只看必需的、不看写法细节）：
1. 上传步骤（名字含「上传」）之前，必须出现一次版本同步检查；
2. 同样之前，必须出现一次 CHANGELOG 分节检查；
3. 上传步骤必须存在——找不到它说明 workflow 结构变了，此时**报错而不是通过**
   （否则「上传被删了」会被当成「没有上传就没有先后问题」而静默变绿）。

退出码：0 = 齐全；1 = 缺项或次序颠倒；2 = 读不到文件。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

RELEASE = ROOT / ".github" / "workflows" / "workbench-release.yml"

REQUIRED = [
    ("版本同步", "check_version_sync"),
    ("CHANGELOG 分节", "check_changelog_entry"),
]

# 步骤边界：一行 `      - ` 开头（6 空格缩进，与 workflow 里 steps 的缩进一致）。
STEP = re.compile(r"^      - ", re.MULTILINE)


def steps(text: str) -> list:
    """按 steps 边界切段，返回每段文本。"""
    parts = []
    for match in STEP.finditer(text):
        parts.append(match.start())
    out = []
    for index, start in enumerate(parts):
        end = parts[index + 1] if index + 1 < len(parts) else len(text)
        out.append(text[start:end])
    return out


def check(text: str) -> list:
    """返回问题列表；空表示通过。抽成纯函数，反向测试直接喂合成文本。"""
    problems = []
    blocks = steps(text)
    upload_index = None
    for index, block in enumerate(blocks):
        if "上传" in block.splitlines()[0]:
            upload_index = index
            break
    if upload_index is None:
        # 找不到上传步骤：要么结构变了，要么上传被删了。两种情况都不能算通过。
        problems.append("发布 workflow 里找不到名字含「上传」的步骤——结构变了，先确认上传还在不在")
        return problems
    for label, needle in REQUIRED:
        found = None
        for index, block in enumerate(blocks):
            if needle in block:
                found = index
                break
        if found is None:
            problems.append("发布 workflow 里没有「" + label + "」检查（" + needle + "）")
        elif found >= upload_index:
            problems.append(
                "「" + label + "」检查排在「上传」之后——那时 Release 已经公开，红也来不及")
    return problems


def main() -> int:
    if not RELEASE.is_file():
        emit("::error::读不到 " + str(RELEASE), file=sys.stderr)
        return 2
    problems = check(RELEASE.read_text(encoding="utf-8"))
    if problems:
        for problem in problems:
            emit("::error::" + problem, file=sys.stderr)
        return 1
    emit("发布 workflow 在上传之前核对了版本同步与 CHANGELOG 分节。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
