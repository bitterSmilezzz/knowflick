#!/usr/bin/env python3
"""check_acceptance_index.py 的反向测试。

守的是「验收索引不能指向不存在的工具」——改名后索引不跟着改，
接手的人会照着一条跑不了的命令折腾。
"""
import re
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


class ToolRefRegexTest(unittest.TestCase):
    def test_matches_tool_paths(self):
        pattern = re.compile(r"tools/[A-Za-z0-9_./-]+")
        refs = pattern.findall("跑 `tools/verify_wal_crash.py` 与 tools/check_gate_scopes.py")
        self.assertEqual(sorted(refs), ["tools/check_gate_scopes.py", "tools/verify_wal_crash.py"])

    def test_does_not_match_plain_names(self):
        pattern = re.compile(r"tools/[A-Za-z0-9_./-]+")
        self.assertEqual(pattern.findall("verify_wal_crash.py 没有 tools/ 前缀"), [])


class RealIndexTest(unittest.TestCase):
    def test_all_referenced_tools_exist(self):
        index = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"
        refs = re.findall(r"tools/[A-Za-z0-9_./-]+", index.read_text(encoding="utf-8"))
        self.assertTrue(refs, "索引里应当列有工具")
        missing = [ref for ref in refs if not (ROOT / ref).exists()]
        self.assertEqual(missing, [], f"索引引用了不存在的工具：{missing}")

    def test_guard_passes_on_repo(self):
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_acceptance_index.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
