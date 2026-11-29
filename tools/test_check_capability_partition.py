#!/usr/bin/env python3
"""反向测试：确认划分守卫抓得住漏项与重项。"""

from pathlib import Path
import sys
import unittest
from collections import Counter

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from check_capability_partition import declared, listed  # noqa: E402


class PartitionGuard(unittest.TestCase):
    def test_map_covers_every_declared_id_exactly_once(self):
        ids = declared()
        rows = listed()
        counts = Counter(rows)
        self.assertEqual([i for i in ids if i not in counts], [], "有项目没进图谱")
        self.assertEqual([k for k in counts if k not in set(ids)], [], "图谱里有不存在的编号")
        self.assertEqual({k: v for k, v in counts.items() if v > 1}, {}, "有项目重复出现")
        self.assertEqual(len(rows), len(ids))

    def test_declared_ids_are_unique_in_catalog(self):
        ids = declared()
        self.assertEqual(len(ids), len(set(ids)), "能力目录里编号重复")

    def test_partition_arithmetic_matches_domain_totals(self):
        # 图谱总览里写的项数之和必须等于 182——手改域边界时最容易忘记改这里。
        text = (ROOT / "docs" / "product" / "UNIFIED_CAPABILITY_MAP.md").read_text(encoding="utf-8")
        import re
        totals = [int(m.group(1)) for m in re.finditer(r"^\| DM\d+ \|[^|]*\| (\d+) \|", text, re.M)]
        self.assertEqual(len(totals), 14, f"域数量应为 14，实际 {len(totals)}")
        self.assertEqual(sum(totals), 182, f"各域项数之和应为 182，实际 {sum(totals)}")


if __name__ == "__main__":
    unittest.main()