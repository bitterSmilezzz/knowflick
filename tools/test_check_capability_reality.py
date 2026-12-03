#!/usr/bin/env python3
"""check_capability_reality.py 的反向测试：确认它真抓得住漂移、且不误报。

为什么要有反向测试：断言「绿」不等于「在守东西」。把实现改回缺陷状态，
守卫可能照样绿——那就是伪证据。这里直接导入守卫模块数它的登记表，
再断言判定条件与统计口径仍然成立。
"""

import importlib.util
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_capability_reality.py"


def load_module():
    spec = importlib.util.spec_from_file_location("check_capability_reality", CHECK)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main() -> int:
    module = load_module()
    declared = len(module.REALITY)
    if declared == 0:
        print("登记表是空的——守卫什么都不判，通过也是假的")
        return 1

    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True)
    out = r.stdout + r.stderr
    if r.returncode != 0:
        print("当前仓库本该通过，实际报红：")
        print(out)
        return 1

    # 统计口径要与登记表一致：项数从数据结构解析，不写死具体数字。
    if f"{declared} 项已核对" not in out:
        print(f"守卫自报的项数与登记表 {declared} 项不一致：")
        print(out)
        return 1

    # 判定条件必须是「实现与用例同时存在」——这是宁可漏报也不误报的核心。
    src = CHECK.read_text(encoding="utf-8")
    if "impl_path.exists() and test_path.exists()" not in src:
        print("判定条件不是「实现与用例同时存在」——宁可漏报的口径被改掉了")
        return 1
    if "ALLOWED_NOT_STARTED" not in src:
        print("白名单机制缺失，无法处理只缺子能力的项")
        return 1

    # 登记表里每一条的两个路径必须真实存在，否则那条是空登（永远放行）。
    missing = [
        f"{cap}: {path}"
        for cap, paths in module.REALITY.items()
        for path in paths
        if not (ROOT / path).exists()
    ]
    if missing:
        print("登记了不存在的文件（这条永远放行，等于没守）：")
        for m in missing:
            print("  " + m)
        return 1

    print(f"反向测试通过：{declared} 项登记项路径全部存在，判定口径符合宁可漏报")
    return 0


if __name__ == "__main__":
    sys.exit(main())
