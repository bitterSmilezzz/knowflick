#!/usr/bin/env python3
"""check_shortcut_parity.py 的反向测试：确认三件事各自真的会报红。

守卫的判据是「多一条少一条都要红」「同一 ID 两边写法必须相同」「菜单不许出现加速器字面量」。
没有这条测试之前，这三句话都只是文档承诺——守卫一直绿着，没人知道它是否真在比对。

三条探针各改一处真实文件、跑守卫、要求报红并点名，然后 finally 恢复：
1. 从 TS 表删掉一条 ID → 报「集合不一致」；
2. 改掉 TS 表里某个 ID 的写法 → 报「写法不同」；
3. 往 menu_service.go 塞一个加速器字面量 → 报「菜单出现字面量」。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_shortcut_parity.py"
HINTS = ROOT / "apps" / "workbench" / "src" / "domain" / "shortcuts.ts"
MENU = ROOT / "apps" / "workbench-go" / "menu_service.go"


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

    hints = HINTS.read_text(encoding="utf-8")
    menu = MENU.read_text(encoding="utf-8")

    # 探针 1：删掉 TS 表里的一条 ID（collection 集合会不一致）。
    line_capture = '  "capture": "⌘N",\n'
    if line_capture not in hints:
        print("shortcuts.ts 里找不到 capture 行，测试过期")
        return 1
    try:
        HINTS.write_text(hints.replace(line_capture, "", 1), encoding="utf-8")
        # 守卫的实际措辞是「Go 表里有 X，前端提示表里没有」——不是「集合不一致」，
        # 第一版按自己猜的措辞找「集合」导致误判；这是反向测试本身的收获。
        if expect_red("前端提示表里没有", "少一条 ID") != 0:
            return 1
    finally:
        HINTS.write_text(hints, encoding="utf-8")

    # 探针 2：改掉某个 ID 的写法（同一 ID 两边不同）。
    try:
        tampered = hints.replace('  "capture": "⌘N",', '  "capture": "⌘J",', 1)
        HINTS.write_text(tampered, encoding="utf-8")
        if expect_red("capture", "写法不同") != 0:
            return 1
    finally:
        HINTS.write_text(hints, encoding="utf-8")

    # 探针 3：往菜单里塞一个加速器字面量。
    # 找一个真实的 Add( 调用点插入；若结构变了就跳过而不是假绿。
    anchor = "func "
    if anchor not in menu:
        print("menu_service.go 结构不符，探针 3 无法构造（测试过期）")
        return 1
    try:
        # 在文件末尾追加一行带加速器字面量的伪调用——只要正则能扫到就算命中。
        # 守卫查的是 `SetAccelerator("...")` 调用形式，注释不会被命中——
        # 第一版写成注释导致假绿（且看着像「守卫坏了」，其实是探针形态不对）。
        tampered = menu + chr(10) + 'func zzProbeMenu() { m.SetAccelerator("CmdOrCtrl+Z") }' + chr(10)
        MENU.write_text(tampered, encoding="utf-8")
        if expect_red("menu_service", "菜单出现字面量") != 0:
            return 1
    finally:
        MENU.write_text(menu, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：少一条 ID / 写法不同 / 菜单出现加速器字面量，三条探针都报红并点名；恢复后绿")
    return 0


if __name__ == "__main__":
    sys.exit(main())
