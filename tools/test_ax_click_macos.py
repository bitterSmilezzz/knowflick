#!/usr/bin/env python3
"""ax_click_macos.swift 的静态契约自检（不启动应用、不需要 AX 权限）。

这四条都对应本轮实测踩过的坑——每一条都曾让工具**静默失灵**，
而失灵的后果是把「工具没走到」写成「产品没有这个入口」：

  1. 入口要同时走 app 与 AXWindows。本应用应用元素的 AXChildren 只有菜单栏，
     只走 AXChildren 时访问到 9 个节点就停了。
  2. 匹配要读 AXValue。内容区很多 AXButton/AXGroup 没有 title/description，
     文案挂在 AXValue 上；只查前两者时「全部知识」永远匹配不到。
  3. 找不到要重试。刚起时内容区还没渲染，同一命令行访问 146 节点/0 命中，
     稍后重试则 197 节点/1 命中——立刻 exit 3 会把加载时序写成产品缺陷。
  4. 遍历不要按菜单角色提前 return。那会连窗口子树一起剪掉。
"""
import re
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = ROOT / "tools" / "ax_click_macos.swift"


class ContractTest(unittest.TestCase):
    def test_walks_both_app_and_windows(self):
        text = SOURCE.read_text(encoding="utf-8")
        self.assertIn("walk(app, 0)", text)
        self.assertIn("kAXWindowsAttribute", text)

    def test_matches_on_axvalue_too(self):
        text = SOURCE.read_text(encoding="utf-8")
        self.assertIn("kAXValueAttribute", text)
        self.assertIn("v.contains(needle)", text)

    def test_retries_before_giving_up(self):
        text = SOURCE.read_text(encoding="utf-8")
        self.assertIn("while result.matches.isEmpty", text)
        self.assertIn("Thread.sleep", text)

    def test_does_not_prune_traversal_by_menu_role(self):
        """匹配时避开菜单，但遍历不能提前 return（否则连窗口子树一起剪掉）。

        按**代码行**判，不按整份文件里有没有这个字符串：注释里引用了那句错误写法
        （作为「别这么写」的例子），整文件查找会把注释也当成违规——实测这条断言
        第一版就是这样假红了一次。判据要针对风险本身，不是针对字符串。
        """
        lines = [l.strip() for l in SOURCE.read_text(encoding="utf-8").splitlines()]
        code = [l for l in lines if l and not l.startswith("//")]
        self.assertFalse(any(l == "if skippedRoles.contains(r) { return }" for l in code),
                         "遍历里按菜单角色提前 return 会剪掉窗口子树")

    def test_exit_codes_are_distinguishable(self):
        text = SOURCE.read_text(encoding="utf-8")
        for code in ("exit(1)", "exit(2)", "exit(3)", "exit(4)", "exit(5)"):
            self.assertIn(code, text,
                          "退出码必须能区分「进程不在」「用法错」「没有这个元素」"
                          "「不可按」「匹配多个」，否则调用方只能一律记 SKIP")

    @unittest.skipUnless(sys.platform == "darwin", "swiftc 只在 macOS 上可用")
    def test_compiles(self):
        with tempfile.TemporaryDirectory(prefix="kf-axclick-") as tmp:
            out = Path(tmp) / "axc"
            env = {"TMPDIR": tmp, "PATH": "/usr/bin:/bin:/usr/sbin:/sbin"}
            r = subprocess.run(["swiftc", "-O", str(SOURCE), "-o", str(out)],
                               env=env, capture_output=True, text=True, timeout=180)
            self.assertEqual(r.returncode, 0, r.stderr[-400:])
            self.assertTrue(out.is_file())


if __name__ == "__main__":
    unittest.main()
