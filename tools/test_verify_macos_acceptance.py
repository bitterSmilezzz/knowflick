#!/usr/bin/env python3
"""verify_macos_acceptance.sh 的实例判据与清理语义测试。

**为什么需要这组用例**：脚本在 cleanup 里结束自己启动的 KnowFlick 实例，
但 2026-12-09 实测漏杀了一个——只发 TERM 不等待、也没有兜底 KILL，于是
TMP 被删之后进程还握着单实例锁，PPID 变成 1，8 小时没人发现；下一次验收被
前置检查挡下，而 --reinstall-only 连前置检查都跳过。

这里守三件事，都不需要真的启动应用：
  1. 判据不能误杀用户自己的实例；
  2. 判据要能在 open -n 改写命令行后仍认得出来（只看环境变量会漏）；
  3. 结束函数必须等到进程真的没了（先 TERM、超时 KILL、再确认）。
"""
import subprocess
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SCRIPT = ROOT / "tools" / "verify_macos_acceptance.sh"


def extract_functions() -> str:
    """按括号深度抽出脚本里的函数（不执行脚本主体）。"""
    text = SCRIPT.read_text(encoding="utf-8")
    out = []
    for head in ("is_own_instance() {", "end_instance() {"):
        start = text.index(head)
        depth = 0
        for line in text[start:].splitlines():
            out.append(line)
            depth += line.count("{") - line.count("}")
            if depth == 0 and line.rstrip().endswith("}"):
                break
        out.append("")
    return "\n".join(out)


FUNCS = extract_functions()


class CriterionTest(unittest.TestCase):
    def classify(self, command: str) -> bool:
        """在干净 bash 里问 is_own_instance：退出 0 表示「是本脚本的实例」。"""
        script = FUNCS + '\nis_own_instance "$1"\n'
        result = subprocess.run(["/bin/bash", "-c", script, "_", command],
                                capture_output=True, text=True, timeout=30)
        return result.returncode == 0

    def test_user_instance_is_never_ours(self):
        """用户在 /Applications 打开、用自己资料库的实例，绝不能被判成我们的。"""
        self.assertFalse(self.classify("/Applications/KnowFlick.app/Contents/MacOS/KnowFlick"))
        self.assertFalse(self.classify(
            "/Applications/KnowFlick.app/Contents/MacOS/KnowFlick "
            "KNOWFLICK_DEBUG_DATA_ROOT=/Users/someone/Library/Application Support/KnowFlick"))

    def test_isolated_root_is_ours(self):
        self.assertTrue(self.classify(
            "/Applications/KnowFlick.app/Contents/MacOS/KnowFlick "
            "KNOWFLICK_DEBUG_DATA_ROOT=/var/folders/x/kf-mac-accept.ABC/data"))

    def test_scratch_path_is_ours_even_without_env(self):
        """TMP 被删后环境变量可能已被覆盖：路径前缀这条必须能独立认出它。"""
        self.assertTrue(self.classify(
            "/Users/me/w/KnowFlick/.scratch/macos-release/run1/kf-mac-accept.ab/KnowFlick.app/"
            "Contents/MacOS/KnowFlick"))

    def test_variant_casing_does_not_match(self):
        """判据是字面前缀，不能因为近似写法误认。"""
        self.assertFalse(self.classify(
            "/Applications/KnowFlick.app/Contents/MacOS/KnowFlick KF-MAC-ACCEPT.abc"))


class TerminationTest(unittest.TestCase):
    """结束函数要真的等进程消失——这正是漏杀形态的反面。"""

    def spawn_stubborn(self):
        # 忽略 TERM 的进程：只有兜底 KILL 才能结束它。
        return subprocess.Popen(["/bin/bash", "-c", "trap '' TERM; sleep 60"],
                                stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

    def test_terminate_escalates_to_kill(self):
        process = self.spawn_stubborn()
        self.addCleanup(lambda: process.poll() is None and process.kill())
        script = FUNCS + "\nend_instance %d\n" % process.pid
        result = subprocess.run(["/bin/bash", "-c", script], capture_output=True, text=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stderr)
        # 函数返回后必须已经没了，不能只是「发过信号」。
        self.assertIsNotNone(process.poll(),
                             "end_instance 返回时进程仍在运行——这就是 8 小时孤儿锁的成因")

    def test_terminate_missing_pid_is_ok(self):
        result = subprocess.run(["/bin/bash", "-c", FUNCS + "\nend_instance 999999\n"],
                                capture_output=True, text=True, timeout=30)
        self.assertEqual(result.returncode, 0, result.stderr)


class ScriptContractTest(unittest.TestCase):
    def test_functions_are_defined_before_use(self):
        """定义在使用之后时脚本会报 command not found——实测踩过一次。"""
        text = SCRIPT.read_text(encoding="utf-8")
        for name in ("is_own_instance", "end_instance"):
            definition = text.index(name + "() {")
            uses = [i for i in range(len(text)) if text.startswith(name + " ", i)]
            for index in uses:
                self.assertLess(definition, index, name + " 的定义出现在使用之后")

    def test_reinstall_only_still_clears_orphans(self):
        """--reinstall-only 曾整段跳过前置检查，于是孤儿锁没人清。"""
        text = SCRIPT.read_text(encoding="utf-8")
        segment = text[text.index("REINSTALL_ONLY"):text.index('TMP="$(mktemp')]
        self.assertIn("own_instances", segment)



class ExitTrapTest(unittest.TestCase):
    """EXIT trap 只能有一个生效的那个。

    2026-12-09 实测：脚本先设 `trap cleanup EXIT`，后段又设 `trap cleanup_swift_tmp EXIT`，
    后者把前者整个覆盖掉——完整路径跑完从不清理实例，留下握着单实例锁的孤儿。
    本轮实跑又复现（PID 33989，PPID 已变 1）。这条用例只看脚本里**有几个** EXIT trap。
    """

    def test_only_one_exit_trap(self):
        text = SCRIPT.read_text(encoding="utf-8")
        traps = [line for line in text.splitlines()
                 if line.strip().startswith("trap ") and "EXIT" in line]
        self.assertEqual(len(traps), 1,
                         "多个 EXIT trap 会互相覆盖，只有最后一个生效：" + repr(traps))

    def test_the_single_trap_runs_cleanup(self):
        text = SCRIPT.read_text(encoding="utf-8")
        traps = [line for line in text.splitlines()
                 if line.strip().startswith("trap ") and "EXIT" in line]
        self.assertIn("cleanup", traps[0])

    def test_cleanup_removes_swift_tmp(self):
        """swift 临时目录的清理要并入 cleanup，而不是另设一个 trap。"""
        text = SCRIPT.read_text(encoding="utf-8")
        start = text.index("cleanup() {")
        depth = 0
        block = []
        for line in text[start:].splitlines():
            block.append(line)
            depth += line.count("{") - line.count("}")
            if depth == 0 and line.rstrip().endswith("}"):
                break
        self.assertIn("SWIFT_TMP", "\n".join(block))


if __name__ == "__main__":
    unittest.main()
