#!/usr/bin/env python3
"""check_release_workflow_gates.py 的反向测试。

守的是「发布链路必须自查」这件事本身，以及三个容易误判的方向：
1. 检查存在但排在「上传」之后 —— 必须报红（红得太晚等于没红）；
2. 上传步骤被删掉 —— 必须报而不是通过（否则「没有上传」会被读成「没有先后问题」）；
3. 两个检查都缺 —— 必须各自点名，不能只报一个。
"""
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_release_workflow_gates as guard  # noqa: E402


class ReleaseWorkflowGatesTest(unittest.TestCase):

    def build(self, with_upload=True, version=True, changelog=True, order="before"):
        """拼一段最小的 workflow 片段，按需要放/挪/删各个步骤。"""
        checks = ""
        if version:
            checks += "      - name: 版本与 CHANGELOG 一致性\n        run: |\n          python3 tools/check_version_sync.py\n"
        if changelog:
            checks += "      - name: CHANGELOG\n        run: python3 tools/check_changelog_entry.py\n"
        upload = "      - name: 上传到 Release\n        run: ./tools/assemble.sh --publish\n"
        if order == "before":
            return checks + ("upload" and upload if with_upload else "")
        return (upload if with_upload else "") + checks

    def test_all_present_before_upload_passes(self):
        self.assertEqual(guard.check(self.build()), [])

    def test_missing_version_check_fails(self):
        problems = guard.check(self.build(version=False))
        self.assertEqual(len(problems), 1)
        self.assertIn("版本同步", problems[0])

    def test_missing_changelog_check_fails(self):
        problems = guard.check(self.build(changelog=False))
        self.assertEqual(len(problems), 1)
        self.assertIn("CHANGELOG", problems[0])

    def test_checks_after_upload_fails(self):
        problems = guard.check(self.build(order="after"))
        self.assertTrue(any("上传" in p and "之后" in p for p in problems),
                        "排在后面的检查没被抓到：" + str(problems))

    def test_missing_upload_step_is_reported(self):
        problems = guard.check(self.build(with_upload=False))
        self.assertEqual(len(problems), 1)
        self.assertIn("上传", problems[0])

    def test_both_missing_names_both(self):
        problems = guard.check(self.build(version=False, changelog=False))
        self.assertEqual(len(problems), 2)

    def test_real_workflow_passes(self):
        text = (ROOT / ".github/workflows/workbench-release.yml").read_text(encoding="utf-8")
        self.assertEqual(guard.check(text), [])


if __name__ == "__main__":
    unittest.main()
