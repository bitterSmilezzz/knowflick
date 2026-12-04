#!/usr/bin/env python3
"""守「依赖更新机制存在且覆盖在发布的端」。

为什么需要这条：§2.8 第 3 项登记的原始状态是「dependabot / renovate 配置 **0 个**」，
同一条还写了 `go.mod` 里 `golang.org/x/crypto` 落在第二个 require 块——
那是「手工改过 go.mod」的证据：直接依赖被标成 `// indirect`、混在间接块里。

两件事都会静默退化：
  · 配置文件被删/改错 → 没有任何人会收到通知，只是「以后再也没有更新 PR」；
  · go.mod 被手工改乱 → `go mod tidy` 一跑就漂，但没人强制要求 tidy 幂等。

所以这里守两条：
  1. `.github/dependabot.yml` 存在，且覆盖**当前在发布的端**的生态（gomod + npm）；
  2. `go.mod` 跑 `go mod tidy` 后**保持不变**（幂等），否则说明它被手工改过、已漂移。

口径（宁可漏报也不误报）：
  · 只认关键字段，不校验 schedule 的具体时刻——那是偏好不是正确性；
  · Android 的 gradle **不要求**：ADR-0044 下该端暂缓推进，给不发布的端刷依赖只是烧额度。
"""

import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

DEPENDABOT = ROOT / ".github" / "dependabot.yml"
GO_MOD_DIR = ROOT / "apps" / "workbench-go"

# 当前在发布的端 → 必须覆盖的生态。ADR-0044 之后只有第一套桌面（npm + Go）。
REQUIRED_ECOSYSTEMS = {
    "gomod": "apps/workbench-go 的 go.mod / go.sum",
    "npm": "apps/workbench 的 package-lock.json（第一套桌面前端）",
}


def main() -> int:
    problems: list[str] = []

    if not DEPENDABOT.exists():
        problems.append(
            "缺少 .github/dependabot.yml——依赖更新机制不存在，"
            "此前登记的状态就是「配置 0 个」，没有任何自动更新会进来"
        )
    else:
        text = DEPENDABOT.read_text(encoding="utf-8")
        # 只认 package-ecosystem 的键值对，不解析整份 YAML（不引第三方依赖）。
        found = set(re.findall(r"package-ecosystem:\s*([a-z-]+)", text))
        for eco, why in REQUIRED_ECOSYSTEMS.items():
            if eco not in found:
                problems.append(
                    f"dependabot.yml 没有覆盖 {eco}（{why}）——该端的依赖不会收到更新"
                )
        if "version: 2" not in text:
            problems.append("dependabot.yml 缺 `version: 2`——这是 Dependabot 的必需字段")

    # go.mod 幂等性：手工改过的 go.mod 跑 tidy 会漂。
    go_mod = GO_MOD_DIR / "go.mod"
    if not go_mod.exists():
        problems.append("找不到 apps/workbench-go/go.mod")
    else:
        before = go_mod.read_text(encoding="utf-8")
        r = subprocess.run(
            ["go", "mod", "tidy"],
            cwd=str(GO_MOD_DIR),
            capture_output=True,
            text=True,
        )
        if r.returncode != 0:
            problems.append(
                "go mod tidy 执行失败（离线或缺模块缓存？）：" + (r.stderr or "")[:200]
            )
        else:
            after = go_mod.read_text(encoding="utf-8")
            if after != before:
                problems.append(
                    "go.mod 跑 `go mod tidy` 后会变——说明它被手工改过、已漂移。"
                    "请提交 tidy 的结果（直接依赖不要标 // indirect，也不要和间接块混放）"
                )

    if problems:
        emit("依赖更新机制有问题：")
        for item in problems:
            emit(f"  - {item}")
        return 1
    emit(f"依赖更新配置覆盖 {len(REQUIRED_ECOSYSTEMS)} 个在发布的端（{sorted(REQUIRED_ECOSYSTEMS)}）；go.mod 跑 tidy 幂等")
    return 0

if __name__ == "__main__":
    sys.exit(main())
