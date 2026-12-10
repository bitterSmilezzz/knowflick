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
            # 允许的写法：显式的计数为 0 判断、扫描根存在性判断，或任何「变量 == 0」比较。
            #
            # 2026-12-10 实测：判据原先只认 scanned==0 / not any( / is_dir() 这几个字面量，
            # 于是 check_comment_tool_refs 即使写了 `if seen == 0: return 1` 也被判成
            # 「看不到扫描下限」——那是判据过窄，不是守卫有问题（移走源码实测 exit 1）。
            # 改成正则匹配任意 `<变量> == 0` 或 `< 下限值`，并保留原有白名单。
            import re
            has_bound = bool(
                any(marker in text for marker in (
                    'scanned == 0', 'scanned = sum', 'not any(', 'is_dir()',
                ))
                or re.search(r"\b(scanned|seen|checked|rows|files|hits)\s*(==|<=|<)\s*\d+", text)
            )
            self.assertTrue(has_bound, f"{name} 看不到扫描下限——它可能在扫描根失效时恒绿")


class ConsoleEncodingTest(unittest.TestCase):
    """本脚本要能在 cp1252 控制台下跑完——云端 test_windows_console 就是这么跑的。

    2026-12-10 云端实测：subprocess.run(..., text=True) 在 cp1252 下解码中文子进程
    输出抛 UnicodeDecodeError，整条前端门禁红在**我们自己的自检**上。这条用例把它钉住。
    """

    def test_no_text_true_on_subprocess(self):
        """判据要**只看出现在代码行里的** text=True——注释里写「不能用 text=True」
        是解释，不是违规（第一版用例就因为把注释也算进去而误报）。"""
        text = (ROOT / "tools" / "check_empty_scan_guards.py").read_text(encoding="utf-8")
        offenders = []
        for number, line in enumerate(text.splitlines(), 1):
            code = line.split("#", 1)[0]
            if "text=True" in code:
                offenders.append(f"{number}: {line.strip()[:80]}")
        self.assertEqual(offenders, [],
                         "自检不能对子进程用 text=True——cp1252 下会抛 UnicodeDecodeError")

    def test_worktree_mode_does_not_extract_tarball(self):
        """--worktree 分支不能走 tar：空 stdout 喂给 tar 会报「解包失败」。

        2026-12-10 云端实测：第一版在 worktree 模式下仍无条件跑 tar -x，
        本机不报（tar 读空 stdin 也能退 0），云端每次都红。判据看源码结构：
        tar 的调用必须缩进在 else 分支里。
        """
        lines = (ROOT / "tools" / "check_empty_scan_guards.py").read_text(
            encoding="utf-8").splitlines()
        tar_lines = [i for i, line in enumerate(lines) if "'tar'" in line]
        self.assertTrue(tar_lines, "找不到 tar 调用——判据失效")
        tar_index = tar_lines[0]
        # 往上找最近的 else:，中间不能再出现同级的 if。
        else_index = None
        for i in range(tar_index, -1, -1):
            if lines[i].strip() == "else:":
                else_index = i
                break
        self.assertIsNotNone(else_index, "tar 不在 else 分支里")
        tar_indent = len(lines[tar_index]) - len(lines[tar_index].lstrip())
        else_indent = len(lines[else_index]) - len(lines[else_index].lstrip())
        self.assertGreater(tar_indent, else_indent,
                           "tar 必须缩进在 else 分支内，否则 --worktree 也会跑它")

    def test_runs_under_cp1252(self):
        """真的在 cp1252 里跑一次（--worktree 模式，不依赖 HEAD）。"""
        import subprocess
        env = {**__import__("os").environ, "PYTHONIOENCODING": "cp1252"}
        result = subprocess.run(
            [sys.executable, str(ROOT / "tools" / "check_empty_scan_guards.py"), "--worktree"],
            capture_output=True, text=True, timeout=600, env=env,
            errors="replace")
        self.assertEqual(result.returncode, 0, (result.stdout or "")[-800:])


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
