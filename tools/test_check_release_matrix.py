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
from unittest.mock import patch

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

    def test_tag_checklist_is_not_treated_as_pending_release_note(self) -> None:
        """workbench_RELEASE_TAG_*.md 是一次性操作说明，不当成对外说明检查。"""
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "apps/workbench").mkdir(parents=True)
            (root / "apps/workbench/package.json").write_text('{"version":"9.9.9"}', encoding="utf-8")
            (root / "docs").mkdir()
            (root / "docs/workbench_RELEASE_9.9.9.md").write_text(
                "# 9.9.9\n\n仅 macOS arm64。\n", encoding="utf-8")
            tag_note = root / "docs/workbench_RELEASE_TAG_9.9.9.md"
            # 若被当成发布说明，这一行会命中「引导下载 Windows 安装器」的正向规则。
            tag_note.write_text(
                "# 打 tag 清单\n\n下载 Windows 安装器（windows-x64.exe）。\n", encoding="utf-8")
            before = len(self.guard.problems)
            try:
                # 第一半：TAG 清单本身确实能被档位规则认出违规（说明这行文本有区分度）。
                self.guard.check_one_doc(tag_note)
                self.assertTrue(any("Windows" in item for item in self.guard.problems[before:]),
                                "这行违规文本应能被档位规则识别，测试前提不成立")
                del self.guard.problems[before:]
                # 第二半：check_release_doc 扫描待发布文案时跳过它，不产生问题。
                with patch.object(self.guard, "ROOT", root), \
                        patch.object(self.guard, "PACKAGE_JSON", root / "apps/workbench/package.json"):
                    self.guard.check_release_doc()
                self.assertEqual(self.guard.problems[before:], [],
                                 "TAG 清单被误当成待发布文案检查了")
            finally:
                del self.guard.problems[before:]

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
        # 档位检查只作用于**未发布**文案：已发布的 rc2 写着「Windows x64 用 EXE」是历史事实，
        # 不该被要求改。所以这里改草稿（下一版要说的话），而不是 release_doc_path()
        # ——后者在版本没 bump 时仍指向已发布的 rc2。
        # 用临时 -DRAFT.md 当待发布文案：rc3 打 tag 之后「当前版本」已是已发布说明，
        # 不能再把仓库状态当判据（2026-12-15 实测两条反向测试因此失效）。
        self.temp_draft("# 草稿\n\n- Windows 用户请下载 windows-x64.exe 安装。\n")
        result = self.run_guard()
        self.assertNotEqual(result.returncode, 0, "发布说明引导下载 EXE 时必须报红")
        self.assertIn("Windows", result.stderr)

    def temp_draft(self, text: str) -> Path:
        path = ROOT / "docs" / "workbench_RELEASE_0.0.0-test-DRAFT.md"
        path.write_text(text, encoding="utf-8")
        self.addCleanup(lambda: path.unlink(missing_ok=True))
        return path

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
        changed = original.replace(target[0] + "\n", "", 1)
        self.assertNotEqual(changed, original, "必须实际删除目标行")
        note.write_text(changed, encoding="utf-8")
        try:
            result = self.run_guard()
            self.assertNotEqual(result.returncode, 0, "删掉已发布说明的行时必须报红")
            self.assertIn("改了已发布 tag workbench-v0.1.0 上的内容", result.stderr)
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

    def pending_note(self):
        """找出「待发布的那份说明」——不能只认 *-DRAFT.md。

        2026-12-13 切 rc3 时踩到：这两条测试原来直接 glob(\"*-DRAFT.md\")，切版把草稿
        转成正式名之后它们就报「仓库里应有待发布草稿」。那是**测试把某一时刻的仓库
        状态写死成了判据**，而「待发布」这件事与文件叫什么名字无关：
        版本还没 bump 时用 -DRAFT，bump 之后就是同名正式文件。
        """
        import json
        version = json.loads((ROOT / "apps" / "workbench" / "package.json").read_text(encoding="utf-8"))["version"]
        for candidate in (
            ROOT / "docs" / f"workbench_RELEASE_{version}.md",
            ROOT / "docs" / f"workbench_RELEASE_{version}-DRAFT.md",
        ):
            if candidate.is_file():
                return candidate
        return None

    def test_guard_reads_the_pending_note_not_a_published_one(self) -> None:
        # 版本已发过版时，活文案在待发布那份里；检查已发布的旧说明等于没守。
        self.temp_draft("# 草稿\n\n- Windows 用户请下载 windows-x64.exe 安装。\n")
        result = self.run_guard()
        self.assertNotEqual(result.returncode, 0, "草稿里引导下载 EXE 时必须报红——否则守的是历史文件")


    def test_guard_and_publish_read_the_same_note(self) -> None:
        # 本轮的真实坑：守卫查草稿、--publish 上传精确名 → 两边各看一份，
        # 草稿里的真实限制永远进不了 Release。
        # 这里直接把 assemble 脚本的解析顺序抄一遍，与守卫的结果对比。
        version = self.guard.package_version()
        exact = ROOT / f"docs/workbench_RELEASE_{version}.md"
        draft = ROOT / f"docs/workbench_RELEASE_{version}-DRAFT.md"
        publish_would_read = exact if exact.exists() else (draft if draft.exists() else None)
        self.assertIsNotNone(publish_would_read, "测试自身前提没了：两个候选名都不存在")
        self.assertEqual(
            self.guard.release_doc_path(),
            publish_would_read,
            "守卫检查的文件与 --publish 读取的文件不一致——会让草稿里的真实限制无声丢失",
        )

    def test_assemble_script_must_fall_back_to_draft(self) -> None:
        # 组装演练接受同版本的草稿回落。
        text = ASSEMBLE.read_text(encoding="utf-8")
        self.assertIn("DRAFT", text, "组装脚本没有 DRAFT 回落路径")


    def test_published_detection_does_not_depend_on_git_tags(self) -> None:
        # CI 的 checkout 默认 fetch-depth: 1，拿不到 tag。若「已发布」只靠 git tag 判，
        # 同一份说明会在本机算历史、在 CI 算活文案——档位正则就会去查已发布文档，
        # 措辞一变就本地绿、CI 红。
        published_with_tags = self.guard.published_versions()
        self.assertIn("0.9.0-rc2", published_with_tags)
        original_run = subprocess.run
        def fake_run(args, **kwargs):
            if isinstance(args, list) and args[:3] == ["git", "tag", "--list"]:
                class Empty:
                    returncode = 0
                    stdout = ""
                return Empty()
            return original_run(args, **kwargs)
        subprocess.run = fake_run
        try:
            published_no_tags = self.guard.published_versions()
        finally:
            subprocess.run = original_run
        # 无 tag 时也要认得已发布的那几份（靠 "Status: released" 或历史体例），
        # 否则它们会被当成活文案，措辞一变就「本地绿、CI 红」。
        for v in ("0.1.0", "0.9.0-rc2"):
            self.assertIn(v, published_no_tags, f"{v} 在无 tag 时应仍判为已发布")


    def test_actions_missing_release_tags_must_fail(self) -> None:
        no_tags = subprocess.CompletedProcess([], 0, stdout="")
        with patch.dict(self.guard.os.environ, {"GITHUB_ACTIONS": "true"}):
            with patch.object(self.guard.subprocess, "run", return_value=no_tags):
                self.guard.check_published_notes_are_frozen()
        self.assertEqual(len(self.guard.problems), 1)
        self.assertIn("没有检出 workbench-v* 发布 tag", self.guard.problems[0])


    def test_unpublished_exact_name_must_still_be_checked(self) -> None:
        # 反向漏报的复现：版本还没打 tag，但已经用精确名写了说明，正文含「候选版」
        # （沿用 rc2 体例）。早先按散文关键词判「已发布」，它会在打 tag 之前
        # ——最该检查的窗口——被静默跳过。
        exact = ROOT / "docs/workbench_RELEASE_0.9.0-rc9.md"
        self.assertFalse(exact.exists(), "测试自身前提：rc9 说明不该已存在")
        source = self.pending_note()
        self.assertIsNotNone(source, "仓库里应有与 package.json 版本对应的待发布说明")
        draft = source.read_text(encoding="utf-8")
        exact.write_text(
            draft.replace("*-DRAFT.md", "") + "\n- Windows 用户请下载 windows-x64.exe 安装。\n",
            encoding="utf-8",
        )
        try:
            result = self.run_guard()
            self.assertNotEqual(result.returncode, 0, "未打 tag 的精确名说明仍必须受档位规则约束")
            self.assertIn("Windows", result.stderr)
        finally:
            exact.unlink()


if __name__ == "__main__":
    unittest.main()
