#!/usr/bin/env python3
"""check_acceptance_tools_runnable.py 的分辨力自检。

一个只报「全部可运行」的守卫与坏掉的守卫在输出上完全一样，所以三个变异都必须红：
语法错误、丢可执行位、索引指向不存在的工具。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_acceptance_tools_runnable as checker  # noqa: E402

BROKEN = ROOT / "tools" / "_broken_probe_tool.sh"
INDEX_BACKUP = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"


def run_guard() -> int:
    issues, _ = checker.problems()
    return 1 if issues else 0


def main() -> int:
    failures = []
    if BROKEN.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{BROKEN}")
    else:
        original = INDEX_BACKUP.read_text(encoding="utf-8")
        try:
            if run_guard() != 0:
                failures.append("基线不干净：现有索引里的工具应当都可运行")

            # 变异 1：语法错误的 shell 脚本，且索引指向它。
            BROKEN.write_text("if then fi\n", encoding="utf-8")
            BROKEN.chmod(0o755)
            INDEX_BACKUP.write_text(
                original + "\n\n- 探针：`tools/_broken_probe_tool.sh`\n", encoding="utf-8"
            )
            if run_guard() == 0:
                failures.append("变异「语法错误的脚本」没有被抓到")

            # 变异 2：语法正确但丢了可执行位。
            BROKEN.write_text("echo ok\n", encoding="utf-8")
            BROKEN.chmod(0o644)
            if run_guard() == 0:
                failures.append("变异「缺可执行位」没有被抓到")

            # 变异 3：索引指向不存在的工具。
            BROKEN.unlink()
            if run_guard() == 0:
                failures.append("变异「索引指向不存在的工具」没有被抓到")
        finally:
            INDEX_BACKUP.write_text(original, encoding="utf-8")
            if BROKEN.exists():
                BROKEN.unlink()
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print("三个变异全部被抓到，基线干净，索引与探针都已还原")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
