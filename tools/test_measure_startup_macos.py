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

    def test_locked_reason_has_control_evidence(self):
        """锁屏理由要带**对照**，不能只说「本应用没渲染」。

        实测（2026-12-11 晚，同一登录窗口会话）：TextEdit 起得来但 cgcount=0、
        Finder cgcount=0，而本应用 cgcount=1——那个会话里谁都拿不到内容。
        没有这条对照，「内容不渲染」就会被误读成产品缺陷。
        """
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("TextEdit 起得来但", text)
        self.assertIn("不是本应用的问题", text)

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
    """这两个是**子进程**用例：被测脚本自己会读 sys.platform。

    上一轮踩的坑：只在本进程里把 sys.platform 打桩成 linux 再跑，子进程仍是 darwin，
    于是本地「模拟 Linux」全绿、CI 上照样红（run 48738870016 实测 2 != 1）。
    打桩必须打到**被测进程真正会读的那个条件**上（这里用 --expect-platform 传下去），
    否则验证的是测试自己的平台，不是被测入口的平台。
    """

    def run_tool(self, *args: str) -> subprocess.CompletedProcess:
        return subprocess.run([sys.executable, str(ROOT / "tools" / "measure_startup_macos.py"),
                               *args], capture_output=True, text=True, timeout=60)

    def test_requires_app_argument(self):
        """不给 --app 必须报错退出，不能默默返回「没问题」。"""
        r = self.run_tool()
        self.assertEqual(r.returncode, 2, r.stderr)

    @unittest.skipUnless(sys.platform == "darwin", "缺二进制那条要求平台判断先放行")
    def test_missing_binary_is_error(self):
        """路径里没有可执行文件时必须 exit 1，而不是把空读数当成功。"""
        r = self.run_tool("--app", str(ROOT / "tools"))
        self.assertEqual(r.returncode, 1, r.stderr)

    def test_non_macos_short_circuits_to_skip(self):
        """非 macOS 必须记 SKIP（exit 2），且**先于**任何 --app 检查。

        Linux 门禁上这条才是真正会走到的分支；它得能被验证，
        所以工具要接受 --expect-platform 把这个条件注射进去。
        """
        r = self.run_tool("--expect-platform", "linux", "--app", str(ROOT / "tools"))
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("跳过", r.stdout + r.stderr)


class ProbeCaliberTest(unittest.TestCase):
    """内容计数必须用探针首行的 `nonMenuNodes`，不能自己另算一套。

    2026-11 实测教训：工具原先自己按 STRUCTURAL_ROLES 累加角色计数，
    而探针的角色行（带 "other "/"menu " 前缀）根本不在首行里 → 永远数成 0，
    于是**解锁会话下也报「未测到」**，把「已渲染」误记成「测不到」。
    这类错会直接把结论反转，所以用静态断言钉住。
    """

    def test_uses_probe_nonmenu_nodes(self):
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn(r"nonMenuNodes", text)
        self.assertIn("nonmenu_n >= CONTENT_THRESHOLD", text)

    def test_reports_captured_node_count(self):
        """两个检查点时间常相等：必须同时报出被捕捉到的节点数，否则会被读成「瞬间填满」。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("t_webarea={fmt(t_webarea)}ms(nodes={webarea_at})", text)
        self.assertIn("不要因为两个数字相等就声称", text)

    def test_requires_complete_observation(self):
        """截断或读失败时不能下结论——这是探针 exit 3 那条约定的延续。"""
        text = (ROOT / "tools" / "measure_startup_macos.py").read_text(encoding="utf-8")
        self.assertIn("truncated=0", text)
        self.assertIn("readErrors=0", text)


if __name__ == "__main__":
    unittest.main()
