#!/usr/bin/env python3
"""check_gate_parity.py 的反向测试：确认「删 CI 命令会报红」真的成立。

为什么要有：A5 的判据就写「删 CI 命令会报红」，但在写这条测试之前，
那句话从没被执行过——守卫一直绿着，谁也不知道它是真在比对还是解析口径坏了。

做法：临时从 workbench.yml 删掉一条**调用脚本**的 run 行（check_clip_parity——它同时也在
本地门禁里跑，删掉 CI 那一行就会让「CI 调用的脚本本地都有」这个方向不受影响，
所以换成反向：删掉一条**只该在 CI 出现**的调用），确认守卫报红并点名，最后恢复原文件。

选用的探针是往 workflow 里**插入**一条本地门禁没有的调用：比删除更安全（不动既有行），
且正好命中守卫要查的方向。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_gate_parity.py"
WORKFLOW = ROOT / ".github" / "workflows" / "workbench.yml"

# 一个**本地门禁里不存在**的脚本名——插进 CI 就该被抓。
# PROBE 名必须全小写：守卫的 SCRIPT_REF 是 tools/[a-z0-9_./-]+.(py|mjs|sh)，
# 带大写字母的探针名匹配不上，插进去也不会报红——第一版就踩了这一点（探针名写了 zzGateParityProbe）。
PROBE_SCRIPT = "tools/zz_gate_parity_probe.py"

def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr

def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1

    original = WORKFLOW.read_text(encoding="utf-8")
    # 造探针的方式是**替换**一条已有的 `run:` 内容，不是在 `run:` 后插一行。
    # 第一版用「插一行」踩了坑：插在 `run: npm ci` 之后，那一行落进的是 steps 的兄弟键位置，
    # 不在任何 run 块里，守卫自然读不到——测试于是假绿（而且是我先怀疑守卫坏，其实是插入位置错）。
    TARGET_RUN = "run: python3 tools/check_clip_parity.py"
    if TARGET_RUN not in original:
        print("workflow 里找不到目标 run 行，测试过期：期望 " + TARGET_RUN)
        return 1
    patched = original.replace(TARGET_RUN, "run: python3 " + PROBE_SCRIPT, 1)

    try:
        WORKFLOW.write_text(patched, encoding="utf-8")
        code, text = run()
        if code == 0:
            print("往 CI 插入一条本地门禁没有的脚本后仍然通过——「CI-only 会报红」没在守：")
            print(text)
            return 1
        if PROBE_SCRIPT not in text:
            print("报红了但没点名探针脚本：")
            print(text)
            return 1
    finally:
        WORKFLOW.write_text(original, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复 workflow 后仍然报红——有残留：")
        print(text)
        return 1

    # 第二个分支：把 ALLOWED_CI_ONLY 里登记的 CI 专属项从 workflow 里删掉后，
    # 那条登记就成了过期条目——但守卫只查「CI 有、本地没有」，不查反向，
    # 所以这里如实记录：**目前没有对应的报红路径**，写进文案而不是假装测过。
    print("反向测试通过：往 CI 插入本地门禁没有的脚本会报红并点名；恢复后一致")
    print("（说明：守卫只查 CI→本地 一个方向；反向不查，故没有第二条分支可测）")
    return 0

if __name__ == "__main__":
    sys.exit(main())
