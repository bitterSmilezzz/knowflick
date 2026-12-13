#!/usr/bin/env python3
"""check_evidence_runs.py 的反向测试。

守的是「证据表里声明的提交必须真在那一轮的历史里」——这条判据两次被违反
（`eaaa36e8` 写进 run 48180820313、`be3322f2` 写进 run 48168438002），
而那两轮的 conclusion 都是 success，靠看 run 绿不绿永远发现不了。

audit 返回四类失败：(链接文字错配, run 查不到, 提交查不到, 提交不在该轮历史里)。
"""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))

from check_evidence_runs import audit, coverage_gap, parse_rows  # noqa: E402


class LinkFirstOrderTest(unittest.TestCase):
    """列序 ②（run 在前、SHA 在后）必须也能解析。

    2026-12-12 实测：证据表从「SHA 在第一列」改成「描述 | run | SHA」之后，
    第一版正则**一条都没再解析**，而工具照样打印「182 行全部核过」——
    202 条带 run 链接的行里 20 条静默退出核对。漏报已经够糟，
    「说全部核过」把漏报变成了假绿。
    """

    def test_parses_run_before_sha(self):
        text = "| 某轮 | [48744568569](https://github.com/o/r/actions/runs/48744568569) | `17d6dee8` 四项全绿 |"
        self.assertEqual(parse_rows(text), [("17d6dee8", "48744568569", 1, "48744568569")])

    def test_multi_run_row_pairs_by_position(self):
        # 一行两轮：第 k 个 run ↔ 第 k 个 SHA，不能把第二个 run 配给第一个提交
        text = (
            "| 某轮 | [48744568569](https://github.com/o/r/actions/runs/48744568569) / "
            "[48743561957](https://github.com/o/r/actions/runs/48743561957) | "
            "`17d6dee8` 与 `aacfff00` 两轮各四项全绿 |"
        )
        self.assertEqual(
            parse_rows(text),
            [
                ("17d6dee8", "48744568569", 1, "48744568569"),
                ("aacfff00", "48743561957", 1, "48743561957"),
            ],
        )

    def test_coverage_gap_reports_unparsed_run_rows(self):
        """带 run 链接却解析不出提交的行，必须被点名而不是静默放过。"""
        text = (
            "| 认得出 | [111](https://github.com/o/r/actions/runs/111) | `abc12345` 全绿 |\n"
            "| 认出不出 | [222](https://github.com/o/r/actions/runs/222) | 没写提交号 |"
        )
        self.assertEqual(parse_rows(text)[0][0], "abc12345")
        self.assertEqual(coverage_gap(text), [2])

    def test_coverage_gap_is_empty_on_a_clean_table(self):
        text = "| 某轮 | [111](https://github.com/o/r/actions/runs/111) | `abc12345` 全绿 |"
        self.assertEqual(coverage_gap(text), [])


class ParseRowsTest(unittest.TestCase):
    def test_extracts_sha_and_both_run_ids(self):
        text = "| `abc12345`（2026-12-09） | [48180820313](https://github.com/o/r/actions/runs/48180820313) | 全绿 |"
        self.assertEqual(parse_rows(text), [("abc12345", "48180820313", 1, "48180820313")])

    def test_link_text_and_url_are_returned_separately(self):
        # 链接文字写 111，URL 指向 222——两处都要带回来，否则读者看到的号没人核
        text = "| `abc12345` | [111](https://github.com/o/r/actions/runs/222) |"
        # 返回顺序与 parse_rows 一致：(sha, 链接文字, 行号, URL)
        self.assertEqual(parse_rows(text), [("abc12345", "111", 1, "222")])

    def test_ignores_rows_without_run_link(self):
        self.assertEqual(parse_rows("| `abc12345` | 没有链接 |"), [])

    def test_ignores_rows_without_sha(self):
        text = "| 第 47 轮 | [123](https://github.com/o/r/actions/runs/123) |"
        self.assertEqual(parse_rows(text), [])

    def test_multi_line_records_lineno(self):
        text = ("表头\n"
                "| `aaaa1111` | [1](https://github.com/o/r/actions/runs/1) |\n"
                "| `bbbb2222` | [2](https://github.com/o/r/actions/runs/2) |")
        rows = parse_rows(text)
        self.assertEqual([r[0] for r in rows], ["aaaa1111", "bbbb2222"])
        self.assertEqual([r[2] for r in rows], [2, 3])


