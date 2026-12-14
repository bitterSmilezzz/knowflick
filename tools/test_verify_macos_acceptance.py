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
import os
import subprocess
import sys
import tempfile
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


def extract_function(name: str) -> str:
    """按括号深度抽出脚本里的一个函数（不执行脚本主体）。"""
    text = SCRIPT.read_text(encoding="utf-8")
    start = text.index(f"{name}() {{")
    out = []
    depth = 0
    for line in text[start:].splitlines():
        out.append(line)
        depth += line.count("{") - line.count("}")
        if depth == 0 and line.rstrip().endswith("}"):
            break
    return "\n".join(out)


FUNC_SHORTCUT_STATUS = extract_function("shortcut_registration_status")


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


class LockedScreenTest(unittest.TestCase):
    """锁屏时「窗口数 >= 1」永远成立，那一项通过时什么都没说明（2026-12-11 实测）。

    所以脚本必须在启动被测应用前先认锁屏，并直接记 SKIP（exit 2）。
    这里守三件事，都不启动应用：
      1. 脚本里确实有 session_locked，并且在断言窗口之前就用了它；
      2. 锁屏分支走到 exit 2（跳过，不是通过、也不是失败）；
      3. **零值与缺失要分开**：键存在但为 0 是「未锁屏」，读不到字典是「未知」。
         只判「键存在 = 锁屏」会让解锁的机器永远 SKIP——仓库里 real_app_pages.mjs
         就踩过这个坑（它把键名出现当成锁着）。
    """

    def _function_text(self) -> str:
        text = SCRIPT.read_text(encoding="utf-8")
        lines = text.splitlines()
        start = next(i for i, l in enumerate(lines) if l.startswith("session_locked() {"))
        # heredoc 里也有 "}"，所以按「这一行只有 }」并取第一处作为函数结尾。
        end = next(i for i in range(start + 1, len(lines)) if lines[i] == "}")
        return "\n".join(lines[start:end + 1])

    def test_locked_check_precedes_window_assertion(self):
        """按**调用行**比位置，不按字符串找。

        变异实测：把调用行整段挪到窗口断言之后，而变量定义留在原处，
        旧写法（text.index 找 "session_locked || echo unknown"）仍然通过——
        因为那句在文档注释里也出现过。真守门要认「第一次**执行**它」的位置。
        """
        lines = SCRIPT.read_text(encoding="utf-8").splitlines()
        call = next(i for i, l in enumerate(lines)
                    if "session_locked" in l and not l.lstrip().startswith("#")
                    and "LOCKED=" in l)
        window = next(i for i, l in enumerate(lines)
                      if '进程在但屏幕上没有任何窗口' in l
                      and not l.lstrip().startswith("#"))
        self.assertLess(call, window,
                        "锁屏判定必须在窗口断言之前，否则锁屏下窗口断言先通过")

    def test_locked_branch_skips_instead_of_passing(self):
        text = SCRIPT.read_text(encoding="utf-8")
        marker = 'if [ "${LOCKED:-}" = "1" ]; then'
        branch = text[text.index(marker):]
        self.assertIn("exit 2", branch.split("fi")[0],
                      "锁屏要记 SKIP（exit 2），不能 exit 0 当成通过")

    @unittest.skipUnless(sys.platform == "darwin",
                         "session_locked 读的是 macOS 的 CGSession；Linux 门禁上只能静态核对")
    def test_locked_function_output_is_zero_or_one(self):
        """真跑那段 heredoc：本机（darwin）输出 0 或 1，不报错。

        平台条件是**被测入口真的会读的全局**，所以这里必须能被打桩/跳过：
        ubuntu 门禁上 find_library("CoreGraphics") 返回 None，
        ctypes.CDLL(None) 不报错但随后调用 .CGSessionCopyCurrentDictionary 会抛
        AttributeError —— 用例会红，而那是平台差异不是缺陷（仓库踩过一次同类坑）。
        """
        script = self._function_text() + "\nsession_locked\n"
        result = subprocess.run(["/bin/bash", "-c", script],
                                capture_output=True, text=True, timeout=60)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(result.stdout.strip(), ("0", "1"))

    @unittest.skipUnless(sys.platform == "darwin",
                         "同 test_locked_function_output_is_zero_or_one：只在 macOS 真跑")
    def test_unknown_state_is_not_treated_as_locked(self):
        """读不到字典时返回非零，调用方记 unknown——不能让整台机器永远 SKIP。"""
        script = self._function_text() + "\nsession_locked\n"
        # 打桩：让 find_library 永远返回 None（模拟非 macOS / 读不到）。
        patched = script.replace(
            'cg = ctypes.CDLL(ctypes.util.find_library("CoreGraphics"))',
            "cg = None")
        result = subprocess.run(["/bin/bash", "-c", patched],
                                capture_output=True, text=True, timeout=60)
        self.assertNotEqual(result.returncode, 0,
                            "读不到会话字典时必须返回非零，调用方据此记 unknown")

    def test_nonempty_check_would_not_distinguish_unknown(self):
        """按非空判会把 unknown 与 0 都算成锁屏——这正是要防的写法。"""
        text = SCRIPT.read_text(encoding="utf-8")
        marker = 'if [ "${LOCKED:-}" = "1" ]; then'
        self.assertIn(marker, text)
        self.assertNotIn('if [ -n "${LOCKED:-}" ]; then', text)


