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

    def test_final_note_with_three_sections_is_clean(self):
        body = (
            "# 0.9.0-rc3\n\n"
            "> 未签名说明：ad-hoc 签名、未经 Apple 公证。\n"
            "> 校验方法：核对 SHA256SUMS.txt。\n"
            "> 回滚：装回上一版打不开新库，改用升级前快照。\n"
        )
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc3.md", body)
            self.assertEqual(guard.problems_for(p), [])

    def test_final_note_without_sections_is_problem(self):
        """正式化之后 check_release_notes_sections 会把这份当历史跳过——这里必须补查。"""
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc3.md", "# 0.9.0-rc3\n正文\n")
            issues = guard.problems_for(p)
            self.assertTrue(any("缺三段" in i for i in issues), issues)

    def test_sections_must_be_in_lead_before_first_h2(self):
        """三段的「顶部」= 文件名之后、第一个 `## ` 之前的导言区（不是固定行数）。"""
        lead = ("# 0.9.0-rc3\n\n> 未签名说明：ad-hoc。\n> 校验方法：SHA256SUMS。\n"
                "> 回滚：装回上一版。\n\n## 版本变化\n正文\n")
        moved = ("# 0.9.0-rc3\n\n导言。\n\n## 版本变化\n\n> 未签名说明：ad-hoc。\n"
                 "> 校验方法：SHA256SUMS。\n> 回滚：装回上一版。\n")
        with tempfile.TemporaryDirectory() as tmp:
            tmp = Path(tmp)
            self.assertEqual(guard.problems_for(self._note(tmp, "workbench_RELEASE_0.9.0-rc4.md", lead)), [])
            issues = guard.problems_for(self._note(tmp, "workbench_RELEASE_0.9.0-rc5.md", moved))
            self.assertTrue(any("缺三段" in i for i in issues), issues)

    def test_published_note_skips_sections_check(self):
        """已发布说明不许改写：对它报三段缺失是死锁（rc1/rc2 实测就缺回滚段）。"""
        with tempfile.TemporaryDirectory() as tmp:
            p = self._note(Path(tmp), "workbench_RELEASE_0.9.0-rc2.md",
                           "# 0.9.0-rc2\n\n> **Status: released.** 已发布。\n")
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
