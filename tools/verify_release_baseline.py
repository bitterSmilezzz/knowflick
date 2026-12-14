#!/usr/bin/env python3
"""产物体积与常驻内存基线：给 WP10 一条可复跑的命令。

为什么需要：发布记录里写着「冷启动 775 ms、常驻内存 73 MB、DMG 13.1 MB」，
但那是 2026-12-02 的一次性实测，没有脚本。包体与内存是**每次发版都该重测**的数字——
一个依赖升级或一张底图复制两份，就会让它变，而没人会为此重跑记录里那句「13.1 MB」。

判据（超了就红）：
  · DMG 体积 ≤ 上限（默认 20 MB；当前 13.4 MB，留余量但不留一个数量级）
  · 启动 10 秒后的主进程 RSS ≤ 上限（默认 200 MB；**2026-12-09 实测 118 MB**）
  · physical footprint 一并报出（实测 37 MB）

**关于 73 MB**：发布记录里写的是 `ps -o rss` 73 MB，但同一份产物复测稳定是 118 MB
（2–20 秒连续采样都不变，本地候选包也一样），那 73 MB 用当前方法复现不出来。
原因（环境差异还是测法出入）现有证据判不出，所以这里不再写「当前 73 MB」——
那句话已经和实测对不上。已发布说明按规则不改写，偏差记在证据表与待发布草稿里。

冷启动到「窗口出现」这里**不测**：它需要窗口级 AX 或 CG 采样与精确定义，
本工具没有做那一段，历史上也没有可复跑的口径（记录里的 775 ms 用的是窗口级 AX 判据，
对 Wails 本应用没有分辨力；2026-12-11 进程内实测 CG 窗口 189–195 ms，历史上的「约 12 秒」
其实是内容就绪）。所以本工具只报体积与内存，
不拿旧记录当当前值。

（**2026-12-11 更正**：这里原本写「本会话拿不到窗口级 AX，连 Finder 都返回 -1719」。
那句是错的——-1719 只覆盖 System Events 那一条路径；换成纯 CF API 后 Finder 的窗口读得到，
被测应用在窗口就绪后也读得到（详见 docs/MAC_ARM64_HUMAN_ACCEPTANCE.md 第 4 节）。
冷启动不测是**本工具没做**，不是「做不到」。）

**证明什么**：本机产出的 DMG 体积与启动后内存占用在基线内。

**不能证明什么**：不证明冷启动耗时；不证明在其他机器（内存更小、开启更多辅助功能）上的占用；
不证明长时间运行后的增长（这里只采样前 20 秒）。
"""
import argparse
import os
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402


def main() -> int:
    parser = argparse.ArgumentParser(description="产物体积与常驻内存基线")
    parser.add_argument("--dmg", required=True, help="安装包路径")
    parser.add_argument("--app", required=True, help="已解出的 .app 路径")
    parser.add_argument("--max-dmg-mb", type=float, default=20.0)
    # 参数名改准（2026-12-10）：它判定的是 **physical footprint**，不是 ps 的 RSS。
    # 老名字 --max-rss-mb 仍接受（向后兼容：文档与 CI 里可能还写着），但别名会明说去向。
    parser.add_argument(
        # 上限从 120 MB 收到 48 MB（2026-12-10）：当时实测 36.8–38 MB，120 MB 等于允许涨到 3 倍，
        # 那样这条基线几乎抓不到回归。要放宽用 --max-footprint-mb 显式指定，别改默认值蒙混。
        #
        # **2026-12-11 复核**：四次实测现在是 39–40 MB（HEAD 39/40/39、rc2 基点包 40），
        # 所以对 48 MB 的实际余量约 20%，不再是当年算的 26%。上限**没有跟着收紧**，
        # 理由：40 → 60 的 1.5 倍退化仍会被抓到，而这台机器不同次测量本身就有 ±1 MB 波动，
        # 收到 44 MB 只剩 10% 余量、容易误报。留着 48，只是把「历史实测」这句话改成当轮事实。
        "--max-footprint-mb", "--max-rss-mb", dest="max_footprint_mb", type=float, default=48.0,
        help="physical footprint 上限（MB，默认 48；2026-12-11 实测 39–40）。"
             "旧名 --max-rss-mb 是历史命名，判的同样是 footprint",
    )
    parser.add_argument("--settle-seconds", type=float, default=10.0)
    args = parser.parse_args()

    dmg = Path(args.dmg)
    app = Path(args.app)
    if not dmg.exists():
        emit(f"::error::找不到安装包：{dmg}", file=sys.stderr)
        return 1
    binary = app / "Contents" / "MacOS" / "KnowFlick"
    if not binary.exists():
        emit(f"::error::找不到可执行文件：{binary}", file=sys.stderr)
        return 1

    dmg_mb = dmg.stat().st_size / (1024 * 1024)
    problems = []
    if dmg_mb > args.max_dmg_mb:
        problems.append(f"DMG {dmg_mb:.1f} MB 超过上限 {args.max_dmg_mb} MB")

    # 常驻内存：隔离数据目录启动，等它稳定后读主进程 RSS。
    workdir = Path(tempfile.mkdtemp(prefix="kf-mem-"))
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(workdir))
    process = subprocess.Popen([str(binary)], env=env, stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL)
    try:
        time.sleep(args.settle_seconds)
        if process.poll() is not None:
            problems.append(f"应用在 {args.settle_seconds:.0f} 秒内退出了（退出码 {process.returncode}）")
            rss_mb = 0.0
        else:
            # **用 physical footprint 而不是 ps 的 RSS**（2026-12-09 实测更正）：
            # 这个构建的 WebView 在进程内，ps 的 RSS 会把 WebKit 预留的 4 GB JS VM 地址空间
            # 计入，报出 121 MB；而 vmmap 的 physical footprint 只有 38 MB。
            # 拿 RSS 做验收会得出「内存涨了 47 MB」的错误结论，也会让上限设得毫无意义。
            rss_mb = 0.0
            footprint_mb = 0.0
            result = subprocess.run(["vmmap", "-summary", str(process.pid)],
                                    capture_output=True, text=True, timeout=60)
            for line in result.stdout.splitlines():
                if line.startswith("Physical footprint:") and "peak" not in line:
                    raw = line.split(":")[-1].strip().rstrip("M").strip()
                    try:
                        footprint_mb = float(raw)
                    except ValueError:
                        footprint_mb = 0.0
            ps_result = subprocess.run(["ps", "-o", "rss=", "-p", str(process.pid)],
                                       capture_output=True, text=True, timeout=20)
            ps_raw = ps_result.stdout.strip()
            rss_mb = int(ps_raw) / 1024 if ps_raw.isdigit() else 0.0
            if footprint_mb == 0.0:
                problems.append("读不到 physical footprint（vmmap 失败），不能改用 RSS 冒充")
            elif footprint_mb > args.max_footprint_mb:
                problems.append(
                    f"物理占用 {footprint_mb:.0f} MB 超过上限 {args.max_footprint_mb} MB"
                    "（判据是 vmmap 的 physical footprint，不是 ps 的 RSS）"
                )
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()

    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    # 分号只写一个：这里原来拼成「均在基线内；；同为 RSS 口径」，多出来那个分号
    # 会让人以为中间漏了一段说明（2026-12-14 复跑时看到）。
    emit(f"DMG {dmg_mb:.1f} MB、物理占用 {footprint_mb:.0f} MB（均在基线内）"
         f"；同为 RSS 口径为 {rss_mb:.0f} MB——WebKit 预留的地址空间会计入 RSS，"
         "与发布记录里的 73 MB 不是同一口径，比较时要说清。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
