#!/usr/bin/env python3
"""check_comment_tool_refs.py 的反向测试。

这道守卫第一版用 findall，被捕获组坑了——25 条"引用了不存在的工具：py"的假红。
改动后修成 finditer，测试要钉住"取整段匹配"这条。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_comment_tool_refs", ROOT / "tools" / "check_comment_tool_refs.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class RegexTest(unittest.TestCase):
    def test_finditer_gives_full_path_not_group(self):
        """findall 在有捕获组时只返回 py/sh/mjs——这是第一版的假红根因。"""
        text = "见 tools/verify_wal_crash.py 与 tools/verify_workbench.sh"
        full = {m.group(0) for m in guard.TOOL_REF.finditer(text)}
        self.assertEqual(full, {"tools/verify_wal_crash.py", "tools/verify_workbench.sh"})
        groups = set(guard.TOOL_REF.findall(text))
        self.assertEqual(groups, {"py", "sh"}, "findall 只给组内容（反证）")


class RealRepoTest(unittest.TestCase):
    def test_all_referenced_tools_exist(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_comment_tool_refs.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
