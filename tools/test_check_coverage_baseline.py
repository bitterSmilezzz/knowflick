#!/usr/bin/env python3
"""check_coverage_baseline.py 的反向测试：确认「下降」与「没数据」都会报红。

为什么必须有：覆盖率守卫最容易变成「永远绿」——因为 baseline 是它自己写的，
降不下去也看不出来。这里两条探针分别验证两个真实分支：
1. 把 summary 里的覆盖率改到基线以下 → 必须报「下降」并点名两个数字；
2. 删掉 summary（模拟 npm test 没带 --coverage）→ 必须报「没数据」，**不能**当成通过。
"""

import json
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_coverage_baseline.py"
SUMMARY = ROOT / "apps" / "workbench" / "coverage" / "coverage-summary.json"


def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True, cwd=str(ROOT))
    return r.returncode, r.stdout + r.stderr


def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1

    if not SUMMARY.exists():
        print("找不到 coverage-summary.json，先跑 `cd apps/workbench && npm test`")
        return 1

    original = SUMMARY.read_text(encoding="utf-8")

    # 探针 1：把 lines.pct 改到基线以下（模拟「删了测试」）。
    try:
        data = json.loads(original)
        data["total"]["lines"]["pct"] = 40.0
        SUMMARY.write_text(json.dumps(data, ensure_ascii=False), encoding="utf-8")
        code, text = run()
        if code == 0:
            print("覆盖率降到 40% 仍然通过——基线守卫没在守：")
            print(text)
            return 1
        # 判据不能把基线值硬编码进来（2026-12-13 实测）：原来这里写死 "51.77"，
        # 于是把基线调到 52.95 之后这条测试必红——而它红的原因跟覆盖率无关，
        # 是判据自己过期了。改成「必须出现当前基线的值」，基线怎么改都成立。
        import re as _re
        baseline = _re.search(r"BASELINE_LINES_PCT\s*=\s*([0-9.]+)",
                              (ROOT / "tools" / "check_coverage_baseline.py").read_text(encoding="utf-8"))
        if not baseline:
            print("读不出检查脚本里的 BASELINE_LINES_PCT，判据无法核对：")
            return 1
        if "40.0" not in text or baseline.group(1) not in text:
            print(f"报红了但没说清下降前后两个数字（应含 40.0 与当前基线 {baseline.group(1)}）：")
            print(text)
            return 1
    finally:
        SUMMARY.write_text(original, encoding="utf-8")

    # 探针 2：删掉 summary（模拟没带 --coverage）。
    try:
        SUMMARY.unlink()
        code, text = run()
        if code == 0:
            print("没有覆盖率数据仍然通过——「没数据」被当成了「通过」：")
            print(text)
            return 1
        if "npm test" not in text:
            print("报红了但没给出修法（应提示跑 npm test）：")
            print(text)
            return 1
    finally:
        SUMMARY.write_text(original, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：覆盖率下降 / 没有数据，两条探针都报红并点名；恢复后绿")
    return 0


if __name__ == "__main__":
    sys.exit(main())
