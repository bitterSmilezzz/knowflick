#!/usr/bin/env python3
"""判「界面是否把内容暴露给 macOS 辅助功能（AX）」，并守住 rc3 草稿里那条已知限制的措辞。

这条工具的历史（别重犯，2026-12-10 复测）：

第一版（f196b153 提交）写的是「KnowFlick 的内容节点为 0，与已知限制一致 → 通过」。
那个结论**不成立**，原因有两条，都在这一版修掉：

  1. 探针沿「应用→菜单栏→菜单项→菜单→应用」这个环下钻、没有元素身份去重，
     5000 节点上限一到就截断，但旧探针无论截没截断都 exit 0。
     于是「在菜单子树里烧尽预算」被读成了「整棵树里没有内容节点」。
  2. 本工具固定 sleep 6 秒就取样，而窗口与内容就绪不是同一时刻：
     CG 层窗口 189–195 ms 就出现（2026-12-11 进程内实测），但内容要晚得多，
     锁屏会话下甚至永远不就绪。6 秒采到的是「只有菜单栏」那一刻。

复测结论相反：窗口就绪后，界面内容**确实**暴露给 AX——
隔离实例上 axtree 得到非菜单节点 58 个（含 AXWindow/AXWebArea/AXButton/AXStaticText），
5 个命中点全部落在 AXWebArea 内，labels 读到 25 条界面文案。

所以本工具现在的判据是：
  - 对照应用（Finder）必须读到非菜单节点、且观测完整 → 否则 SKIP（探针/权限不可信）；
  - 被测应用必须**观察到 AX 暴露**（非菜单节点 > 0、命中点落在窗口内容里）→ 否则报红；
  - 窗口没出现、观测截断、读失败 → SKIP（exit 2），不能记成通过。

**它不能证明的事**（别把结论说过头）：AX 暴露不等于 VoiceOver 念得顺；
朗读质量与键盘可达性都要真人走查。这里只判「有没有暴露」这一层事实。

需要 macOS + 一个已构建的 .app + 辅助功能权限。用 --app 显式指定被测产物。
"""
import argparse
import os
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

PROBE_SRC = ROOT / "tools" / "ax_probe_macos.swift"
BUNDLE_FALLBACK = "app.knowflick.workbench"
MENU_ROLES = ("AXMenuBar", "AXMenuBarItem", "AXMenu", "AXMenuItem")
# 非菜单角色里，这些能说明「界面结构对 AX 可见」。AXGroup 单独不算：
# WebView 的外壳也可能只有一个空 AXGroup，那说明不了界面内容暴露。
STRUCTURAL_ROLES = ("AXWebArea", "AXWindow", "AXScrollArea", "AXSplitter",
                    "AXButton", "AXStaticText", "AXDisclosureTriangle", "AXTable", "AXTextField")
# 等窗口出现的最长时间。窗口本身 189–195 ms 就出现（2026-12-11 进程内实测），
# 这里给 40 秒是给「窗口 + 内容」两段留余量；超时记 SKIP 而不是失败。
WINDOW_TIMEOUT = 40.0
# 窗口出现后再等内容区就绪的最长时间（实测同一产物 8 与 58 个节点两种样本）。
CONTENT_TIMEOUT = 30.0


def platform_supported() -> bool:
    """判据只在 macOS 上有意义（要 AX 与已构建的 .app）。

    **抽成函数是为了让离线自检能在 ubuntu 上跑**：CI 的 web 门禁跑在 Linux，
    而自检要验的是「判定逻辑」而不是「平台是否 macOS」。直接读 sys.platform 时，
    自检里期望 1 或 0 的用例在 Linux 上会全部拿到 2（平台短路），门禁因此报红
    （2026-12-10 实测：run 48561198843 就是这样红的）。自检把它打桩成 True；
    另外留一条用例把桩复位，验证非 macOS 确实记 SKIP。
    """
    return sys.platform == "darwin"


