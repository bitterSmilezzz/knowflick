#!/usr/bin/env python3
"""守「发布组装链路能在本地真的跑通」，而不只是「脚本文件存在」。

为什么需要这条：§2.9 第 3 / 7 条一直写着「脚本齐」，但「齐」和「跑得通」是两件事。
2026-12-04 实测之前从没人验证过整条链路——脚本第 83 行用 `-s` 判产物非空，
空文件会被判「缺少安装包」；而一旦给定非空占位产物，它确实能生成 SHA256SUMS.txt 并自校验。

做法：在临时目录里造一个**非空占位产物**，跑真实的 assemble 脚本，检查：
  1. 退出码 0；
  2. 输出目录里有 SHA256SUMS.txt；
  3. 校验和内容与产物一致（脚本自己已 `sha256 -c` 过，这里再独立核一遍）。

口径（宁可漏报也不误报）：
  · 用**占位**产物，不要求真 DMG——真包里需要 codesign/bundle，本机不一定有；
  · 版本取 package.json，tag 拼成 workbench-v<版本>，与真实发版口径一致；
  · 全程在 tempfile.TemporaryDirectory 里做，不碰仓库与用户目录。
"""

import json
import subprocess
import sys
import tempfile
import hashlib
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

ASSEMBLE = ROOT / "tools" / "assemble_workbench_release.sh"
PKG = ROOT / "apps" / "workbench" / "package.json"

# 产物在真实 CI 里的目录与命名（矩阵收窄到 macOS arm64 之后的唯一档）。
FOLDER = "workbench-dmg"


def main() -> int:
    if not ASSEMBLE.exists():
        emit("找不到 tools/assemble_workbench_release.sh")
        return 1
    if not PKG.exists():
        emit("找不到 apps/workbench/package.json——版本来源缺失")
        return 1

    version = json.loads(PKG.read_text(encoding="utf-8"))["version"]
    name = f"KnowFlick-Workbench-{version}-macos-arm64.dmg"

    problems: list[str] = []
    with tempfile.TemporaryDirectory(prefix="kf-assemble-") as tmp:
        art = Path(tmp) / "artifacts"
        out = Path(tmp) / "out"
        (art / FOLDER).mkdir(parents=True)
        # 非空占位——脚本用 `-s` 判，空文件会被当成缺失（实测踩过）。
        payload = b"placeholder dmg payload for assembly dry-run\n"
        (art / FOLDER / name).write_bytes(payload)

        r = subprocess.run(
            [
                "bash", str(ASSEMBLE),
                "--tag", f"workbench-v{version}",
                "--artifacts-dir", str(art),
                "--out", str(out),
            ],
            cwd=str(ROOT),
            capture_output=True,
            text=True,
        )
        if r.returncode != 0:
            problems.append(
                "组装脚本空跑失败（退出码 " + str(r.returncode) + "）："
                + (r.stdout + r.stderr).strip()[-300:]
            )
        else:
            sums = out / "SHA256SUMS.txt"
            if not sums.exists():
                problems.append("组装完成后没有 SHA256SUMS.txt——来源不可验证")
            else:
                line = sums.read_text(encoding="utf-8").strip()
                expected = hashlib.sha256(payload).hexdigest()
                if expected not in line:
                    problems.append(
                        "SHA256SUMS.txt 里的校验和与占位产物不符："
                        "期望 " + expected[:16] + "…，"
                        "实际写的是 " + line.split()[0][:16] + "…"
                    )
                if name not in line:
                    problems.append("SHA256SUMS.txt 里没有产物文件名 " + name)

    if problems:
        emit("发布组装链路断在本地：")
        for item in problems:
            emit(f"  - {item}")
        return 1
    emit(
        "发布组装链路本地可跑通：" + name + " → SHA256SUMS.txt 生成且校验和与产物一致"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
