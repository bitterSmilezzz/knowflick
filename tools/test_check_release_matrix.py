#!/usr/bin/env python3
"""check_release_matrix.py 的反向测试：造违规，守卫必须报红。

为什么要有它：手工退化验证只在那一次提交里算证据，退出仓库就没了。
这个测试把三次退化固定下来——以后有人把矩阵改回三档、或把组装脚本改回要四档，
这里会红，且报错会说清是哪一处不一致。

原则：断言方向必须是「**必须**非 0」，不是「必须为 0」；
且每处违规都要能被**指出来**（报错里带档位名），不是只给一个失败码。
"""

from __future__ import annotations

import importlib.util
import subprocess
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
GUARD = ROOT / "tools/check_release_matrix.py"
WORKFLOW = ROOT / ".github/workflows/workbench-release.yml"
ASSEMBLE = ROOT / "tools/assemble_workbench_release.sh"
RELEASE_DOC = ROOT / "docs/workbench_RELEASE_0.9.0-rc2.md"


def load_guard():
    spec = importlib.util.spec_from_file_location("check_release_matrix", GUARD)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


class ReleaseMatrixGuardTest(unittest.TestCase):
    def setUp(self) -> None:
        self.guard = load_guard()
        self.originals = {
            "workflow": WORKFLOW.read_text(encoding="utf-8"),
            "assemble": ASSEMBLE.read_text(encoding="utf-8"),
            "doc": RELEASE_DOC.read_text(encoding="utf-8"),
        }

    def tearDown(self) -> None:
        WORKFLOW.write_text(self.originals["workflow"], encoding="utf-8")
        ASSEMBLE.write_text(self.originals["assemble"], encoding="utf-8")
        RELEASE_DOC.write_text(self.originals["doc"], encoding="utf-8")

    def run_guard(self) -> subprocess.CompletedProcess[str]:
        # 退出码取自守卫本身，**不经管道**。
        return subprocess.run(
            ["python3", str(GUARD)], capture_output=True, text=True, cwd=str(ROOT)
        )

    def test_current_tree_passes(self) -> None:
        result = self.run_guard()
        self.assertEqual(result.returncode, 0, f"当前树本该通过，却报：{result.stderr}")

    def test_workflow_re_enabling_linux_must_fail(self) -> None:
        # 造违规：把 Linux 档从注释里放出来（等价于「悄悄加回一档」）。
        text = self.originals["workflow"].replace(
            "          # - os: ubuntu-24.04",
            "          - os: ubuntu-24.04\n          # - os: ubuntu-24.04",
            1,
        )
        self.assertNotEqual(text, self.originals["workflow"], "测试自身的改写没生效，断言会变成伪证据")
        WORKFLOW.write_text(text, encoding="utf-8")
        result = self.run_guard()
        self.assertNotEqual(result.returncode, 0, "矩阵加回 Linux 档时必须报红")
        self.assertIn("Linux DEB", result.stderr, "报错要指得出是哪一档")

    def test_assemble_requiring_four_artifacts_must_fail(self) -> None:
        text = self.originals["assemble"].replace(
            'files=("$prefix-macos-arm64.dmg")',
            'files=("$prefix-macos-arm64.dmg" "$prefix-windows-x64.exe")',
            1,
        )
        self.assertNotEqual(text, self.originals["assemble"], "测试自身的改写没生效")
        ASSEMBLE.write_text(text, encoding="utf-8")
        result = self.run_guard()
        self.assertNotEqual(result.returncode, 0, "组装脚本仍要 Windows 档时必须报红")
        self.assertIn("windows-x64.exe", result.stderr, "报错要指出具体缺哪一档")

    def test_release_doc_offering_exe_must_fail(self) -> None:
        RELEASE_DOC.write_text(
            self.originals["doc"] + "\n- Windows 用户请下载 windows-x64.exe 安装。\n",
            encoding="utf-8",
        )
        result = self.run_guard()
        self.assertNotEqual(result.returncode, 0, "发布说明引导下载 EXE 时必须报红")
        self.assertIn("Windows", result.stderr)

    def test_clarifying_absence_is_not_a_violation(self) -> None:
        # **宁可漏报也不误报**：说「本次不提供 EXE / DEB / Intel 版」是真话，不该报红。
        RELEASE_DOC.write_text(
            self.originals["doc"] + "\n- 本次不提供 EXE、DEB 与 Intel 版：这三档按 ADR-0044 暂缓。\n",
            encoding="utf-8",
        )
        result = self.run_guard()
        self.assertEqual(result.returncode, 0, f"澄清句被误报了：{result.stderr}")


if __name__ == "__main__":
    unittest.main()
