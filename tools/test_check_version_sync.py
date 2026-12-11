#!/usr/bin/env python3
"""check_version_sync.py 的自检（全部用合成输入，不读真实仓库）。

守三件事，其中第一条正是**切版本号时最容易漏的**：
  1. lock 的两处 version 与 manifest 不一致 → 报红（只改 package.json 的形态）；
  2. 版本没有对应发布说明、也没有任何草稿 → 报红（发布时挑不到文案）；
  3. 有文件缺失 → exit 2，不能当通过。
"""
import subprocess
import sys
import unittest
from pathlib import Path
from unittest.mock import patch

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_version_sync as version  # noqa: E402


class ProblemsTest(unittest.TestCase):
    """判据要看**文件真的存在**，所以每条用例建临时目录，不放合成文件名。"""

    def setUp(self):
        import tempfile
        self._tmp = tempfile.TemporaryDirectory()
        self.dir = Path(self._tmp.name)
        self.addCleanup(self._tmp.cleanup)

    def make(self, name: str) -> list[str]:
        (self.dir / name).write_text("# 标题\n", encoding="utf-8")
        return [name]

    def test_consistent_inputs_pass(self):
        self.assertEqual(version.problems("0.9.0-rc3", "0.9.0-rc3", "0.9.0-rc3",
                                          self.make("workbench_RELEASE_0.9.0-rc3.md"),
                                          self.dir), [])

    def test_lock_root_drift_is_reported(self):
        issues = version.problems("0.9.0-rc3", "0.9.0-rc2", "0.9.0-rc3",
                                  self.make("workbench_RELEASE_0.9.0-rc3.md"), self.dir)
        self.assertTrue(any("根 version" in issue for issue in issues), issues)

    def test_lock_package_drift_is_reported(self):
        """只改 package.json 时，packages[""].version 会留在旧值。"""
        issues = version.problems("0.9.0-rc3", "0.9.0-rc3", "0.9.0-rc2",
                                  self.make("workbench_RELEASE_0.9.0-rc3.md"), self.dir)
        self.assertTrue(any("packages" in issue for issue in issues), issues)

    def test_missing_note_without_draft_is_reported(self):
        # 只有旧版本说明、没有本版说明也没有草稿 → 发布时挑不到文案。
        issues = version.problems("0.9.0-rc3", "0.9.0-rc3", "0.9.0-rc3",
                                  self.make("workbench_RELEASE_0.9.0-rc2.md"), self.dir)
        self.assertTrue(any("发布时" in issue for issue in issues), issues)

    def test_draft_counts_as_note(self):
        """预发布阶段只有草稿也算有文案——不该因为还没正式命名就报红。"""
        self.assertEqual(version.problems("0.9.0-rc3", "0.9.0-rc3", "0.9.0-rc3",
                                          self.make("workbench_RELEASE_0.9.0-rc3-DRAFT.md"),
                                          self.dir), [])


class MainTest(unittest.TestCase):
    def test_missing_file_exits_2(self):
        with patch.object(version, "MANIFEST", Path("/nonexistent/package.json")), \
                patch.object(version, "emit"):
            self.assertEqual(version.main(), 2)


if __name__ == "__main__":
    unittest.main()