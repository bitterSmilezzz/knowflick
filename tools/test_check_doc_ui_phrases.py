#!/usr/bin/env python3
"""check_doc_ui_phrases.py 的反向测试。

要证明它**真的会红**：把上一轮实测出的两个错误文案注入文档，守卫必须点名它们；
同时真实存在的文案（如「容易」）必须通过——否则收紧过度会误伤。
"""
import importlib.util
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_doc_ui_phrases", ROOT / "tools" / "check_doc_ui_phrases.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


dp = _load()


class LabelSetTest(unittest.TestCase):
    """按钮文案集合必须真的收进了这几类位置。"""

    def test_scoring_labels_are_collected(self):
        labels = dp.button_labels()
        for expected in ("重来", "较难", "良好", "容易"):
            self.assertIn(expected, labels)

    def test_nav_label_is_collected(self):
        """侧栏导航项用 label= 承载文案，漏了会误报「知识测验」。"""
        self.assertIn("知识测验", dp.button_labels())

    def test_bare_button_text_is_collected(self):
        """「再来一轮温故」是按钮裸文本，不在 <strong> 里。"""
        self.assertIn("再来一轮温故", dp.button_labels())


class DetectionTest(unittest.TestCase):
    """把 DOCS 指到临时文档，逐向验判据。"""

    def check(self, content):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "doc.md"
            target.write_text(content, encoding="utf-8")
            original = dp.DOCS
            dp.DOCS = (target,)
            try:
                return dp.problems()
            finally:
                dp.DOCS = original

    def test_wrong_scoring_label_is_reported(self):
        issues = self.check("按钮「一般」")
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("一般", issues[0])

    def test_another_wrong_label_is_reported(self):
        issues = self.check("按钮「简单」")
        self.assertEqual(len(issues), 1, issues)

    def test_real_label_passes(self):
        self.assertEqual(self.check("按钮「容易」"), [])

    def test_flow_description_is_not_checked(self):
        """含箭头的流程描述不是按钮原文，不该被要求存在。"""
        self.assertEqual(self.check("断言「揭示答案 → 四档评分」"), [])


class RealRepoTest(unittest.TestCase):
    def test_repo_is_clean(self):
        self.assertEqual(dp.problems(), [])

    def test_guard_runs(self):
        result = subprocess.run([sys.executable, str(ROOT / 'tools' / 'check_doc_ui_phrases.py')],
                                capture_output=True, text=True, timeout=600)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
