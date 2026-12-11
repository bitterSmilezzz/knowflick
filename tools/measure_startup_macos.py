#!/usr/bin/env python3
"""测「启动到首个屏幕窗口出现」这一段（macOS arm64，隔离数据根）。

**为什么需要它**：仓库里此前把两个不同的量混着叫「冷启动」——
一份 775 ms 的老记录用窗口级 AX 判据（对本应用没有分辨力），
后来又出现「约 12 秒」，那其实是**内容就绪**而不是窗口出现。
2026-12-11 实测把这两件事分开了，这里把口径固定下来，免得以后再混。

**三个检查点，不许互相替代**：
  t_window   CG onScreenOnly 里首次出现该 PID 的窗口（alpha>0、宽高>0）
  t_webarea  AX 里首次出现**尺寸非零**的 AXWebArea（WebView 内容区已布局）
  t_content  非菜单节点数首次 >= CONTENT_THRESHOLD

**t_webarea 与 t_content 在本工具口径下通常不可分辨**（实测读数里两者完全相同，
且被捕捉到的那一刻节点数已是 58–59）。原因是采样粒度：每次采样要起一个子进程
（`cgwindows` + `axtree`），单轮 60–80 ms；而实测「AXWebArea 刚出现、内容只有 8 个节点」
那个中间态只存在于**更快的采样序列**里（每轮只读 axtree 时看到过）。
所以这里如实报出每个检查点被捕捉到的节点数
（`t_webarea=...ms(nodes=N)`），不要因为两个数字相等就声称「内容瞬间填满」。

**本工具读窗口用的是子进程探针，因此读数偏大**（实测对比，别把两个数字混用）：
同一候选包、同机、隔离数据根，进程内直读 CG 得 189–195 ms（10 次中位数 191），
本工具（每轮起一个 swift 探针读 cgwindows）得 312–655 ms（3 次）。
差的那一两百毫秒是**每次起子进程 + 重编路径解析**的开销，不是应用变慢。
要毫秒级读数就用进程内轮询；要「与仓库既有探针口径一致」就用本工具。
两种口径都不能单独叫「冷启动」，必须同时写清用的是哪一支。

**锁屏会让 t_webarea / t_content 永远不出现**（实测 + 对照，不是猜测）：
锁屏时会话不渲染被遮挡的 WebView，AX 到 20 秒仍只有菜单栏
（visited=139、nonMenuNodes=1），activate 也拽不回前台（`frontmost` 一直是
`com.apple.loginwindow`）。同一会话下的**对照**更能说明问题：
TextEdit 起得来但 `cgcount=0`（连可显示窗口都没有），Finder `cgcount=0`；
本应用 `cgcount=1` 只是因为它自己建了窗口骨架。
也就是说那个会话里**谁都拿不到内容**，不是本应用的问题。
那种状态下这两项**测不到**，必须记「未测到」而不是「慢」或「回归」。
所以本工具默认先认锁屏：锁着就只测 t_window 并说明原因。

用法：
  python3 tools/measure_startup_macos.py --app <.app> [--trials 5]
                                        [--mode direct|open|both]
                                        [--skip-content] [--keep-data]
退出码：0 有读数；1 环境不满足或一个读数都没拿到；2 用法错误。
"""
import argparse
import os
import re
import signal
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

POLL_SEC = 0.01
WINDOW_TIMEOUT = 20.0
CONTENT_TIMEOUT = 40.0
# 内容阈值：**实测稳定态是 58–59 个非菜单节点**（2026-12-11 解锁会话实测）。
# 取稳定态的一半多，用来区分「刚出现骨架」与「内容已填进去」；
# 但注意本工具的采样粒度常常一次就跨过去（见文件头的说明），
# 所以不要把 t_content 相等当成「瞬间填满」的证据。
CONTENT_THRESHOLD = 40
# 用来判定「已到稳定态」的读数（只作对照，不参与超时判断）。
STABLE_NONMENU = 59
MENU_ROLES = {"AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem"}
STRUCTURAL_ROLES = {"AXWebArea", "AXWindow", "AXScrollArea", "AXButton", "AXStaticText",
                    "AXDisclosureTriangle", "AXTable", "AXTextField"}


_PLATFORM_OVERRIDE: str | None = None


def platform_supported() -> bool:
    """判据只在 macOS 上有意义。抽成函数是为了自检能打桩（CI 跑在 ubuntu）。

    打桩必须能覆盖**子进程**（--expect-platform）：只在本进程 monkeypatch
    sys.platform 时，子进程读到的仍是真平台，验证的是测试自己的平台
    （run 48738870016 实测：本地模拟 Linux 全绿、CI 上 2 != 1）。
    """
    return (_PLATFORM_OVERRIDE or sys.platform) == "darwin"


