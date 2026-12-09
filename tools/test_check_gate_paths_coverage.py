#!/usr/bin/env python3
"""check_gate_paths_coverage.py 的反向测试。

守的是「门禁调用的脚本改了要能触发云端门禁」——2026-12-09 实测 61 个里有 26 个
没登记，只改它们时云端门禁不会启动，而本机照样绿。
"""
import importlib.util
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_gate_paths_coverage", ROOT / "tools" / "check_gate_paths_coverage.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


gpc = _load()


class UncoveredTest(unittest.TestCase):
    """纯函数判据：列表里有、patterns 里没有 → 点名。"""

    def test_exact_path_covered(self):
        self.assertEqual(gpc.uncovered(["tools/a.py"], ["tools/a.py"]), [])

    def test_missing_path_reported(self):
        self.assertEqual(gpc.uncovered(["tools/a.py"], ["tools/b.py"]), ["tools/a.py"])

    def test_prefix_pattern_covers(self):
        self.assertEqual(gpc.uncovered(["tools/sub/a.py"], ["tools/sub/**"]), [])

    def test_prefix_pattern_does_not_cover_sibling(self):
        self.assertEqual(gpc.uncovered(["tools/other/a.py"], ["tools/sub/**"]), ["tools/other/a.py"])

    def test_empty_patterns_reports_everything(self):
        self.assertEqual(gpc.uncovered(["tools/a.py", "tools/b.py"], []),
                         ["tools/a.py", "tools/b.py"])



class PatternWideningTest(unittest.TestCase):
    """判据不能退回前缀白名单——2026-12-09 实测前缀只认 check|test|verify，
    漏掉了 12 个脚本（assert_go_test_matched.sh、run_all_smokes.sh、run_benchmarks.sh、
    build_workbench_go.sh、五个 mcp_* 冒烟等），它们改了同样不触发云端门禁却不被发现。
    """

    def test_non_prefixed_script_is_recognised(self):
        found = gpc.SCRIPT.findall("bash tools/assert_go_test_matched.sh Foo")
        self.assertEqual(found, ["tools/assert_go_test_matched.sh"])

    def test_mjs_smoke_is_recognised(self):
        found = gpc.SCRIPT.findall("node tools/mcp_smoke.mjs")
        self.assertEqual(found, ["tools/mcp_smoke.mjs"])

    def test_run_entry_is_recognised(self):
        self.assertEqual(gpc.SCRIPT.findall("bash tools/run_all_smokes.sh"),
                         ["tools/run_all_smokes.sh"])

    def test_extensionless_ref_ignored(self):
        self.assertEqual(gpc.SCRIPT.findall("tools/foo"), [])


class InvokedMatchTest(unittest.TestCase):
    """不能靠子串判断「这个脚本被门禁调用过」。

    2026-12-09 自查出来的假绿：check_evidence_runs.py 是 test_check_evidence_runs.py 的子串，
    而门禁里只有后者——子串匹配把前者判成「已执行」，那正是这道守卫要防的东西。
    """

    def test_substring_of_test_file_is_not_invoked(self):
        text = "python3 -m unittest discover -s tools -p test_check_evidence_runs.py"
        self.assertFalse(gpc.invoked("tools/check_evidence_runs.py", text))
        self.assertTrue(gpc.invoked("tools/test_check_evidence_runs.py", text))

    def test_real_invocation_is_detected(self):
        text = '  python3 tools/check_gate_scopes.py\n'
        self.assertTrue(gpc.invoked("tools/check_gate_scopes.py", text))

    def test_run_step_form_is_detected(self):
        text = '  run_step "注释引用的工具存在" python3 "$ROOT/tools/check_comment_tool_refs.py"\n'
        self.assertTrue(gpc.invoked("tools/check_comment_tool_refs.py", text))

    def test_absent_script_is_not_invoked(self):
        self.assertFalse(gpc.invoked("tools/check_no_such_guard.py", "python3 tools/other.py"))

    def test_unittest_discover_form_is_detected(self):
        """`-p <文件名>` 同样是调用：文件名是独立 token，边界正则就该认它。

        这条用例是变异验证逼出来的：我原本另写了一条「按 -p 特判」的分支，
        删掉该分支后用例仍全绿——说明特判是多余的，而用例本身当时没在守任何东西。
        现在它守的是**正则这条路**：把 invoked 改成子串匹配就会失败。
        """
        text = "python3 -m unittest discover -s tools -p test_verify_macos_acceptance.py"
        self.assertTrue(gpc.invoked("tools/test_verify_macos_acceptance.py", text))
        self.assertFalse(gpc.invoked("tools/test_verify_other.py", text))

    def test_evidence_guard_is_exempt_with_reason(self):
        # 它要 gh 与网络，只在基准机跑——所以必须登记豁免，而不是假装它在门禁里。
        self.assertIn("tools/check_evidence_runs.py", gpc.EXEMPT)
        self.assertTrue(gpc.EXEMPT["tools/check_evidence_runs.py"].strip())

