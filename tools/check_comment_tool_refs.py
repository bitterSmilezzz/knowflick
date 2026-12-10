#!/usr/bin/env python3
"""守住「注释里引用的 tools/*.py 必须真实存在」。

为什么需要：`MailboxView.tsx` 与 `userError.ts` 的注释都写着
「守卫 `tools/check_rust_error_messages.py` 盯着」，而那个脚本**已随 ADR-0042 删除**。
注释指向不存在的工具，等于告诉接手人"这里有人管着"，实际上没有——
比不写更糟，因为读者会据此判断"不需要我操心"。

判据：前端与 Go 生产代码的注释里，凡出现 `tools/xxx.py` / `tools/xxx.sh`，
该文件必须真实存在。

**证明什么**：注释引用的工具路径都能打开。
**不能证明什么**：不判断注释描述的内容是否仍然正确（那要人读）；
不检查文档里的引用（那由 check_doc_paths.py 守）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

TOOL_REF = re.compile(r"tools/[A-Za-z0-9_.-]+[.](py|sh|mjs)")
SCAN_DIRS = (ROOT / "apps" / "workbench" / "src", ROOT / "apps" / "workbench-go")


def main() -> int:
    problems = []
    seen = 0
    for root in SCAN_DIRS:
        if not root.exists():
            continue
        for path in root.rglob("*"):
            if path.suffix not in {".ts", ".tsx", ".go"}:
                continue
            text = path.read_text(encoding="utf-8", errors="ignore")
            # **必须用 finditer 取整段匹配**：findall 在有捕获组时只返回组内容（py/sh/mjs），
            # 第一版就是这么错的——它报了 25 条"引用了不存在的工具：py"的假红。
            refs = sorted({m.group(0) for m in TOOL_REF.finditer(text)})
            for ref in refs:
                seen += 1
                if not (ROOT / ref).exists():
                    problems.append((path.relative_to(ROOT), ref))
    if problems:
        for file, ref in problems:
            emit(f"::error::{file} 的注释引用了不存在的工具：{ref}", file=sys.stderr)
        return 1
    if seen == 0:
        emit("::error::扫描到 0 处注释引用——扫描根失效或注释写法变了，按失败处理", file=sys.stderr)
        return 1
    emit(f"注释里的工具引用都存在：扫描 {seen} 处引用")
    return 0


if __name__ == "__main__":
    sys.exit(main())
