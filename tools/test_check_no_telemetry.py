#!/usr/bin/env python3
"""check_no_telemetry.py 的反向测试。

它只认字面量端点（本仓请求目标都是变量，因此当前 0 命中）。
测试要证明两件事：命中时真的会红；0 命中时如实说明「不能据此认为已证明无遥测」。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_no_telemetry", ROOT / "tools" / "check_no_telemetry.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class HostOfTest(unittest.TestCase):
    def test_extracts_host_after_marker(self):
        text = 'x := http.Post("https://telemetry.example.org/v1/events", "application/json", nil)'
        pos = text.find("http.Post(")
        self.assertEqual(guard.host_of(text, pos + len("http.Post(")), "telemetry.example.org")

    def test_ignores_variable_targets(self):
        """目标不是字面量时取不到主机——这正是本仓 0 命中的原因。"""
        text = "req, _ := http.NewRequestWithContext(ctx, method, target.String(), nil)"
        pos = text.find("http.NewRequestWithContext(")
        self.assertIsNone(guard.host_of(text, pos + len("http.NewRequestWithContext(")))

    def test_allowed_hosts_are_loopback_only(self):
        for host in guard.ALLOWED_HOSTS:
            self.assertIn(host, ("127.0.0.1", "localhost", "example.test"),
                          f"{host} 不在预期的白名单里")


class ReverseProbeTest(unittest.TestCase):
    def test_literal_endpoint_outside_allowlist_is_reported(self):
        """用临时文件真的跑一次守卫，确认它抓到硬编码上报端点。"""
        import shutil
        import subprocess
        import tempfile
        target = ROOT / "apps" / "workbench-go" / "telemetry_test_probe_tmp.go"
        try:
            target.write_text(
                'package main\n\nimport "net/http"\n\nfunc f() {\n'
                '\t_, _ = http.Get("https://telemetry.example.org/collect")\n}\n',
                encoding="utf-8")
            result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_no_telemetry.py")],
                                    capture_output=True, text=True)
            self.assertEqual(result.returncode, 1, "硬编码上报端点必须被拦住")
            self.assertIn("telemetry.example.org", result.stderr)
        finally:
            target.unlink(missing_ok=True)


if __name__ == "__main__":
    unittest.main()
