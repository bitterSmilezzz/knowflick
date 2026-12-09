#!/usr/bin/env python3
"""check_background_assets.py 的反向测试。

守的是「allKeys 的每个 key 都有对应 webp，且不存在没人引用的 webp」。
两个方向都要有区分度：只测一个方向时，另一边的退化不会被发现。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_background_assets", ROOT / "tools" / "check_background_assets.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ba = _load()


class ProblemsTest(unittest.TestCase):
    """把 theme_keys / background_files 换成夹具，逐向验判据。"""

    def check(self, keys, files, wired=False, shipped=0):
        """四个判据全部换成夹具：新增的产物侧两条也必须可控，否则测试会耦合真实产物。"""
        originals = (ba.theme_keys, ba.background_files,
                     ba.image_url_is_wired, ba.shipped_backgrounds)
        ba.theme_keys = lambda: keys
        ba.background_files = lambda: files
        ba.image_url_is_wired = lambda: wired
        ba.shipped_backgrounds = lambda: shipped
        try:
            return ba.problems()
        finally:
            (ba.theme_keys, ba.background_files,
             ba.image_url_is_wired, ba.shipped_backgrounds) = originals

    def test_perfect_match_has_no_problem(self):
        self.assertEqual(self.check(["ai", "math"], ["ai", "math"]), [])

    def test_key_without_file_is_reported(self):
        """404 空背景这条：key 有、文件没有。"""
        issues = self.check(["ai", "math"], ["ai"])
        self.assertEqual(len(issues), 1)
        self.assertIn("math", issues[0])
        self.assertIn("404", issues[0])

    def test_file_without_key_is_reported(self):
        """白占体积这条：文件有、没人引用。"""
        issues = self.check(["ai"], ["ai", "orphan"])
        self.assertEqual(len(issues), 1)
        self.assertIn("orphan", issues[0])

    def test_both_directions_reported_together(self):
        issues = self.check(["ai", "math"], ["ai", "orphan"])
        self.assertEqual(len(issues), 2, issues)

    def test_wired_but_nothing_shipped_is_reported(self):
        """这是最初的真盲区：仓库名字全对，安装包里却是 0 张（实测过的形态）。"""
        issues = self.check(["ai"], ["ai"], wired=True, shipped=0)
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("安装包里底图为 0", issues[0])
        self.assertIn("publicDir", issues[0])

    def test_not_wired_but_shipped_is_reported(self):
        """反方向：没人用却被打进包，白占体积还带来授权负担。"""
        issues = self.check(["ai"], ["ai"], wired=False, shipped=42)
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("没有调用点", issues[0])
        self.assertIn("授权负担", issues[0])

    def test_consistent_states_are_clean(self):
        """两种自洽状态：接了图且图在包里；没接图且包里没有。"""
        self.assertEqual(self.check(["ai"], ["ai"], wired=True, shipped=42), [])
        self.assertEqual(self.check(["ai"], ["ai"], wired=False, shipped=0), [])


class RealRepoTest(unittest.TestCase):
    def test_repo_matches(self):
        self.assertEqual(ba.problems(), [])

    def test_counts_are_nontrivial(self):
        """空集合也能「零差集」，所以必须同时看数量。"""
        self.assertGreaterEqual(len(ba.background_files()), 10)
        self.assertGreaterEqual(len(ba.theme_keys()), 10)

    def test_parse_failure_is_reported_not_silently_empty(self):
        """解析不到 allKeys 时必须报错，而不是返回空集合让守卫「通过」。"""
        original = ba.THEME
        import tempfile
        with tempfile.NamedTemporaryFile("w", suffix=".ts", delete=False, encoding="utf-8") as handle:
            handle.write("// 没有 allKeys\n")
            broken = Path(handle.name)
        ba.THEME = broken
        try:
            with self.assertRaises(ValueError):
                ba.theme_keys()
        finally:
            ba.THEME = original
            broken.unlink(missing_ok=True)


if __name__ == "__main__":
    unittest.main()
