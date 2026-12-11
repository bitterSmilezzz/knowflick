#!/usr/bin/env python3
"""measure_startup_macos.py 的口径自检（不启动应用、不需要 .app）。

守四件事，全部来自 2026-12-11 的实测教训：
  1. 锁屏必须被认出来，并且只关掉内容检查点——否则 t_webarea/t_content
     会一直等满超时，看上去像「启动很慢」；
  2. 读不到就是 None，不能折成 0（0 毫秒是假通过）；
  3. 平台判断要能打桩（CI 跑 ubuntu；直接读 sys.platform 会让期望 0/1 的
     用例在 Linux 上全拿到 2 —— 仓库踩过这个坑）；
  4. 「未测到」与「慢」在输出里必须字面可区分。
"""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import measure_startup_macos as m  # noqa: E402


class PlatformTest(unittest.TestCase):
    def test_platform_is_stubbable(self):
        """平台判断抽成函数才能被打桩；本机是 darwin 时必须为真。"""
        original = sys.platform
        try:
            sys.platform = "linux"
            self.assertFalse(m.platform_supported())
            sys.platform = "darwin"
            self.assertTrue(m.platform_supported())
        finally:
            sys.platform = original


class LockedSemanticsTest(unittest.TestCase):
    def test_locked_turns_content_off(self):
        """锁屏时 content 必须被关掉：否则两项永远等满超时，会被读成「慢」。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("if locked and not args.skip_content:", text)
        branch = text[text.index("if locked and not args.skip_content:"):]
        self.assertIn("args.skip_content = True", branch.split("readings")[0])

    def test_locked_reason_mentions_not_slow(self):
        """输出里要把「未测到」与「慢」分开，免得被引用成性能回归。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("不是慢", text)
        self.assertIn("未测到", text)

    def test_no_collapse_of_none_to_zero(self):
        """fmt 必须把 None 印成「未测到」，不能 int(None) 或当成 0。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn('"未测到" if v is None else', text)
        self.assertNotIn("v or 0", text)


class ProbeResolutionTest(unittest.TestCase):
    def test_documented_probe_cost_is_stated(self):
        """子进程探针的偏大读数必须在文件头写明，否则会与进程内读数混用。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("189–195 ms", text)
        self.assertIn("312–655 ms", text)
        self.assertIn("不是应用变慢", text)


class UsageTest(unittest.TestCase):
    def test_requires_app_argument(self):
        """不给 --app 必须报错退出，不能默默返回「没问题」。"""
        r = subprocess.run([sys.executable, str(ROOT / "tools" / "measure_startup_macos.py")],
                           capture_output=True, text=True, timeout=60)
        self.assertEqual(r.returncode, 2, r.stderr)

    def test_missing_binary_is_error(self):
        """路径里没有可执行文件时必须 exit 1，而不是把空读数当成功。"""
        r = subprocess.run([sys.executable, str(ROOT / "tools" / "measure_startup_macos.py"),
                            "--app", str(ROOT / "tools")],
                           capture_output=True, text=True, timeout=60)
        self.assertEqual(r.returncode, 1, r.stderr)


if __name__ == "__main__":
    unittest.main()
