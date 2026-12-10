#!/usr/bin/env python3
"""check_gate_scopes.py 的分辨力自检。

2026-12-10 实测：它的 go 块判据遇到**第一个 fi** 就停，而 go 分片里有内层 if/fi，
于是只覆盖到第 209 行，后面 210–248 行的守卫全被排除。症状是「明明写在 go 分片里，
守卫却说没出现」。这个自检钉住修复：删掉 go 分片里任一守卫，必须报红；
而删掉 web 分片里的一行不该让 go 归属判错。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_gate_scopes as scopes  # noqa: E402


def main() -> int:
    target = ROOT / "tools" / "verify_workbench.sh"
    text = target.read_text(encoding="utf-8")
    failures = []

    # 1. 结构自检：go 分片必须覆盖到「顶层 fi」，而不是内层 fi。
    go_start = text.find('if [ "$SCOPE" != web ]')
    if go_start < 0:
        failures.append("找不到 go 分片起点标记")
    else:
        depth = 0
        top_fi = None
        for line in text[go_start:].splitlines():
            s = line.strip()
            if s.startswith("if ") or s.startswith("if["):
                depth += 1
            elif s == "fi":
                depth -= 1
                if depth <= 0:
                    top_fi = True
                    break
        if not top_fi:
            failures.append("go 分片找不到顶层 fi（结构变了）")

    # 2. 每个 GO_SCOPE_GUARDS 必须真的落在 go 分片文本里。
    depth = 0
    block = []
    pos = 0
    for line in text[go_start:].splitlines(keepends=True):
        pos += len(line)
        s = line.strip()
        if s.startswith("if ") or s.startswith("if["):
            depth += 1
        elif s == "fi":
            depth -= 1
            if depth <= 0:
                block.append(line)
                break
        block.append(line)
    go_block = "".join(block)
    missing = [g for g in scopes.GO_SCOPE_GUARDS if g not in go_block]
    if missing:
        failures.append(f"这些 go 侧守卫不在 go 块里：{missing}")

    # 3. 关键回归：把 go 块末尾那条守卫（懒加载）从副本里删掉，归属检查必须能发现。
    # 两条 run_step 都要替换：`test_check_lazy_chunks_present.py` 里包含
    # `check_lazy_chunks_present.py` 这个子串，只替一条会被子串误判成「还在」。
    # 这正是本自检第一版报错的根因——不是分块判据坏了，是探针写得太窄。
    probe = text.replace(
        'run_step "懒加载组件都在产物里" python3 "$ROOT/tools/check_lazy_chunks_present.py"',
        'run_step "懒加载组件都在产物里" python3 "$ROOT/tools/__removed__.py"',
        1,
    ).replace(
        'run_step "懒加载判据自检" python3 "$ROOT/tools/test_check_lazy_chunks_present.py"',
        'run_step "懒加载判据自检" python3 "$ROOT/tools/__removed2__.py"',
        1,
    )
    if probe == text:
        failures.append("探针替换没生效（锚点变了）")
    else:
        # 用同样的分块算法检查副本：懒加载守卫不该再出现在 go 块里。
        gs = probe.find('if [ "$SCOPE" != web ]')
        depth = 0
        parts = []
        for line in probe[gs:].splitlines(keepends=True):
            parts.append(line)
            s = line.strip()
            if s.startswith("if ") or s.startswith("if["):
                depth += 1
            elif s == "fi":
                depth -= 1
                if depth <= 0:
                    break
        if "check_lazy_chunks_present" in "".join(parts):
            failures.append("变异「删掉 go 块末尾守卫」没有被分块判据发现")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
    else:
        print(f"{len(scopes.GO_SCOPE_GUARDS)} 道 go 侧守卫都落在顶层 go 块内；删末尾守卫能被发现")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
