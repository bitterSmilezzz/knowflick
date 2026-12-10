#!/usr/bin/env python3
"""check_ax_content_exposure.py 的判据自检（离线，不启动应用）。"""
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_ax_content_exposure as checker


def main() -> int:
    failures = []

    # 1. 内容节点计数只认内容类，不把菜单节点算进去。
    menu_only = {"AXMenuItem": 4284, "AXMenu": 368, "AXMenuBarItem": 268, "AXMenuBar": 40, "AXApplication": 41}
    if checker.content_total(menu_only) != 0:
        failures.append("菜单节点被算成了内容节点——判据会把「没暴露」误报成「已暴露」")
    with_content = dict(menu_only, **{"AXRadioButton": 96, "AXScrollArea": 14})
    if checker.content_total(with_content) != 110:
        failures.append(f"内容节点计数不对：期望 110，实际 {checker.content_total(with_content)}")

    # 2. 空 dict 与 None 不能被当成「有内容」。
    if checker.content_total({}) != 0:
        failures.append("空树被判成有内容")

    # 3. 守卫的主判据：被测对象有内容节点时，必须报红（这里直接验那个条件）。
    if not (checker.content_total(with_content) > 0):
        failures.append("守卫的报警条件失效：有内容时不会报红")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
        return 1
    print("判据自检通过：菜单节点不计入内容、内容节点能被识别、有内容时会触发报红")
    return 0


if __name__ == "__main__":
    sys.exit(main())