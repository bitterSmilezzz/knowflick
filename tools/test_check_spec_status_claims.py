#!/usr/bin/env python3
"""check_spec_status_claims.py 的分辨力自检。

必须先证明「守卫真的会红」——本守卫修好后在当前仓库里「核了 0 份」，
一个恒绿的守卫看起来完全一样。所以两个变异 + 一个反例都不能省。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_spec_status_claims as checker  # noqa: E402

PROBE = checker.SPECS / "_probe_spec.md"


def run_guard() -> int:
    issues, _ = checker.problems()
    return 1 if issues else 0


CASES = {
    "整体否定 + 已实现主题": "# 探针\n\n> **状态**：代码里除已有基础外**都还没有做**。\n\n## 1. P9-1 属性系统\n",
    "尚未实现 + 已实现主题": "# 探针\n\n> **状态**：本批**尚未实现**。\n\n## 1. P9-2 视图\n",
    "尚未开工 + 已实现主题": "# 探针\n\n## 1. P9-3 标签\n\n**尚未开工**（整体）。\n",
}

# 反例：整体否定但主题在代码里没有线索——不该报红。
CONTROL = "# 探针\n\n> **状态**：本批**尚未实现**。\n\n## 1. P9-9 火星殖民\n"


def main() -> int:
    failures = []
    if PROBE.exists():
        failures.append(f"临时文件已存在，拒绝覆盖：{PROBE}")
    else:
        try:
            for name, body in CASES.items():
                PROBE.write_text(body, encoding="utf-8")
                if run_guard() == 0:
                    failures.append(f"变异「{name}」没有被抓到（守卫形同虚设）")
                PROBE.unlink()
            PROBE.write_text(CONTROL, encoding="utf-8")
            if run_guard() != 0:
                failures.append("反例被误报：主题在代码里没有线索时不该判红")
            PROBE.unlink()
        finally:
            if PROBE.exists():
                PROBE.unlink()
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"三个变异全部被抓到（{len(CASES)} 项），反例不误报，无残留探针")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
