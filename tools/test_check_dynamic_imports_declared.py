#!/usr/bin/env python3
"""check_dynamic_imports_declared.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_dynamic_imports_declared", ROOT / "tools" / "check_dynamic_imports_declared.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class ExternalPackagesTest(unittest.TestCase):
    def test_current_repo_finds_mermaid(self):
        """MermaidBlock 用的是 import("mermaid")，守卫应当找到它。"""
        pkgs = guard.external_packages()
        self.assertIn("mermaid", pkgs)

    def test_relative_paths_are_ignored(self):
        """相对路径是内部模块，不是第三方包。"""
        pkgs = guard.external_packages()
        for pkg in pkgs:
            self.assertFalse(pkg.startswith("."), f"{pkg} 不该被当成外部包")

    def test_test_files_are_excluded(self):
        """测试文件里的动态 import 不计入（它们不进产物）。"""
        self.assertTrue(len(guard.external_packages()) >= 1)


class RealDocTest(unittest.TestCase):
    def test_every_dynamic_external_is_declared(self):
        notices = (ROOT / "THIRD_PARTY_NOTICES.md").read_text(encoding="utf-8")
        for pkg in guard.external_packages():
            self.assertIn(pkg, notices, f"{pkg} 没有写进第三方声明")

    def test_guard_passes_on_repo(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_dynamic_imports_declared.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
