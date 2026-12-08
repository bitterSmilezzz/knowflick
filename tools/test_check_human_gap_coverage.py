#!/usr/bin/env python3
"""check_human_gap_coverage.py 的反向测试。

这道守卫的判据改过两次：先是文字匹配（"安装版的测验入口" vs "安装版里的测验页" 失配，
误报），后改成按节号引用。测试要钉住"节号覆盖"这条现在的判据。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_human_gap_coverage", ROOT / "tools" / "check_human_gap_coverage.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


cov = _load()


class SectionCoveredTest(unittest.TestCase):
    def test_single_section_reference(self):
        self.assertTrue(cov._section_covered(3, "见第 3 节"))

    def test_range_covers_middle(self):
        self.assertTrue(cov._section_covered(4, "真人验收单第 1–7 节"))

    def test_range_excludes_outside(self):
        self.assertFalse(cov._section_covered(6, "只看第 1–5 节"))

    def test_no_reference_means_uncovered(self):
        self.assertFalse(cov._section_covered(2, "差距表里没有节号"))

    def test_ascii_hyphen_also_works(self):
        self.assertTrue(cov._section_covered(5, "第 1-9 节"))


class RealDocsTest(unittest.TestCase):
    def test_current_docs_pass(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_human_gap_coverage.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
