#!/usr/bin/env python3
"""check_no_cookie_jar.py 的反向测试。"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_no_cookie_jar", ROOT / "tools" / "check_no_cookie_jar.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


def _hits(text: str) -> bool:
    return any(pattern.search(text) for pattern in guard.JAR_PATTERNS)


class CookieJarGuardTest(unittest.TestCase):

    def test_plain_client_is_clean(self):
        text = 'package main\n\nimport "net/http"\n\nvar c = &http.Client{Timeout: 5}\n'
        self.assertFalse(_hits(text))

    def test_cookiejar_import_is_caught(self):
        text = 'package main\n\nimport (\n\t"net/http"\n\t"net/http/cookiejar"\n)\n'
        self.assertTrue(_hits(text))

    def test_jar_field_is_caught(self):
        text = 'package main\n\nvar c = &http.Client{Jar: jar}\n'
        self.assertTrue(_hits(text))

    def test_timeout_field_does_not_trigger(self):
        """Timeout 字段里没有 Jar，不该误报。"""
        text = 'package main\n\nvar c = &http.Client{Timeout: time.Second}\n'
        self.assertFalse(_hits(text))


class RealRepoTest(unittest.TestCase):
    def test_repo_has_no_cookiejar(self):
        for path in guard.go_sources():
            text = path.read_text(encoding="utf-8", errors="ignore")
            self.assertFalse(_hits(text), f"{path.name} 出现了 Cookie 容器")


if __name__ == "__main__":
    unittest.main()
