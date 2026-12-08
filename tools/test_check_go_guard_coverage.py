#!/usr/bin/env python3
"""check_go_guard_coverage.py 的反向测试。"""
import importlib.util
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_go_guard_coverage", ROOT / "tools" / "check_go_guard_coverage.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


cov = _load()


class CoverageTest(unittest.TestCase):
    def test_every_reader_has_a_conclusion(self):
        """"读 Go 的守卫必须要么在 go 分片、要么有排除理由"——这是判据本体。"""
        listed = set(cov.scopes.GO_SCOPE_GUARDS)
        excluded = set(cov.NOT_GO_SCOPE)
        readers = [p.name for p in (ROOT / "tools").glob("check_*.py")
                   if p.name != "check_go_guard_coverage.py" and cov.reads_go(p)]
        orphans = [n for n in readers if n not in listed and n not in excluded]
        self.assertEqual(orphans, [], f"这些守卫没有归属结论：{orphans}")

    def test_no_overlap_between_lists(self):
        """同时出现在两个清单里会让计数失真（9+4 曾大于 13）。"""
        overlap = set(cov.scopes.GO_SCOPE_GUARDS) & set(cov.NOT_GO_SCOPE)
        self.assertEqual(overlap, set(), f"两个清单有交集：{overlap}")

    def test_exclusions_carry_a_reason(self):
        for name, reason in cov.NOT_GO_SCOPE.items():
            self.assertTrue(reason.strip(), f"{name} 的排除理由不能为空")

    def test_guard_passes_on_repo(self):
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_go_guard_coverage.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


class CodeOnlyTest(unittest.TestCase):
    """注释里提到路径不等于读它——清单里一行注释曾把它自己判成读 Go 的守卫。"""

    def test_strips_line_comments(self):
        text = "x = 1  # 它扫 apps/workbench-go 下的注释" + chr(10)
        stripped = cov.code_only(text)
        self.assertNotIn("apps/workbench-go", stripped)
        self.assertIn("x = 1", stripped)

    def test_strips_docstrings(self):
        quote3 = chr(34) * 3
        text = quote3 + "说明：读 apps/workbench-go" + quote3 + chr(10) + "y = 2" + chr(10)
        stripped = cov.code_only(text)
        self.assertNotIn("apps/workbench-go", stripped)
        self.assertIn("y = 2", stripped)

    def test_keeps_real_path_use(self):
        text = '(ROOT / "apps" / "workbench-go").rglob("*.go")' + chr(10)
        self.assertIn("workbench-go", cov.code_only(text))


class ReadsGoTest(unittest.TestCase):
    def _temp_file(self, body: str) -> Path:
        handle = tempfile.NamedTemporaryFile("w", suffix=".py", delete=False, encoding="utf-8")
        handle.write(body)
        handle.close()
        return Path(handle.name)

    def test_split_path_counts_as_reading_go(self):
        """check_no_cookie_jar 写成 Path(ROOT / "apps" / "workbench-go")——整串不在文件里。"""
        path = self._temp_file('(ROOT / "apps" / "workbench-go").rglob("*.go")')
        try:
            self.assertTrue(cov.reads_go(path))
        finally:
            path.unlink()

    def test_comment_only_is_not_a_reader(self):
        path = self._temp_file("# 说明里提到 apps/workbench-go" + chr(10) + "print(1)" + chr(10))
        try:
            self.assertFalse(cov.reads_go(path), "只有注释提到路径，不该算读 Go")
        finally:
            path.unlink()

    def test_literal_path_counts_as_reading_go(self):
        path = self._temp_file('SCAN = ROOT / "apps/workbench-go"' + chr(10))
        try:
            self.assertTrue(cov.reads_go(path))
        finally:
            path.unlink()


if __name__ == "__main__":
    unittest.main()
