#!/usr/bin/env python3
"""check_clip_parity.py 的反向测试：确认跨端剪藏规则表不一致真的会红。

这是 23 个守卫里唯一没有反向测试的一个——它的判据（逐条相同 / 大小写一致 / 嗅探窗口三处对齐）
此前都只是文档承诺，从没被执行过。

它的历史事故很具体：2026-10-13 Kotlin 侧 JUNK_TOKENS 有 3 条写成大写
（APP下载 / Cookie / JavaScript），而 isJunkLine 比对前先把整行 lowercase()，
那 3 条永不命中，TS 侧（小写）却能命中——同一张「逐条对齐」的表行为分叉。探针 2 专门重演这一条。

做法：临时改一份真实规则表、跑守卫、要求报红并点名，然后 finally 恢复。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_clip_parity.py"
KOTLIN = ROOT / "apps/android/domain/src/jvmAndAndroidMain/kotlin/com/knowflick/app/domain/WebClipEngine.kt"
TS = ROOT / "apps/workbench/src/domain/clipEngine.ts"


def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True, cwd=str(ROOT))
    return r.returncode, r.stdout + r.stderr


def expect_red(needle: str, label: str) -> int:
    code, text = run()
    if code == 0:
        print(label + ": 制造不一致后仍然通过——这条规则没在守：")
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

    kotlin = KOTLIN.read_text(encoding="utf-8")
    ts = TS.read_text(encoding="utf-8")
    lower_cookie = chr(34) + "cookie" + chr(34)
    if lower_cookie not in kotlin:
        print("WebClipEngine.kt 里找不到小写 cookie token，测试过期")
        return 1

    # 探针 1：Kotlin 侧把一个 token 换成 TS 没有的 —— 集合不一致。
    try:
        KOTLIN.write_text(kotlin.replace(lower_cookie, chr(34) + "zz-removed-probe" + chr(34), 1), encoding="utf-8")
        if expect_red("JUNK", "Kotlin 少一个 token") != 0:
            return 1
    finally:
        KOTLIN.write_text(kotlin, encoding="utf-8")

    # 探针 2：重演历史事故 —— 把 Kotlin 侧小写 token 改成大写。
    try:
        KOTLIN.write_text(kotlin.replace(lower_cookie, chr(34) + "COOKIE" + chr(34), 1), encoding="utf-8")
        code, text = run()
        if code == 0:
            print("大小写不一致仍然通过——守卫没查大小写（历史事故会复发）：")
            print(text)
            return 1
        # 必须点名是大小写问题，不能只报「不一致」。
        # 守卫的实际措辞是「非小写 token，永不命中」——第一版按自己猜的' + '大小写' + '找，
        # 明明报红了却判失败（又一次「按猜的措辞断言」）。
        if "非小写" not in text:
            print("报红了但没说清是大小写分叉：")
            print(text)
            return 1
    finally:
        KOTLIN.write_text(kotlin, encoding="utf-8")

    # 探针 3：TS 侧改掉嗅探窗口（三处之一分叉）。
    # **必须改常量那一行，不是注释**：clipEngine.ts 第 24 行的注释里也写着「1024」，
    # 第一版 replace("1024", ..., 1) 命中的是注释，守卫当然不报——探针改错了对象还以为是守卫坏了。
    real_line = "const META_SNIFF_BYTES = 1024;"
    if real_line not in ts:
        print("clipEngine.ts 里找不到 META_SNIFF_BYTES 常量行，测试过期")
        return 1
    try:
        TS.write_text(ts.replace(real_line, "const META_SNIFF_BYTES = 4096;", 1), encoding="utf-8")
        if expect_red("1024", "嗅探窗口分叉") != 0:
            return 1
    finally:
        TS.write_text(ts, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：少 token / 大小写分叉 / 嗅探窗口分叉，三条探针都报红并点名；恢复后绿")
    return 0


if __name__ == "__main__":
    sys.exit(main())
