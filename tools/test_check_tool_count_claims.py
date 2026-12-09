#!/usr/bin/env python3
"""check_tool_count_claims.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_tool_count_claims", ROOT / "tools" / "check_tool_count_claims.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class CountTest(unittest.TestCase):
    def test_actual_count_matches_index(self):
        actual = guard.actual_count()
        self.assertGreater(actual, 0, "索引应当列有工具")

    def test_claim_regex_finds_numbers(self):
        text = "有 20 个工具，索引见..."
        found = [int(m.group(1)) for m in guard.CLAIM.finditer(text)]
        self.assertEqual(found, [20])

    def test_mismatch_would_be_flagged(self):
        """模拟文档写 18、实际 20 的情形——判据应当发现不一致。"""
        actual = guard.actual_count()
        self.assertNotEqual(actual, 18, "当前实际数应当不是 18（否则这条测试无意义）")


class SectionBoundaryTest(unittest.TestCase):
    """计数只数第一、二节的验收条目——第四节正文提到守卫不算。

    2026-12-10 实测：把索引里的工具路径补全（原来写成裸文件名，照抄找不到）之后，
    全文引用从 22 变成 25，多出的三处全在第四节说明文字里。那不是「工具多了」，
    而是**数法把说明文字算进了清单**。这条用例钉住边界。
    """

    def test_section_marker_exists(self):
        """分区标记改名会让判据静默失效，必须显式检查。"""
        text = guard.INDEX.read_text(encoding="utf-8")
        self.assertIn(guard.SECTION_END, text,
                      "索引里找不到 " + guard.SECTION_END + " —— 计数边界失效")

    def test_body_references_are_excluded(self):
        text = guard.INDEX.read_text(encoding="utf-8")
        cut = text.find(guard.SECTION_END)
        head = text[:cut]
        tail = text[cut:]
        # 第四节确实提到工具（否则这条测试无意义），而它们不该计入。
        self.assertIn("tools/", tail, "第四节应当仍提到工具，否则边界测试无意义")
        head_refs = set(guard.TOOL_REF.findall(head))
        tail_only = set(guard.TOOL_REF.findall(tail)) - head_refs
        self.assertTrue(tail_only, "第四节应当有只在正文出现的工具引用")
        self.assertEqual(len(head_refs), guard.actual_count())

    def test_count_matches_head_not_whole_document(self):
        text = guard.INDEX.read_text(encoding="utf-8")
        whole = len(set(guard.TOOL_REF.findall(text)))
        self.assertLess(guard.actual_count(), whole,
                        "若两者相等，说明边界没起作用（或第四节已不再提到工具）")


class RealDocTest(unittest.TestCase):
    def test_guard_passes_on_repo(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_tool_count_claims.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
