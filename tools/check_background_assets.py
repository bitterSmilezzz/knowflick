#!/usr/bin/env python3
"""底图清单与文件必须一一对应：`allKeys` 的每个 key 都要有 `shared/assets/bg/<key>.webp`。

为什么需要：`themeImageUrl()` 直接拼 `/bg/<key>.webp`，不存在的 key 不会报错，
只会在运行时得到一个 404 和一个空背景——前端测试抓不到，安装包里也看不出来。
反过来，仓库里多一张没人引用的 webp 只是白占安装包体积（42 张全部被引用，实测核对）。

2026-12-10 核对：42 个 key ↔ 42 个文件，双向零差集。这条守卫把那个状态钉住。

**但它一度只看仓库**（这正是它最初的盲区）：实测安装包里 webp 数为 `0`——
`go-preview/vite.config.mts` 写的是 `publicDir: false`，而 `themeImageUrl()`
**没有调用点**（界面一直用 `themeFallbackBackground()` 的渐变）。
所以「仓库里名字全对」与「用户能拿到图」是两件事，必须分开判：
· 若 `themeImageUrl` 有调用点 → `apps/workbench-go/assets/dist` 必须真的带 `bg/`；
· 若没有调用点 → 就不该带（带了只是白占体积，还让素材授权变成发布阻塞）。

**同目录下的 `taxonomy_map.json` 不适用这条**：它是**契约文件**，单一事实来源，
由 `tools/taxonomy.py` / `check_taxonomy.py` 在构建期读取，两端各自内嵌同一张表；
它**本就不该随应用分发**（实测安装包里没有它，且没有任何运行时代码读它）。
别把「仓库里有、包里没有」一律当成缺陷——先分清契约文件与随包素材。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

THEME = ROOT / "apps" / "workbench" / "src" / "domain" / "cardTheme.ts"
BG_DIR = ROOT / "shared" / "assets" / "bg"
# 真正被 //go:embed 嵌进二进制的目录：只有这里的文件才随应用分发。
EMBED_DIST = ROOT / "apps" / "workbench-go" / "assets" / "dist"
SRC_DIRS = (ROOT / "apps" / "workbench" / "src", ROOT / "apps" / "workbench" / "go-preview")


def image_url_is_wired() -> bool:
    """themeImageUrl 是否真的被界面调用（排除定义本身与注释）。"""
    name = "themeImageUrl"
    for directory in SRC_DIRS:
        for path in directory.rglob("*"):
            if path.suffix not in {".ts", ".tsx"} or not path.is_file():
                continue
            if path == THEME:
                continue
            text = path.read_text(encoding="utf-8", errors="replace")
            if name in text:
                return True
    return False


def shipped_backgrounds() -> int:
    bg = EMBED_DIST / "bg"
    return len(list(bg.glob("*.webp"))) if bg.is_dir() else 0


def theme_keys() -> list[str]:
    text = THEME.read_text(encoding="utf-8")
    match = re.search(r"export const allKeys = \[([^\]]*)\]", text)
    if not match:
        raise ValueError("cardTheme.ts 里找不到 allKeys 定义——解析口径坏了")
    return re.findall(r"\"([a-z]+)\"", match.group(1))


def background_files() -> list[str]:
    return sorted(path.stem for path in BG_DIR.glob("*.webp"))


def problems() -> list[str]:
    keys = theme_keys()
    files = background_files()
    issues = []
    for key in sorted(set(keys) - set(files)):
        issues.append(f"allKeys 里的 {key} 没有对应文件 shared/assets/bg/{key}.webp——"
                      f"运行时 themeImageUrl 会拼出一个 404 的地址，界面只得到空背景")
    for name in sorted(set(files) - set(keys)):
        issues.append(f"shared/assets/bg/{name}.webp 不被 allKeys 引用——随安装包分发了却没人用，白占体积")

    # 产物侧：仓库里名字对得上 ≠ 用户拿得到。
    wired = image_url_is_wired()
    shipped = shipped_backgrounds()
    if wired and shipped == 0:
        issues.append("themeImageUrl 已被调用，但 apps/workbench-go/assets/dist/bg 里没有 webp——"
                      "安装包里底图为 0，界面会拿到 404 和空背景（检查 go-preview/vite.config.mts 的 publicDir）")
    if not wired and shipped != 0:
        issues.append(f"themeImageUrl 没有调用点，但嵌入产物里带了 {shipped} 张 webp——"
                      f"白占安装包体积，还让这些素材变成随包分发的授权负担")
    return issues


def main() -> int:
    try:
        keys = themeKeys = theme_keys()
        files = background_files()
    except (OSError, ValueError) as error:
        emit(f"::error::{error}", file=sys.stderr)
        return 1
    issues = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    wired = image_url_is_wired()
    shipped = shipped_backgrounds()
    emit(f"底图清单一致：allKeys {len(themeKeys)} 个 key ↔ shared/assets/bg 下 {len(files)} 个 webp，双向零差集")
    # 这句必须写，否则「一致」会被读成「用户拿得到」——实测就踩过这个误读。
    if wired:
        emit(f"产物侧：themeImageUrl 有调用点，嵌入目录里带 {shipped} 张 webp")
    else:
        emit(f"产物侧：themeImageUrl **无调用点**，界面用渐变；嵌入目录里带 {shipped} 张 webp（应为 0，符合当前状态）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
