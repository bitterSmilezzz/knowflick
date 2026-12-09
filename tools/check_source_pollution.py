#!/usr/bin/env python3
"""拦截「生成源码时被文本处理吃掉」的残留。

背景：本项目两次真实事故——① 用模板字符串生成 Go/TSX 时，中文短语被替换成
`{{PERSON_*}}` 这类占位符（go build 与 tsc 都照样通过，只有 grep 看得见）；
② 写 Go 源码时把反引号写成 `\\``，导致结构体标签与 SQL 原始字符串全部损坏。

两者都是**静默污染**：代码能编译、界面能跑，但用户会在错误信息里看到占位符，
或者字面量语义已经变了。几十个文件靠肉眼盯不住，所以交给守卫。

判定口径（宁可漏报也不误报——误报的守卫会被关掉，比没有守卫更糟）：
- 占位符：`{{PERSON_<token>}}` / `{{ADDRESS_<token>}}` / `{{EMAIL_<token>}}` 这类
  **人名/地址/邮箱**型占位符。**不查 `{{SECRET_*}}`**：脱敏测试里它被当作哨兵串
  刻意写进夹具（`dataEgress.test.ts` 与 `store.redact.test.ts`），那是正常用法。
- 坏转义：Go 源码里出现 `\\``。**不扫 TS**——TS 模板字符串内部对反引号用 `\\`` 转义
  本来就是合法写法（`CreativeView.tsx`、`backupRestore.ts` 都这么用）。

不扫 `_test.go`（夹具里可能刻意出现），也不扫构建产物与第三方目录。
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

ROOT = Path(__file__).resolve().parent.parent
WORKBENCH_SRC = ROOT / "apps/workbench/src"
GO_ROOT = ROOT / "apps/workbench-go"

# 只认「人名 / 地址 / 邮箱 / 电话」型占位符：这些是内容替换器的产物，
# 落进源码就是污染。SECRET_* 在脱敏测试里是哨兵串，故意保留。
PLACEHOLDER = re.compile(r"\{\{(?:PERSON|ADDRESS|EMAIL|PHONE|NAME)_[0-9A-Za-z]{4,}\}\}")

# 坏转义只对 Go 判：TS 模板里的 \\` 是合法转义。
ESCAPED_BACKTICK_GO = re.compile(r"\\`")

SKIP_PARTS = {"node_modules", "dist", "build", "vendor", ".git"}


def iter_go_files():
    for path in sorted(GO_ROOT.rglob("*.go")):
        if any(part in SKIP_PARTS for part in path.parts):
            continue
        if path.name.endswith("_test.go"):
            continue
        yield path


def iter_src_files():
    for path in sorted(WORKBENCH_SRC.rglob("*")):
        if not path.is_file() or path.suffix not in {".ts", ".tsx"}:
            continue
        if any(part in SKIP_PARTS for part in path.parts):
            continue
        yield path


def problems_in() -> list[str]:
    problems: list[str] = []
    for path in iter_src_files():
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            if PLACEHOLDER.search(line):
                problems.append(
                    f"{path.relative_to(ROOT)}:{lineno} 占位符残留：" + line.strip()[:90]
                )
    for path in iter_go_files():
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            continue
        for lineno, line in enumerate(text.splitlines(), 1):
            if PLACEHOLDER.search(line):
                problems.append(
                    f"{path.relative_to(ROOT)}:{lineno} 占位符残留：" + line.strip()[:90]
                )
            if ESCAPED_BACKTICK_GO.search(line):
                problems.append(
                    f"{path.relative_to(ROOT)}:{lineno} 坏转义 \\`：" + line.strip()[:90]
                )
    return problems


def main() -> int:
    # 空扫描必须报错，不能报通过：2026-12-10 实测把 apps/workbench/src 整个移走后，
    # 这个守卫仍然打印「源码没有占位符或坏转义残留」并退出 0——那是恒绿。
    scanned = sum(1 for _ in iter_src_files())
    if scanned == 0:
        emit("::error::一个源文件都没扫到——扫描根失效，这条守卫的「通过」没有意义", file=sys.stderr)
        return 1
    problems = problems_in()
    if problems:
        emit("源码里有「生成时被吃掉」的残留：")
        for problem in problems:
            emit(f"  - {problem}")
        emit("修法：占位符用精确字面替换清掉；Go 里的坏转义改回正常反引号。")
        return 1
    emit("源码没有占位符或坏转义残留")
    return 0


if __name__ == "__main__":
    sys.exit(main())
