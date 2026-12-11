#!/usr/bin/env python3
"""check_frontend_skip_fixtures.py 的自检（离线，不依赖 CI 与真实仓库状态）。

必须写成 unittest.TestCase：门禁用 `python3 -m unittest discover -p ...` 跑它，
没有 TestCase 会直接 NO TESTS RAN（第一版正是栽在这里，门禁当场报退出码 5）。
"""
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_frontend_skip_fixtures as guard


class ParseTest(unittest.TestCase):
    def test_direct_env_in_skip_if(self):
        got = guard.skip_variables('it.skipIf(!process.env.KF_GO_HASH_FIXTURE)("x", () => {})')
        self.assertEqual(got, {"KF_GO_HASH_FIXTURE"})

    def test_alias_then_skip_if(self):
        text = 'const fixture = process.env.KF_A; it.skipIf(!fixture)("x", () => {})'
        self.assertEqual(guard.skip_variables(text), {"KF_A"})

    def test_multiple_skips(self):
        text = ('const a = process.env.KF_A; const b = process.env.KF_B;\n'
                'it.skipIf(!a)("x", () => {});\nit.skipIf(!b)("y", () => {});')
        self.assertEqual(guard.skip_variables(text), {"KF_A", "KF_B"})

    def test_without_skip_if_yields_nothing(self):
        # 没有 skipIf 的文件不该被算成「检查过」——否则计数虚高。
        self.assertEqual(guard.skip_variables("it('x', () => {})"), set())


class MainTest(unittest.TestCase):
    def setUp(self):
        self._ci = guard.ci_variables
        self._exempt = dict(guard.EXEMPT_WITH_REASON)
        self._src = guard.SRC

    def tearDown(self):
        guard.ci_variables = self._ci
        guard.SRC = self._src
        guard.EXEMPT_WITH_REASON.clear()
        guard.EXEMPT_WITH_REASON.update(self._exempt)

    def test_missing_ci_variable_is_red(self):
        # 模拟 2026-12-11 修复前的状态：CI 里一个夹具变量都没有。
        guard.ci_variables = lambda: set()
        guard.EXEMPT_WITH_REASON.clear()
        self.assertNotEqual(guard.main(), 0,
                            "CI 里没有夹具变量时仍然通过——这不就是假绿")

    def test_exempt_allows(self):
        guard.ci_variables = lambda: set()
        guard.EXEMPT_WITH_REASON.clear()
        # 把仓库里实际出现的都登记豁免，应当放行——豁免机制本身要可用。
        for name in ("KF_GO_HASH_FIXTURE", "KF_GO_SYSTEM_BACKUP_FIXTURE",
                     "KF_GO_SQLITE_BACKUP_FIXTURE", "KF_GO_V15_BACKUP_FIXTURE"):
            guard.EXEMPT_WITH_REASON[name] = "自检用"
        self.assertEqual(guard.main(), 0, "全部登记豁免后仍报红——豁免机制失效")

    def test_missing_scan_root_is_red(self):
        # 空扫描必须报错，不能「没找到文件所以通过」。
        guard.SRC = ROOT / "no-such-dir"
        self.assertNotEqual(guard.main(), 0, "扫描根不存在时仍然通过——空扫描假绿")


if __name__ == "__main__":
    unittest.main()
