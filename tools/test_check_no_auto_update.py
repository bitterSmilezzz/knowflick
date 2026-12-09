#!/usr/bin/env python3
"""check_no_auto_update.py 的反向测试。

两个方向都要验：
  · 判据真的能抓到「接了更新器/广告 SDK」（否则它只是恒绿）；
  · 扫描范围不能空（扫 0 个文件也会「通过」，那是另一种假绿）。
"""
import importlib.util
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_no_auto_update", ROOT / "tools" / "check_no_auto_update.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


au = _load()


class DetectionTest(unittest.TestCase):
    """把扫描根指到临时目录，逐条喂「应当被抓到」的内容。"""

    def scan(self, filename: str, content: str):
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / filename
            target.write_text(content, encoding="utf-8")
            original = au.SCAN_ROOTS
            au.SCAN_ROOTS = (str(target.parent),)
            try:
                return au.problems()
            finally:
                au.SCAN_ROOTS = original

    def test_update_feed_key_is_reported(self):
        issues = self.scan("Info.plist", "<key>SUFeedURL</key><string>https://example.test/appcast.xml</string>")
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("SUFeedURL", issues[0])

    def test_sparkle_reference_is_reported(self):
        issues = self.scan("main.go", 'import "github.com/sparkle-project/Sparkle"' if False else "var u = Sparkle updater")
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("Sparkle", issues[0])

    def test_auto_updater_identifier_is_reported(self):
        issues = self.scan("updater.ts", "const autoUpdater = create(); autoUpdater.checkForUpdates();")
        self.assertTrue(any("autoUpdater" in i for i in issues), issues)

    def test_ad_sdk_is_reported(self):
        issues = self.scan("ads.ts", "init(GoogleMobileAds);")
        self.assertEqual(len(issues), 1, issues)
        self.assertIn("GoogleMobileAds", issues[0])

    def test_clean_source_has_no_problem(self):
        self.assertEqual(self.scan("plain.ts", "export const x = 1;"), [])

    def test_word_boundary_does_not_match_substring(self):
        """\"Sparkleless\" 不该被当成 Sparkle ——边界判据要真的生效。"""
        self.assertEqual(self.scan("plain.ts", "const sparkleless = true;"), [])


class RealRepoTest(unittest.TestCase):
    def test_repo_passes(self):
        self.assertEqual(au.problems(), [])

    def test_scan_is_not_empty(self):
        """扫 0 个文件也会「通过」——必须钉住扫描范围真的有内容。"""
        self.assertGreater(len(list(au.source_files())), 100)


if __name__ == "__main__":
    unittest.main()
