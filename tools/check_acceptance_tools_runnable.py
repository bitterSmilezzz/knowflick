#!/usr/bin/env python3
"""验收索引里列的每个工具都必须「结构上可运行」。

为什么需要（2026-12-10）：`check_acceptance_index.py` 只核对**文件是否存在**，
不核对工具本身是否还能跑。索引里有一批工具（`verify_single_instance_macos.sh`、
`verify_sync_encryption_crossproc.sh`、`verify_s3_presigned.sh` …）不在门禁里，
只能本机手动跑——它们一旦坏掉（语法错、可执行位丢失、解释器不存在），
要等到发版前有人照着索引去跑才发现，而那时已经是最贵的时候。

判据（只做静态、可离线、不执行被检查的脚本）：
  · `.sh`：`bash -n` 语法通过，且有可执行位（索引里写的就是可执行命令）；
  · `.py`：`py_compile` 通过（不 import、不跑 main，避免副作用）；
  · `.mjs`：`node --check` 通过；
  · `.swift`：只查文件存在与 shebang/编译入口说明，不做 swiftc（太慢且要工具链）；
  · 其它扩展名：跳过并计数，不静默通过。

**证明什么**：索引里点名的工具不是损坏文件。
**不能证明什么**：不证明它们跑得出正确结论（那要真跑，多数还需要外部条件）；
不覆盖运行时依赖缺失（那是跑起来才暴露的）。
"""
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

INDEX = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"
TOOL_REF_RE = __import__("re").compile(r"tools/[A-Za-z0-9_./-]+\.(?:py|sh|mjs|swift)")


def run(cmd: list[str]) -> tuple[int, str]:
    # 不带 text=True：云端 windows_console 用例会在 cp1252 控制台下跑工具脚本，
    # 解码中文输出会抛 UnicodeDecodeError（本仓已踩过）。只看退出码。
    proc = subprocess.run(cmd, capture_output=True, cwd=str(ROOT))
    return proc.returncode, (proc.stdout or b"").decode("utf-8", "ignore") + (proc.stderr or b"").decode("utf-8", "ignore")


def problems() -> tuple[list[str], dict[str, int]]:
    issues: list[str] = []
    stats = {"sh": 0, "py": 0, "mjs": 0, "swift": 0, "skipped": 0}
    refs = sorted(set(TOOL_REF_RE.findall(INDEX.read_text(encoding="utf-8", errors="ignore"))))
    if not refs:
        return ["索引里没有列出任何可运行工具"], stats
    for ref in refs:
        path = ROOT / ref
        if not path.exists():
            issues.append(f"{ref} 不存在（索引指向了不存在的工具）")
            continue
        suffix = path.suffix
        if suffix == ".sh":
            stats["sh"] += 1
            rc, out = run(["bash", "-n", str(path)])
            if rc != 0:
                issues.append(f"{ref} 语法检查失败（bash -n rc={rc}）：{out.strip()[:120]}")
            if not path.stat().st_mode & 0o111:
                issues.append(f"{ref} 没有可执行位——索引里写的是可执行命令，照抄会报 Permission denied")
        elif suffix == ".py":
            stats["py"] += 1
            rc, out = run([sys.executable, "-m", "py_compile", str(path)])
            if rc != 0:
                issues.append(f"{ref} 编译失败（py_compile rc={rc}）：{out.strip()[:120]}")
        elif suffix == ".mjs":
            stats["mjs"] += 1
            rc, out = run(["node", "--check", str(path)])
            if rc != 0:
                issues.append(f"{ref} 语法检查失败（node --check rc={rc}）：{out.strip()[:120]}")
        elif suffix == ".swift":
            stats["swift"] += 1
            # swiftc 太慢（且需要工具链），这里只确认它读起来像个可编译入口。
            text = path.read_text(encoding="utf-8", errors="ignore")
            if "import " not in text or "func " not in text:
                issues.append(f"{ref} 看起来不像 Swift 源文件（缺 import / func）")
        else:
            stats["skipped"] += 1
    return issues, stats


def main() -> int:
    issues, stats = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    skipped = f"，跳过 {stats['skipped']} 个未知类型" if stats["skipped"] else ""
    emit(
        f"验收索引里 {stats['sh']} 个 shell、{stats['py']} 个 python、"
        f"{stats['mjs']} 个 node 脚本、{stats['swift']} 个 swift 源都可运行{skipped}"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
