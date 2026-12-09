#!/usr/bin/env python3
"""verify_no_network_on_start.py 的判据测试（不启动应用）。

真实那条要启动安装包、要几十秒，不进默认门禁；但**过滤判据**必须每轮都验——
否则「零对外连接」可能只是把一切都过滤掉了。
"""
import importlib.util
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "verify_no_network_on_start", ROOT / "tools" / "verify_no_network_on_start.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


nn = _load()


class ExternalTest(unittest.TestCase):
    def test_loopback_is_ignored(self):
        line = "node 1 u IPv4 0x0 0t0 TCP 127.0.0.1:5000->127.0.0.1:6000 (ESTABLISHED)"
        self.assertEqual(nn.external([line]), [])

    def test_ipv6_loopback_is_ignored(self):
        line = "node 1 u IPv6 0x0 0t0 TCP [::1]:1420->[::1]:55951 (ESTABLISHED)"
        self.assertEqual(nn.external([line]), [])

    def test_ipv4_mapped_loopback_is_ignored(self):
        line = "node 1 u IPv6 0x0 0t0 TCP 127.0.0.1:80->[::1]:9 (ESTABLISHED)"
        self.assertEqual(nn.external([line]), [])

    def test_public_address_is_reported(self):
        """这条反着守：真联网必须被抓到，否则「0 个连接」毫无意义。"""
        line = ("Python 49528 fangshoufanji 3u IPv4 0x0 0t0 TCP 172.30.8.149:59164->1.1.1.1:80"
                " (ESTABLISHED)")
        self.assertEqual(len(nn.external([line])), 1)

    def test_listen_on_public_interface_is_reported(self):
        line = "node 1 u IPv6 0x0 0t0 TCP *:8080 (LISTEN)"
        self.assertEqual(len(nn.external([line])), 1)

    def test_empty_input_stays_empty(self):
        self.assertEqual(nn.external([]), [])


class ResolutionTest(unittest.TestCase):
    """方法没有分辨力时必须报错，而不是报「零连接」。"""

    def test_probe_process_is_detected_when_working(self):
        """本机 lsof 可用时，对照的 LISTEN 应当能被测到。"""
        self.assertTrue(nn.method_has_resolution(),
                        "对照进程在监听却测不到——观测方法失效，不能把 0 连接当结论")


if __name__ == "__main__":
    unittest.main()
