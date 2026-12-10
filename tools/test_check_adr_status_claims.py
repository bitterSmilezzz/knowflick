#!/usr/bin/env python3
"""check_adr_status_claims.py 的分辨力自检。

本会话已经修过多次「守卫看起来在守、其实永远绿」。这个守卫的第一版还有一次真实误报
（把「同步通道加密未开工」——一句对的事实——判成口径矛盾），所以三个变异与一个反例都必须钉住。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_adr_status_claims as checker  # noqa: E402

TARGET = ROOT / "docs" / "adr_status_probe_tmp.md"

CASES = {
    # 必须报红的三类：把已定案的 ADR 说成仍然没定。
    "说成待批准": "ADR-0043 仍待批准，P3-3 不开工。",
    "说成尚未被接受": "ADR-0043 尚未被接受，内部 e2ee 未做任何改动。",
    "ADR 紧邻未开工": "ADR-0043 未开工。",
}


def run_guard() -> int:
    issues, _ = checker.problems()
    return 1 if issues else 0


def main() -> int:
    failures = []
    if TARGET.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{TARGET}")
    else:
        try:
            if run_guard() != 0:
                failures.append("基线不干净：修好之后的文档应当无问题")
            for name, body in CASES.items():
                TARGET.write_text(f"# 探针\n\n{body}\n", encoding="utf-8")
                # 探针故意放在 docs/ 下但不属于 adr/，模拟真实被检查的文档。
                if run_guard() == 0:
                    failures.append(f"变异「{name}」没有被抓到（守卫形同虚设）")
                TARGET.unlink()
            # 反例：说「功能没做完」但不是「ADR 没定」——不能报红，否则会逼人删掉正确的话。
            TARGET.write_text(
                "# 探针\n\nADR-0043 已接受并实现，但同步通道加密未开工。\n", encoding="utf-8"
            )
            if run_guard() != 0:
                failures.append("反例被误报：把「功能未开工」当成了「ADR 未定案」")
            TARGET.unlink()
        finally:
            if TARGET.exists():
                TARGET.unlink()
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"三个变异全部被抓到（{len(CASES)} 项），反例不误报，基线干净")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
