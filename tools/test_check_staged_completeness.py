#!/usr/bin/env python3
"""check_staged_completeness.py 的反向测试。

两个方向：改了没暂存必须报出来；改了就暂存必须安静。
用真实 git 仓库（临时目录）验，不依赖当前工作树状态。
"""
import importlib.util
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_staged_completeness", ROOT / "tools" / "check_staged_completeness.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


sc = _load()


class RepoTest(unittest.TestCase):
    """在临时 git 仓库里把模块的 ROOT 指过去，逐向验。"""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory(prefix="kf-staged-")
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        for cmd in (["init", "-q"], ["config", "user.email", "t@t"],
                    ["config", "user.name", "t"]):
            subprocess.run(["git", *cmd], cwd=self.repo, check=True, capture_output=True)
        (self.repo / "a.txt").write_text("one\n", encoding="utf-8")
        subprocess.run(["git", "add", "a.txt"], cwd=self.repo, check=True, capture_output=True)
        subprocess.run(["git", "commit", "-qm", "init"], cwd=self.repo, check=True, capture_output=True)
        self.original = sc.ROOT
        sc.ROOT = self.repo

    def tearDown(self):
        sc.ROOT = self.original

    def test_clean_tree_has_no_leftovers(self):
        self.assertEqual(sc.leftovers(), [])

    def test_modified_but_unstaged_is_reported(self):
        """这正是 44175227 那次红灯的形态：文件改了，没进提交。"""
        (self.repo / "a.txt").write_text("two\n", encoding="utf-8")
        self.assertEqual(sc.leftovers(), ["a.txt"])

    def test_modified_and_staged_is_not_reported(self):
        (self.repo / "a.txt").write_text("two\n", encoding="utf-8")
        subprocess.run(["git", "add", "a.txt"], cwd=self.repo, check=True, capture_output=True)
        self.assertEqual(sc.leftovers(), [])
        self.assertEqual(sc.staged_paths(), ["a.txt"])

    def test_mixed_state_reports_only_the_unstaged_one(self):
        for name in ("b.txt", "c.txt"):
            (self.repo / name).write_text("x\n", encoding="utf-8")
            subprocess.run(["git", "add", name], cwd=self.repo, check=True, capture_output=True)
        subprocess.run(["git", "commit", "-qm", "two"], cwd=self.repo, check=True, capture_output=True)
        (self.repo / "b.txt").write_text("y\n", encoding="utf-8")
        subprocess.run(["git", "add", "b.txt"], cwd=self.repo, check=True, capture_output=True)
        (self.repo / "c.txt").write_text("z\n", encoding="utf-8")
        self.assertEqual(sc.leftovers(), ["c.txt"])

    def test_untracked_is_detected(self):
        """未跟踪文件也是漏提交的来源——只查已跟踪会漏掉新文件。"""
        (self.repo / "new.txt").write_text("n\n", encoding="utf-8")
        self.assertEqual(sc.untracked_paths(), ["new.txt"])
        self.assertEqual(sc.leftovers(), [])

    def test_untracked_ignores_gitignored(self):
        (self.repo / ".gitignore").write_text("*.log\n", encoding="utf-8")
        subprocess.run(["git", "add", ".gitignore"], cwd=self.repo, check=True, capture_output=True)
        (self.repo / "noise.log").write_text("x\n", encoding="utf-8")
        self.assertEqual(sc.untracked_paths(), [])


if __name__ == "__main__":
    unittest.main()
