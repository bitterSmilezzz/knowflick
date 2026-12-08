#!/usr/bin/env python3
"""守住「门禁分片的归属」：守 Go 代码的检查必须在 go 分片里跑。

为什么需要：这条规律我犯过两次。`check_go_error_messages.py` 当初只挂在 web 分片，
于是「只改 Go 代码、只跑 go 分片」时漏检，直到云端 web job 才被拦下；
后来 `check_backup_no_walk.py` 与 `check_no_telemetry.py` 又犯了同一件事——
我把它们放进 web 分片，而它们扫的正是 Go 代码。

**放错分片不会报错，只会静默不执行**，比检查本身写错更难发现：
本地全量跑（`all`）时它照样执行，所以「本机绿」证明不了分片正确。

判据：这些「守 Go 代码」的脚本，必须出现在 `verify_workbench.sh` 的
`if [ "$SCOPE" != web ]` 块内（即 go 分片）。

**证明什么**：给定的 Go 侧守卫确实挂在 go 分片里。
**不能证明什么**：不证明它们也在 all 分片执行（那不是本意）；
不覆盖将来新增、但没登记进本清单的守卫——新加守卫时要记得同时加到这里。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

SCRIPT = ROOT / "tools" / "verify_workbench.sh"
# 守 Go 代码的守卫：它们扫 .go 文件，必须能在 go 分片里拦住。
GO_SCOPE_GUARDS = (
    "check_go_error_messages.py",
    "check_backup_no_walk.py",
    "check_no_telemetry.py",
    "check_no_cookie_jar.py",
)


def main() -> int:
    text = SCRIPT.read_text(encoding="utf-8")
    # go 分片是从 `if [ "$SCOPE" != web ]` 到同级的 fi；范围取到 web 分片起点为止。
    web_marker = 'if [ "$SCOPE" != go ]'
    start = text.find('if [ "$SCOPE" != web ]')
    end = text.find(web_marker, start) if start >= 0 else -1
    if start < 0 or end < 0:
        emit("::error::在 verify_workbench.sh 里找不到 go / web 分片的边界标记",
             file=sys.stderr)
        return 1
    go_block = text[start:end]
    problems = []
    for guard in GO_SCOPE_GUARDS:
        if guard not in go_block:
            problems.append(f"{guard} 没有出现在 go 分片里")
    if problems:
        for problem in problems:
            emit(f"::error::{problem}——它守的是 Go 代码，只跑 go 分片时必须能拦住",
                 file=sys.stderr)
        return 1
    emit(f"分片归属正确：{len(GO_SCOPE_GUARDS)} 道 Go 侧守卫都在 go 分片里"
         f"（{', '.join(GO_SCOPE_GUARDS)}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
