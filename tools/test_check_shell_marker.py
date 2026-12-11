#!/usr/bin/env python3
import unittest
from pathlib import Path
from unittest.mock import patch

import check_shell_marker as marker

ASSIGN = "(window as unknown as { __TAURI_INTERNALS__: object }).__TAURI_INTERNALS__ = {};"
REPORT = "installFrontendCrashReporter();"
MOUNT = "if (container) createRoot (container).render(<App />);"
GOOD = "\n".join(('import { createRoot } from "react-dom/client";', ASSIGN, REPORT, MOUNT))


class CheckTest(unittest.TestCase):
    def test_checks_calls_and_ignores_import(self):
        self.assertEqual(marker.check(GOOD), [])

    def test_ignores_comments_and_comparisons(self):
        for fake in ("// " + ASSIGN, "/*\n" + ASSIGN + "\n*/", "window.__TAURI_INTERNALS__ === {};"):
            with self.subTest(fake=fake):
                self.assertIn("未找到", marker.check(GOOD.replace(ASSIGN, fake))[0])

    def test_checks_each_startup_call(self):
        for preceding in (REPORT, MOUNT):
            with self.subTest(preceding=preceding):
                problems = marker.check(preceding + "\n" + GOOD.replace(preceding, ""))
                self.assertIn("之后", problems[0])
                self.assertIn("无法核对", marker.check(GOOD.replace(preceding, ""))[0])

    def test_missing_file_exits_2(self):
        with patch.object(marker, "HOST", Path(__file__) / "main.tsx"), patch.object(marker, "emit"):
            self.assertEqual(marker.main(), 2)


if __name__ == "__main__":
    unittest.main()
