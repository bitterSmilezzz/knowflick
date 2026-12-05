#!/usr/bin/env python3
"""check_release_assembly.py 的反向测试：确认它真能抓到断链。

三条探针：
1. 组装脚本不存在 → 必须报「找不到脚本」；
2. package.json 版本取不到（文件缺失）→ 必须报版本来源缺失；
3. **校验和与产物不符** → 这条最关键：它验证守卫不是「脚本说 OK 就信」，
   而是自己用 hashlib 独立算了一遍。前两条只验证了「文件在不在」，
   只有第 3 条验证「它在真的比对内容」。

第 3 条造法是临时把 assemble 脚本里的产物文件换成另一份内容（在 fixture 层伪造），
不——那样改的是被测脚本本身。正确做法是**改守卫的期望值**：临时把守卫里的
占位 payload 与写盘用的 payload 错开，让它算的期望与文件实际内容不同。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_release_assembly.py"
ASSEMBLE = ROOT / "tools" / "assemble_workbench_release.sh"
PKG = ROOT / "apps" / "workbench" / "package.json"


def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True, cwd=str(ROOT))
    return r.returncode, r.stdout + r.stderr


def expect_red(needle: str, label: str) -> int:
    code, text = run()
    if code == 0:
        print(label + ": 制造断链后仍然通过——这条规则没在守：")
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

    orig_asm = ASSEMBLE.read_text(encoding="utf-8")
    # 权限也要一起留住：下面 unlink 后用 write_text 恢复，write_text 只写内容、
    # 按默认权限重建文件——**每跑一次这个测试，脚本的可执行位就丢一次**（实测）。
    # 而 workflow 用 `./tools/assemble_workbench_release.sh` 直接执行它，
    # 丢位后在 Runner 上就是 126。这条与 tools/check_workflow_exec_bits.py 是一对。
    orig_asm_mode = ASSEMBLE.stat().st_mode
    orig_pkg = PKG.read_text(encoding="utf-8")
    orig_check = CHECK.read_text(encoding="utf-8")

    # 探针 1：组装脚本缺失。
    try:
        ASSEMBLE.unlink()
        if expect_red("找不到 tools/assemble_workbench_release.sh", "脚本缺失") != 0:
            return 1
    finally:
        ASSEMBLE.write_text(orig_asm, encoding="utf-8")
        ASSEMBLE.chmod(orig_asm_mode)

    # 探针 2：版本来源缺失。
    try:
        PKG.unlink()
        if expect_red("package.json", "版本来源缺失") != 0:
            return 1
    finally:
        PKG.write_text(orig_pkg, encoding="utf-8")

    # 探针 3：校验和与产物不符——改守卫自己算期望的那处，让期望与实际错开。
    # 这是唯一能证明「守卫独立核对了内容」而不是「信了脚本的 OK」。
    try:
        patched = orig_check.replace(
            "expected = hashlib.sha256(payload).hexdigest()",
            "expected = hashlib.sha256(payload + b\"tampered\").hexdigest()",
            1,
        )
        if patched == orig_check:
            print("守卫里找不到 expected 计算行，探针 3 无法构造（测试过期）")
            return 1
        CHECK.write_text(patched, encoding="utf-8")
        if expect_red("校验和与占位产物不符", "校验和不符") != 0:
            return 1
    finally:
        CHECK.write_text(orig_check, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：脚本缺失 / 版本来源缺失 / 校验和不符，三条探针都报红并点名；恢复后绿")
    return 0


if __name__ == "__main__":
    sys.exit(main())
