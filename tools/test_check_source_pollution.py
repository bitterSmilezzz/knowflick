#!/usr/bin/env python3
"""回归：占位符守卫要真的抓得住污染，且不误报正常代码。

背景：本项目两次真实事故——① 模板字符串生成源码时中文短语被替换成人名占位符，
go build 与 tsc 都照样通过；② 写 Go 时把反引号写成反斜杠+反引号，结构体标签与 SQL 全坏。

第一版守卫太宽，在真实代码上误报 6 处（脱敏测试的 SECRET 哨兵串、TS 模板里合法的转义）。
收窄后必须两头都验：抓得住污染、不误伤正常写法。

**所有样例都在临时目录里造**——不改动仓库里的任何文件。
"""
from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

import check_source_pollution as checker

BACKTICK = chr(96)
BACKSLASH = chr(92)


class GuardTestCase(unittest.TestCase):
    """在临时目录里造一套 src + Go，替换守卫的扫描根。"""

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        root = Path(self._tmp.name)
        self.src = root / "apps/workbench/src"
        self.go = root / "apps/workbench-go"
        self.src.mkdir(parents=True)
        self.go.mkdir(parents=True)
        self._orig = (checker.WORKBENCH_SRC, checker.GO_ROOT, checker.ROOT)
        checker.WORKBENCH_SRC = self.src
        checker.GO_ROOT = self.go
        checker.ROOT = root

    def tearDown(self) -> None:
        checker.WORKBENCH_SRC, checker.GO_ROOT, checker.ROOT = self._orig
        self._tmp.cleanup()

    def write(self, path: Path, text: str) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")

    def problems(self) -> list[str]:
        return checker.problems_in()


class CatchesPollution(GuardTestCase):
    def test_catches_person_placeholder_in_tsx(self) -> None:
        # 真实事故形态：中文短语被替换成人名占位符。
        self.write(self.src / "Panel.tsx", "const msg = \"检查同名字{{PERSON_ab12cd34}}\";\n")
        problems = self.problems()
        self.assertTrue(problems, "人名占位符必须被抓到")
        self.assertIn("占位符残留", problems[0])

    def test_catches_placeholder_in_go(self) -> None:
        self.write(self.go / "svc.go", "errtext.Wrap(\"读取模板字{{PERSON_ab12cd34}}\", err)\n")
        self.assertTrue(self.problems(), "Go 里的人名占位符必须被抓到")

    def test_catches_escaped_backtick_in_go(self) -> None:
        # 真实事故形态：Go 结构体标签被写成 反斜杠+反引号。
        self.write(self.go / "model.go", "ID string " + BACKSLASH + BACKTICK + "json:\"id\"" + BACKSLASH + BACKTICK + "\n")
        problems = self.problems()
        self.assertTrue(problems, "Go 里的坏转义必须被抓到")
        self.assertIn("坏转义", problems[0])


class AvoidsFalsePositives(GuardTestCase):
    def test_secret_sentinel_in_test_fixture_is_allowed(self) -> None:
        # 脱敏测试把 SECRET 占位符当哨兵串，刻意写进夹具——那是正常用法。
        self.write(self.src / "redact.test.ts", "const SENTINEL = \"{{SECRET_ab12cd34}}\";\n")
        self.assertEqual(self.problems(), [])

    def test_escaped_backtick_in_ts_template_is_allowed(self) -> None:
        # TS 模板字符串内部对反引号用 反斜杠+反引号 转义本来就合法。
        self.write(self.src / "View.tsx", "lines.push(" + BACKTICK + "a " + BACKSLASH + BACKTICK + "b" + BACKSLASH + BACKTICK + BACKTICK + ");\n")
        self.assertEqual(self.problems(), [])

    def test_go_test_files_are_skipped(self) -> None:
        self.write(self.go / "pollution_test.go", "const sample = \"{{PERSON_ab12cd34}}\"\n")
        self.assertEqual(self.problems(), [])

    def test_clean_source_reports_nothing(self) -> None:
        self.write(self.src / "Panel.tsx", "const msg = \"检查同名字段\";\n")
        self.write(self.go / "model.go", "ID string " + BACKTICK + "json:\"id\"" + BACKTICK + "\n")
        self.assertEqual(self.problems(), [])


if __name__ == "__main__":
    unittest.main()
