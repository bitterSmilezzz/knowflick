#!/usr/bin/env python3
"""前端「靠夹具才跑」的用例，其夹具变量必须在 CI 里有人设置。

为什么需要（2026-12-11 实测两次踩同一个坑）：
  · `test_verify_library_upgrade.py` 的夹具指向 .scratch 缓存，CI 上 9 条全跳过，
    而 unittest 照样打印 OK——那条门禁一直是假绿；
  · `hashParity.test.ts` / `goSystemBackup.test.ts` 用 `it.skipIf(!fixture)`，
    而 `KF_GO_HASH_FIXTURE`、`KF_GO_SYSTEM_BACKUP_FIXTURE` 在 CI 里**一次都没设置过**，
    于是它们从未在云端执行。
  两次都是「本地绿、云端绿、实际零覆盖」。这类问题靠人工巡检发现不了，
  因为它长得和正常通过一模一样。

判据：
  1. 扫 `apps/workbench/src/**/*.test.ts(x)` 里所有 `it.skipIf(...)`；
  2. 取出它依赖的环境变量名（`process.env.XXX` 或 `!fixture` 对应的赋值）；
  3. 该变量必须在 `.github/workflows/*.yml` 里出现过（有人会设它）；
     否则必须登记在 EXPEMPT_WITH_REASON 里，写清为什么它不需要在 CI 跑。

**证明什么**：不存在「因为 CI 从不设这个变量，所以这条用例从未执行」的静默零覆盖。
**不能证明什么**：
  · 不证明设了变量的那些用例真的通过（那由 vitest 自己负责）；
  · 不覆盖 Go 侧 `t.Skip`——那里 40 处多是「需要真实 IMAP/模型/设备」，
    本就不该在 CI 跑，硬要求会导致误报；
  · 不覆盖「变量设了但值不对」的情况。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

SRC = ROOT / "apps" / "workbench" / "src"
WORKFLOWS = ROOT / ".github" / "workflows"

# 允许不在 CI 运行的，必须写清理由。空字典是合法的——那时每条都必须能在 CI 找到变量。
EXEMPT_WITH_REASON: dict[str, str] = {}


def skip_variables(text: str) -> set[str]:
    """从一个测试文件里取出所有 it.skipIf 依赖的环境变量名。

    写法有三种（都在这份仓库里出现过）：
      it.skipIf(!process.env.KF_X)
      const fixture = process.env.KF_X; it.skipIf(!fixture)
      it.skipIf(!resolveFixture(process.env.KF_X))
    """
    found: set[str] = set()
    # 直接写在 skipIf 里的 process.env
    for match in re.finditer(r"it\.skipIf\(([^)]*)\)", text):
        for name in re.findall(r"process\.env\.([A-Z_][A-Z0-9_]*)", match.group(1)):
            found.add(name)
    # 先赋给局部变量、再 skipIf(!fixture) 的：把变量名映射回 process.env
    aliases: dict[str, str] = {}
    for match in re.finditer(r"(?:const|let|var)\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*process\.env\.([A-Z_][A-Z0-9_]*)", text):
        aliases[match.group(1)] = match.group(2)
    for match in re.finditer(r"it\.skipIf\(\s*!\s*([A-Za-z_][A-Za-z0-9_]*)\s*\)", text):
        name = match.group(1)
        if name in aliases:
            found.add(aliases[name])
    return found


def ci_variables() -> set[str]:
    """CI 工作流里出现过的所有 KF_* 变量名（出现即视为「有人会设它」）。"""
    names: set[str] = set()
    if not WORKFLOWS.is_dir():
        return names
    for path in sorted(WORKFLOWS.glob("*.yml")):
        names |= set(re.findall(r"KF_[A-Z0-9_]+", path.read_text(encoding="utf-8", errors="ignore")))
    return names


def main() -> int:
    if not SRC.is_dir():
        emit(f"::error::找不到前端源码目录 {SRC}", file=sys.stderr)
        return 1
    tests = sorted(list(SRC.rglob("*.test.ts")) + list(SRC.rglob("*.test.tsx")))
    if not tests:
        emit("::error::没有找到任何前端测试文件——扫描根可能失效了", file=sys.stderr)
        return 1
    ci = ci_variables()
    missing: list[tuple[str, str]] = []
    checked = 0
    for path in tests:
        text = path.read_text(encoding="utf-8", errors="ignore")
        if "it.skipIf" not in text:
            continue
        checked += 1
        for name in sorted(skip_variables(text)):
            if name in ci or name in EXEMPT_WITH_REASON:
                continue
            missing.append((path.relative_to(SRC).as_posix(), name))
    if missing:
        for file_name, name in missing:
            emit(f"::error::{file_name} 的 it.skipIf 依赖 {name}，但 CI 里从未设置过它"
                 f"——这条用例在云端是零覆盖。要么在 workflow 里设它，"
                 f"要么登记进 EXEMPT_WITH_REASON 并写清为什么不需要跑", file=sys.stderr)
        return 1
    emit(f"前端 {checked} 个含 it.skipIf 的测试文件，依赖的夹具变量都在 CI 里有设置"
         f"（或已登记豁免）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