class VerifyTestGlobTest(unittest.TestCase):
    """`test_verify_*.py` 必须被方向二覆盖。

    2026-12-09 实测：放一个从不被门禁调用的 `test_verify_zz_probe_guard.py` 到 tools/ 下，
    守卫照样 EXIT=0 并报「全部被门禁执行」——它的结论句正是这句。同一份探针改名成
    `test_check_zz_probe_guard.py` 才会报红。缺的正是这个 glob。
    """

    def test_glob_covers_test_verify_files(self):
        import fnmatch
        names = ["test_verify_macos_acceptance.py", "test_verify_library_upgrade.py",
                 "test_check_gate_paths_coverage.py", "verify_macos_acceptance.sh"]
        matched = [n for n in names if any(fnmatch.fnmatch(n, pat) for pat in gpc.GUARD_GLOB)]
        self.assertIn("test_verify_macos_acceptance.py", matched)
        self.assertIn("test_verify_library_upgrade.py", matched)
        # 只能本机跑的验收脚本本体仍不在此列（它们由 LOCAL_ONLY 单列理由）。
        self.assertNotIn("verify_macos_acceptance.sh", matched)

    def test_on_disk_scan_includes_test_verify(self):
        found = {Path(p).name for p in gpc.guards_on_disk()}
        self.assertIn("test_verify_release_provenance.py", found)
        self.assertIn("test_verify_macos_acceptance.py", found)


class RealRepoTest(unittest.TestCase):
    def test_gate_scripts_are_discovered(self):
        scripts = gpc.gate_scripts()
        self.assertGreater(len(scripts), 40, "门禁里应当解析出四十个以上的脚本")
        self.assertIn("tools/check_gate_paths_coverage.py", scripts)

    def test_every_script_exists(self):
        missing = [name for name in gpc.gate_scripts() if not (ROOT / name).exists()]
        self.assertEqual(missing, [], f"门禁引用了不存在的脚本：{missing}")

    def test_exempt_entries_carry_reason(self):
        for name, reason in gpc.EXEMPT.items():
            self.assertTrue(reason.strip(), f"{name} 的豁免理由不能为空")

    def test_guard_passes_on_repo(self):
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_gate_paths_coverage.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)

    def test_new_guard_is_itself_registered(self):
        """守卫自己也要在 paths 里，否则改它等于没人验——这就是它守的那条规律。"""
        import json
        text = (ROOT / ".github" / "workflows" / "workbench.yml").read_text(encoding="utf-8")
        self.assertIn("tools/check_gate_paths_coverage.py", text)
        self.assertIn("tools/test_check_gate_paths_coverage.py", text)
        self.assertTrue(json is not None)




class LocalOnlyTruthTest(unittest.TestCase):
    """LOCAL_ONLY 必须名副其实：表里每一项都**不能**出现在门禁里。

    这张表在 2026-12-09 审计时是空转的（三个脚本从不出现在 verify_workbench.sh），
    local_used 恒为 0。留一条校验，免得某个脚本被接进门禁后它还在这里、
    把一条永远不生效的分支当成"豁免"继续挂着。
    """

    def test_local_only_entries_真的不在门禁里(self):
        gate = (gpc.ROOT / "tools" / "verify_workbench.sh").read_text(encoding="utf-8")
        for name in gpc.LOCAL_ONLY:
            self.assertFalse(gpc.invoked(name, gate),
                             f"{name} 已出现在门禁里，LOCAL_ONLY 该删这一项并更新计数口径")


if __name__ == "__main__":
    unittest.main()
