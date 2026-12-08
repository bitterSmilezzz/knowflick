#!/usr/bin/env python3
"""check_gate_platform_scope.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_gate_platform_scope", ROOT / "tools" / "check_gate_platform_scope.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class SectionTest(unittest.TestCase):
    def test_takes_hard_gate_only(self):
        text = "**硬门槛**\nA Windows 暂缓\n**建议门槛**\nB Linux 可用"
        section = guard.gate_section(text)
        self.assertIn("Windows", section)
        self.assertNotIn("Linux", section, "建议门槛不该被纳入")

    def test_missing_markers_returns_empty(self):
        self.assertEqual(guard.gate_section("没有任何标记"), "")


class RealDocTest(unittest.TestCase):
    def test_every_platform_mention_is_marked_deferred(self):
        section = guard.gate_section((ROOT / "docs" / "product" / "GA_PLAN.md").read_text(encoding="utf-8"))
        self.assertTrue(section, "应当能找到硬门槛段")
        for line in section.splitlines():
            if "Windows" in line or "Linux" in line:
                self.assertIn("暂缓", line, f"这行缺暂缓标注：{line.strip()}")

    def test_guard_passes_on_repo(self):
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_gate_platform_scope.py")],
            capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
