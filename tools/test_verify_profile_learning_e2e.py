#!/usr/bin/env python3
"""verify_profile_learning_e2e.py 的判据测试（不需要真实模型）。

真实模型那条要回环中转，不能进默认门禁；但**判据本身**必须每轮都验——
否则「模型编造证据 id 会被拒绝」这句话就没人守，等真实模型跑偏时才暴露。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "verify_profile_learning_e2e", ROOT / "tools" / "verify_profile_learning_e2e.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


pe = _load()
ALLOWED = ["note-aaaaaaaa", "note-bbbbbbbb"]


class ParseTest(unittest.TestCase):
    def test_valid_proposals_are_accepted(self):
        text = '[{"content":"早上复习","evidenceIds":["note-aaaaaaaa"]}]'
        result = pe.parse_proposals(text, ALLOWED)
        self.assertEqual(len(result), 1)
        self.assertEqual(result[0]["content"], "早上复习")

    def test_invented_evidence_is_rejected(self):
        """模型凭空编造 id 时不能采纳——这是这条验收的核心判据。"""
        text = '[{"content":"编造","evidenceIds":["note-fake-999"]}]'
        with self.assertRaises(RuntimeError) as ctx:
            pe.parse_proposals(text, ALLOWED)
        self.assertIn("不在本次选中范围", str(ctx.exception))

    def test_duplicate_evidence_is_rejected(self):
        text = '[{"content":"a","evidenceIds":["note-aaaaaaaa","note-aaaaaaaa"]}]'
        with self.assertRaises(RuntimeError):
            pe.parse_proposals(text, ALLOWED)

    def test_non_array_is_rejected(self):
        with self.assertRaises(RuntimeError) as ctx:
            pe.parse_proposals('{"content":"x"}', ALLOWED)
        self.assertIn("不是 JSON 数组", str(ctx.exception))

    def test_code_fence_is_tolerated(self):
        text = '```json\n[{"content":"a","evidenceIds":["note-aaaaaaaa"]}]\n```'
        self.assertEqual(len(pe.parse_proposals(text, ALLOWED)), 1)

    def test_empty_array_is_zero_proposals(self):
        """空数组是合法返回，但**调用方**必须把它判成失败（提不出建议等于没验）。"""
        self.assertEqual(pe.parse_proposals("[]", ALLOWED), [])

    def test_empty_content_is_rejected(self):
        with self.assertRaises(RuntimeError):
            pe.parse_proposals('[{"content":"  ","evidenceIds":["note-aaaaaaaa"]}]', ALLOWED)


class SentinelTest(unittest.TestCase):
    """被排除的笔记不能进请求——这条在发请求前就该拦住。"""

    def test_sentinel_not_in_built_prompt(self):
        prompt = pe.build_user_prompt(pe.NOTES)
        self.assertNotIn(pe.SENTINEL_BODY, prompt)
        self.assertNotIn(pe.SENTINEL_ID, prompt)

    def test_selected_notes_are_in_prompt(self):
        prompt = pe.build_user_prompt(pe.NOTES)
        for note in pe.NOTES:
            self.assertIn(note["id"], prompt)
            self.assertIn(note["body"], prompt)


class SourcePromptTest(unittest.TestCase):
    def test_system_prompt_comes_from_source(self):
        """必须与 TS 源码同一份文本——另写一份就会漂移。"""
        prompt = pe.source_prompt()
        self.assertIn("只输出 JSON 数组", prompt)
        text = pe.THEME.read_text(encoding="utf-8")
        self.assertIn(prompt, text)


if __name__ == "__main__":
    unittest.main()