class AuditTest(unittest.TestCase):
    """用注入的 resolve / is_ancestor 跑，不碰网络与真实 git。

    audit 返回 (mismatched, missing_run, missing_sha, not_covered)。
    """

    def test_head_itself_counts_as_covered(self):
        failures = audit([("abc12345", "1", 10, "1")], {"1": "abc12345deadbeef"},
                         lambda s: s, lambda s, h: h.startswith(s))
        self.assertEqual(failures, ([], [], [], [], []))  # 5 元组：2026-12-10 新增「声称绿而实际红」

    def test_ancestor_commit_counts_as_covered(self):
        failures = audit([("abc12345", "1", 10, "1")], {"1": "ffff9999aaaa"},
                         lambda s: s, lambda s, h: True)
        self.assertEqual(failures, ([], [], [], [], []))  # 5 元组：2026-12-10 新增「声称绿而实际红」

    def test_commit_not_in_history_is_reported(self):
        # 这就是 eaaa36e8 / be3322f2 那条：run 绿，但历史里没有这个提交
        failures = audit([("eaaa36e8", "48180820313", 1017, "48180820313")],
                         {"48180820313": "cbadfc51157e3bcf"}, lambda s: s, lambda s, h: False)
        self.assertEqual(failures[0], [])
        self.assertEqual(failures[1], [])
        self.assertEqual(failures[2], [])
        self.assertEqual(failures[3], [("eaaa36e8", "48180820313", 1017, "cbadfc51")])

    def test_link_text_mismatch_is_reported(self):
        # 反向验证时我只改了链接文字、URL 没动——守卫当时只读 URL，差点没抓住。
        failures = audit([("abc12345", "111", 5, "222")], {"111": "abc12345ff"},
                         lambda s: s, lambda s, h: True)
        self.assertEqual(failures[0], [("abc12345", "111", "222", 5)])
        self.assertEqual(failures[3], [])

    def test_unknown_run_is_reported_separately(self):
        failures = audit([("abc12345", "999", 10, "999")], {}, lambda s: s, lambda s, h: True)
        self.assertEqual(failures[0], [])
        self.assertEqual(failures[1], [("abc12345", "999", 10)])
        self.assertEqual(failures[2], [])
        self.assertEqual(failures[3], [])

    def test_unknown_run_is_rescued_by_lookup(self):
        # 2026-12-10 实测：run list --limit 200 只覆盖最近 200 轮，更早的行会被挤出窗口。
        # 那种情况 heads 里没有，但 run 本身存在——lookup 救回来，不该报「查不到」。
        entries = [("abc12345", "999", 1, "999")]
        heads = {}
        looked_up = []

        def lookup(run_id):
            looked_up.append(run_id)
            return {"headSha": "abc12345deadbeef", "conclusion": "success"}

        failures = audit(entries, heads, lambda sha: sha + "deadbeef", lambda s, h: h.startswith(s),
                         lookup=lookup)
        self.assertEqual(looked_up, ["999"], "窗口外应当按 id 精确查一次")
        self.assertEqual(failures[1], [], "lookup 查到的 run 不该再被报成「查不到」")

    def test_lookup_miss_still_reports_unknown_run(self):
        # 反过来：精确查也查不到时，必须照旧报「查不到」——不能让回退吞掉真问题。
        entries = [("abc12345", "999", 1, "999")]
        failures = audit(entries, {}, lambda sha: sha + "deadbeef",
                         lambda s, h: h.startswith(s), lookup=lambda run_id: None)
        self.assertEqual(failures[1], [("abc12345", "999", 1)],
                         "精确查也查不到时，仍必须报成「查不到」")

    def test_lookup_not_used_when_head_already_known(self):
        # 缺省 lookup=None 时行为与以前完全一致（既有调用方不受影响）。
        entries = [("abc12345", "999", 1, "999")]
        failures = audit(entries, {}, lambda sha: sha + "deadbeef",
                         lambda s, h: h.startswith(s), lookup=None)
        self.assertEqual(failures[1], [("abc12345", "999", 1)])

    def test_missing_commit_is_reported_separately(self):
        failures = audit([("abc12345", "1", 10, "1")], {"1": "ffff9999"},
                         lambda s: None, lambda s, h: True)
        self.assertEqual(failures[2], [("abc12345", "1", 10)])
        self.assertEqual(failures[3], [])

    def test_all_kinds_can_coexist(self):
        entries = [("abc12345", "1", 1, "1"), ("bbbb2222", "2", 2, "2"), ("cccc3333", "3", 3, "3")]
        heads = {"1": "ffff9999", "2": "dddd8888", "3": "eeee7777"}

        def resolve(s):
            return None if s == "cccc3333" else s

        failures = audit(entries, heads, resolve, lambda s, h: s == "abc12345")
        self.assertEqual(failures[0], [])      # 三行链接文字都自洽
        self.assertEqual(failures[1], [])      # 三个 run 都查得到
        self.assertEqual(len(failures[2]), 1)  # cccc3333 不存在于本机 git
        self.assertEqual(len(failures[3]), 1)  # bbbb2222 不在 run 2 的历史里

    def test_run_lookup_happens_before_commit_lookup(self):
        # run 都查不到时不该再报「本机 git 里没有这个提交」——否则同一处错误报两遍，
        # 读者会以为是两个问题。
        failures = audit([("abc12345", "999", 1, "999")], {}, lambda s: None, lambda s, h: False)
        self.assertEqual(len(failures[1]), 1)
        self.assertEqual(failures[2], [])
        self.assertEqual(failures[3], [])