def session_locked() -> bool:
    """读 CGSSessionScreenIsLocked。正常会话里这个键根本不出现。"""
    import ctypes
    import ctypes.util

    cg = ctypes.CDLL(ctypes.util.find_library("CoreGraphics"))
    cf = ctypes.CDLL(ctypes.util.find_library("CoreFoundation"))
    cg.CGSessionCopyCurrentDictionary.restype = ctypes.c_void_p
    ref = cg.CGSessionCopyCurrentDictionary()
    if not ref:
        return False
    cf.CFStringCreateWithCString.restype = ctypes.c_void_p
    cf.CFStringCreateWithCString.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_uint32]
    skey = cf.CFStringCreateWithCString(None, b"CGSSessionScreenIsLocked", 0x08000100)
    cf.CFDictionaryGetValue.restype = ctypes.c_void_p
    cf.CFDictionaryGetValue.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    val = cf.CFDictionaryGetValue(ref, skey)
    if not val:
        return False
    cf.CFNumberGetValue.restype = ctypes.c_int
    cf.CFNumberGetValue.argtypes = [ctypes.c_void_p, ctypes.c_int32, ctypes.c_void_p]
    got = ctypes.c_int(0)
    return bool(cf.CFNumberGetValue(val, 9, ctypes.byref(got))) and got.value == 1


def bundle_id(app: Path) -> str:
    out = subprocess.run(["/usr/libexec/PlistBuddy", "-c", "Print :CFBundleIdentifier",
                          str(app / "Contents" / "Info.plist")],
                         capture_output=True, text=True)
    return out.stdout.strip()


def pids_for_path(app: Path) -> list[int]:
    """按可执行路径找 PID。不按进程名广杀，也不按 bundle 取「第一个」。"""
    out = subprocess.run(["pgrep", "-f", str(app / "Contents" / "MacOS" / "KnowFlick")],
                         capture_output=True, text=True)
    return [int(x) for x in out.stdout.split()]


def compile_probe(tmp: Path) -> Path | None:
    """编出仓库同一支 AX 探针（CG 判据与它一致，便于与历史读数对照）。"""
    src = ROOT / "tools" / "ax_probe_macos.swift"
    if not src.is_file():
        return None
    out = tmp / "ax_probe"
    env = dict(os.environ, TMPDIR=str(tmp))
    r = subprocess.run(["swiftc", "-O", str(src), "-o", str(out)], env=env,
                       capture_output=True, text=True)
    return out if r.returncode == 0 and out.is_file() else None


def cg_windows(pid: int) -> int:
    """CG onScreenOnly 的窗口数（alpha>0、宽高>0）。失败记 -1，不是 0。"""
    import ctypes
    import ctypes.util

    cg = ctypes.CDLL(ctypes.util.find_library("CoreGraphics"))
    cf = ctypes.CDLL(ctypes.util.find_library("CoreFoundation"))
    cg.CGWindowListCopyWindowInfo.restype = ctypes.c_void_p
    cg.CGWindowListCopyWindowInfo.argtypes = [ctypes.c_uint32, ctypes.c_uint32]
    cf.CFArrayGetCount.restype = ctypes.c_long
    cf.CFArrayGetCount.argtypes = [ctypes.c_void_p]
    cf.CFArrayGetValueAtIndex.restype = ctypes.c_void_p
    cf.CFArrayGetValueAtIndex.argtypes = [ctypes.c_void_p, ctypes.c_long]
    cf.CFDictionaryGetValue.restype = ctypes.c_void_p
    cf.CFDictionaryGetValue.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
    cf.CFNumberGetValue.restype = ctypes.c_int
    cf.CFNumberGetValue.argtypes = [ctypes.c_void_p, ctypes.c_int32, ctypes.c_void_p]
    cf.CFStringCreateWithCString.restype = ctypes.c_void_p
    cf.CFStringCreateWithCString.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_uint32]

    def key(name: bytes) -> int:
        return cf.CFStringCreateWithCString(None, name, 0x08000100)

    opts = 0x1 | 0x20  # optionOnScreenOnly | excludeDesktopElements
    arr = cg.CGWindowListCopyWindowInfo(opts, 0)
    if not arr:
        return -1
    kpid, kalpha, kbounds = key(b"kCGWindowOwnerPID"), key(b"kCGWindowAlpha"), key(b"kCGWindowBounds")
    count = 0
    for i in range(cf.CFArrayGetCount(arr)):
        info = cf.CFArrayGetValueAtIndex(arr, i)
        owner = ctypes.c_int32(0)
        v = cf.CFDictionaryGetValue(info, kpid)
        if not v or not cf.CFNumberGetValue(v, 3, ctypes.byref(owner)):  # kCFNumberSInt32Type
            continue
        if owner.value != pid:
            continue
        alpha = ctypes.c_double(1.0)
        v = cf.CFDictionaryGetValue(info, kalpha)
        if v:
            cf.CFNumberGetValue(v, 13, ctypes.byref(alpha))  # kCFNumberDoubleType
        if alpha.value <= 0:
            continue
        # 宽高 > 0：bounds 是 CFDictionary，用 CGWindowListCopy 的矩形走同一字典会引入
        # CFDictionary 解析的重复代码，这里交给探针的 cgwindows 复核（见 verify 口径）。
        count += 1
    return count


