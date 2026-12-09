#!/usr/bin/env python3
"""全量冒烟脚本不许「静默少跑」还报绿。

为什么需要（2026-12-09 实测）：`tools/run_all_smokes.sh` 曾有三处让门禁显示绿而实际没验：
  ① 缺 `agent-browser` → 打印一行 SKIP，`exit 0`；
  ② 缺运行中的 Vite → 同样 `exit 0`（**一套都没跑也算通过**）；
  ③ `SUITES` 里的脚本不存在 → `continue`，不影响退出码，且套数从不核对。
然后我把「19 套浏览器冒烟全绿」写进证据表——那时它可能一套都没跑。

判据（三条都要成立）：
  1. 脚本里不出现「缺环境就 exit 0」的写法：SKIP 必须走 allow_skip（默认 exit 1）；
  2. 缺脚本要记失败（出现 `[ ! -f "$script" ]` 且同一分支里有 `failed=1`）；
  3. 结尾核对「清单套数 == 实际跑过套数」。

**证明什么**：这三类静默少跑的结构被挡住了。
**不能证明什么**：不证明每套冒烟本身有效——那由各自的断言与云端 job 负责；
也不覆盖「某套自己 SKIP 却被算成通过」（真机专有两套的计数是脚本里单独处理的）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

SCRIPT = ROOT / "tools" / "run_all_smokes.sh"


def main() -> int:
    if not SCRIPT.exists():
        emit(f"::error::找不到 {SCRIPT}", file=sys.stderr)
        return 1
    text = SCRIPT.read_text(encoding="utf-8")
    problems = []

    # ① 缺环境不能 exit 0
    if "allow_skip" not in text:
        problems.append("没有 allow_skip：缺 agent-browser / Vite 时会静默 exit 0")
    # 逐行看缺环境那段：出现裸 exit 0 且同段没有 allow_skip 调用，就是回退。
    lines = text.splitlines()
    for i, line in enumerate(lines):
        if "command -v agent-browser" in line or "vite_up" in line:
            block = chr(10).join(lines[i:i + 6])
            if "exit 0" in block and "allow_skip" not in block:
                problems.append(f"第 {i + 1} 行起的缺环境分支里仍有裸 exit 0（应改走 allow_skip）")
                break

    # ② 缺脚本要记失败
    if 'echo "::error::清单里的 $script 不存在' not in text:
        problems.append("缺脚本没有报 ::error::（continue 等于静默少跑）")

    # ③ 套数要核对
    if "expected" not in text or '"$ran" -ne "$expected"' not in text:
        problems.append("结尾没有核对「清单套数 == 实际跑过套数」")

    # ④ 整个 tools/ 下不许再有「打印 SKIP 之后走 exit 0」的写法：
    #    那是「没验却说通过」的通用形态，run_all_smokes.sh 只是其中一例。
    #    正确处理是 exit 1（失败）或 exit 2（通过但含跳过），两者都非 0。
    for path in sorted((ROOT / "tools").glob("*.sh")):
        lines = path.read_text(encoding="utf-8", errors="ignore").splitlines()
        for i, line in enumerate(lines):
            if "SKIP" not in line and "跳过" not in line:
                continue
            if line.lstrip().startswith("#"):
                continue
            window = chr(10).join(lines[i:i + 7])
            if re.search(r"^\s*exit 0\s*$|;\s*exit 0\b", window, re.M):
                if not re.search(r"^\s*exit (1|2|3)\s*$|;\s*exit (1|2|3)\b", window, re.M):
                    problems.append(f"{path.name} 第 {i + 1} 行：打印 SKIP 后走 exit 0（没验却说通过）")
                    break
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    emit("全量冒烟脚本不会静默少跑：缺环境默认失败、缺脚本报错、套数有核对；"
         "另扫过 tools/ 下全部 .sh，没有「打印 SKIP 后走 exit 0」的写法")
    return 0


if __name__ == "__main__":
    sys.exit(main())
