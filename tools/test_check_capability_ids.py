#!/usr/bin/env python3
"""反向测试：确认 check_capability_ids 真的会报错，而不是永远通过。

守卫最危险的失败模式是「什么都报不出来」。这里每条用例都故意造坏输入，要求必须报出来；
再补好输入，要求不许误报。
"""

from pathlib import Path
import re
import sys
import unittest

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from check_capability_ids import ID_RE, declared_ids  # noqa: E402


def refs(text: str) -> list[str]:
    return [m.group(1) + m.group(2) for m in ID_RE.finditer(text)]


class CapabilityIdGuard(unittest.TestCase):
    def test_catalog_declares_every_group(self):
        ids = declared_ids()
        self.assertEqual(len(ids), 182, f"能力项目数变了：{len(ids)}")
        for group in "ABCDEFGHIJKLMN":
            self.assertTrue(any(i.startswith(group) for i in ids), f"{group} 组一项都没有")

    def test_full_id_is_recognised(self):
        self.assertEqual(refs("见 A15 与 M12"), ["A15", "M12"])

    def test_longer_number_is_not_truncated(self):
        # A150 不能被认成 A15——那样会把一个不存在的编号读成存在的。
        self.assertEqual(refs("A150 不是编号"), [])

    def test_trailing_letter_does_not_match(self):
        self.assertEqual(refs("A15x"), [])

    def test_group_outside_range_is_ignored(self):
        # O12 不在 A–N 里，不该被当成能力编号。
        self.assertEqual(refs("O12 P12"), [])

    def test_unknown_id_is_detectable(self):
        ids = declared_ids()
        self.assertNotIn("A99", ids)
        self.assertIn("A99", refs("见 A99"))

    def test_real_document_ids_all_exist(self):
        ids = declared_ids()
        survey = ROOT / "docs/product/research/2026-11-29-cross-product-capability-survey.md"
        text = survey.read_text(encoding="utf-8")
        missing = sorted({r for r in refs(text) if r not in ids})
        self.assertEqual(missing, [], f"调研文档引用了不存在的编号：{missing}")


if __name__ == "__main__":
    unittest.main()