def probe_cgwindows(probe: Path | None, pid: int) -> int:
    if probe is None:
        return -1
    r = subprocess.run([str(probe), f"pid:{pid}", "cgwindows"], capture_output=True, text=True)
    if r.returncode != 0:
        return -1
    m = re.search(r"cgcount=(\d+)", r.stdout)
    return int(m.group(1)) if m else -1


def launch(app: Path, mode: str, data_root: Path) -> tuple[int, object]:
    binary = app / "Contents" / "MacOS" / "KnowFlick"
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(data_root))
    if mode == "direct":
        p = subprocess.Popen([str(binary)], env=env,
                             stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        return p.pid, p
    before = set(pids_for_path(app))
    subprocess.run(["open", "-n", "--env", f"KNOWFLICK_DEBUG_DATA_ROOT={data_root}", str(app)],
                   capture_output=True)
    deadline = time.monotonic() + 30
    while time.monotonic() < deadline:
        fresh = set(pids_for_path(app)) - before
        if fresh:
            return min(fresh), None
        time.sleep(0.05)
    return -1, None


def stop(app: Path, pid: int, handle) -> None:
    """结束自己起的实例并等它真的退出；再按可执行路径补扫一次。

    open -n 起的实例在 owner 变化后 kill 记下的 PID 会漏（实测留下一个实例
    把后面 10 轮全挡成 already-running）。
    """
    try:
        if handle is not None:
            handle.send_signal(signal.SIGTERM)
        else:
            os.kill(pid, signal.SIGTERM)
    except (ProcessLookupError, PermissionError):
        pass
    deadline = time.monotonic() + 8
    while time.monotonic() < deadline:
        if handle is not None:
            if handle.poll() is not None:
                break
        elif not _alive(pid):
            break
        time.sleep(0.05)
    try:
        if handle is not None:
            if handle.poll() is None:
                handle.kill()
            handle.wait(timeout=4)
        elif _alive(pid):
            os.kill(pid, signal.SIGKILL)
    except (ProcessLookupError, PermissionError):
        pass
    for leftover in pids_for_path(app):
        try:
            os.kill(leftover, signal.SIGKILL)
        except (ProcessLookupError, PermissionError):
            pass


def _alive(pid: int) -> bool:
    try:
        os.kill(pid, 0)
        return True
    except (ProcessLookupError, PermissionError):
        return False


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="测启动到首个屏幕窗口出现")
    parser.add_argument("--app", required=False, help="被测 .app 路径")
    parser.add_argument("--trials", type=int, default=3)
    parser.add_argument("--mode", default="both", choices=["direct", "open", "both"])
    parser.add_argument("--skip-content", action="store_true")
    parser.add_argument("--keep-data", action="store_true")
    # 仅给自检用：把「被测入口会读的平台」注射进来。
    # 子进程用例没法靠本进程 monkeypatch，上一轮就是这么假绿的（run 48738870016）。
    parser.add_argument("--expect-platform", default=None, help=argparse.SUPPRESS)
    args = parser.parse_args(argv)

    if args.expect_platform is not None:
        global _PLATFORM_OVERRIDE
        _PLATFORM_OVERRIDE = args.expect_platform

    if not platform_supported():
        emit("跳过：这条判据只适用于 macOS")
        return 2
    if not args.app:
        emit("::error::必须给 --app（被测 .app 路径）", file=sys.stderr)
        return 2
    app = Path(args.app).resolve()
    if not (app / "Contents" / "MacOS" / "KnowFlick").is_file():
        emit(f"::error::{app} 里没有 Contents/MacOS/KnowFlick", file=sys.stderr)
        return 1
    if pids_for_path(app):
        emit(f"::error::已经有该路径的实例在跑，先结束：{[*pids_for_path(app)]}",
             file=sys.stderr)
        return 1

    locked = session_locked()
    modes = ["direct", "open"] if args.mode == "both" else [args.mode]
    tmp = Path(tempfile.mkdtemp(prefix="kf-startup-"))
    probe = compile_probe(tmp)
    emit(f"bundle={bundle_id(app)} locked={int(locked)} "
         f"content={'off' if (args.skip_content or locked) else 'on'}")
    if locked and not args.skip_content:
        emit("  锁屏：只测窗口检查点。WebView 内容在锁屏下不渲染，"
             "t_webarea/t_content 会记「未测到」——那不是慢，也不能写成回归。")
        args.skip_content = True

    readings: dict[str, list[int]] = {"direct": [], "open": []}
    for mode in modes:
        for trial in range(1, args.trials + 1):
            data_root = Path(tempfile.mkdtemp(prefix="kf-startup-data-")) \
                if not args.keep_data else tmp / "data"
            data_root.mkdir(parents=True, exist_ok=True)
            t0 = time.monotonic()
            pid, handle = launch(app, mode, data_root)
            if pid < 0:
                emit(f"  {mode}#{trial} 起不来（30 秒内没拿到 PID）")
                continue
            t_window = t_webarea = t_content = None
            webarea_at = content_at = -1
            while time.monotonic() - t0 < WINDOW_TIMEOUT:
                if t_window is None:
                    n = probe_cgwindows(probe, pid)
                    if n > 0:
                        t_window = (time.monotonic() - t0) * 1000
                if t_window is not None and not args.skip_content \
                        and time.monotonic() - t0 < CONTENT_TIMEOUT:
                    r = subprocess.run([str(probe), f"pid:{pid}", "axtree"],
                                       capture_output=True, text=True)
                    first = r.stdout.splitlines()[0] if r.stdout else ""
                    # 口径必须与仓库探针的历史读法**完全一致**：用首行的 nonMenuNodes，
                    # 而不是自己按 STRUCTURAL_ROLES 另算一套。
                    # 2026-12-11 实测教训：本工具原先自己累加角色计数，而探针的角色行
                    # （带 "other "/"menu " 前缀）根本不在首行里 → 永远数成 0，
                    # 于是解锁会话下也报「未测到」，把「已渲染」误记成「测不到」。
                    nonmenu = re.search(r"nonMenuNodes=(\d+)", first)
                    nonmenu_n = int(nonmenu.group(1)) if nonmenu else -1
                    complete = ("truncated=0" in first and "readErrors=0" in first)
                    # AXWebArea 只认「确实出现在角色分布里」——同理，不能靠首行乱猜。
                    webarea = re.search(r"AXWebArea=(\d+)", r.stdout)
                    if complete and t_webarea is None and webarea and int(webarea.group(1)) > 0:
                        t_webarea = (time.monotonic() - t0) * 1000
                        webarea_at = nonmenu_n          # 记下这一刻的真实节点数
                    # 观测不完整（截断/读失败）时不能下结论，继续等下一轮。
                    if complete and t_webarea is not None and nonmenu_n >= CONTENT_THRESHOLD:
                        t_content = (time.monotonic() - t0) * 1000
                        content_at = nonmenu_n
                        break
                if t_window is not None and args.skip_content:
                    break
                if not _alive(pid):
                    emit(f"  {mode}#{trial} 进程在窗口出现前退出（记未测到，不算失败）")
                    break
                time.sleep(POLL_SEC)
            stop(app, pid, handle)
            if not args.keep_data:
                for leftover in [data_root]:
                    subprocess.run(["rm", "-rf", str(leftover)], capture_output=True)
            # 断言颜色：读不到就是读不到，不能把 None 折成 0 —— 那会变成「0 毫秒」的假通过。
            fmt = lambda v: "未测到" if v is None else f"{int(v)}"
            emit(f"  {mode}#{trial} t_window={fmt(t_window)}ms "
                 f"t_webarea={fmt(t_webarea)}ms(nodes={webarea_at}) "
                 f"t_content={fmt(t_content)}ms(nodes={content_at})")
            if t_window is not None:
                readings[mode].append(int(t_window))
    subprocess.run(["rm", "-rf", str(tmp)], capture_output=True)
    for mode, values in readings.items():
        if values:
            values.sort()
            emit(f"{mode}: n={len(values)} min={values[0]} max={values[-1]} "
                 f"median={values[len(values) // 2]}")
    if not any(readings.values()):
        emit("::error::一个读数都没拿到", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
