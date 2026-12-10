#!/usr/bin/env python3
"""verify_webdav_prefix_e2e.sh 的分辨力自检：断言不能与被测输入同源。

2026-12-10 实测：该脚本原先用 PREFIX_RAW 同时喂 rclone --baseurl 和 grep 断言，
把 alice 改成 MUTATED 时两处一起变，脚本**仍然 PASS**——断言是同义反复。
修复后断言比对写死的 EXPECT_PREFIX。本自检每次真验一次这个性质。
"""
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
TOOL = ROOT / "tools" / "verify_webdav_prefix_e2e.sh"


def main() -> int:
    failures = []
    text = TOOL.read_text(encoding="utf-8")

    # 1. 静态：断言必须用独立常量，不能 grep 喂给 --baseurl 的那个变量。
    if "EXPECT_PREFIX=" not in text:
        failures.append("脚本里没有 EXPECT_PREFIX 常量——断言可能与被测输入同源")
    # 用纯字符串判断，避免正则转义层层叠加（这里已踩过两次引号/转义错）。
    grep_lines = [ln for ln in text.splitlines() if "grep -q" in ln or ln.lstrip().startswith("if ! grep")]
    if any("PREFIX_RAW" in ln for ln in grep_lines):
        failures.append("断言仍在 grep 喂给 --baseurl 的 PREFIX_RAW——同义反复")

    # 2. 动态：改掉服务端前缀、期望值不动，必须红。
    if shutil.which("rclone") is None:
        print("跳过动态验证：没有 rclone（静态两项已核）")
    else:
        with tempfile.TemporaryDirectory(prefix="kf-prefix-mut-") as d:
            copy = Path(d) / "mut.sh"
            mutated = text.replace(
                'PREFIX_RAW="/remote.php/dav/files/alice/KnowFlick Sync"' ,
                'PREFIX_RAW="/remote.php/dav/files/MUTATED/KnowFlick Sync"' ,
                1,
            )
            if mutated == text:
                failures.append("变异锚点没命中（脚本结构变了）")
            else:
                copy.write_text(mutated, encoding="utf-8")
                copy.chmod(0o755)
                proc = subprocess.run(
                    ["bash", str(copy)], capture_output=True, cwd=str(ROOT),
                )
                if proc.returncode == 0:
                    failures.append("改掉服务端前缀后脚本仍 exit 0——断言没有分辨力")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
        return 1
    print("前缀断言独立且可分辨：改服务端参数会红")
    return 0


if __name__ == "__main__":
    sys.exit(main())