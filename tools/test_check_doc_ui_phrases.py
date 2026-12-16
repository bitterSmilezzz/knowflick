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
        """侧栏导航项用 label= 属性或 label: 数据字段承载文案，漏了会误报「知识测验」。"""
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


class EmptyScanTest(unittest.TestCase):
    """扫描根失效时必须报错，不能报「都能在代码里找到」。

    2026-12-13 实测：移走 apps/workbench/src 与 apps/workbench-go 后，
    button_labels() 返回 0（正常 587），而文档里所有「按钮「X」」断言照旧通过，
    守卫打印「都能在代码里找到」并 exit 0。那时它**不在** check_empty_scan_guards
    的名单里——名单只登实测过的，所以盲区就是这样形成的。
    """

    def test_no_labels_is_an_error_not_a_pass(self):
        original = dp.button_labels
        original_docs = dp.DOCS
        with tempfile.TemporaryDirectory() as tmp:
            doc = Path(tmp) / "CLAIM.md"
            doc.write_text("点**按钮「不存在的按钮」**继续。", encoding="utf-8")
            dp.button_labels = lambda: set()
            dp.DOCS = [doc]
            try:
                issues = dp.problems()
            finally:
                dp.button_labels = original
                dp.DOCS = original_docs
        self.assertTrue(issues, "取到 0 个标签时 problems() 必须报错")
        self.assertIn("扫描根失效", issues[0])

    def test_real_label_makes_the_same_doc_pass(self):
        """同一个文档，标签存在时应当通过——否则下限会变成无差别报错。"""
        original = dp.button_labels
        original_docs = dp.DOCS
        with tempfile.TemporaryDirectory() as tmp:
            doc = Path(tmp) / "CLAIM.md"
            doc.write_text("点**按钮「不存在的按钮」**继续。", encoding="utf-8")
            dp.button_labels = lambda: {"不存在的按钮"}
            dp.DOCS = [doc]
            try:
                issues = dp.problems()
            finally:
                dp.button_labels = original
                dp.DOCS = original_docs
        self.assertEqual(issues, [])


class RealRepoTest(unittest.TestCase):
    def test_repo_is_clean(self):
        self.assertEqual(dp.problems(), [])

    def test_guard_runs(self):
        result = subprocess.run([sys.executable, str(ROOT / 'tools' / 'check_doc_ui_phrases.py')],
                                capture_output=True, text=True, timeout=600)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
