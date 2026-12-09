#!/usr/bin/env python3
"""check_tmp_artifacts.py 的反向测试。

判据有三向：没目录→安静；小量→安静；超阈值→报红（不能恒绿）。
用临时目录替换 TMP 与 PREFIXES，不碰真实 /tmp。
"""
import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_tmp_artifacts", ROOT / "tools" / "check_tmp_artifacts.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


ta = _load()


class TraceTest(unittest.TestCase):
    def run_with(self, build):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            build(root)
            original = ta.TMP
            ta.TMP = root
            try:
                return ta.main()
            finally:
                ta.TMP = original

    def test_no_dirs_is_clean(self):
        self.assertEqual(self.run_with(lambda root: None), 0)

    def test_small_amount_is_clean(self):
        def build(root):
            d = root / "kf-small"
            d.mkdir()
            (d / "a.txt").write_text("x" * 1024, encoding="utf-8")
        self.assertEqual(self.run_with(build), 0)

    def test_oversized_is_reported(self):
        """必须能真的报红，否则这条只是恒绿。"""
        def build(root):
            d = root / "kf-big"
            d.mkdir()
            (d / "a.bin").write_bytes(b"x" * (310 * 1024 * 1024))
        self.assertEqual(self.run_with(build), 1)

    def test_non_kf_dirs_are_ignored(self):
        def build(root):
            d = root / "other-dir"
            d.mkdir()
            (d / "a.bin").write_bytes(b"x" * (310 * 1024 * 1024))
        self.assertEqual(self.run_with(build), 0)


if __name__ == "__main__":
    unittest.main()
