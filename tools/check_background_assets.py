#!/usr/bin/env python3
"""底图清单与文件必须一一对应：`allKeys` 的每个 key 都要有 `shared/assets/bg/<key>.webp`。

为什么需要：`themeImageUrl()` 直接拼 `/bg/<key>.webp`，不存在的 key 不会报错，
只会在运行时得到一个 404 和一个空背景——前端测试抓不到，安装包里也看不出来。
反过来，仓库里多一张没人引用的 webp 只是白占安装包体积（42 张全部被引用，实测核对）。

2026-12-10 核对：42 个 key ↔ 42 个文件，双向零差集。这条守卫把那个状态钉住。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

THEME = ROOT / "apps" / "workbench" / "src" / "domain" / "cardTheme.ts"
BG_DIR = ROOT / "shared" / "assets" / "bg"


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
    emit(f"底图清单一致：allKeys {len(themeKeys)} 个 key ↔ shared/assets/bg 下 {len(files)} 个 webp，双向零差集")
    return 0


if __name__ == "__main__":
    sys.exit(main())
