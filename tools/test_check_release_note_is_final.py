#!/usr/bin/env python3
"""check_release_note_is_final.py 的反向测试。

守的是「发版时选中的说明不能是草稿」——2026-12-09 实测：只 bump 版本、草稿没转正式名时，
present 与 matrix 两道守卫都 EXIT=0，组装脚本也真的返回 DRAFT。
"""
import json
import os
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


class PublishEntryTest(unittest.TestCase):
    version = "0.9.0-rc3"
    final_name = f"workbench_RELEASE_{version}.md"
    valid_note = "> 未签名说明：ad-hoc。\n> 校验方法：SHA256SUMS。\n> 回滚：使用升级前快照。\n"

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="kf-publish-test-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        tools = self.root / "tools"
        tools.mkdir()
        for filename in (
            "assemble_workbench_release.sh",
            "check_release_note_is_final.py",
            "check_release_notes_sections.py",
            "github_release_notes.py",
            "windows_console.py",
        ):
            shutil.copyfile(ROOT / "tools" / filename, tools / filename)
        self.docs = self.root / "docs"
        self.docs.mkdir()
        package = self.root / "apps/workbench/package.json"
        package.parent.mkdir(parents=True)
        package.write_text(json.dumps({"version": self.version}), encoding="utf-8")
        artifact = self.root / f"artifacts/workbench-dmg/KnowFlick-Workbench-{self.version}-macos-arm64.dmg"
        artifact.parent.mkdir(parents=True)
        artifact.write_bytes(b"fixture dmg\n")

        bin_dir = self.root / "bin"
        bin_dir.mkdir()
        gh = bin_dir / "gh"
        gh.write_text(
            '#!/bin/sh\n'
            'printf "%s\\n" "$@" >> "$KF_PUBLISH_TEST_LOG"\n'
            'if [ "$2" = view ]; then exit "$KF_PUBLISH_TEST_VIEW_EXIT"; fi\n',
            encoding="utf-8",
        )
        gh.chmod(0o700)
        self.calls = self.root / "gh.log"
        self.env = {
            **os.environ,
            "PATH": str(bin_dir) + os.pathsep + os.environ["PATH"],
            "KF_PUBLISH_TEST_LOG": str(self.calls),
            "KF_PUBLISH_TEST_VIEW_EXIT": "1",
        }
        for key in ("GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN"):
            self.env.pop(key, None)

    def assemble(self, *flags):
        return subprocess.run(
            ["bash", "tools/assemble_workbench_release.sh", "--tag", f"workbench-v{self.version}", *flags],
            cwd=self.root, env=self.env, capture_output=True, text=True, timeout=15,
        )

    def test_draft_can_be_assembled_but_cannot_be_published(self):
        draft = self.docs / f"workbench_RELEASE_{self.version}-DRAFT.md"
        draft.write_text(self.valid_note, encoding="utf-8")
        rehearsal = self.assemble()
        self.assertEqual(rehearsal.returncode, 0, rehearsal.stderr)
        self.assertFalse(self.calls.exists())
        publish = self.assemble("--publish")
        self.assertEqual(publish.returncode, 1, publish.stdout + publish.stderr)
        self.assertIn("草稿文件名", publish.stderr)
        self.assertFalse(self.calls.exists())

    def test_missing_note_stops_before_gh(self):
        result = self.assemble("--publish")
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("找不到 docs/workbench_RELEASE_", result.stderr)
        self.assertFalse(self.calls.exists())

    def test_creation_uses_the_final_note(self):
        note = self.docs / self.final_name
        note.write_text(self.valid_note, encoding="utf-8")
        result = self.assemble("--publish")
        self.assertEqual(result.returncode, 0, result.stderr)
        calls = self.calls.read_text(encoding="utf-8")
        self.assertIn("release\ncreate\n", calls)
        lines = calls.splitlines()
        posted = Path(lines[lines.index("--notes-file") + 1])
        if not posted.is_absolute():
            posted = self.root / posted
        self.assertTrue(posted.exists())
        self.assertEqual(posted.read_text(encoding="utf-8"), self.valid_note)
        self.assertNotIn("--generate-notes", calls)

    def test_github_body_links_are_docs_prefixed(self):
        note = self.docs / self.final_name
        note.write_text(self.valid_note + "\n[安装](INSTALL_UNSIGNED.md)\n", encoding="utf-8")
        (self.docs / "INSTALL_UNSIGNED.md").write_text("guide\n", encoding="utf-8")
        result = self.assemble("--publish")
        self.assertEqual(result.returncode, 0, result.stderr)
        lines = self.calls.read_text(encoding="utf-8").splitlines()
        posted = Path(lines[lines.index("--notes-file") + 1])
        if not posted.is_absolute():
            posted = self.root / posted
        self.assertIn("(docs/INSTALL_UNSIGNED.md)", posted.read_text(encoding="utf-8"))
        self.assertIn("(INSTALL_UNSIGNED.md)", note.read_text(encoding="utf-8"))

    def test_creation_requires_sections_even_with_released_marker(self):
        note = self.docs / self.final_name
        note.write_text("> **Status: released.**\n", encoding="utf-8")
        result = self.assemble("--publish")
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("顶部缺三段", result.stderr)
        self.assertEqual(self.calls.read_text(encoding="utf-8"), f"release\nview\nworkbench-v{self.version}\n")

    def test_existing_release_keeps_its_historical_notes(self):
        self.env["KF_PUBLISH_TEST_VIEW_EXIT"] = "0"
        (self.docs / self.final_name).write_text("> **Status: released.**\n", encoding="utf-8")
        result = self.assemble("--publish")
        self.assertEqual(result.returncode, 0, result.stderr)
        calls = self.calls.read_text(encoding="utf-8")
        self.assertIn("release\nupload\n", calls)
        self.assertNotIn("--notes-file", calls)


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