class CoverageGateInMainTest(unittest.TestCase):
    """`main` 里那条「带 run 链接的行必须全被解析」的闸门本身也要有自检。

    2026-12-12 变异实测：把 `gap = coverage_gap(text)` 后的 `if gap:` 改成
    `gap = []`（等于拆掉闸门），整套自检**依然 OK**——23 条里没有一条盯着 main。
    判据函数有测试、接线没有，正是「守卫存在但没接上」的典型。

    另一个坑（同日云端实测）：不带参数调 `main()` 会用上 `sys.argv`，而 unittest
    进程的 argv 带着 `-p test_xxx.py`，argparse 认不出就 `SystemExit: 2`——
    本机直跑 argv 干净，永远复现不出来。所以这里显式传 `argv=[]`。
    """

    def _run_main_with_text(self, text):
        import io
        import tempfile
        from contextlib import redirect_stdout
        import check_evidence_runs as guard

        with tempfile.TemporaryDirectory() as tmp:
            fake = Path(tmp) / "EVIDENCE.md"
            fake.write_text(text, encoding="utf-8")
            original = guard.EVIDENCE
            guard.EVIDENCE = fake
            try:
                buf = io.StringIO()
                with redirect_stdout(buf):
                    code = guard.main([])
                return code, buf.getvalue()
            finally:
                guard.EVIDENCE = original

    def test_main_fails_when_a_run_row_has_no_sha(self):
        """漏核闸门必须在碰网络之前就报红——这条不依赖 gh，云端也能跑。"""
        text = (
            "| 认得出 | [111](https://github.com/o/r/actions/runs/111) | `abc12345` 全绿 |\n"
            "| 认出不出 | [222](https://github.com/o/r/actions/runs/222) | 没写提交号 |"
        )
        code, output = self._run_main_with_text(text)
        self.assertEqual(code, 1, output)
        self.assertIn("从未参与核对", output)

    def test_main_accepts_injected_argv(self):
        """参数从 argv 注入，不读进程 argv（unittest 的 argv 带 -p，会 SystemExit 2）。"""
        text = "| 认得出 | [111](https://github.com/o/r/actions/runs/111) | `abc12345` 全绿 |"
        code, _ = self._run_main_with_text(text)
        # 闸门通过后才会去查网络；gh 不可用时为 1，可用时为 0——两种都不是崩。
        self.assertIn(code, (0, 1))


