#!/usr/bin/env python3
"""verify_release_provenance.py 的重试边界测试。

为什么需要：发布 workflow 在上传成功后**立刻**核对来源。那时 provenance 可能还在传播，
`gh attestation verify` 会短暂报「no attestation found / 404」。不重试就会把「刚发布还没传播完」
误报成「产物有问题」——而真问题（权限、网络、产物不符）又不能被重试掩盖。
这组用例把这条分界钉住：可传播的失败有上限地重试，其它失败立刻判红。
"""
import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import verify_release_provenance as prov  # noqa: E402


class RetryTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="kf-prov-")
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.bin = self.root / "bin"
        self.bin.mkdir()
        self.dmg = self.root / "KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg"
        self.dmg.write_bytes(b"fixture dmg\n")
        self.count = self.root / "count"

    def fake(self, body: str):
        """装一个假 gh：release view 返回资产，attestation verify 按计数文件决定成败。"""
        script = self.bin / "gh"
        script.write_text(
            "#!/bin/sh\n" + body.replace("__NAME__", self.dmg.name).replace("__DIGEST__", prov.sha256(self.dmg)),
            encoding="utf-8")
        script.chmod(0o700)

    def run_tool(self, *args):
        env = {**os.environ, "PATH": str(self.bin) + os.pathsep + os.environ["PATH"]}
        return subprocess.run([sys.executable, str(ROOT / "tools" / "verify_release_provenance.py"), *args],
                              env=env, capture_output=True, text=True, timeout=60)

    def test_transient_missing_is_retried_then_succeeds(self):
        """前两次说「查不到」，第三次成功——应当重试到成功，且不判红。"""
        self.fake(
            'if [ "$2" = view ]; then printf \'{"assets":[{"name":"__NAME__","digest":"sha256:__DIGEST__"}]}\''
            ' "__NAME__" "$KF_DIGEST"; exit 0; fi\n'
            'n=$(cat "$KF_COUNT" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$KF_COUNT"\n'
            'if [ "$n" -lt 3 ]; then echo "no attestation found" >&2; exit 1; fi\n'
            'exit 0\n',
        )
        digest = prov.sha256(self.dmg)
        os.environ["KF_DIGEST"] = digest
        os.environ["KF_COUNT"] = str(self.count)
        try:
            result = self.run_tool("--require", "workbench-v0.9.0-rc3",
                                   "--cache", str(self.root), "--attestation-delay", "0")
        finally:
            del os.environ["KF_DIGEST"]
            del os.environ["KF_COUNT"]
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("重试", result.stdout)
        self.assertEqual(self.count.read_text().strip(), "3")

    def test_retries_are_bounded_and_still_red(self):
        """一直查不到也不能无限重试：达到上限仍判红，并说明试了几次。"""
        self.fake(
            'if [ "$2" = view ]; then printf \'{"assets":[{"name":"__NAME__","digest":"sha256:__DIGEST__"}]}\''
            ' "__NAME__" "$KF_DIGEST"; exit 0; fi\n'
            'n=$(cat "$KF_COUNT" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$KF_COUNT"\n'
            'echo "no attestation found" >&2; exit 1\n',
        )
        digest = prov.sha256(self.dmg)
        os.environ["KF_DIGEST"] = digest
        os.environ["KF_COUNT"] = str(self.count)
        try:
            result = self.run_tool("--require", "workbench-v0.9.0-rc3",
                                   "--cache", str(self.root), "--attestation-delay", "0",
                                   "--attestation-retries", "2")
        finally:
            del os.environ["KF_DIGEST"]
            del os.environ["KF_COUNT"]
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("共试 3 次", result.stderr)
        self.assertEqual(self.count.read_text().strip(), "3")

    def test_non_transient_failure_is_not_retried(self):
        """权限/网络这类失败重试也不会好，必须立刻判红，不能被当成偶发。"""
        self.fake(
            'if [ "$2" = view ]; then printf \'{"assets":[{"name":"__NAME__","digest":"sha256:__DIGEST__"}]}\''
            ' "__NAME__" "$KF_DIGEST"; exit 0; fi\n'
            'n=$(cat "$KF_COUNT" 2>/dev/null || echo 0); n=$((n+1)); echo "$n" > "$KF_COUNT"\n'
            'echo "HTTP 403: Resource not accessible by integration" >&2; exit 1\n',
        )
        digest = prov.sha256(self.dmg)
        os.environ["KF_DIGEST"] = digest
        os.environ["KF_COUNT"] = str(self.count)
        try:
            result = self.run_tool("--require", "workbench-v0.9.0-rc3",
                                   "--cache", str(self.root), "--attestation-delay", "0",
                                   "--attestation-retries", "5")
        finally:
            del os.environ["KF_DIGEST"]
            del os.environ["KF_COUNT"]
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertEqual(self.count.read_text().strip(), "1")
        self.assertNotIn("共试", result.stderr)

    def test_no_retry_by_default_when_ok(self):
        """一次就成功时不该有任何重试输出。"""
        self.fake(
            'if [ "$2" = view ]; then printf \'{"assets":[{"name":"__NAME__","digest":"sha256:__DIGEST__"}]}\''
            ' "__NAME__" "$KF_DIGEST"; exit 0; fi\n'
            'exit 0\n',
        )
        digest = prov.sha256(self.dmg)
        os.environ["KF_DIGEST"] = digest
        try:
            result = self.run_tool("--require", "workbench-v0.9.0-rc3",
                                   "--cache", str(self.root), "--attestation-delay", "0")
        finally:
            del os.environ["KF_DIGEST"]
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertNotIn("重试", result.stdout)


if __name__ == "__main__":
    unittest.main()
