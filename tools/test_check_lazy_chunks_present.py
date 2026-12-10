#!/usr/bin/env python3
"""check_lazy_chunks_present.py 的分辨力自检。

它现在报「9 个组件全都搜得到」——恒绿与正常在输出上一样，
所以必须证明：组件名在产物里不存在时会红。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_lazy_chunks_present as checker  # noqa: E402

PROBE_DIST = ROOT / "apps" / "_probe_dist"


def main() -> int:
    failures = []
    if not checker.DIST_ASSETS.is_dir():
        print("跳过：没有构建产物，先打包再来核")
        return 0
    entries, unparsed = checker.component_names()
    if unparsed:
        failures.append(f"有 {unparsed} 个懒加载形态解析不出来——判据覆盖不全")

    real_assets = checker.DIST_ASSETS
    if PROBE_DIST.exists():
        failures.append(f"临时目录已存在，拒绝覆盖：{PROBE_DIST}")
    else:
        try:
            # 变异 1：把产物目录换成一个**只有无关内容**的目录，所有组件都该搜不到。
            PROBE_DIST.mkdir(parents=True)
            (PROBE_DIST / "empty.js").write_text("var unrelated = 1;\n", encoding="utf-8")
            checker.DIST_ASSETS = PROBE_DIST
            issues, checked, _ = checker.problems()
            if not issues:
                failures.append("变异「产物里没有任何组件」没有被抓到（守卫形同虚设）")
            if checked != len(entries):
                failures.append(f"检查数不符：期望 {len(entries)}，实际 {checked}")

            # 变异 2：只留一个组件名，其余仍该报红。
            (PROBE_DIST / "empty.js").write_text(
                "var QuizView = function(){};\n", encoding="utf-8"
            )
            issues2, _, _ = checker.problems()
            if len(issues2) != len(entries) - 1:
                failures.append(
                    f"变异「只留一个组件」应报 {len(entries) - 1} 条，实际 {len(issues2)} 条"
                )
        finally:
            checker.DIST_ASSETS = real_assets
            if PROBE_DIST.exists():
                import shutil
                shutil.rmtree(PROBE_DIST)
    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"两个变异都被抓到（{len(entries)} 个组件），基线干净，探针已清")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
