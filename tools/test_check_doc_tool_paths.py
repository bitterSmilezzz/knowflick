#!/usr/bin/env python3
"""check_doc_tool_paths.py 的反向测试。

必须证明它**真的会报**，否则只是恒绿的守卫。判据用的是真实存在的工具名，
所以注入一个裸名一定命中。
"""
import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_doc_tool_paths", ROOT / "tools" / "check_doc_tool_paths.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


dp = _load()


class DetectionTest(unittest.TestCase):
    def check(self, content: str):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / "doc.md"
            target.write_text(content, encoding="utf-8")
            original = dp.DOCS
            dp.DOCS = (target,)
            try:
                return dp.problems()
            finally:
                dp.DOCS = original

    def test_bare_command_is_reported(self):
        issues = self.check("跑 python3 check_background_assets.py 看看")
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("裸名", issues[0])
        self.assertIn("tools/check_background_assets.py", issues[0])

    def test_full_path_command_is_fine(self):
        self.assertEqual(self.check("跑 python3 tools/check_background_assets.py 看看"), [])

    def test_dot_slash_path_is_fine(self):
        self.assertEqual(self.check("跑 ./tools/verify_workbench.sh web"), [])

    def test_prose_mention_is_fine(self):
        """正文随文提到工具名不该被要求写全路径——那是文风，不是命令。"""
        self.assertEqual(self.check("由 check_doc_paths.py 守着这条规则"), [])

    def test_unknown_name_is_ignored(self):
        """示例占位名（库里不存在）不该报——它不是真工具。"""
        self.assertEqual(self.check("python3 some_placeholder_name.py"), [])

    def test_bash_and_node_forms_are_both_checked(self):
        self.assertEqual(len(self.check("bash generate_app_icons.py")), 1)
        self.assertEqual(len(self.check("node browser_resource_guard.mjs")), 1)


class RealRepoTest(unittest.TestCase):
    def test_repo_is_clean(self):
        self.assertEqual(dp.problems(), [])

    def test_scan_is_not_empty(self):
        self.assertGreater(sum(1 for p in dp.DOCS if p.is_file()), 3)


if __name__ == "__main__":
    unittest.main()
