#!/usr/bin/env python3
"""共享 Kotlin 模块的「用例数」声明，必须与实测一致。

为什么需要（2026-12-10 实测）：`MULTI_PLATFORM.md` 与 `AGENTS.md` 两处都写着
「`./gradlew :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test`（**201 项**）」，
而本轮实跑同一组命令后的 JUnit XML 汇总为 **467 项**（domain 266 / shared-data 164 /
shared-ui 17 / desktop 20），0 失败。差了一倍多——读者会拿这个数字判断「这套测试够不够」。
现有 `check_tool_count_claims.py` 只核「N 个工具」，且它自己在文档里承认不追这类计数。

判据：
  · 只认**同时出现** gradlew 四模块命令与「N 项」的文档行——别处的「N 项」不参与；
  · 实测值来自 `apps/android/{domain,shared-data,shared-ui,desktop}/build/test-results/**/*.xml`
    的 `tests=` 之和；
  · XML 不存在时**跳过并说明**，不猜、不用文档里的数字反推（否则守卫自己就成了污染源）。

证明什么：这几处写着的用例数与最近一次本地跑出来的结果一致。
不能证明什么：不证明测试跑过（XML 可能是旧的）——要新鲜证据仍须重跑那条 gradle 命令；
不覆盖其它形式的计数声明。
"""
import re
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

MODULES = ("domain", "shared-data", "shared-ui", "desktop")
# app 模块是**另一套**测试（Android 装配层，要 SDK）：2026-12-10 实跑 :app:testDebugUnitTest
# 得 25 个文件 / 98 个用例 / 0 失败。它不在共享模块那条命令里（AGENTS.md:111 记着这个坑：
# 四个共享模块不在 :app 的依赖图里，只跑 :app 会静默少跑）。所以计数分开核。
APP_MODULE = "app"
ANDROID = ROOT / "apps" / "android"

# 声明行必须同时含这条命令与「N 项」。
GRADLE_HINT = "jvmTest"
# 两种写法都实测出现过，必须都认：
#   · AGENTS.md：「…:desktop:test`（201 项） |」——全角括号；
#   · MULTI_PLATFORM.md：「…:desktop:test   # 201 项，只需 JDK 17」——注释里、无括号。
# 只认括号版时后者完全漏掉（本轮实测：第一版只报了 AGENTS.md）。
CLAIM_BRACKET = re.compile(r"（\s*([\d,]+)\s*项")
CLAIM_COMMENT = re.compile(r"#\s*([\d,]+)\s*项")

DOCS = (
    ROOT / "docs" / "MULTI_PLATFORM.md",
    ROOT / "AGENTS.md",
)

TESTS_ATTR = re.compile(r'tests="(\d+)"')
FAIL_ATTR = re.compile(r'failures="(\d+)"')


def measured() -> tuple[int, int, int] | None:
    """返回 (用例总数, 失败数, 文件数)；拿不到结果时返回 None。"""
    total = failures = files = 0
    for module in MODULES:
        results = ANDROID / module / "build" / "test-results"
        if not results.is_dir():
            continue
        for xml in results.rglob("*.xml"):
            text = xml.read_text(encoding="utf-8", errors="ignore")
            m = TESTS_ATTR.search(text)
            if not m:
                continue
            files += 1
            total += int(m.group(1))
            f = FAIL_ATTR.search(text)
            if f:
                failures += int(f.group(1))
    if files == 0:
        return None
    return total, failures, files


def problems() -> tuple[list[str], int]:
    result = measured()
    if result is None:
        return [], 0  # 没有 XML：跳过，不猜
    total, failures, _ = result
    issues: list[str] = []
    checked = 0
    for doc in DOCS:
        if not doc.is_file():
            continue
        for line_no, line in enumerate(doc.read_text(encoding="utf-8", errors="ignore").splitlines(), 1):
            if GRADLE_HINT not in line:
                continue
            claim = CLAIM_BRACKET.search(line) or CLAIM_COMMENT.search(line)
            if not claim:
                continue
            # 只数「那条四模块命令」的行；:app 的声明另一套口径，见 APP_MODULE 注释。
            if "jvmTest" not in line:
                continue
            checked += 1
            declared = int(claim.group(1).replace(",", ""))
            if declared != total:
                try:
                    shown = doc.relative_to(ROOT)
                except ValueError:
                    shown = doc
                issues.append(
                    f"{shown}:{line_no} 写「{declared} 项」，实测共享 Kotlin 模块 {total} 项"
                    f"（失败 {failures}）——实测值来自 build/test-results 的 JUnit XML"
                )
    return issues, checked


def main() -> int:
    result = measured()
    if result is None:
        # 「跳过」与「通过」必须分开（2026-12-13）。这条守卫在 web 分片里跑，而 web
        # 分片**不跑 Android jvmTest**，所以它在那里每次都走这一支、退出 0——
        # 门禁日志里看着是绿的，实际一个数都没核。修法是给门禁一个开关：
        # 设了 KF_REQUIRE_INPUT=1 就要求输入必须存在，缺了算失败。
        # 手动跑（想先看别的）仍可跳过，但输出要说清「没有核」。
        missing = "apps/android 下没有 build/test-results，先跑一次四模块 jvmTest 再来核"
        if os.environ.get("KF_REQUIRE_INPUT") == "1":
            emit(f"::error::{missing}——门禁要求这条必须真核，不允许跳过当作通过", file=sys.stderr)
            return 1
        emit(f"跳过（未核对任何数字）：{missing}")
        return 0
    issues, checked = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    emit(f"共享 Kotlin 模块用例数声明与实测一致（核了 {checked} 处，实测 {result[0]} 项）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
