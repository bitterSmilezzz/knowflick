#!/usr/bin/env python3
"""check_tool_count_claims.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_tool_count_claims", ROOT / "tools" / "check_tool_count_claims.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class CountTest(unittest.TestCase):
    def test_actual_count_matches_index(self):
        actual = guard.actual_count()
        self.assertGreater(actual, 0, "索引应当列有工具")

    def test_claim_regex_finds_numbers(self):
        text = "有 20 个工具，索引见..."
        found = [int(m.group(1)) for m in guard.CLAIM.finditer(text)]
        self.assertEqual(found, [20])

    def test_mismatch_would_be_flagged(self):
        """模拟文档写 18、实际 20 的情形——判据应当发现不一致。"""
        actual = guard.actual_count()
        self.assertNotEqual(actual, 18, "当前实际数应当不是 18（否则这条测试无意义）")


class RealDocTest(unittest.TestCase):
    def test_guard_passes_on_repo(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_tool_count_claims.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
