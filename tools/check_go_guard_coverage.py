#!/usr/bin/env python3
"""守住「读 Go 的守卫必须有归属结论」——要么在 go 分片，要么写明为什么不在。

为什么需要：分片归属这件事我已经犯过四次（2026-12-09）。前三次靠"想一想"去查，
每次都只找到一部分；第四次改用脚本枚举「哪些 check_*.py 真的读 apps/workbench-go」，
立刻又找出漏掉的两道。**靠印象检查自己是不可靠的**，所以把枚举固化成守卫。

判据：每个在源码里出现 `apps/workbench-go` 的 check_*.py，必须满足其一：
  · 出现在 GO_SCOPE_GUARDS（即必须在 go 分片里跑）；
  · 或出现在 NOT_GO_SCOPE（并附原因，说明它由什么触发、为什么不归 go 分片）。
两者都不在就报红并点名——新增守卫忘了登记时，这里会立刻拦住。

**证明什么**：所有读 Go 的守卫都有明确的归属结论（在分片里，或有书面排除理由）。

**不能证明什么**：不判断排除理由写得对不对（那要靠人读）；
不覆盖"读 Go 但用的是变量拼出的路径"（枚举只看字面量）。
"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402
import check_gate_scopes as scopes  # noqa: E402

# 读 Go、但不归 go 分片：每条都要写触发条件，否则以后没人知道为什么排除。
NOT_GO_SCOPE = {
    "check_capability_reality.py": "文档声称 vs 实现存在——由文档改动触发",
    "check_clip_parity.py": "Kotlin ↔ TypeScript 剪藏规则表——由 shared/clip 改动触发",
    "check_doc_consistency.py": "文档与门禁文案一致——由文档改动触发",
    "check_doc_paths.py": "文档引用的仓库路径存在——由文档改动触发",
}


def reads_go(path: Path) -> bool:
    return "apps/workbench-go" in path.read_text(encoding="utf-8", errors="ignore")


def main() -> int:
    listed = set(scopes.GO_SCOPE_GUARDS)
    excluded = set(NOT_GO_SCOPE)
    # 排除自身：本文件也含 "apps/workbench-go" 字面量，它不是被检查的对象。
    readers = sorted(p.name for p in (ROOT / "tools").glob("check_*.py")
                     if p.name != Path(__file__).name and reads_go(p))
    problems = [name for name in readers if name not in listed and name not in excluded]
    if problems:
        for name in problems:
            emit(f"::error::{name} 读 Go 代码，但既不在 GO_SCOPE_GUARDS 也不在 NOT_GO_SCOPE——"
                 "请决定它该在哪个分片跑，并写进对应清单", file=sys.stderr)
        return 1
    # 计数口径：分母是「读 Go 的守卫」，分子只数读 Go 且在清单里的那些——
    # 第一版用了 len(listed)，把「在清单里但不读 Go」的也数进去，10+4 会大于 13。
    in_scope = [n for n in readers if n in listed]
    excluded_readers = [n for n in readers if n in excluded]
    emit(f"归属结论完整：{len(readers)} 道读 Go 的守卫——"
         f"{len(in_scope)} 道在 go 分片、{len(excluded_readers)} 道有书面排除理由")
    orphans = sorted(listed - set(readers))
    if orphans:
        emit(f"注意：{', '.join(orphans)} 在 GO_SCOPE_GUARDS 里，但没有出现 'apps/workbench-go' 字面量"
             "（可能用相对路径或已改名）——不影响判定，但清单该跟着更新")
    return 0


if __name__ == "__main__":
    sys.exit(main())
