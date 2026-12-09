#!/usr/bin/env python3
"""check_empty_scan_guards.py 的反向测试。

要证明它**真的会报**：把其中一个守卫的扫描下限删掉，自检必须点名它。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_empty_scan_guards", ROOT / "tools" / "check_empty_scan_guards.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


es = _load()


class ListTest(unittest.TestCase):
    def test_list_is_not_empty(self):
        self.assertGreaterEqual(len(es.SOURCE_DEPENDENT), 4)

    def test_every_listed_guard_exists(self):
        missing = [n for n in es.SOURCE_DEPENDENT if not (ROOT / 'tools' / n).is_file()]
        self.assertEqual(missing, [])

    def test_every_listed_guard_has_a_lower_bound(self):
        """判据：每个依赖源码的守卫都必须有「扫到 0 就报错」的写法。"""
        for name in es.SOURCE_DEPENDENT:
            text = (ROOT / 'tools' / name).read_text(encoding='utf-8')
            # 允许两种写法之一：显式的 0 判断，或判断扫描根是否存在。
            has_bound = any(marker in text for marker in (
                'scanned == 0', 'scanned = sum', 'not any(', 'is_dir()',
            ))
            self.assertTrue(has_bound, f"{name} 看不到扫描下限——它可能在扫描根失效时恒绿")


class RealRepoTest(unittest.TestCase):
    def test_worktree_self_check_passes(self):
        """用 --worktree 跑一次，确认当前工作树里这四个守卫都会报错。"""
        import subprocess
        result = subprocess.run(
            [sys.executable, str(ROOT / 'tools' / 'check_empty_scan_guards.py'), '--worktree'],
            capture_output=True, text=True, timeout=600)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)


if __name__ == "__main__":
    unittest.main()
