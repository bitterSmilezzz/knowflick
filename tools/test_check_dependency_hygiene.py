#!/usr/bin/env python3
"""check_dependency_hygiene.py 的反向测试：四条探针各验证一个真实分支。

1. 删掉 .github/dependabot.yml → 必须报「缺少配置」；
2. 配置里移除 npm 生态 → 必须报「没覆盖 npm」；
3. 移除 `version: 2` → 必须报缺必需字段；
4. 手工把 go.mod 改漂（在直接依赖块里塞一个假包）→ 必须报「tidy 后会变」。

每条都真实改盘、跑守卫、确认报红并点名，然后 finally 恢复。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_dependency_hygiene.py"
DEPENDABOT = ROOT / ".github" / "dependabot.yml"
GO_MOD = ROOT / "apps" / "workbench-go" / "go.mod"


def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True, cwd=str(ROOT))
    return r.returncode, r.stdout + r.stderr


def expect_red(needle: str, label: str) -> int:
    """跑一次守卫，要求报红且输出含 needle。返回 0 表示通过。"""
    code, text = run()
    if code == 0:
        print(label + ": 制造问题后仍然通过——这条规则没在守：")
        print(text)
        return 1
    if needle not in text:
        print(label + ": 报红了但没点名（找 " + needle + "）：")
        print(text)
        return 1
    return 0


def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1

    original_db = DEPENDABOT.read_text(encoding="utf-8")
    original_go = GO_MOD.read_text(encoding="utf-8")

    # 探针 1：整份配置缺失。
    try:
        DEPENDABOT.unlink()
        if expect_red("缺少 .github/dependabot.yml", "配置缺失") != 0:
            return 1
    finally:
        DEPENDABOT.write_text(original_db, encoding="utf-8")

    # 探针 2：少了 npm 生态。
    try:
        # 删掉 npm 那一段（从 `- package-ecosystem: npm` 到下一个块或文件尾）。
        patched = original_db.replace("package-ecosystem: npm", "package-ecosystem: npm-removed-probe", 1)
        DEPENDABOT.write_text(patched, encoding="utf-8")
        if expect_red("没有覆盖 npm", "缺 npm 生态") != 0:
            return 1
    finally:
        DEPENDABOT.write_text(original_db, encoding="utf-8")

    # 探针 3：缺 version: 2。
    try:
        patched = original_db.replace("version: 2", "version: 1", 1)
        DEPENDABOT.write_text(patched, encoding="utf-8")
        if expect_red("version: 2", "缺必需字段") != 0:
            return 1
    finally:
        DEPENDABOT.write_text(original_db, encoding="utf-8")

    # 探针 4：把 go.mod 改漂——在直接依赖块里插一个 tidy 会删掉的假依赖。
    try:
        patched = original_go.replace(
            "require (\n\tgithub.com/google/uuid v1.6.0\n",
            "require (\n\tgithub.com/google/uuid v1.6.0\n\tgithub.com/zz-not-used-probe/pkg v1.0.0\n",
            1,
        )
        if patched == original_go:
            print("go.mod 结构与预期不符，探针 4 无法构造（测试过期）")
            return 1
        GO_MOD.write_text(patched, encoding="utf-8")
        if expect_red("go mod tidy", "go.mod 漂移") != 0:
            return 1
    finally:
        GO_MOD.write_text(original_go, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：配置缺失 / 缺 npm 生态 / 缺 version / go.mod 漂移，四条探针都报红并点名；恢复后绿")
    return 0


if __name__ == "__main__":
    sys.exit(main())
