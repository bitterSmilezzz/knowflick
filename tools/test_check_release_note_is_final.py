#!/usr/bin/env python3
"""check_release_note_is_final.py 的反向测试。

守的是「发版时选中的说明不能是草稿」——2026-12-09 实测：只 bump 版本、草稿没转正式名时，
present 与 matrix 两道守卫都 EXIT=0，组装脚本也真的返回 DRAFT。
"""
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_release_note_is_final as guard  # noqa: E402

DRAFT_STATUS = "Status: not released"


class ProblemsTest(unittest.TestCase):
    def _note(self, tmp: Path, name: str, body: str) -> Path:
        p = tmp / name
        p.write_text(body, encoding="utf-8")
        return p

    def test_draft_filename_is_problem(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc3-DRAFT.md", "# t\n正文\n")
            self.assertTrue(any("草稿文件名" in i for i in guard.problems_for(p)))

    def test_draft_status_line_is_problem(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc3.md",
                           f"> **{DRAFT_STATUS}.**\n正文\n")
            self.assertTrue(any("草稿标记" in i for i in guard.problems_for(p)))

    def test_final_note_is_clean(self):
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc3.md", "# 0.9.0-rc3\n正式文案\n")
            self.assertEqual(guard.problems_for(p), [])


class RepoStateTest(unittest.TestCase):
    def test_selected_note_for_current_version(self):
        version = guard.package_version()
        path = guard.selected(version)
        self.assertTrue(path.exists())

    def test_current_repo_is_final(self):
        """仓库当前版本（rc2）应当是正式文案，不是草稿。"""
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_release_note_is_final.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
