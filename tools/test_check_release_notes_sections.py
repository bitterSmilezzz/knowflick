#!/usr/bin/env python3
"""`check_release_notes_sections.py` 的反向测试。

守的是「缺一段会红」这件事本身：如果守卫只在齐备时通过、缺失时也通过，
那它只是给发布说明加了一句注解。三条退化各自对应一段被删掉的情形。
"""
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_release_notes_sections as guard  # noqa: E402

DRAFT = ROOT / "docs" / "workbench_RELEASE_0.9.0-rc3-DRAFT.md"


class ReleaseNotesSectionsTest(unittest.TestCase):
    def setUp(self):
        self.text = DRAFT.read_text(encoding="utf-8")
        self.assertEqual(guard.check(DRAFT), [], "当前草稿应当三段齐全")

    def _without(self, needle: str) -> list[str]:
        return guard.check_text_for_test(self.text.replace(needle, ""))

    def test_missing_unsigned_note_fails(self):
        """删掉「未签名」那一段，必须在顶部找不到它。"""
        stripped = self.text
        for needle in ("未签名说明", "ad-hoc", "adhoc", "未经 Apple 公证"):
            stripped = stripped.replace(needle, "")
        self.assertIn("未签名说明", guard.check_text_for_test(stripped))

    def test_missing_verify_step_fails(self):
        stripped = self.text.replace("SHA256SUMS", "").replace("shasum", "")
        self.assertIn("校验方法", guard.check_text_for_test(stripped))

    def test_missing_rollback_fails(self):
        stripped = self.text.replace("回滚", "").replace("装回上一版", "")
        self.assertIn("回滚", guard.check_text_for_test(stripped))

    def test_sections_must_be_in_the_intro(self):
        """把三段整体搬到正文之后必须报红：用户看不到就等于没有。

        **这条测试自己踩过一次坑**：第一版只是把原文在第一个 `##` 处切开又原样接回去，
        三段其实还在导言里，于是守卫判「齐备」、用例反而红——错的是用例，不是守卫。
        现在真的把三段摘出来、追加到文件末尾。
        """
        lines = self.text.splitlines()
        intro_end = next(i for i, line in enumerate(lines) if line.startswith("## "))
        intro, rest = lines[:intro_end], lines[intro_end:]
        moved = [line for line in intro if not any(k in line for k in ("未签名", "ad-hoc", "SHA256SUMS", "shasum", "回滚", "装回上一版"))]
        tail = [line for line in intro if line not in moved]
        relocated = "\n".join(moved) + "\n" + "\n".join(rest) + "\n" + "\n".join(tail)
        self.assertTrue(guard.check_text_for_test(relocated), "三段被搬到正文之后，守卫应当报红")


if __name__ == "__main__":
    unittest.main()
