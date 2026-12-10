#!/usr/bin/env python3
"""守住「剪藏抓取不带 Cookie」这条对用户的承诺。

`PRIVACY.md` 写明剪藏「只发 GET，不带 Cookie」，这条靠的是 Go 的默认行为：
`http.Client` 不配 `Jar` 就不保存也不发送 Cookie。全仓当前确实没有 `CookieJar`（2026-12-09 实测）。

问题在于：这是**隐式的默认行为**，没有任何东西拦得住「有人为了记住登录态顺手加一个 Jar」——
那一刻起，用户点「从链接抓取正文」就会带着第三方站点的 Cookie 出去，而文档还在说不带。

判据：生产 Go 代码里不许出现 `cookiejar` 导入或 `Jar:` 字段赋值。

**证明什么**：没有配置 Cookie 容器。
**不能证明什么**：不证明运行时不发 Cookie（显式 `Header.Set("Cookie", ...)` 抓不到，
但那样的写法在代码评审里一眼可见，与本条不同）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

# 只扫生产代码：测试里用 cookiejar 造夹具是合理的，也影响不到用户。
JAR_PATTERNS = (
    re.compile(r'"net/http/cookiejar"'),
    re.compile(r"\bJar\s*:"),
)


def go_sources() -> list[Path]:
    out = []
    for path in (ROOT / "apps" / "workbench-go").rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        out.append(path)
    return out


def main() -> int:
    problems = []
    scanned = 0
    for path in go_sources():
        text = path.read_text(encoding="utf-8", errors="ignore")
        scanned += 1
        for pattern in JAR_PATTERNS:
            if pattern.search(text):
                problems.append(f"{path.relative_to(ROOT)} 出现 {pattern.pattern}")
                break
    if problems:
        for problem in problems:
            emit(f"::error::{problem}——PRIVACY.md 写明剪藏不带 Cookie，"
                 "配置 Cookie 容器会让它静默带上", file=sys.stderr)
        return 1
    if scanned == 0:
        emit("::error::扫描到 0 个生产 Go 文件——扫描根失效时这条会静默通过，按失败处理", file=sys.stderr)
        return 1
    emit(f"剪藏不带 Cookie 成立：扫描 {scanned} 个生产 Go 文件，没有 CookieJar 或 Jar 字段")
    return 0


if __name__ == "__main__":
    sys.exit(main())
