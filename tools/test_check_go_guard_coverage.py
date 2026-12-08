#!/usr/bin/env python3
"""check_go_guard_coverage.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_go_guard_coverage", ROOT / "tools" / "check_go_guard_coverage.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


cov = _load()


class CoverageTest(unittest.TestCase):
    def test_every_reader_has_a_conclusion(self):
        """"读 Go 的守卫必须要么在 go 分片、要么有排除理由"——这是判据本体。"""
        listed = set(cov.scopes.GO_SCOPE_GUARDS)
        excluded = set(cov.NOT_GO_SCOPE)
        readers = [p.name for p in (ROOT / "tools").glob("check_*.py")
                   if p.name != "check_go_guard_coverage.py" and cov.reads_go(p)]
        orphans = [n for n in readers if n not in listed and n not in excluded]
        self.assertEqual(orphans, [], f"这些守卫没有归属结论：{orphans}")

    def test_no_overlap_between_lists(self):
        """同时出现在两个清单里会让计数失真（9+4 曾大于 13）。"""
        overlap = set(cov.scopes.GO_SCOPE_GUARDS) & set(cov.NOT_GO_SCOPE)
        self.assertEqual(overlap, set(), f"两个清单有交集：{overlap}")

    def test_exclusions_carry_a_reason(self):
        for name, reason in cov.NOT_GO_SCOPE.items():
            self.assertTrue(reason.strip(), f"{name} 的排除理由不能为空")

    def test_guard_passes_on_repo(self):
        import subprocess
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_go_guard_coverage.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
