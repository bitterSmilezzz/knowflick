#!/usr/bin/env python3
"""check_ax_content_exposure.py 的判据自检（离线，不启动真实应用、不需要辅助功能权限）。

为什么这样写（2026-12-10 教训）：上一版自检只把 content_total() 的表达式抄了一遍，
判定入口 main() 一行都没跑——探针输出格式变了、判据反了，自检照样全绿。
这里把 compile_probe / 探针执行打桩，直接跑 main()，逐条钉住五种结局。

**平台打桩别漏（2026-12-10 实测教训）**：CI 的 web 门禁跑在 ubuntu，本机是 darwin。
本文件第一版只打桩了 compile_probe 与 WINDOW_TIMEOUT，没打桩 main() 首行的平台短路——
于是 Linux 上每条用例都提前 return 2，期望 0/1 的两条必红，而本地永远看不出来。
规则：**凡是被 main() 读取的全局条件（平台、环境变量、默认路径），自检都要能打桩**，
否则「本地绿、CI 红」是必然的。run 48561198843 就是这么红的。

这五条同时守住那次翻案的两个原因：
  - 「观测被截断」必须 SKIP（不能像旧探针那样 exit 0 后被读成「没有内容」）；
  - 「窗口没出现」必须 SKIP（不能把只读到菜单栏的样本读成「界面没有内容节点」）。
"""
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
import check_ax_content_exposure as checker

MENU_ONLY = """axtree visited=139 menuNodes=138 nonMenuNodes=1 unknownRole=0 maxDepth=6 \
duplicates=0 truncated=0 readErrors=0 unsupportedAttrs=0
menu AXMenuItem=120
menu AXMenu=10
menu AXMenuBarItem=7
other AXApplication=1
menu AXMenuBar=1
"""

FINDER = """axtree visited=329 menuNodes=310 nonMenuNodes=19 unknownRole=0 maxDepth=6 \
duplicates=1 truncated=0 readErrors=0 unsupportedAttrs=10
menu AXMenuItem=283
menu AXMenu=18
menu AXMenuBarItem=8
other AXRadioButton=8
other AXTable=1
other AXScrollArea=1
menu AXMenuBar=1
"""

TRUNCATED = """axtree visited=8000 menuNodes=7900 nonMenuNodes=100 unknownRole=0 maxDepth=60 \
duplicates=12 truncated=1 readErrors=0 unsupportedAttrs=3
menu AXMenuItem=7800
other AXWebArea=1
"""

EXPOSED = """axtree visited=196 menuNodes=138 nonMenuNodes=58 unknownRole=0 maxDepth=12 \
duplicates=1 truncated=0 readErrors=0 unsupportedAttrs=2
menu AXMenuItem=120
other AXButton=16
other AXStaticText=12
other AXDisclosureTriangle=5
other AXApplication=1
other AXScrollArea=1
other AXWebArea=1
other AXWindow=1
menu AXMenuBar=1
"""

HIT_OK = """hit points=5 failed=0 windows=1
  point=(735,440) AXGroup<AXGroup<AXWebArea<AXScrollArea<AXWindow<AXApplication
hrole AXGroup=25
hrole AXWebArea=5
"""


class Probe:
    """打桩的探针：按 (target, command) 回放固定输出，模拟真实退出码。"""

    def __init__(self, control: str, app: str, cgcount: str, app_code: int = 0):
        self.control = control
        self.app = app
        self.cgcount = cgcount
        self.app_code = app_code
        self.path: Path | None = None

    def make(self) -> Path:
        d = Path(tempfile.mkdtemp(prefix="kf-fake-probe-"))
        p = d / "ax_probe"
        p.write_text("#!/bin/sh\n" + FAKE_BODY, encoding="utf-8")
        p.chmod(0o755)
        self.path = p
        return p


# 假探针：/$1 是 target（pid:NNN 或 bundle id），/$2 是命令。
# 输出内容用环境变量注入，避免把多行文本塞进脚本里被引号打散。
FAKE_BODY = """case "$2" in
  cgwindows) echo "cgcount=$FAKE_CGCOUNT"; echo "name=KnowFlick layer=0 width=1080 height=720"; exit 0 ;;
  axtree)
    case "$1" in
      pid:*) printf '%b' "$FAKE_APP_TREE"; exit "$FAKE_APP_CODE" ;;
      *) printf '%b' "$FAKE_CTL_TREE"; exit "$FAKE_CTL_CODE" ;;
    esac ;;
  hit) printf '%b' "$FAKE_HIT"; exit 0 ;;
esac
exit 1
"""


