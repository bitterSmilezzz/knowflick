#!/usr/bin/env python3
"""守住「动态 import 的外部包必须写进第三方声明」。

为什么需要：THIRD_PARTY_NOTICES.md 曾写"运行时依赖只有 React 家族"，但 MermaidBlock.tsx
用 `import("mermaid")` 动态加载 mermaid——它同样随包分发、在用户机器上执行。
这类包最容易被漏掉：它不是启动时加载的，看 vendor 清单看不到它，
而许可义务并不因此消失。

判据：前端生产代码（排除 *.test.*）里 `import("<包名>")` 的目标，
若不以 . 开头（即外部包），其包名必须出现在 THIRD_PARTY_NOTICES.md 里。

**证明什么**：所有延迟加载的外部包都在第三方声明中被提及。
**不能证明什么**：不证明声明里给出了正确的许可信息（那要人核对）；
不覆盖 `await import(变量)` 这类动态拼接。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

SRC = ROOT / "apps" / "workbench" / "src"
NOTICES = ROOT / "THIRD_PARTY_NOTICES.md"
DYN = re.compile(r'import\(\s*"([^"]+)"\s*\)')


def external_packages() -> set[str]:
    out: set[str] = set()
    for path in SRC.rglob("*"):
        if path.suffix not in {".ts", ".tsx"}:
            continue
        if ".test." in path.name:
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        for target in DYN.findall(text):
            if target.startswith(".") or target.startswith("/"):
                continue
            # 取作用域名或包名的第一段（@scope/name → @scope/name）
            parts = target.split("/")
            out.add("/".join(parts[:2]) if target.startswith("@") else parts[0])
    return out


def main() -> int:
    if not NOTICES.exists():
        emit("::error::找不到 THIRD_PARTY_NOTICES.md", file=sys.stderr)
        return 1
    notices = NOTICES.read_text(encoding="utf-8")
    # 空扫描必须报错：2026-12-10 实测把 apps/workbench/src 整个移走后，这个守卫
    # 仍打印「动态加载的外部包都有声明：0 个（无）」并退出 0——扫描根失效时那是恒绿。
    if not SRC.is_dir():
        emit(f"::error::找不到源码目录 {SRC.relative_to(ROOT)}——扫描根失效，这条守卫的「通过」没有意义",
             file=sys.stderr)
        return 1
    packages = sorted(external_packages())
    missing = [p for p in packages if p not in notices]
    if missing:
        for pkg in missing:
            emit(f"::error::动态 import 的外部包 {pkg} 没有写进 THIRD_PARTY_NOTICES.md——"
                 "它随包分发，许可义务不因为延迟加载而消失", file=sys.stderr)
        return 1
    emit(f"动态加载的外部包都有声明：{len(packages)} 个（{', '.join(packages) or '无'}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
