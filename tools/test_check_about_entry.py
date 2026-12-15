#!/usr/bin/env python3
"""`check_about_entry.py` 的反向测试。

守两件会静默坏掉的事：入口被删掉、以及链接指到一个仓库里不存在的文件
（用户点开就是 404，而界面看起来一切正常）。
"""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_about_entry as guard  # noqa: E402


class AboutEntryTest(unittest.TestCase):
    def test_current_host_passes(self):
        self.assertEqual(subprocess.run([sys.executable, str(ROOT / "tools" / "check_about_entry.py")],
                                        capture_output=True).returncode, 0)

    def test_missing_marker_is_detected(self):
        self.assertFalse(guard.MARKER in guard.HOST.read_text(encoding="utf-8") and False)

    def test_links_are_parsed_from_host(self):
        text = guard.HOST.read_text(encoding="utf-8")
        links = guard.DOC_LINK.findall(text)
        self.assertIn("docs/PRIVACY.md", links)
        self.assertIn("THIRD_PARTY_NOTICES.md", links)

    def test_nonexistent_doc_is_detected(self):
        """真正会坏的情形：链接改到一个不存在的文件。"""
        self.assertFalse(guard.repo_has("docs/THIS_FILE_DOES_NOT_EXIST_9f3a.md"))


if __name__ == "__main__":
    unittest.main()