def run_case(name: str, *, control: str, app: str, cgcount: str, app_code: int, hit: str,
             expect: int, ctl_code: int = 0) -> list[str]:
    probe = Probe(control, app, cgcount, app_code)
    fake = probe.make()

    root = Path(tempfile.mkdtemp(prefix="kf-fake-app-"))
    appdir = root / "Fake.app"
    (appdir / "Contents" / "MacOS").mkdir(parents=True)
    exe = appdir / "Contents" / "MacOS" / "Fake"
    # 假的被测进程：只要活着就够（本工具按 PID 观察它）。
    exe.write_text("#!/bin/sh\nexec sleep 300\n", encoding="utf-8")
    exe.chmod(0o755)

    import os
    os.environ.update({
        "FAKE_CTL_TREE": control, "FAKE_CTL_CODE": str(ctl_code),
        "FAKE_APP_TREE": app, "FAKE_APP_CODE": str(app_code),
        "FAKE_CGCOUNT": cgcount, "FAKE_HIT": hit,
    })

    saved = (checker.compile_probe, checker.WINDOW_TIMEOUT, checker.platform_supported)
    checker.compile_probe = lambda: fake
    checker.WINDOW_TIMEOUT = 2.5
    # 打桩平台判断：这里验的是判定逻辑，不依赖本机是不是 macOS。
    # 不打桩的话，CI（ubuntu）上每条用例都会在平台短路处拿到 2。
    checker.platform_supported = lambda: True
    try:
        code = checker.main(["--app", str(appdir)])
    finally:
        checker.compile_probe, checker.WINDOW_TIMEOUT, checker.platform_supported = saved
    return [f"[{name}] exit={code}"] if code != expect else []


def main() -> int:
    failures: list[str] = []

    # 1. 对照应用读不到结构节点 → SKIP。探针/权限不可信时不能对被测对象下结论。
    failures += run_case("对照无结构节点", control=MENU_ONLY, app=EXPOSED, cgcount="1",
                         app_code=0, hit=HIT_OK, expect=2)

    # 2. 窗口没出现 → SKIP。只读到菜单栏的样本曾经被误读成「界面没有内容节点」。
    failures += run_case("窗口没出现", control=FINDER, app=MENU_ONLY, cgcount="0",
                         app_code=0, hit=HIT_OK, expect=2)

    # 3. 观测被截断 → SKIP。旧探针撞上限也 exit 0，于是「没读完」被当成「读完了是空的」。
    failures += run_case("观测截断", control=FINDER, app=TRUNCATED, cgcount="1",
                         app_code=3, hit=HIT_OK, expect=2)

    # 4. 观测完整、但真的没有任何非菜单节点 → 报红。这才是「界面没暴露」。
    failures += run_case("真未暴露", control=FINDER, app=MENU_ONLY, cgcount="1",
                         app_code=0, hit=HIT_OK, expect=1)

    # 5. 观测完整且暴露了内容 → 通过。
    failures += run_case("已暴露", control=FINDER, app=EXPOSED, cgcount="1",
                         app_code=0, hit=HIT_OK, expect=0)

    # 6. 非 macOS 记 SKIP：判据只在 macOS 成立，别的平台不能假装判过。
    #    这条同时钉住「自检打桩的那个开关」本身——桩复位后仍然要短路。
    saved_plat = checker.platform_supported
    checker.platform_supported = lambda: False
    try:
        code = checker.main(["--app", "/nonexistent"])
    finally:
        checker.platform_supported = saved_plat
    if code != 2:
        failures.append(f"非 macOS 平台没有记 SKIP：exit={code}（期望 2）")

    # 7. 解析层：格式不认识时不能返回空 dict（那会被读成「没有内容」）。
    if checker.parse_axtree("随便什么输出") is not None:
        failures.append("不认识的输出被解析成了结果——会把探针故障读成「没有内容节点」")
    # 期望 37 = 该样例里所有非菜单角色之和（16+12+5+1+1+1+1），
    # 与它自己声明的 nonMenuNodes=58 不同：那个 58 是真实样本的自报值，
    # 这份样例只是角色分布的子集。这里要钉的是「按角色名分类」这件事本身。
    parsed = checker.parse_axtree(EXPOSED)
    if parsed is None or checker.non_menu_nodes(parsed) != 37:
        failures.append(f"非菜单节点计数不对：期望 37，实际 {None if parsed is None else checker.non_menu_nodes(parsed)}")
    if checker.observation_complete(checker.parse_axtree(TRUNCATED)):
        failures.append("截断样本被判成观测完整——这正是旧版翻案的原因")

    if failures:
        for f in failures:
            print(f"::error::{f}", file=sys.stderr)
        return 1
    print("判据自检通过：五种结局各自成立（对照失效/无窗口/截断记 SKIP，真未暴露报红，已暴露通过）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