class ShortcutRegistrationStatusTest(unittest.TestCase):
    """⌥Space 那段的「注册成功」必须以**真的读了日志**为准（2026-12-15 更正）。

    上一版脚本在输出里写「可自动的部分已核：应用日志里没有『全局快捷键未注册』→ 注册本身是
    成功的」，但它从不打开任何日志——那是一条没验过的结论，属于本仓明令禁止的伪证据。
    这里用三个方向的日志夹具钉住新函数：失败 → failed、干净 → ok、没有日志 → unknown。
    """

    def classify(self, logdir) -> str:
        script = FUNC_SHORTCUT_STATUS + '\nshortcut_registration_status "$1"\n'
        result = subprocess.run(["/bin/bash", "-c", script, "_", str(logdir)],
                                capture_output=True, text=True, timeout=30)
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout.strip()

    def test_failure_line_is_failed(self):
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "knowflick-2026-12-15.log").write_text(
                "2026/12/15 00:00:00 全局快捷键未注册：hotkey already registered\n",
                encoding="utf-8")
            self.assertEqual(self.classify(tmp), "failed")

    def test_clean_log_is_ok(self):
        with tempfile.TemporaryDirectory() as tmp:
            (Path(tmp) / "knowflick-2026-12-15.log").write_text(
                "2026/12/15 00:00:00 资料库 quick_check=ok\n", encoding="utf-8")
            self.assertEqual(self.classify(tmp), "ok")

    def test_missing_log_is_unknown_not_ok(self):
        """没有日志 ≠ 注册成功：那是「没读到」，必须单独记 unknown。"""
        with tempfile.TemporaryDirectory() as tmp:
            self.assertEqual(self.classify(tmp), "unknown")

    def test_only_newest_log_counts(self):
        """多份按天日志时只看最新的：旧日志里的一次失败不该永远毒化后续判定。"""
        with tempfile.TemporaryDirectory() as tmp:
            old = Path(tmp) / "knowflick-2026-12-14.log"
            new = Path(tmp) / "knowflick-2026-12-15.log"
            old.write_text("2026/12/14 00:00:00 全局快捷键未注册：旧\n", encoding="utf-8")
            new.write_text("2026/12/15 00:00:00 资料库 quick_check=ok\n", encoding="utf-8")
            os.utime(old, (1_700_000_000, 1_700_000_000))
            os.utime(new, (1_700_000_100, 1_700_000_100))
            self.assertEqual(self.classify(tmp), "ok")


class HotkeySegmentTest(unittest.TestCase):
    """⌥Space 那一段的两种伪证据：没读日志就说「注册成功」、没测就说「会话不接收按键」。"""

    def test_no_claim_without_reading_log(self):
        text = SCRIPT.read_text(encoding="utf-8")
        self.assertIn('shortcut_registration_status "${TMP}/data/logs"', text,
                      "注册状态必须从本次启动的隔离数据根下读日志")
        # 「日志里没有那句」这类结论只能出现在读了日志之后的 ok 分支里。
        # 上一版把它写死在 echo 里、脚本从不打开文件——那是对外输出伪证据。
        case = text[text.index('case "${SHORTCUT_STATUS}" in'):]
        ok_start = case.index("ok)")
        ok_branch = case[ok_start:case.index(";;", ok_start)]
        offenders = [line for line in text.splitlines()
                     if "应用日志里没有" in line
                     and not line.lstrip().startswith("#")
                     and line not in ok_branch.splitlines()]
        self.assertEqual(offenders, [],
                         "这句结论必须在 shortcut_registration_status 返回 ok 之后才输出")

    def test_registration_failure_is_a_real_failure(self):
        """日志里有那句就是注册失败——真缺陷，不能混进 SKIP 当成「合成事件无效」。"""
        text = SCRIPT.read_text(encoding="utf-8")
        case = text[text.index('case "${SHORTCUT_STATUS}" in'):]
        case = case[:case.index("esac")]
        failed = case[case.index("failed)"):case.index(";;")]
        self.assertIn("exit 1", failed)
        self.assertNotIn("SKIPPED=", failed)

    def test_session_skip_requires_measured_selfcheck(self):
        """Finder 没到前台时不能打印「当前会话不接收注入快捷键」——那是没测过的结论。"""
        lines = SCRIPT.read_text(encoding="utf-8").splitlines()
        index = next(i for i, l in enumerate(lines)
                     if "当前会话不接收注入的全局快捷键" in l
                     and not l.lstrip().startswith("#"))
        head = "\n".join(lines[max(0, index - 3):index])
        self.assertIn("FINDER_FRONT", head, "这句结论只在 Finder 真的到前台后才成立")
        self.assertIn("SELFCHECK", head, "这句结论只在自检真的跑过之后才成立")


if __name__ == "__main__":
    unittest.main()
