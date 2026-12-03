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
# 不再写死某个版本：已发布的说明由「冻结规则」单独守，档位检查走 guard.release_doc_path()。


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
        }

    def tearDown(self) -> None:
        WORKFLOW.write_text(self.originals["workflow"], encoding="utf-8")
        ASSEMBLE.write_text(self.originals["assemble"], encoding="utf-8")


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
        # 用守卫自己解析出的「当前文案」：版本已发版时那是 *-DRAFT.md，
        # 写死已发布的 rc2 会让这条测试变成「守历史文件」。
        live = self.guard.release_doc_path()
        original = live.read_text(encoding="utf-8")
        live.write_text(original + "\n- Windows 用户请下载 windows-x64.exe 安装。\n", encoding="utf-8")
        try:
            result = self.run_guard()
        finally:
            live.write_text(original, encoding="utf-8")
        self.assertNotEqual(result.returncode, 0, "发布说明引导下载 EXE 时必须报红")
        self.assertIn("Windows", result.stderr)

    def test_clarifying_absence_is_not_a_violation(self) -> None:
        # **宁可漏报也不误报**：说「本次不提供 EXE / DEB / Intel 版」是真话，不该报红。
        live = self.guard.release_doc_path()
        original = live.read_text(encoding="utf-8")
        live.write_text(
            original + "\n- 本次不提供 EXE、DEB 与 Intel 版：这三档按 ADR-0044 暂缓。\n",
            encoding="utf-8",
        )
        try:
            result = self.run_guard()
        finally:
            live.write_text(original, encoding="utf-8")
        self.assertEqual(result.returncode, 0, f"澄清句被误报了：{result.stderr}")


    def test_rewriting_published_release_note_must_fail(self) -> None:
        # 造违规：把已发布说明里的一行「安装包」指引删掉（等于伪造用户当初拿到的文案）。
        note = ROOT / "docs/workbench_RELEASE_0.1.0.md"
        original = note.read_text(encoding="utf-8")
        target = [l for l in original.splitlines() if l.startswith("| Linux（x86_64）")]
        self.assertTrue(target, "测试自身的前提没了：0.1.0 说明里找不到安装包表格行")
        note.write_text(original.replace(target[0] + "\n", ""), encoding="utf-8")
        try:
            result = self.run_guard()
            self.assertNotEqual(result.returncode, 0, "删掉已发布说明的行时必须报红")
            self.assertIn("已发布", result.stderr, "报错要说清是「已发布说明被改写」")
        finally:
            note.write_text(original, encoding="utf-8")

    def test_appending_to_published_release_note_is_allowed(self) -> None:
        # 本仓惯例：发布记录可以**续写**实测记录（0.1.0 就这样补过几行）。
        # 只追加不删改旧行，不该报红——否则会逼着人为了过守卫去删已提交的内容。
        note = ROOT / "docs/workbench_RELEASE_0.1.0.md"
        original = note.read_text(encoding="utf-8")
        note.write_text(original + "\n| 补记 | 发布后追加的一行实测记录 |\n", encoding="utf-8")
        try:
            result = self.run_guard()
            self.assertEqual(result.returncode, 0, f"追加行被误报了：{result.stderr}")
        finally:
            note.write_text(original, encoding="utf-8")

    def test_guard_reads_the_draft_not_the_published_note(self) -> None:
        # 版本已发过版时，活文案在 *-DRAFT.md 里；检查已发布的旧说明等于没守。
        draft = next((ROOT / "docs").glob("workbench_RELEASE_*-DRAFT.md"), None)
        self.assertIsNotNone(draft, "仓库里应有待发布草稿（*-DRAFT.md）")
        original = draft.read_text(encoding="utf-8")
        draft.write_text(original + "\n- Windows 用户请下载 windows-x64.exe 安装。\n", encoding="utf-8")
        try:
            result = self.run_guard()
            self.assertNotEqual(result.returncode, 0, "草稿里引导下载 EXE 时必须报红——否则守的是历史文件")
        finally:
            draft.write_text(original, encoding="utf-8")


if __name__ == "__main__":
    unittest.main()
