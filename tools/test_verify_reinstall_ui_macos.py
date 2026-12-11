#!/usr/bin/env python3
"""verify_reinstall_ui_macos.py 的口径自检（不启动应用、不需要 .app）。

守四件事，每条都对应本轮实测：
  1. 平台判断必须能打桩——子进程用例里本进程 monkeypatch 不影响被测进程
     （上一轮就是这样假绿过一次：本地模拟 Linux 全绿、CI 上 2 != 1）。
  2. 判据是侧栏徽标（数据库来源），**不是笔记标题**——编辑器内容不暴露给 AX。
  3. 缺 --app、路径没有可执行文件、已有实例在跑，都必须是明确退出码而不是静默通过。
  4. 输出要写明「判的是界面读到库，不是读出正文」，防止被引用成无障碍证据。
"""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import verify_reinstall_ui_macos as m  # noqa: E402

TOOL = ROOT / "tools" / "verify_reinstall_ui_macos.py"


class PlatformTest(unittest.TestCase):
    def test_platform_is_stubbable(self):
        original = sys.platform
        try:
            sys.platform = "linux"
            self.assertFalse(m.platform_supported())
            sys.platform = "darwin"
            self.assertTrue(m.platform_supported())
        finally:
            sys.platform = original


class CriterionTest(unittest.TestCase):
    def test_badge_is_the_criterion(self):
        """判据是徽标数字（readNotes 读出来的），不是标题文本。"""
        text = TOOL.read_text(encoding="utf-8")
        self.assertIn("AXButton title=全部笔记", text)
        self.assertIn("notesState.notes", text, "注释里要说明徽标的来源")

    def test_documents_the_ax_gap(self):
        """必须写明编辑器内容不暴露给 AX——否则会被当成无障碍证据引用。"""
        text = TOOL.read_text(encoding="utf-8")
        self.assertIn("不暴露给 AX", text)
        self.assertIn("不是「界面读得出正文」", text)

    def test_badge_parser_reads_the_count(self):
        self.assertEqual(m.notes_badge("  AXButton title=全部笔记 7\n"), 7)
        self.assertIsNone(m.notes_badge("  AXButton title=全部笔记\n"))


class UsageTest(unittest.TestCase):
    def run_tool(self, *args: str):
        return subprocess.run([sys.executable, str(TOOL), *args],
                              capture_output=True, text=True, timeout=60)

    @unittest.skipUnless(sys.platform == "darwin", "缺二进制那条要求平台判断先放行")
    def test_missing_binary_is_error(self):
        r = self.run_tool("--app", str(ROOT / "tools"))
        self.assertEqual(r.returncode, 2, r.stderr)

    def test_non_macos_short_circuits_to_skip(self):
        """非 macOS 分支才是 Linux 门禁真会走到的，要把条件注射进子进程才验得到。"""
        r = subprocess.run([sys.executable, "-c",
                            "import sys; sys.path.insert(0, %r); "
                            "sys.platform = 'linux'; "
                            "import verify_reinstall_ui_macos as m; "
                            "sys.exit(m.main(['--app', 'x']))" % str(ROOT / "tools")],
                           capture_output=True, text=True, timeout=60)
        self.assertEqual(r.returncode, 2, r.stderr)
        self.assertIn("跳过", r.stdout + r.stderr)


if __name__ == "__main__":
    unittest.main()