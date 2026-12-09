#!/usr/bin/env python3
"""check_smoke_skip_trap.py 的反向测试。

守的是「没验却说通过」的两类形态：
  ① run_all_smokes.sh 缺环境时曾经 exit 0（本机 all 分片全绿可能一套都没跑）；
  ② tools/ 下任何 .sh 打印 SKIP 之后走 exit 0。
正确做法是 exit 1（失败）或 exit 2（通过但含跳过）——两者都非 0。
"""
import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def run_guard():
    return subprocess.run([sys.executable, str(ROOT / "tools" / "check_smoke_skip_trap.py")],
                          capture_output=True, text=True, cwd=str(ROOT))


class RealScriptTest(unittest.TestCase):
    def test_real_script_has_no_trap(self):
        text = (ROOT / "tools" / "run_all_smokes.sh").read_text(encoding="utf-8")
        self.assertIn("allow_skip", text)
        self.assertIn("expected", text)

    def test_guard_passes_on_repo(self):
        result = run_guard()
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)

    def test_summary_does_not_claim_all_suites_passed(self):
        """收尾文案不许再把跳过的算成通过——那是我犯过的同类错误。"""
        text = (ROOT / "tools" / "run_all_smokes.sh").read_text(encoding="utf-8")
        self.assertIn("跳过的没验过，不算通过", text)


class TrapDetectionTest(unittest.TestCase):
    def _probe(self, body: str) -> int:
        probe = ROOT / "tools" / "_tmp_skip_probe_under_test.sh"
        probe.write_text(body, encoding="utf-8")
        try:
            return run_guard().returncode
        finally:
            probe.unlink()

    def test_skip_then_exit_zero_is_caught(self):
        body = chr(10).join([
            "#!/usr/bin/env bash",
            "if ! command -v nothere >/dev/null 2>&1; then",
            chr(39) + "  echo \"SKIP 缺少 nothere\" >&2" + chr(39) + ",",
            "  exit 0",
            "fi",
            "",
        ])
        self.assertEqual(self._probe(body), 1, "SKIP 后 exit 0 应当被点名")

    def test_skip_then_exit_two_is_allowed(self):
        body = chr(10).join([
            "#!/usr/bin/env bash",
            "if ! command -v nothere >/dev/null 2>&1; then",
            chr(39) + "  echo \"SKIP 缺少 nothere\" >&2" + chr(39) + ",",
            "  exit 2",
            "fi",
            "",
        ])
        self.assertEqual(self._probe(body), 0, "exit 2（通过但含跳过）是合法写法")

    def test_comment_mentioning_skip_is_ignored(self):
        body = chr(10).join([
            "#!/usr/bin/env bash",
            "# 这里以前会 print SKIP 然后 exit 0，已改掉",
            "true",
            "",
        ])
        self.assertEqual(self._probe(body), 0, "注释里提到不算违规")


if __name__ == "__main__":
    unittest.main()
