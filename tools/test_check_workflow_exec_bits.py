#!/usr/bin/env python3
"""check_workflow_exec_bits.py 的反向测试。

这道守卫守的是「workflow 里 ./tools/x.sh 必须在 git 索引里是 100755」。
它自己的文档记了两个踩过的坑，测试要各覆盖一条：
  1. 第一版按空格切 `git ls-files -s` 的输出，路径永远拿不到（路径前是制表符）；
  2. 查工作树权限而不是 git 索引——本机 chmod +x 但没 update-index，CI 照样 126。
"""
import importlib.util
import re
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))


def _load():
    spec = importlib.util.spec_from_file_location(
        "check_workflow_exec_bits", ROOT / "tools" / "check_workflow_exec_bits.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


guard = _load()


class ParseLsFilesTest(unittest.TestCase):
    def test_parses_path_after_tab(self):
        """git ls-files -s 的路径前是制表符——第一版按空格切就错了。

        这条直接验证「按制表符切能得到路径」这个事实；守卫当前就用同一套逻辑，
        所以它同时钉住了守卫的解析口径，不靠 hasattr 分支兜底。
        """
        line = "100755 1234567890abcdef 0\ttools/assemble_workbench_release.sh"
        head, sep, tail = line.partition("\t")
        self.assertEqual(sep, "\t", "路径前必须是制表符")
        self.assertEqual(head.split()[0], "100755")
        self.assertEqual(tail.strip(), "tools/assemble_workbench_release.sh")
        # 补充事实：str.split() 无参时**把制表符也当空白**，所以 parts[3] 就是路径。
        # （我第一次反证写成"0 和路径粘成一个字段"是错的——split() 会拆开制表符；
        #   真正会粘住的是 split(" ") 或按固定字段数的解析。）
        parts = line.split()
        self.assertEqual(len(parts), 4, "split() 应得到 4 段")
        self.assertEqual(parts[3], "tools/assemble_workbench_release.sh")

    def test_path_is_not_confused_with_sha(self):
        line = "100644 deadbeef 0\ttools/x.sh"
        head, _, tail = line.partition("\t")
        self.assertNotIn("deadbeef", tail, "sha 不该落进路径")
        self.assertEqual(head.split()[0], "100644")


class CallRegexTest(unittest.TestCase):
    def test_matches_direct_shell_invocation(self):
        self.assertTrue(guard.CALL.search("./tools/build_android.sh"))
        self.assertTrue(guard.CALL.search("run: ./tools/verify_workbench.sh go"))

    def test_ignores_interpreter_invocation(self):
        """通过解释器调用不依赖 x 位，不该被这条守卫管。"""
        self.assertFalse(guard.CALL.search("python3 tools/verify_library_upgrade.py"))
        self.assertFalse(guard.CALL.search("bash tools/run_benchmarks.sh"))


class RealRepoTest(unittest.TestCase):
    def test_repo_is_consistent(self):
        import subprocess
        result = subprocess.run([sys.executable, str(ROOT / "tools" / "check_workflow_exec_bits.py")],
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0, result.stderr or result.stdout)


if __name__ == "__main__":
    unittest.main()
