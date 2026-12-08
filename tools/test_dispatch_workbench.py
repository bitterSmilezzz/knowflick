#!/usr/bin/env python3
"""`dispatch_workbench.py` 预检判据的反向测试。

这条预检是为了拦住「同分支连开两轮导致前一轮被取消」。它必须真的会拦——
否则只是一句提示。所以这里直接喂假的运行列表，看它是否拒绝。

用假数据而不是真去 dispatch：测试不能改变仓库的云端状态。
"""
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import dispatch_workbench as guard  # noqa: E402


class ActiveRunsTest(unittest.TestCase):
    def test_active_statuses_are_treated_as_blocking(self):
        """正在跑 / 排队中都必须挡住——排队中的一轮同样会在启动时取消前一轮。"""
        for status in ("in_progress", "queued", "pending", "waiting", "requested"):
            self.assertIn(status, guard.ACTIVE, f"{status} 应当算作进行中")

    def test_finished_statuses_are_not_blocking(self):
        """已完成的不该挡住下一次 dispatch，否则永远开不了新的。"""
        for status in ("completed", "conclusion", ""):
            self.assertNotIn(status, guard.ACTIVE, f"{status} 不该算作进行中")


class GuardRefusesTest(unittest.TestCase):
    """把 gh 换成假实现，验证「有在跑的就返回 1」这条判据真的生效。"""

    def setUp(self):
        self.original = guard.active_runs

    def tearDown(self):
        guard.active_runs = self.original

    def _run_main(self, branch="test/branch") -> int:
        sys.argv = ["dispatch_workbench.py", "--branch", branch, "--check"]
        return guard.main()

    def test_blocks_when_one_run_is_active(self):
        guard.active_runs = lambda branch: [{"databaseId": 1, "headSha": "a" * 8,
                                             "status": "in_progress"}]
        self.assertEqual(self._run_main(), 1)

    def test_allows_when_nothing_is_active(self):
        guard.active_runs = lambda branch: []
        self.assertEqual(self._run_main(), 0)

    def test_fails_loudly_when_listing_breaks(self):
        def boom(branch):
            raise RuntimeError("gh 挂了")
        guard.active_runs = boom
        self.assertEqual(self._run_main(), 1)


if __name__ == "__main__":
    unittest.main()
