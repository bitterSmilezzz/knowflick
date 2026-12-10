#!/usr/bin/env python3
"""源码里的每个 lazy(() => import(...)) 目标，其组件必须真的进了产物。

为什么需要（2026-12-10 实测）：安装版里「知识测验」是 `lazy(() => import("../StudyViews"))`
后取 `QuizView`。如果那个模块没被打进 dist，点进测验页就是**白屏**——
而浏览器冒烟跑的是 dev server（模块永远在），抓不到；真人验收才会发现，
那时已经是最贵的时候。这正是 E3 第 6 项「安装版测验页」担心的事。

实测结论（2026-12-10）：7 个懒加载点全部落地——4 个生成独立 chunk
（CreativeView / ReviewFactsView / ProfileGovernanceView / BrainViews），
3 个（StudyViews→QuizView、GoalsView、ProjectsView）被 Rollup 内联进主包
`index-*.js`。内联不是丢包：产物里搜得到组件名，且没有指向它们的动态 import。

判据：对每个 `lazy(() => import("<path>"))>...then(... m.<Name>) 目标，
在 `apps/workbench-go/assets/dist/assets/*.js` 里搜组件名 `<Name>`，必须至少命中一个文件。
搜不到就报红并点名——那意味着点进去白屏。

**证明什么**：产物里存在这些组件的代码。
**不能证明什么**：不证明运行时能正确加载（那要真实点击，属真人验收）；
不覆盖 CSS / 资源文件缺失；dist 不存在时跳过（构建产物没打包就无从判定）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

SRC = ROOT / "apps" / "workbench" / "src"
DIST_ASSETS = ROOT / "apps" / "workbench-go" / "assets" / "dist" / "assets"

# lazy(() => import("../StudyViews").then((m) => ({ default: m.QuizView })))
LAZY = re.compile(
    r'lazy\(\s*\(\)\s*=>\s*import\("(?P<path>[^"]+)"\)\s*\.then\(\s*\(',
    re.S,
)
# 紧随其后的组件名（m.XxxView / default: m.XxxView）。
COMPONENT = re.compile(r"m\.([A-Za-z_][A-Za-z0-9_]*)")
# 另一形态：lazy(() => import("./GoalsView")) 直接当组件用，组件名就是文件名。
LAZY_PLAIN = re.compile(r'lazy\(\s*\(\)\s*=>\s*import\("(?P<path>[^"]+)"\)\s*\)')


def component_names() -> tuple[list[tuple[str, str, str]], int]:
    """返回 [(源文件, 模块路径, 组件名)], 以及解析失败数。"""
    found: list[tuple[str, str, str]] = []
    unparsed = 0
    for path in list(SRC.rglob("*.tsx")) + list(SRC.rglob("*.ts")):
        text = path.read_text(encoding="utf-8", errors="ignore")
        for m in LAZY.finditer(text):
            tail = text[m.end(): m.end() + 300]
            comp = COMPONENT.search(tail)
            if comp:
                found.append((path.name, m.group("path"), comp.group(1)))
            else:
                unparsed += 1
        for m in LAZY_PLAIN.finditer(text):
            module = m.group("path")
            # 已被上面的 .then 形态匹配过就跳过（避免重复）。
            if any(module == mod for _, mod, _ in found):
                continue
            # 直接 import 的形态：组件名 = 模块文件名（如 ./GoalsView -> GoalsView）。
            name = module.rstrip("/").split("/")[-1]
            found.append((path.name, module, name))
    return found, unparsed


def problems() -> tuple[list[str], int, int]:
    if not DIST_ASSETS.is_dir():
        return [], 0, 0  # 没有构建产物：跳过，不猜
    entries, unparsed = component_names()
    if not entries:
        return ["源码里一个懒加载目标都没解析出来——判据可能失效，按失败处理"], 0, unparsed
    corpus = []
    for js in DIST_ASSETS.glob("*.js"):
        corpus.append((js.name, js.read_text(encoding="utf-8", errors="ignore")))
    issues: list[str] = []
    for source, module, name in entries:
        hits = [fname for fname, text in corpus if name in text]
        if not hits:
            issues.append(
                f"{source} 的 lazy(import({module!r})) 取 {name}，"
                f"但产物里搜不到 {name}——点进去会白屏"
            )
    return issues, len(entries), unparsed


def main() -> int:
    if not DIST_ASSETS.is_dir():
        emit("跳过：apps/workbench-go/assets/dist 不存在（先打包再看这条）")
        return 0
    issues, checked, unparsed = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    note = f"，{unparsed} 个形态无法解析" if unparsed else ""
    emit(f"懒加载目标全部落地：{checked} 个组件在产物里都搜得到{note}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
