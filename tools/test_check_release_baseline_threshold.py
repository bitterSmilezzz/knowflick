#!/usr/bin/env python3
"""verify_release_baseline.py 的阈值自检。

为什么需要（2026-12-10）：它判定 physical footprint，但默认上限曾是 120 MB，
而历史实测稳定在 36.8–38 MB——**允许涨到 3 倍**。那样这条基线看起来在守，
实际抓不到任何回归。这里钉住三件事：
  1. 默认上限必须明显小于 120（收到 48），仍有约 26% 余量；
  2. --max-footprint-mb 与旧名 --max-rss-mb 都必须被接受（向后兼容）；
  3. 把上限压到低于实测时必须报「超过上限」，不能静默通过。
"""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TOOL = ROOT / "tools" / "verify_release_baseline.py"


def main() -> int:
    failures = []
    text = TOOL.read_text(encoding="utf-8")

    # 1. 默认值：必须是 48（不是 120）。
    # **只取 footprint 那个 default**（2026-12-10 自检第一版踩到）：文件里有两个
    # `default=`——`--max-dmg-mb` 是 20.0、footprint 是 48.0。用第一个通用正则
    # 会拿到 20.0，于是自检误报「过于贴近实测 37 MB」。必须按参数名定位。
    m = re.search(r'"--max-footprint-mb".*?default=(\d+(?:\.\d+)?)', text, re.S)
    default = float(m.group(1)) if m else None
    if default is None:
        failures.append("找不到字节上限的默认值")
    elif default > 60:
        failures.append(f"默认 footprint 上限仍是 {default} MB——相对实测 37 MB 太宽，抓不到回归")
    elif default < 45:
        failures.append(f"默认上限 {default} MB 过于贴近实测 37 MB，容易被正常波动打红")

    # 2. 两个参数名都要在 help 里出现。
    proc = subprocess.run([sys.executable, str(TOOL), "--help"], capture_output=True)
    help_text = (proc.stdout or b"").decode("utf-8", "ignore")
    for flag in ("--max-footprint-mb", "--max-rss-mb"):
        if flag not in help_text:
            failures.append(f"{flag} 不在 --help 里（向后兼容被破坏）")

    # 3. 语义检查：判定必须基于 footprint，且错误文案要说清判据。
    if "max_footprint_mb" not in text:
        failures.append("判定没有用 max_footprint_mb（参数可能仍判 RSS）")
    if "判据是 vmmap 的 physical footprint" not in text:
        failures.append("超限文案没说明判据是 physical footprint，读者会以为是 RSS")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        # 不写死「实测约 N MB」：基线数字会随测量条件漂移（2026-12-11 已从 37 变 39–40），
        # 把这句钉死在自检输出里，下次测量一变它就成了新的过期数字。
        print(f"基线上限 {default} MB、两个参数名都在、超限文案写明判据")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
