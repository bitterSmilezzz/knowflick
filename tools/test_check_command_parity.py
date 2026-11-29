#!/usr/bin/env python3
"""反向测试：确认 check_command_parity 真的在守东西，而不是永远通过。

守卫最危险的失败模式是「什么都报不出来」——那是一条永远绿的假覆盖。
这里每条用例都故意造一个坏输入，要求守卫**必须**报出来；再补一条好输入，
要求守卫**不许**误报。
"""

from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parent.parent

sys.path.insert(0, str(ROOT / "tools"))
from check_command_parity import (  # noqa: E402
    GO_METHOD_RE,
    TS_ENTRY_RE,
    collect_problems,
    parse_go_methods,
    parse_ts_entries,
)


class CommandParityGuard(unittest.TestCase):
    def test_missing_go_method_is_reported(self):
        entries = [("note_list", "PreviewService", "ListNotes")]
        problems = collect_problems(entries, {"PreviewService": {"SaveMaterial"}})
        self.assertEqual(len(problems), 1)
        self.assertIn("ListNotes", problems[0])

    def test_existing_go_method_is_clean(self):
        entries = [("note_list", "PreviewService", "ListNotes")]
        problems = collect_problems(entries, {"PreviewService": {"ListNotes"}})
        self.assertEqual(problems, [])

    def test_unknown_service_is_reported(self):
        entries = [("x", "GhostService", "Foo")]
        problems = collect_problems(entries, {"PreviewService": {"Foo"}})
        self.assertEqual(len(problems), 1)
        self.assertIn("GhostService", problems[0])

    def test_duplicate_command_name_is_reported(self):
        entries = [
            ("note_list", "PreviewService", "ListNotes"),
            ("note_list", "PreviewService", "ListNotesScoped"),
        ]
        problems = collect_problems(entries, {"PreviewService": {"ListNotes", "ListNotesScoped"}})
        self.assertTrue(any("重复" in p for p in problems), problems)

    def test_null_entry_is_not_counted(self):
        # null 表示「还没接后端」，不该算成缺失。
        text = '  "future_command": null,\n  "note_list": {"service": "PreviewService","method": "ListNotes"}'
        entries = parse_ts_entries(text)
        self.assertEqual([e[0] for e in entries], ["note_list"])

    def test_empty_table_is_reported(self):
        # 解析口径坏了（正则被改坏、文件被清空）时必须报错，不能看起来像「全通过」。
        problems = collect_problems([], {"PreviewService": {"ListNotes"}})
        self.assertEqual(len(problems), 1)
        self.assertIn("一条", problems[0])

    def test_go_method_regex_matches_pointer_and_value_receivers(self):
        pointer = GO_METHOD_RE.findall("func (s *PreviewService) SaveMaterial(x string) error {")
        value = GO_METHOD_RE.findall("func (s PreviewService) Helper() {}")
        self.assertEqual(pointer, [("PreviewService", "SaveMaterial")])
        self.assertEqual(value, [("PreviewService", "Helper")])

    def test_ts_entry_regex_ignores_entries_without_method(self):
        text = '  "a": {"service": "PreviewService"},\n  "b": {"service": "PreviewService","method": "M"}'
        entries = parse_ts_entries(text)
        self.assertEqual([e[0] for e in entries], ["b"])

    def test_real_repository_is_clean(self):
        entries = parse_ts_entries(
            (ROOT / "apps/workbench/src/shell/bridge/commandTable.ts").read_text(encoding="utf-8")
        )
        go_methods = parse_go_methods(ROOT / "apps/workbench-go")
        problems = collect_problems(entries, go_methods)
        self.assertEqual(problems, [], "\n".join(problems))
        self.assertGreater(len(entries), 100)


if __name__ == "__main__":
    unittest.main()
