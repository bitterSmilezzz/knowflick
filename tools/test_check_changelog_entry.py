#!/usr/bin/env python3
"""check_changelog_entry.py 的反向测试。

守的是「缺分节会红」这件事本身，以及三条**容易误判的方向**：
1. Android 的 `## [android-v0.9.0]` 不能冒充 mac 的 `## [Workbench 0.9.0]`；
2. 版本号前缀相同的 `0.9.0-rc30` 不能冒充 `0.9.0-rc3`；
3. 只有草稿说明（没有正式说明）时**不该**要求分节——否则每次 bump 版本号都误报。
"""
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_changelog_entry as guard  # noqa: E402


class FakeDir:
    """最小化的「说明目录」：只回答某个文件名在不在。"""

    def __init__(self, names):
        self.names = set(names)

    def __truediv__(self, name):
        return _FakePath(name, name in self.names)


class _FakePath:
    def __init__(self, name, exists):
        self.name = name
        self._exists = exists

    def is_file(self):
        return self._exists


def manifest(version):
    return {"version": version}


class ChangelogEntryTest(unittest.TestCase):
    def test_missing_section_fails(self):
        """有正式说明、CHANGELOG 里没有这一版 → 必须报问题。"""
        notes = FakeDir(["workbench_RELEASE_0.9.0-rc3.md"])
        problems = guard.check(manifest("0.9.0-rc3"), "## [Workbench 0.9.0-rc2]\n", notes)
        self.assertEqual(len(problems), 1)
        self.assertIn("0.9.0-rc3", problems[0])

    def test_present_section_passes(self):
        notes = FakeDir(["workbench_RELEASE_0.9.0-rc3.md"])
        text = "## [Workbench 0.9.0-rc3]\n\n- 一条变更\n"
        self.assertEqual(guard.check(manifest("0.9.0-rc3"), text, notes), [])

    def test_date_suffix_is_accepted(self):
        """现存的 0.1.0 分节带「 - 2026-11-24」，这种形状必须算有。"""
        notes = FakeDir(["workbench_RELEASE_0.1.0.md"])
        text = "## [Workbench 0.1.0] - 2026-11-24\n"
        self.assertEqual(guard.check(manifest("0.1.0"), text, notes), [])

    def test_android_section_does_not_count(self):
        """Android 是独立版本序列，它的 0.9.0 分节不能冒充 mac 的。"""
        notes = FakeDir(["workbench_RELEASE_0.9.0.md"])
        text = "## [android-v0.9.0] - 2026-09-20\n\n- 安卓变更\n"
        problems = guard.check(manifest("0.9.0"), text, notes)
        self.assertEqual(len(problems), 1, "android 分节被当成 mac 的了")

    def test_longer_version_does_not_count(self):
        """0.9.0-rc30 不能冒充 0.9.0-rc3。"""
        notes = FakeDir(["workbench_RELEASE_0.9.0-rc3.md"])
        text = "## [Workbench 0.9.0-rc30]\n"
        problems = guard.check(manifest("0.9.0-rc3"), text, notes)
        self.assertEqual(len(problems), 1, "rc30 分节被当成 rc3 的了")

    def test_draft_only_does_not_require_section(self):
        """只有 -DRAFT 说明时不要求分节：版本刚 bump 还没到写 CHANGELOG 的时候。"""
        notes = FakeDir(["workbench_RELEASE_0.9.0-rc4-DRAFT.md"])
        self.assertEqual(guard.check(manifest("0.9.0-rc4"), "## [Workbench 0.9.0-rc3]\n", notes), [])

    def test_empty_version_is_reported(self):
        notes = FakeDir([])
        problems = guard.check({}, "", notes)
        self.assertEqual(len(problems), 1)
        self.assertIn("version", problems[0])

    def test_real_repository_passes(self):
        """当前仓库应当通过：rc3 有正式说明，也有分节。"""
        import json
        real = json.loads((ROOT / "apps/workbench/package.json").read_text(encoding="utf-8"))
        text = (ROOT / "CHANGELOG.md").read_text(encoding="utf-8")
        self.assertEqual(guard.check(real, text), [])


if __name__ == "__main__":
    unittest.main()
