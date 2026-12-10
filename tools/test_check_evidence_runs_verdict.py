#!/usr/bin/env python3
"""check_evidence_runs.py 的「声称绿而实际红」判据自检。

2026-12-10 实测两件事，两个都要钉住：
  1. 判据第一版用全文匹配（全绿|通过|success），把八行**诚实的失败记录**全误报
     （那些行写着「**失败（真实红灯）**：……不是通过也不是失败」）。所以要有反例：
     如实记录失败的行绝不能被当成假绿。
  2. 反过来，真正写错的（声称全绿但 run 是 failure）必须抓到（变异）。

这组用例不碰网络：audit 的依赖全部注入。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_evidence_runs as checker  # noqa: E402

SHA = "abcdef12"
FULL = "abcdef12" + "0" * 32
RUN = 123456


def heads(conclusion: str) -> dict:
    return {str(RUN): {"headSha": FULL, "conclusion": conclusion}}


def audit_with(claim_line: str, conclusion: str):
    entries = [(SHA, str(RUN), 7, str(RUN))]
    claims = {7: f"| `{SHA}` | [1](https://github.com/x/actions/runs/{RUN}) | {claim_line} |"}
    return checker.audit(entries, heads(conclusion), lambda s: FULL, lambda s, h: True, claims)


def main() -> int:
    failures = []

    # 变异：声称全绿，而 run 是 failure / cancelled → 必须报「声称绿而实际红」。
    for conclusion in ("failure", "cancelled"):
        result = audit_with("**四项全绿**（守卫改动之后）", conclusion)
        wrongly = result[4]
        if not wrongly:
            failures.append(f"声称全绿但 run={conclusion} 没有被抓到（守卫形同虚设）")

    # 反例 1：如实写失败，run 也是 failure → 不该报假绿。
    for claim in ("**失败**：`presign_s3_url.py` 裸 print 中文",
                  "**失败（真实红灯）**：前端守卫报 21 vs 22",
                  "**被取消（`cancelled`），不是通过也不是失败**：我又 dispatch 了一轮",
                  "第六十轮**浏览器冒烟失败**（真实红灯，不是取消也不是通过）"):
        result = audit_with(claim, "failure")
        if result[4]:
            failures.append(f"如实记录失败的行被误判成假绿：{claim[:24]}…")

    # 反例 2：声称全绿且 run 真是 success → 不该报。
    result = audit_with("**四项全绿**", "success")
    if result[4]:
        failures.append("声称全绿且 run 确实 success，仍被报错")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print("声称绿+实际红（failure/cancelled）都能抓到；四类如实失败记录与真绿都不误报")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
