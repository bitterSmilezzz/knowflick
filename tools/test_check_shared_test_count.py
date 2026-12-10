#!/usr/bin/env python3
"""check_shared_test_count.py 的分辨力自检。

守卫的第一版只认全角括号写法，漏掉了写在注释里的 201 项——所以两个写法各要一个变异。
另一个反例：数字正确时必须放过，否则它只能靠人工绕过。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_shared_test_count as checker  # noqa: E402

PROBE = ROOT / "docs" / "_shared_count_probe.md"
CMD = "cd apps/android && ./gradlew :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test"

CASES = {
    "括号写法错数": f"{CMD}`（999 项） |\n",
    "注释写法错数": f"{CMD}   # 999 项，只需 JDK 17\n",
}


def run_guard() -> int:
    issues, _ = checker.problems()
    return 1 if issues else 0


def main() -> int:
    failures = []
    result = checker.measured()
    if result is None:
        print("跳过：没有 build/test-results，先跑一次四模块 jvmTest 再来")
        return 0
    real = result[0]
    if PROBE.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{PROBE}")
    else:
        try:
            # 把探针加进被检查文档列表（不改主文件里的 DOCS 常量）。
            original = checker.DOCS
            checker.DOCS = original + (PROBE,)
            for name, body in CASES.items():
                PROBE.write_text(body, encoding="utf-8")
                if run_guard() == 0:
                    failures.append(f"变异「{name}」没有被抓到（守卫形同虚设）")
                PROBE.unlink()
            # 反例：写实测值必须放过。
            PROBE.write_text(f"{CMD}`（{real} 项） |\n", encoding="utf-8")
            if run_guard() != 0:
                failures.append("反例被误报：写实测值不该报红")
            PROBE.unlink()
            checker.DOCS = original
        finally:
            if PROBE.exists():
                PROBE.unlink()
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"两个写法各一个变异全部被抓到（实测基线 {real} 项），反例不误报，无残留探针")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
