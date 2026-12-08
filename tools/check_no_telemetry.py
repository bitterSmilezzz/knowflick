#!/usr/bin/env python3
"""守住「不内置遥测」这条声明：只查**硬编码的固定上报端点**。

为什么要守：`PRIVACY.md` 对用户承诺「不内置遥测、崩溃上报、广告或账号登录」。
这句话一旦悄悄失效（有人为了排查加了一行上报），**没有任何测试会红**——
用户也看不出来，因为应用本来就在联网（模型、IMAP、WebDAV 都是用户自己配的）。

**两版判据都不理想，都值得记下来**：

1. 第一版扫描所有出现过的绝对 URL，报出 7 项——全是测试里的站点样例
   （`v2ex.com`、`bilibili.com`）与 XML 命名空间（`www.w3.org`）。满屏误报的守卫
   等于没有守卫：它会被习惯性忽略，真出事那次也一样。
2. 第二版只认「请求调用 + 字面量 URL」，实测在本仓命中 **0 处**——因为真实调用全是
   `http.NewRequestWithContext(ctx, method, target.String(), nil)` 与 `fetch(endpoint, ...)`，
   **目标都是变量**。所以它对「悄悄加一个遥测端点」这件事其实是盲的。

这条工具真正的用途因此要缩小到它做得到的事：**防止硬编码的固定上报端点被加进来**
（`http.Post("https://telemetry.example/x")` 这类写法会被抓到），并在扫到 0 处时
**如实说明「本次没有可比对的字面量」**，而不是把它当成「已证明无遥测」。

**证明什么**：生产代码里没有硬编码到名单外的固定上报端点。

**不能证明什么**：动态拼接的报告地址、依赖库内部的自发请求、流量层面的任何事。
要真正证明「不联网」，得靠运行时抓包或代理审计——不在本工具范围内。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

GO_ROOTS = ("apps/workbench-go",)
WEB_ROOT = "apps/workbench/src"

# 允许的字面量目的地：都是用户自己在设置里填的，或文档列明的公共端点。
ALLOWED_HOSTS = {
    "127.0.0.1",      # 本机模型 / 中转
    "localhost",
    "example.test",   # 夹具占位
}

# Go 里"发起请求"的调用前缀。用 startswith 而不是正则：
# 这段代码要跨平台可读，正则里的引号与反斜杠转义层数很容易写错（第一版就写错了）。
GO_CALL_MARKERS = (
    "http.NewRequest(",
    "http.NewRequestWithContext(",
    "http.Get(",
    "http.Post(",
    "http.Head(",
)
# 前端同样用标记法。
WEB_CALL_MARKERS = ("fetch(", "sendBeacon(")

URL_START = re.compile(r"https?://([A-Za-z0-9_.:\[\]-]+)")


def host_of(text: str, start: int) -> str | None:
    """在调用位置之后找第一个字面量 URL，取出主机；找不到就 None。"""
    window = text[start:start + 400]
    match = URL_START.search(window)
    if not match:
        return None
    host = match.group(1).split(":")[0]
    if not host or "$" in host or "{" in host:
        return None
    return host


def scan() -> list[tuple[str, str, int]]:
    """返回 (文件, 目的地, 出现次数)。只看请求调用附近的字面量 URL。"""
    hits: list[tuple[str, str, int]] = []
    for root in GO_ROOTS:
        for path in (ROOT / root).rglob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            text = path.read_text(encoding="utf-8", errors="ignore")
            for marker in GO_CALL_MARKERS:
                pos = text.find(marker)
                while pos != -1:
                    host = host_of(text, pos + len(marker))
                    if host:
                        hits.append((str(path.relative_to(ROOT)), host, pos))
                    pos = text.find(marker, pos + 1)
    web = ROOT / WEB_ROOT
    if web.exists():
        for path in web.rglob("*"):
            if path.suffix not in {".ts", ".tsx"}:
                continue
            if path.name.endswith((".test.ts", ".test.tsx")):
                continue
            text = path.read_text(encoding="utf-8", errors="ignore")
            for marker in WEB_CALL_MARKERS:
                pos = text.find(marker)
                while pos != -1:
                    host = host_of(text, pos + len(marker))
                    if host:
                        hits.append((str(path.relative_to(ROOT)), host, pos))
                    pos = text.find(marker, pos + 1)
    return hits


def main() -> int:
    hits = scan()
    unexpected = [hit for hit in hits if hit[1] not in ALLOWED_HOSTS]
    if unexpected:
        for file, host, _ in unexpected:
            emit(f"::error::生产代码发起请求到名单外目的地 {host}：{file}", file=sys.stderr)
        emit("若这是有意新增的联网场景，请先在 docs/PRIVACY.md 列明，再加入允许清单。",
             file=sys.stderr)
        return 1
    hosts = sorted({hit[1] for hit in hits})
    joined = ", ".join(hosts) if hosts else "无"
    if not hits:
        # 0 命中不等于"已证明无遥测"：本仓真实调用全是变量目标，这条工具本来就看不到。
        # 说成"声明成立"就是拿空证据支撑宽结论。
        emit("没有可比对的字面量端点：本仓请求目标都是变量，这条工具查不到它们，"
             "**不能**据此认为已证明无遥测")
        return 0
    emit(f"没有硬编码的名单外上报端点：扫到 {len(hits)} 处字面量目的地，都在允许清单内（{joined}）")
    emit("这条只认字面量：动态拼接的目标看不到，也不做流量审计")
    return 0


if __name__ == "__main__":
    sys.exit(main())
