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


def missing_input_case() -> list[str]:
    """缺输入时：开关该报错、不设开关要说清「未核对任何数字」。

    2026-12-13：这一段此前是 `print("跳过"); return 0`——和被测守卫犯同一个错，
    自检跟着恒绿，等于没人守。现在它真的去跑一遍守卫的两种模式。
    """
    import os
    import shutil
    import subprocess
    import tempfile

    problems: list[str] = []
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "tools").mkdir()
        for name in ("check_shared_test_count.py", "windows_console.py"):
            shutil.copy(ROOT / "tools" / name, root / "tools")
        base = {**os.environ}
        base.pop("KF_REQUIRE_INPUT", None)
        cmd = [sys.executable, str(root / "tools" / "check_shared_test_count.py")]
        strict = subprocess.run(cmd, cwd=str(root), capture_output=True,
                                env={**base, "KF_REQUIRE_INPUT": "1"})
        if strict.returncode == 0:
            problems.append("缺输入时 KF_REQUIRE_INPUT=1 仍退出 0——开关没接上")
        lenient = subprocess.run(cmd, cwd=str(root), capture_output=True, env=base)
        if lenient.returncode != 0:
            problems.append("缺输入且未设开关时不该报错（那是环境的事）")
        if "未核对任何数字" not in lenient.stdout.decode("utf-8", "replace"):
            problems.append("跳过时必须写明「未核对任何数字」，否则读者会以为核过了")
    return problems


def main() -> int:
    failures = []
    result = checker.measured()
    if result is None:
        failures = missing_input_case()
        if failures:
            for f in failures:
                print(f"::error::{f}", file=sys.stderr)
        else:
            print("缺输入场景两种模式行为正确（严格报错、宽松说清未核）")
        return 1 if failures else 0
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
