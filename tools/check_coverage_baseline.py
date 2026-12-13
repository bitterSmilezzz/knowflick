#!/usr/bin/env python3
"""守「前端覆盖率不低于基线」。

为什么需要这条：§2.5 的实测证据里写着「vite 无 coverage 配置」——，
1337 条用例跑得再快，也没人知道覆盖了哪些行。2026-12-04 配上之后第一次有了数字：
  Lines 51.77%（6421/12402）、Statements 49.7%、Branches 50.34%、Functions 39.21%。

**为什么不设阈值**：一上手就写 thresholds 会让存量不足的部分永远红，最后被关掉——那等于没有。
这里守的是**基线**：数字不许比登记值下降。想要它上升就得改代码去测，而不是改阈值。

口径（宁可漏报也不误报）：
  · 只比 Lines（最稳的那一项），不比 Functions/Branches——后两者会因重构小幅波动；
  · 容差 0.1 个百分点：浮点与执行顺序会带来微小抖动，容差过小会误报；
  · 找不到 coverage-summary.json 时如实报错（说明 npm test 没带 --coverage 或没跑），
    不把「没数据」当「通过」。
"""

import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SUMMARY = ROOT / "apps" / "workbench" / "coverage" / "coverage-summary.json"

# 2026-12-04 首次配置 coverage 时的实测基线（Lines 百分比）。
# 上升了就把它调高；下降说明有人删了测试或加了没测的代码——两种情况都该看。
#
# 2026-12-13 上调 51.77 → 52.95：守卫自己提示「已高于基线 1.18pt，可以把
# BASELINE_LINES_PCT 调到 52.95 锁定成果」。不锁的话，覆盖回落到 51.77% 时
# 没人会察觉——那 1.18pt 就白涨了。数字当场重跑两次一致（52.95）。
# 容差 0.1 仍在，所以实际闸门是「低于 52.9% 才红」。
#
# 同日再上调 → 53：给 store.ts 的 completeChat 浏览器分支补了 9 条测试
# （请求头按服务商分化、超时与跨域分别提示、两种响应格式、错误原文脱敏），
# store.ts 行覆盖 13.93% → 16.39%，总覆盖 52.95% → 53%。
BASELINE_LINES_PCT = 53
# 浮点与执行顺序的微小抖动，不要因为 0.01 就红。
TOLERANCE_PCT = 0.1


def main() -> int:
    try:
        sys.path.insert(0, str(ROOT / "tools"))
        from windows_console import emit
    except ImportError:
        def emit(msg: str, *args, **kwargs) -> None:
            print(msg, *args, **kwargs)

    if not SUMMARY.exists():
        emit("找不到 " + str(SUMMARY.relative_to(ROOT)) + "——前端覆盖率没生成：")
        emit("  修法：跑 `cd apps/workbench && npm test`（它的 test 脚本已带 --coverage）")
        emit("  不把「没有数据」当成「通过」——这正是覆盖率配置缺失时的状态。")
        return 1

    data = json.loads(SUMMARY.read_text(encoding="utf-8"))
    total = data.get("total", {})
    lines = total.get("lines", {})
    pct = lines.get("pct")
    if pct is None:
        emit("coverage-summary.json 里读不出 total.lines.pct——格式变了，先修守卫")
        return 1

    if pct + TOLERANCE_PCT < BASELINE_LINES_PCT:
        emit(f"前端行覆盖率下降到 {pct}%，低于基线 {BASELINE_LINES_PCT}%（容差 {TOLERANCE_PCT}）：")
        emit(f"  已覆盖 {lines.get('covered')} / {lines.get('total')} 行")
        emit("  修法：补测试让数字回来；若确实降不下来，说明基线要重定——但那要先问所有者，不是自己改。")
        return 1

    delta = pct - BASELINE_LINES_PCT
    emit(
        f"前端行覆盖率 {pct}%（基线 {BASELINE_LINES_PCT}%，"
        + ("+" if delta >= 0 else "") + f"{delta:.2f}pt）："
        f"{lines.get('covered')}/{lines.get('total')} 行"
    )
    if delta > 1:
        emit(f"  提示：已高于基线 {delta:.2f}pt，可以把 BASELINE_LINES_PCT 调到 {pct} 锁定成果。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
