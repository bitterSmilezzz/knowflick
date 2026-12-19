#!/usr/bin/env python3
"""Regression tests for the verification-gate checks.

（原先这里还有 Tauri 命令三处一致的回归；Rust 壳已随 ADR-0042 删除，
那套检查与它保护的 Tauri ACL 一起移除。）
"""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import check_doc_consistency as checker


class CISmokeSuiteDiscoveryTest(unittest.TestCase):
    """CI 浏览器冒烟的套件名单必须**结构化**地读出来。

    踩过的坑：第一版用全文 grep 判断「某套件在不在 CI 的冒烟里」，
    于是「把它从执行列表删掉、只在注释里留个名字」也能通过检查——
    守卫报绿，而 CI 上那一套其实已经不跑了。
    """

    def suites_from(self, body: str) -> set[str]:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            script = root / "tools/ci_run_browser_smokes.sh"
            script.parent.mkdir(parents=True)
            script.write_text(body, encoding="utf-8")
            with patch.object(checker, "ROOT", root):
                return checker.ci_browser_smoke_suites()

    def test_reads_array_entries(self):
        suites = self.suites_from(
            "#!/usr/bin/env bash\nSUITES=(\n  alpha_smoke\n  beta_smoke\n)\n"
        )
        self.assertEqual(suites, {"alpha_smoke", "beta_smoke"})

    def test_ignored_comments_are_not_suites(self):
        suites = self.suites_from(
            "SUITES=(\n  # alpha_smoke 已移除\n  beta_smoke\n)\n"
        )
        self.assertEqual(suites, {"beta_smoke"})
        self.assertNotIn("alpha_smoke", suites)

    def test_suite_mentioned_only_in_a_comment_is_not_counted(self):
        suites = self.suites_from(
            "SUITES=(\n  beta_smoke\n)\n# alpha_smoke 以前跑过\n"
        )
        self.assertNotIn("alpha_smoke", suites)

    def test_missing_array_is_an_error_not_a_silent_pass(self):
        with self.assertRaises(ValueError):
            self.suites_from("#!/usr/bin/env bash\necho 没有数组\n")

    def test_unparsable_entry_is_an_error(self):
        with self.assertRaises(ValueError):
            self.suites_from('SUITES=(\\n  "quoted_smoke"\\n)\\n')

    def test_skipif_counts_as_a_test(self):
        """it.skipIf(!x)("...") 必须计入用例数。

        2026-12-11 实测漏数 5 条：旧正则 \b(?:it|test)\s*\( 要求 it 后紧跟 "("，
        而 it.skipIf(...)("...") 里 it 后面是 "."，于是 goSystemBackup(4) 与 hashParity(1)
        那几条从未被计数——恰好都是「靠夹具才跑」的用例。统计偏小不会报错，只有这条钉住它。
        """
        # **必须调用真正的统计函数**，不能把正则抄一份进测试——
        # 第一版就是抄的：变异（把实现里的正则退回旧版）照样通过，
        # 因为测的是测试里那份副本，不是被测代码。
        # **必须调用真正的统计函数**，不能把正则抄一份进测试——
        # 第一版就是抄的：变异（把实现里的正则退回旧版）照样通过，
        # 因为测的是测试里那份副本，不是被测代码。
        sample = 'it.skipIf(!f)("靠夹具", () => {});\nit("普通", () => {});'
        self.assertEqual(checker.count_tests_in_text(sample), 2,
                         "it.skipIf 没有被算进用例数")

    def test_missing_script_yields_no_suites(self):
        with tempfile.TemporaryDirectory() as directory:
            with patch.object(checker, "ROOT", Path(directory)):
                self.assertEqual(checker.ci_browser_smoke_suites(), set())


class EvidenceRegistrationTest(unittest.TestCase):
    """证据登记必须指向**可执行**的测试。

    踩过的坑：四条登记指向的是**实现文件**（`http.rs` / `db.rs` / `StatsView.tsx`），
    而守卫对实现文件只查「文件存在 + 标识在文件里」——那些标识**只出现在实现里、
    任何测试里都没有**，所以这条检查**永远不可能失败**，等于没守。

    现在那四条都指向真正断言该行为的测试/冒烟。这里锁住这个性质：
    凡是登记为「证据」的文件，标识必须**也出现在测试文件里**。
    """

    TEST_SUFFIXES = (".test.ts", ".test.tsx", ".kt", ".mjs", "_test.go")

    def test_registrations_point_at_executable_evidence(self):
        for label, rel, needle in checker.EVIDENCE_MAP:
            if not rel.endswith((".test.ts", ".test.tsx", ".kt", ".mjs", "_test.go")):
                continue
            path = checker.ROOT / rel
            self.assertTrue(path.exists(), f"「{label}」的证据文件没了：{rel}")
            text = path.read_text(encoding="utf-8", errors="ignore")
            self.assertIn(needle, text, f"「{label}」的标识在 {rel} 里找不到")

    def test_no_registration_points_at_a_bare_implementation_file(self):
        """实现文件当证据 = 守不住任何东西（标识不会出现在测试里）。"""
        offenders = []
        for label, rel, needle in checker.EVIDENCE_MAP:
            if rel.endswith(self.TEST_SUFFIXES):
                continue
            offenders.append((label, rel))
        self.assertEqual(
            offenders,
            [],
            "这些登记指向没有测试的实现文件："
            + "、".join(f"{label}→{rel}" for label, rel in offenders),
        )


