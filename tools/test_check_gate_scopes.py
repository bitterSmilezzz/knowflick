#!/usr/bin/env python3
"""check_gate_scopes.py 的反向测试。

这道守卫连续两次静默失效（先是定位区间错、后是 go 分片范围取到文件尾），
两次都靠手工反向验证才发现。所以它必须有可复跑的测试，而不是只留一段注释。

用临时文件构造 verify_workbench.sh，不碰仓库里的真实脚本。
"""
import importlib.util
import shutil
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_gate_scopes", ROOT / "tools" / "check_gate_scopes.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


def _segment(text: str) -> tuple[str, str]:
    """按守卫的判据切出 go / web 两段（复制其逻辑，供测试独立验算）。"""
    go_start = text.find('if [ "$SCOPE" != web ]')
    web_start = text.find('if [ "$SCOPE" != go ]')
    if go_start < 0 or web_start < 0 or go_start < web_start:
        raise AssertionError("分片标记缺失或顺序不对")
    # **按嵌套深度找顶层 fi**（2026-12-10 与 check_gate_scopes 同步修）：
    # go 分片里有 `if [ "\${KF_SKIP_BENCH}" = "1" ]; then … fi` 这类内层块，
    # 见第一个 fi 即停会把 210–248 行（含构建入口、备份/强杀、懒加载）全排除。
    # 这个测试与守卫用同一套判据，所以两处必须一起改，否则测试会替 bug 背书。
    go_end = 0
    depth = 0
    for line in text[go_start:].splitlines(keepends=True):
        go_end += len(line)
        stripped = line.strip()
        if stripped.startswith("if ") or stripped.startswith("if["):
            depth += 1
        elif stripped == "fi":
            depth -= 1
            if depth <= 0:
                break
    return text[go_start:go_start + go_end], text[web_start:go_start]


class SegmentTest(unittest.TestCase):
    def test_go_segment_stops_at_its_fi(self):
        """go 分片必须在自己 fi 处结束，不能延伸到文件尾——这是第二次失效的根因。"""
        text = (
            'if [ "$SCOPE" != go ]; then\n'
            '  echo web-part\n'
            'fi\n'
            'if [ "$SCOPE" != web ]; then\n'
            '  echo go-part\n'
            'fi\n'
            'if [ "$SCOPE" != go ]; then\n'
            '  echo web-tail-with-go-name\n'
            'fi\n'
        )
        go_part, web_part = _segment(text)
        self.assertIn("go-part", go_part)
        self.assertNotIn("web-tail-with-go-name", go_part,
                         "go 分片不该把 fi 之后的内容算进来")

    def test_reversed_order_is_rejected(self):
        """go 在 web 之前时，判据假设不成立，必须显式失败而不是硬套。"""
        text = 'if [ "$SCOPE" != web ]; then\nfi\nif [ "$SCOPE" != go ]; then\nfi\n'
        with self.assertRaises(AssertionError):
            _segment(text)


class RealScriptTest(unittest.TestCase):
    def test_repo_script_passes(self):
        import subprocess
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_gate_scopes.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)

    def test_each_guard_is_named_in_go_segment(self):
        text = (ROOT / "tools" / "verify_workbench.sh").read_text(encoding="utf-8")
        go_part, _ = _segment(text)
        for name in guard.GO_SCOPE_GUARDS:
            self.assertIn(name, go_part, f"{name} 不在 go 分片里")


if __name__ == "__main__":
    unittest.main()
