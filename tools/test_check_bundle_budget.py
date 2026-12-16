#!/usr/bin/env python3
"""check_bundle_budget.py 的分辨力自检：超预算/缺产物必须报红，合规产物通过。"""
import os
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_bundle_budget as checker  # noqa: E402


def main() -> int:
    failures = []
    with tempfile.TemporaryDirectory(prefix="kf-bundle-") as tmp:
        assets = Path(tmp)

        # 合规：极小入口与分块。
        (assets / "index-small.js").write_text("console.log('ok');\n", encoding="utf-8")
        (assets / "chunk-a.js").write_text("export const a = 1;\n", encoding="utf-8")
        stats, issues = checker.measure(assets)
        if issues or stats["entry"] != "index-small.js" or stats["files"] != 2:
            failures.append(f"合规产物被误报或统计不符：{stats} {issues}")

        # 缺入口：只有分块没有 index-*。
        for path in assets.glob("*.js"):
            path.unlink()
        (assets / "chunk-a.js").write_text("export const a = 1;\n", encoding="utf-8")
        _, issues = checker.measure(assets)
        if not any("index-*.js" in item for item in issues):
            failures.append(f"缺入口未被报出：{issues}")

        # 入口超预算：随机字节不可压缩，应超过 400 KiB。
        (assets / "chunk-a.js").unlink()
        (assets / "index-big.js").write_bytes(os.urandom(checker.ENTRY_BUDGET_GZIP + 4096))
        _, issues = checker.measure(assets)
        if not any("入口 bundle" in item for item in issues):
            failures.append(f"入口超预算未被报出：{issues}")

        # 总量超预算：合规入口 + 多个 1 MB 随机分块。
        (assets / "index-big.js").unlink()
        (assets / "index-ok.js").write_text("console.log('ok');\n", encoding="utf-8")
        for i in range(3):
            (assets / f"chunk-big-{i}.js").write_bytes(os.urandom(1024 * 1024))
        _, issues = checker.measure(assets)
        if not any("全部 JS" in item for item in issues):
            failures.append(f"总量超预算未被报出：{issues}")

        # 缺产物目录。
        _, issues = checker.measure(assets / "missing")
        if not any("缺少前端构建产物" in item for item in issues):
            failures.append(f"缺产物目录未被报出：{issues}")

    if failures:
        for item in failures:
            print("::error::" + item, file=sys.stderr)
        return 1
    print("包体预算自检通过：合规通过、缺入口/超入口/超总量/缺产物都会报红")
    return 0


if __name__ == "__main__":
    sys.exit(main())