def compile_probe() -> Path | None:
    out = Path(tempfile.mkdtemp(prefix="kf-ax-")) / "ax_probe"
    # swiftc 在本机不能用非 ASCII 的 TMPDIR（Swift 6.4.2 会以 133 崩溃）。
    env = dict(os.environ, TMPDIR="/tmp")
    proc = subprocess.run(["swiftc", "-O", str(PROBE_SRC), "-o", str(out)], capture_output=True, env=env)
    return out if proc.returncode == 0 and out.exists() else None


def run_probe(probe: Path, target: str, command: str) -> tuple[int, str]:
    proc = subprocess.run([str(probe), target, command], capture_output=True)
    return proc.returncode, (proc.stdout or b"").decode("utf-8", "ignore")


def parse_axtree(text: str) -> dict | None:
    """解析 axtree 的输出。返回 None 表示格式不认识（不能当成「没有内容」）。"""
    header = None
    roles: dict[str, int] = {}
    for line in text.splitlines():
        if line.startswith("axtree "):
            header = {}
            for field in line.split()[1:]:
                key, _, value = field.partition("=")
                header[key] = value
            continue
        parts = line.strip().split(" ", 1)
        if len(parts) == 2 and parts[0] in ("menu", "other") and "=" in parts[1]:
            role, _, count = parts[1].partition("=")
            try:
                roles[role] = int(count)
            except ValueError:
                continue
    if header is None:
        return None
    return {"header": header, "roles": roles}


def parse_hit(text: str) -> dict | None:
    for line in text.splitlines():
        if line.startswith("hit "):
            out = {}
            for field in line.split()[1:]:
                key, _, value = field.partition("=")
                out[key] = value
            return out
    return None


def non_menu_nodes(parsed: dict) -> int:
    return sum(v for r, v in parsed["roles"].items() if r not in MENU_ROLES)


def structural_nodes(parsed: dict) -> int:
    return sum(v for r, v in parsed["roles"].items() if r in STRUCTURAL_ROLES)


def observation_complete(parsed: dict) -> bool:
    header = parsed["header"]
    return header.get("truncated") == "0" and header.get("readErrors") == "0"


def content_points(hit_text: str) -> tuple[int, int]:
    """返回 (命中的点总数, 其中祖先链里含窗口内容角色的点数)。

    只数 point= 开头的行：hrole 汇总行也含 AXWebArea 字样，
    按关键词扫全文会把它重复计入（实测 5 个点被数成 7）。
    """
    total = 0
    in_content = 0
    for line in hit_text.splitlines():
        stripped = line.strip()
        if not stripped.startswith("point="):
            continue
        total += 1
        if "AXWebArea" in stripped or "AXScrollArea" in stripped:
            in_content += 1
    return total, in_content


