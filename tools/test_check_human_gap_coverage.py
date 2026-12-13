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


class ContradictionTest(unittest.TestCase):
    """「提没提」之外还要判「状态对不对」。

    2026-12-13 实测：差距表一直写「7 项全部未验、全部不能自动化」，而其中两项
    在 12-11 就已自动取证——旧判据全绿，因为两边都提到了。能自动判的那部分是：
    真人单已声明有项目「已有自动取证」时，差距表不能再一刀切写「全部未验」。
    """

    def test_all_unverified_next_to_automated_claim_is_contradiction(self):
        gap = "| 4 | 首启验收 | **E3 真人 7 项全部未验** | 用户 |"
        human = "> 第 6、7 项自 2026-12-11 起已有自动取证。"
        self.assertTrue(cov.says_all_unverified_today(gap))
        self.assertTrue(cov.claims_some_automated(human))

    def test_corrected_line_is_not_treated_as_current_claim(self):
        """更正时原样引用旧说法，不该被当成「现在仍这么写」。"""
        gap = "**真人项由 7 项收窄为 5 项**（订正：此格原写「E3 真人 7 项全部未验」）"
        self.assertFalse(cov.says_all_unverified_today(gap))

    def test_quoted_block_is_not_treated_as_current_claim(self):
        gap = "> 原文写「七节全部未验、全部不能自动化」——后半句已不成立。\n\n现行：5 项。"
        self.assertFalse(cov.says_all_unverified_today(gap))

    def test_quoted_block_alone_is_excluded(self):
        """只靠「引用块」这一层排除也能挡住——不带任何更正词。

        上一版用例的引用行里恰好含「原文写」，于是把「引用块排除」删掉后
        这条仍然绿（被更正词那层拦住），变异没被抓到。这条专门只依赖引用块排除。
        """
        gap = "> 七节全部未验、全部不能自动化\n\n现行：真人项为 5 项。"
        self.assertFalse(cov.says_all_unverified_today(gap))

    def test_without_automated_claim_no_contradiction(self):
        """真人单若没声明任何自动取证，差距表写「全部未验」就不算矛盾。"""
        human = "七节都要真人做。"
        self.assertFalse(cov.claims_some_automated(human))


class RealDocsTest(unittest.TestCase):
    def test_current_docs_pass(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_human_gap_coverage.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