class LookupRetryTest(unittest.TestCase):
    """gh 抖动要重试，不能直接报成「这一轮查不到」。

    2026-12-13 实测：同一份证据表连跑两次报出**不同的行**——那说明报的是网络，
    不是数据。而措辞「该分支下查不到这个 run」会让接手人以为证据造假。
    """

    def test_transient_failure_is_retried(self):
        import check_evidence_runs as guard
        calls = []

        class FakeRun:
            def __init__(self, returncode, stdout="", stderr=""):
                self.returncode, self.stdout, self.stderr = returncode, stdout, stderr

        def fake_subprocess_run(cmd, **kwargs):
            calls.append(cmd)
            if len(calls) == 1:
                return FakeRun(1, "", "read: connection reset by peer")
            return FakeRun(0, '{"headSha": "abc12345deadbeef", "conclusion": "success"}', "")

        original = guard.subprocess.run
        guard.subprocess.run = fake_subprocess_run
        try:
            info = guard.lookup_run("111")
        finally:
            guard.subprocess.run = original
        self.assertEqual(len(calls), 2, "第一次失败后应当重试一次")
        self.assertEqual(info["headSha"], "abc12345deadbeef")

    def test_permanent_failure_returns_none_after_retry(self):
        import check_evidence_runs as guard

        class FakeRun:
            returncode, stdout, stderr = 1, "", "gh: not found"

        calls = []

        def fake_subprocess_run(cmd, **kwargs):
            calls.append(cmd)
            return FakeRun()

        original = guard.subprocess.run
        guard.subprocess.run = fake_subprocess_run
        try:
            info = guard.lookup_run("111")
        finally:
            guard.subprocess.run = original
        self.assertIsNone(info)
        self.assertEqual(len(calls), 2, "两次都失败才放弃")


class RealTableTest(unittest.TestCase):
    def test_parse_real_evidence_table(self):
        table = ROOT / "docs" / "EVIDENCE_E1_E2_LOCAL_2026-12-05.md"
        rows = parse_rows(table.read_text(encoding="utf-8"))
        self.assertGreater(len(rows), 30, "证据表里应当有三十行以上的轮次记录")

    def test_real_table_has_no_link_text_mismatch(self):
        # 这条不依赖网络：链接文字与 URL 是否一致，纯文本就能判。
        table = ROOT / "docs" / "EVIDENCE_E1_E2_LOCAL_2026-12-05.md"
        mismatched = [(sha, text_id, url_id, line)
                      for sha, text_id, line, url_id in parse_rows(table.read_text(encoding="utf-8"))
                      if text_id != url_id]
        self.assertEqual(mismatched, [], f"证据表里有链接文字与 URL 不一致的行：{mismatched}")

    def test_guard_runs_and_reports_on_repo(self):
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_evidence_runs.py")],
                                capture_output=True, text=True)
        # 需要 gh 已登录；退出码 1 允许是「真的查出假绿」，也可能是 gh 不可用。
        # 所以这里只断言它不崩、有输出——判据本身由上面 AuditTest 全覆盖。
        self.assertIn(result.returncode, (0, 1), result.stderr or result.stdout)
        self.assertTrue((result.stdout + result.stderr).strip(), "应当有输出")


if __name__ == "__main__":
    unittest.main()
