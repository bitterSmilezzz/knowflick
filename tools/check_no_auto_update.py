#!/usr/bin/env python3
"""守住 `docs/PRIVACY.md` 里那几条**否定式承诺**的结构部分。

为什么需要：隐私页承诺「不内置遥测、崩溃上报、广告或账号登录」，且「更新也是手动，
没有自动更新器」。这些句子一旦悄悄失效，没有任何测试会红——用户也看不出来。
`check_no_telemetry.py` 只查硬编码上报端点，**不覆盖自动更新器**（Sparkle / SUFeedURL 之类）。

这条只做结构检查（不联网、不启动应用）：
  · 打包配置（Info.plist / plist 模板）里没有 `SUFeedURL` 等更新器 feed 键；
  · 生产代码里没有 Sparkle 一类自动更新依赖；
  · 源码里没有广告 SDK 的典型标识。

**证明什么**：仓库里没有把自动更新器或广告 SDK 接进来的痕迹。
**不能证明什么**：动态引入（运行时加载的插件）、依赖库内部行为、流量层面；
也不能证明「永远不会有」——它是每次提交的静态关口，不是终局证明。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 打包配置里出现即意味着「接了更新 feed」。
UPDATE_KEYS = ("SUFeedURL", "SUUpdateGroupIdentifier", "SUScheduledCheckInterval")

# 自动更新依赖的典型包名/框架名。
UPDATE_LIBS = ("Sparkle", "Sparkle.framework", "Squirrel", "electron-updater", "autoUpdater")

# 广告 SDK 的典型标识（本仓是本地优先应用，出现任何一个都该有人解释）。
AD_SDKS = ("AdMob", "GoogleMobileAds", "FacebookAudienceNetwork", "UnityAds")

SCAN_SUFFIXES = {".go", ".ts", ".tsx", ".mts", ".json", ".plist", ".toml", ".yaml", ".yml", ".sh", ".md"}
SCAN_ROOTS = ("apps/workbench-go", "apps/workbench/src", "apps/workbench/go-preview",
              "apps/workbench/package.json", "packaging")
# 文档与守卫自身会提到这些名字（说明「我们不用它」），不算接入。
SKIP_DIRS = {".scratch", "node_modules", "dist", "assets"}


def source_files():
    for root in SCAN_ROOTS:
        path = ROOT / root
        if path.is_file():
            yield path
            continue
        if not path.is_dir():
            continue
        for candidate in path.rglob("*"):
            if not candidate.is_file() or candidate.suffix not in SCAN_SUFFIXES:
                continue
            if any(part in SKIP_DIRS for part in candidate.parts):
                continue
            yield candidate


def problems() -> list[str]:
    issues = []
    for path in source_files():
        # 允许把扫描根指到仓库外（反向测试要喂临时文件）；算不出相对路径就用绝对路径。
        try:
            relative = path.relative_to(ROOT)
        except ValueError:
            relative = path
        # 这条守卫与隐私页本身会写这些名字，跳过以免自报。
        if path.name in {"check_no_auto_update.py", "PRIVACY.md"}:
            continue
        try:
            text = path.read_text(encoding="utf-8", errors="ignore")
        except OSError as error:
            issues.append(f"{relative} 读不了：{error}")
            continue
        for key in UPDATE_KEYS:
            if key in text:
                issues.append(f"{relative} 出现 {key}——那是自动更新的 feed 配置，与「更新是手动」冲突")
        for lib in UPDATE_LIBS:
            if re.search(r"(?<![A-Za-z])" + re.escape(lib) + r"\b", text):
                issues.append(f"{relative} 引用 {lib}——自动更新依赖，与「没有自动更新器」冲突")
        for sdk in AD_SDKS:
            if sdk in text:
                issues.append(f"{relative} 出现 {sdk}——广告 SDK，与「不内置广告」冲突")
    return issues


def main() -> int:
    issues = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    scanned = len(list(source_files()))
    if scanned < 200:
        emit(f"::error::只扫到 {scanned} 个文件（下限 200）——扫描根失效时会静默通过，按失败处理", file=sys.stderr)
        return 1
    emit(f"隐私承诺（结构）通过：扫了 {scanned} 个文件，没有更新 feed 键、自动更新依赖或广告 SDK")
    emit("不覆盖：运行时动态引入、依赖库内部行为、流量层面")
    return 0


if __name__ == "__main__":
    sys.exit(main())
