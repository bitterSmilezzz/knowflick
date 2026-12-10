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

from check_evidence_runs import audit, parse_rows  # noqa: E402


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