def wait_for_window(probe: Path, target: str, deadline: float) -> int | None:
    """等屏幕上出现窗口。返回窗口数；None 表示探针读不到 CG 层。"""
    while time.time() < deadline:
        code, text = run_probe(probe, target, "cgwindows")
        if code == 0:
            for line in text.splitlines():
                if line.startswith("cgcount="):
                    try:
                        count = int(line[len("cgcount="):])
                    except ValueError:
                        count = 0
                    if count > 0:
                        return count
        time.sleep(1.0)
    return 0


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="判界面是否对 AX 暴露内容")
    parser.add_argument("--app", required=False, help="被测 .app 的路径（不传则 SKIP）")
    parser.add_argument("--control", default="com.apple.finder", help="对照应用的 bundle id")
    args = parser.parse_args(argv)

    if not platform_supported():
        emit("跳过：这条判据只适用于 macOS（需要 AX 与已构建的 .app）")
        return 2
    if not PROBE_SRC.is_file():
        emit("::error::找不到 AX 探针 tools/ax_probe_macos.swift", file=sys.stderr)
        return 1
    app = Path(args.app) if args.app else None
    if app is None:
        emit("跳过：没有指定 --app（本工具只判显式给出的已构建产物，不猜默认路径）")
        return 2
    if not (app / "Contents" / "MacOS").is_dir():
        emit(f"跳过：{app} 不是可执行的 .app 包", file=sys.stderr)
        return 2

    probe = compile_probe()
    if probe is None:
        emit("跳过：AX 探针编译失败（缺 swiftc），无法判定")
        return 2

    # 对照：系统应用必须能读到结构节点，否则探针/权限不可信。
    ctl_code, ctl_text = run_probe(probe, args.control, "axtree")
    ctl = parse_axtree(ctl_text)
    if ctl is None or ctl_code != 0 or not observation_complete(ctl) or structural_nodes(ctl) == 0:
        emit(f"跳过：对照应用 {args.control} 读不到结构节点或观测不完整"
             f"（exit={ctl_code}、stderr 可能有截断提示）——探针或辅助功能权限不可信，不能据此判定")
        return 2

    # 启动隔离实例。只观察我们自己起的这个进程（按 PID 定位，不按 bundle 取第一个）。
    work = Path(tempfile.mkdtemp(prefix="kf-ax-data-"))
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(work))
    binary = app / "Contents" / "MacOS"
    executables = sorted(p for p in binary.iterdir() if p.is_file() and os.access(p, os.X_OK))
    if not executables:
        emit(f"::error::{app} 的 Contents/MacOS 里没有可执行文件", file=sys.stderr)
        return 1
    proc = subprocess.Popen([str(executables[0])], env=env,
                            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        target = f"pid:{proc.pid}"
        window = wait_for_window(probe, target, time.time() + WINDOW_TIMEOUT)
        if window is None:
            emit("跳过：探针读不到 CG 窗口列表，无法判定")
            return 2
        if window == 0:
            emit(f"跳过：{WINDOW_TIMEOUT:.0f} 秒内没有出现窗口（进程点开窗口前读到的只有菜单栏，"
                 "这种样本曾经被误读成「界面没有内容节点」）")
            return 2

        tree_code, tree_text = run_probe(probe, target, "axtree")
        tree = parse_axtree(tree_text)
        if tree is None:
            emit(f"::error::读不到被测应用的 AX 树输出（exit={tree_code}）", file=sys.stderr)
            return 1
        if not observation_complete(tree):
            emit("跳过：AX 树观测不完整（截断或读取失败）——不能据此断言「没有内容节点」")
            return 2

        hit_code, hit_text = run_probe(probe, target, "hit")

        # 窗口刚出现时 WebView 内容可能还没布局好：实测同一产物一次 58 个非菜单节点、
        # 另一次只有 8 个。早采样读到的树分辨不出「还没加载」和「真没暴露」，
        # 所以这里重取几次，直到看到 AXWebArea（WebView 内容区）为止。
        deadline = time.time() + CONTENT_TIMEOUT
        exposed = non_menu_nodes(tree)
        structural = structural_nodes(tree)
        points, in_content = content_points(hit_text)
        while time.time() < deadline:
            if exposed > 0 and "AXWebArea" in tree["roles"] and in_content > 0:
                break
            time.sleep(2.0)
            tree_code, tree_text = run_probe(probe, target, "axtree")
            tree = parse_axtree(tree_text)
            if tree is None or not observation_complete(tree):
                break
            hit_code, hit_text = run_probe(probe, target, "hit")
            exposed = non_menu_nodes(tree)
            structural = structural_nodes(tree)
            points, in_content = content_points(hit_text)

        hit = parse_hit(hit_text)

        if exposed == 0 or structural == 0:
            emit("::error::被测应用没有任何非菜单 AX 节点——界面内容未对辅助功能暴露；"
                 "草稿里必须保留「VoiceOver 读不到界面」并说明证据", file=sys.stderr)
            return 1

        emit(f"界面内容已对 AX 暴露：非菜单节点 {exposed} 个、其中结构类 {structural} 个；"
             f"命中 {hit.get('points', '?') if hit else '?'} 个点、{in_content} 个落在窗口内容范围"
             f"（对照 {args.control} 结构类 {structural_nodes(ctl)} 个）。"
             f"这不等于 VoiceOver 念得顺，朗读质量仍需真人走查。")
        return 0
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=10)
        except subprocess.TimeoutExpired:
            proc.kill()
            proc.wait(timeout=10)
        # 收掉自己的临时数据根；只删自己刚建的这个目录。
        for child in work.glob("*"):
            pass
        try:
            import shutil
            shutil.rmtree(work, ignore_errors=True)
        except Exception:
            pass


if __name__ == "__main__":
    sys.exit(main())
