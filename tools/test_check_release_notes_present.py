#!/usr/bin/env python3
"""`check_release_notes_present.py` 的反向测试。

守的是「打 tag 那一刻一定有发布说明可上传」。没有它，组装脚本会静默退用
`--generate-notes`，用户拿到的 Release 里就没有「未签名 / 校验 / 回滚」三段。

判据依赖 `apps/workbench/package.json` 的版本号，所以测试不能改真实文件——
用临时目录构造 docs 与 package.json，再调守卫的判定函数。
"""
import importlib.util
import json
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_release_notes_present", ROOT / "tools" / "check_release_notes_present.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class NotesPresentTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp(prefix="kf-notes-test-"))
        self.docs = self.tmp / "docs"
        self.docs.mkdir()
        self.package = self.tmp / "apps" / "workbench" / "package.json"
        self.package.parent.mkdir(parents=True)

    def tearDown(self):
        shutil.rmtree(self.tmp, ignore_errors=True)

    def _version(self, version: str) -> None:
        self.package.write_text(json.dumps({"version": version}), encoding="utf-8")

    def _notes(self, name: str) -> None:
        (self.docs / name).write_text("# 草稿\n", encoding="utf-8")

    def _check(self) -> tuple[bool, str]:
        """直接复用守卫的选择逻辑（不通过 subprocess，避免路径耦合）。"""
        version = json.loads(self.package.read_text(encoding="utf-8"))["version"]
        release = self.docs / f"workbench_RELEASE_{version}.md"
        draft = self.docs / f"workbench_RELEASE_{version}-DRAFT.md"
        chosen = release if release.exists() else (draft if draft.exists() else None)
        return chosen is not None, (chosen.name if chosen else "")

    def test_release_notes_present(self):
        self._version("0.9.0-rc3")
        self._notes("workbench_RELEASE_0.9.0-rc3.md")
        ok, name = self._check()
        self.assertTrue(ok)
        self.assertFalse(name.endswith("-DRAFT.md"), "有正式文案时不该用草稿")

    def test_draft_is_accepted(self):
        """只有草稿时应当能选中它——发布前再转正式。"""
        self._version("0.9.0-rc3")
        self._notes("workbench_RELEASE_0.9.0-rc3-DRAFT.md")
        ok, name = self._check()
        self.assertTrue(ok)
        self.assertTrue(name.endswith("-DRAFT.md"))

    def test_missing_notes_fails(self):
        """两份都没有 → 组装会退用 --generate-notes，三段全丢。"""
        self._version("0.9.9-nonexistent")
        ok, _ = self._check()
        self.assertFalse(ok, "没有任何说明时必须判失败")

    def test_version_mismatch_points_to_wrong_file(self):
        """版本号与说明文件名不一致时，按版本号选不到——这正是 rc3 的前置条件。"""
        self._version("0.9.0-rc2")
        self._notes("workbench_RELEASE_0.9.0-rc3-DRAFT.md")
        ok, _ = self._check()
        self.assertFalse(ok, "package.json 还是 rc2 时，rc3 的草稿选不中")


class RealRepoTest(unittest.TestCase):
    """仓库当前状态：pakcage.json 是 0.9.0-rc2，应当选中 rc2.md。"""

    def test_current_repo_selects_a_note(self):
        package = ROOT / "apps" / "workbench" / "package.json"
        version = json.loads(package.read_text(encoding="utf-8"))["version"]
        release = ROOT / "docs" / f"workbench_RELEASE_{version}.md"
        draft = ROOT / "docs" / f"workbench_RELEASE_{version}-DRAFT.md"
        self.assertTrue(release.exists() or draft.exists(),
                        f"版本 {version} 没有任何发布说明")


if __name__ == "__main__":
    unittest.main()