class ReleaseNotesTriggerCoverageTest(unittest.TestCase):
    """发布说明必须登记在 workbench.yml 的 push / pull_request paths 里。

    漏登记的后果不是报错，而是「改发布说明不触发 workbench 门禁」——版本号/CHANGELOG 检查
    静默不跑，看着绿。用合成临时仓库双向验证：少一处就报，两处都在才通过。
    """

    NOTES = ["workbench_RELEASE_0.9.0-rc1.md", "workbench_RELEASE_0.9.0-rc4.md"]

    def _problems(self, workflow_text: str) -> list[str]:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            (root / "docs").mkdir(parents=True)
            for note in self.NOTES:
                (root / "docs" / note).write_text("# notes\n", encoding="utf-8")
            wf = root / ".github/workflows/workbench.yml"
            wf.parent.mkdir(parents=True)
            wf.write_text(workflow_text, encoding="utf-8")
            problems: list[str] = []
            with patch.object(checker, "ROOT", root):
                checker.check_release_notes_trigger_coverage(problems)
            return problems

    @staticmethod
    def _workflow(push: list[str], pr: list[str]) -> str:
        def block(entries: list[str]) -> str:
            return "    paths:\n" + "".join(f"      - 'docs/{name}'\n" for name in entries)

        return "on:\n  push:\n" + block(push) + "  pull_request:\n" + block(pr)

    def test_missing_entry_in_either_event_is_reported(self):
        missing_pr = self._workflow(self.NOTES, [self.NOTES[0]])
        problems = self._problems(missing_pr)
        self.assertEqual(len(problems), 1)
        self.assertIn("pull_request", problems[0])
        self.assertIn(self.NOTES[1], problems[0])

        missing_push = self._workflow([self.NOTES[0]], self.NOTES)
        problems = self._problems(missing_push)
        self.assertEqual(len(problems), 1)
        self.assertIn("push", problems[0])

    def test_both_events_covered_passes(self):
        self.assertEqual(self._problems(self._workflow(self.NOTES, self.NOTES)), [])


class StepWordsTest(unittest.TestCase):
    """步数解析必须能覆盖文档里声明的进度。

    为什么单立一条：`NUM_STEP_WORDS` 那版是手写枚举表，漏一个词时守卫不报「步数不符」，
    而是走「读不出 N步」——报错完全没提示你忘了补字典项。第十六步与第二十一步各撞一次，
    现改为 `parse_cn_number` 解析（支持一 ~ 九十九），这两个用例守的就是它。
    """

    def test_parses_chinese_numbers_up_to_99(self):
        import check_doc_consistency as guard

        cases = {
            "一": 1, "十": 10, "十一": 11, "十五": 15, "二十": 20,
            "二十一": 21, "三十": 30, "三十一": 31, "九十九": 99,
        }
        for text, expected in cases.items():
            self.assertEqual(guard.parse_cn_number(text), expected, f"{text} 应解析为 {expected}")

    def test_unknown_input_returns_none(self):
        import check_doc_consistency as guard

        # 不认识就返回 None，由调用方报「读不出」——不能猜。
        for text in ("", "abc", "十二三", "零"):
            self.assertIsNone(guard.parse_cn_number(text), f"{text!r} 不该被解析出数字")

    def test_documented_step_declaration_is_parseable(self):
        import check_doc_consistency as guard

        # 文档里真实写的那句必须能被解析出来（否则守卫落到「读不出 N步」）。
        line = "| C2 | 拆 | 2 | 进行中（二十一步，3,327→3,018，-309） | 3–5 天 |"
        matched = guard.REVIEW_STEPS_DECL.search(line)
        self.assertIsNotNone(matched, "二十一步 应能被步数正则解析")
        self.assertEqual(guard.parse_cn_number(matched.group(1)), 21)

if __name__ == "__main__":
    unittest.main()
