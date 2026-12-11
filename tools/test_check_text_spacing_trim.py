#!/usr/bin/env python3
"""check_text_spacing_trim.mjs 的契约自检（不启浏览器）。

守四件事：
  1. 量的是**排印宽度**，不是「属性是否被支持」——两者在 2026-12-03 的实测里就不一致
     （supports 为 true，但宽度零变化）。只查 supports 会把「没效果」写成「有效果」。
  2. 默认阈值存在且可调：零变化要判成「没改变」，不能被浮点噪声骗成「有效果」。
  3. 输出必须写明「不说明好不好看」——这一项的美丑只能人眼判，工具不能越界。
  4. 用法错误要 exit 2，测量失败要 exit 1，两者不能混。
"""
import re
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TOOL = ROOT / "tools" / "check_text_spacing_trim.mjs"


class ContractTest(unittest.TestCase):
    def test_measures_rendered_width_not_support(self):
        text = TOOL.read_text(encoding="utf-8")
        self.assertIn("getBoundingClientRect", text)
        self.assertIn("setProperty", text)
        # supports 只作为参考输出，不能是唯一判据。
        self.assertIn("supported", text)
        self.assertIn("Math.abs(delta) <= tolerance", text)

    def test_default_tolerance_exists(self):
        text = TOOL.read_text(encoding="utf-8")
        self.assertRegex(text, r"let tolerance = [0-9.]+;")

    def test_states_the_visual_limit(self):
        text = TOOL.read_text(encoding="utf-8")
        self.assertIn("不说明「好不好看」", text)

    def test_both_outcomes_are_reported(self):
        """有变化与没变化都要有明确结论，不能只写一种。"""
        text = TOOL.read_text(encoding="utf-8")
        self.assertIn("没有改变排印宽度", text)
        self.assertIn("确实改变了宽度", text)

    def test_usage_error_exits_2(self):
        text = TOOL.read_text(encoding="utf-8")
        self.assertEqual(len(re.findall(r"process.exit\(2\)", text)), 2)


if __name__ == "__main__":
    unittest.main()