#!/usr/bin/env python3
"""运行时观测：安装包启动后是否主动建立对外网络连接。

为什么要这条：`tools/check_no_telemetry.py` 只查**硬编码的固定上报端点**，它在扫到 0 处时
自己就写着「**不能**据此认为已证明无遥测」——真实调用的目标全是变量，静态扫描对这件事是盲的。
要证明「启动时不联网」，只能看运行中的进程实际建了哪些连接。

做法：用隔离数据根启动指定 .app，连续采样 `lsof -i` 若干秒，统计非本机回环的连接。
**方法本身必须先有分辨力**：脚本先对一个已知在监听的进程做对照，如果对照也测不到连接，
就判为「观测方法失效」而不是「应用很干净」——否则恒 0 的观测会给出假绿。

证明什么：在本机、这个时间窗口内，该产物启动后没有建立到回环之外的连接。
不能证明什么：不覆盖用户配置模型/IMAP/WebDAV 之后的连接（那时联网是预期行为）；
不覆盖依赖库内部的短连接（窗口内未出现不等于永不出现）；不覆盖流量层面的任何事；
也不证明「永不联网」——它只观测启动后这段时间。

用法：
  python3 tools/verify_no_network_on_start.py --app <KnowFlick.app>
"""
import argparse
import os
import re
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

LOOPBACK = ("127.0.0.1", "[::1]", "localhost")


def connections(pid: int) -> list[str]:
    """返回该进程当前的网络连接行（去掉表头）。"""
    result = subprocess.run(["lsof", "-nP", "-a", "-p", str(pid), "-i"],
                            capture_output=True, text=True, timeout=120)
    return [line for line in result.stdout.splitlines()[1:] if line.strip()]


def external(lines: list[str]) -> list[str]:
    """过滤出非回环的连接行。回环是用户自己配的本机服务，不算对外。"""
    kept = []
    for line in lines:
        if any(token in line for token in LOOPBACK):
            continue
        kept.append(line)
    return kept


def method_has_resolution() -> bool:
    """对照：找一个已知在监听的进程，确认同一命令能测到连接。

    这一条是这条工具的关键。没有它，「0 个连接」既可能是应用干净，也可能是 lsof 没工作。
    """
    probe = subprocess.Popen([sys.executable, "-c",
                              "import socket,sys\ns=socket.socket()\ns.bind(('127.0.0.1',0))\ns.listen(1)\nprint(s.getsockname()[1],flush=True)\nimport time;time.sleep(30)"],
                             stdout=subprocess.PIPE, text=True)
    try:
        port = probe.stdout.readline().strip()
        if not port:
            return False
        time.sleep(1.5)
        result = subprocess.run(["lsof", "-nP", "-a", "-p", str(probe.pid), "-i"],
                                capture_output=True, text=True, timeout=60)
        return any("LISTEN" in line for line in result.stdout.splitlines())
    finally:
        probe.kill()
        probe.wait(timeout=10)
        # 显式关闭管道：不关会留 ResourceWarning，测试里看得出噪声。
        if probe.stdout:
            probe.stdout.close()


def launch(app: Path, data_root: Path) -> int:
    env_root = str(data_root)
    subprocess.run(["open", "-n", "--env", f"KNOWFLICK_DEBUG_DATA_ROOT={env_root}", str(app)],
                   check=True, timeout=120)
    store = data_root / "store" / "knowflick.db"
    pid = 0
    for _ in range(120):
        time.sleep(0.5)
        found = subprocess.run(["pgrep", "-x", "KnowFlick"], capture_output=True, text=True)
        ids = [int(x) for x in found.stdout.split()]
        if ids:
            pid = ids[0]
            if store.exists() and store.stat().st_size > 0:
                return pid
    raise RuntimeError("应用没有启动或没有建库——无法观测" if not pid else "应用启动了但没有建库")


def stop(pid: int) -> None:
    """结束并等它真的退出——只发 TERM 会留下握锁的孤儿（本仓实测过）。"""
    subprocess.run(["kill", str(pid)], capture_output=True, timeout=30)
    for _ in range(40):
        if subprocess.run(["kill", "-0", str(pid)], capture_output=True).returncode != 0:
            return
        time.sleep(0.25)
    subprocess.run(["kill", "-9", str(pid)], capture_output=True, timeout=30)


def main() -> int:
    parser = argparse.ArgumentParser(description="启动后是否建立对外网络连接")
    parser.add_argument("--app", required=True, help="解出的 .app 路径")
    parser.add_argument("--seconds", type=int, default=30, help="观测窗口（默认 30 秒）")
    args = parser.parse_args()

    app = Path(os.path.expanduser(args.app)).resolve()
    binary = app / "Contents" / "MacOS" / "KnowFlick"
    if not binary.exists():
        emit(f"::error::找不到可执行文件：{binary}", file=sys.stderr)
        return 1
    if subprocess.run(["pgrep", "-x", "KnowFlick"], capture_output=True).returncode == 0:
        emit("::error::已有 KnowFlick 在运行——先退出它，否则观测到的可能不是本次启动的实例",
             file=sys.stderr)
        return 1

    if not method_has_resolution():
        emit("::error::观测方法没有分辨力：对照进程在监听，但 lsof 测不到它的连接。"
             "这时报「0 个连接」等于假绿，先修观测方法。", file=sys.stderr)
        return 1
    emit("观测方法有分辨力：对照进程的 LISTEN 能被 lsof 测到")

    work = Path(tempfile.mkdtemp(prefix="kf-net-audit-"))
    data = work / "data"
    data.mkdir(parents=True)
    pid = 0
    try:
        pid = launch(app, data)
        emit(f"已启动（隔离数据根）：PID {pid}")
        samples = 0
        seen = []
        for _ in range(args.seconds):
            time.sleep(1)
            samples += 1
            for line in external(connections(pid)):
                if line not in seen:
                    seen.append(line)
    finally:
        if pid:
            stop(pid)

    if not samples:
        emit("::error::没有采到任何样本", file=sys.stderr)
        return 1
    if seen:
        emit(f"::error::启动后建立了 {len(seen)} 条非回环连接（采样 {samples} 次）：", file=sys.stderr)
        for line in seen:
            emit(f"  {line}", file=sys.stderr)
        return 1
    emit(f"启动后 {samples} 次采样（每秒一次）没有建立任何非回环连接；回环与其他本机连接不计入")
    emit("不覆盖：用户配置模型/IMAP/WebDAV 之后的连接、依赖库内部短连接、流量层面")
    return 0


if __name__ == "__main__":
    sys.exit(main())
