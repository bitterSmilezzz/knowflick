#!/usr/bin/env python3
"""`/tmp` 下本仓验收副本的存量自检（只报告，不删）。

为什么需要：验收脚本常把整个仓库副本放 `/tmp/kf-*`（`git archive` 或 `copytree`）。
2026-12-10 实测一轮调试下来堆了 11 个目录、约 196 MB；攒几十轮就上 GB。
`AGENTS.md` 的「临时产物写 .scratch」那条现已明确管到 `/tmp`。

这条**只统计与提示**，不删除：`/tmp` 里认不清归属的可能是别处仍在用的，也可能存着证据。

判据：列出前缀匹配的目录、总量与最老的一个，超过阈值时提醒清理。

证明什么：本机 `/tmp` 里有多少本仓副本、占多少。
不能证明什么：不判断某个目录是否可删（那是人的决定）；不覆盖 `.scratch/` 内的临时产物。
"""
import sys
import time
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

TMP = Path('/tmp')
PREFIXES = ('kf-',)
# 超过这个量就提示——不是硬门槛，是「该看一眼了」的信号。
WARN_BYTES = 300 * 1024 * 1024


def candidates() -> list[Path]:
    found = []
    for prefix in PREFIXES:
        for path in TMP.glob(prefix + '*'):
            if path.is_dir():
                found.append(path)
    return sorted(found)


def size_of(path: Path) -> int:
    total = 0
    try:
        for item in path.rglob('*'):
            if item.is_file():
                total += item.stat().st_size
    except OSError:
        pass
    return total


def main() -> int:
    dirs = candidates()
    if not dirs:
        emit('/tmp 下没有本仓验收副本')
        return 0

    total = sum(size_of(d) for d in dirs)
    oldest = min(dirs, key=lambda d: d.stat().st_mtime)
    age_hours = (time.time() - oldest.stat().st_mtime) / 3600
    emit(f"/tmp 下有 {len(dirs)} 个 kf-* 目录，合计 {total / 1e6:.0f} MB；"
         f"最老的是 {oldest.name}（{age_hours:.0f} 小时前）")
    if total >= WARN_BYTES:
        emit("::warning::超过 300 MB——跑完验收请删掉自己造的那些；认不清归属的不要动")
        return 1
    emit('未超过 300 MB 阈值')
    return 0


if __name__ == "__main__":
    sys.exit(main())
