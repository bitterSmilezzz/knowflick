#!/usr/bin/env python3
"""守住「读 Go 的守卫必须有归属结论」——要么在 go 分片，要么写明为什么不在。

为什么需要：分片归属这件事我已经犯过四次（2026-12-09）。前三次靠"想一想"去查，
每次都只找到一部分；第四次改用脚本枚举「哪些 check_*.py 真的读 apps/workbench-go」，
立刻又找出漏掉的两道。**靠印象检查自己是不可靠的**，所以把枚举固化成守卫。

判据：每个读 Go 源码的 check_*.py，必须满足其一：
  · 出现在 GO_SCOPE_GUARDS（即必须在 go 分片里跑）；
  · 或出现在 NOT_GO_SCOPE（并附原因，说明它由什么触发、为什么不归 go 分片）。
两者都不在就报红并点名——新增守卫忘了登记时，这里会立刻拦住。

"读 Go" 两种写法都认（2026-12-09 两次补充）：
  · 整串 `apps/workbench-go` 出现在**代码行**里；
  · 或 `"apps"` 与 `"workbench-go"` 两个片段都出现在代码行里——有的守卫写成
    `Path(ROOT / "apps" / "workbench-go")`（check_no_cookie_jar.py 就是），
    只看整串会把它漏成 orphan，而 orphan 只是「注意」不是报红。

**注释行与文档字符串不算**（2026-12-09 实测误报）：判据收紧后，`check_gate_scopes.py`
因为清单里新增的一行注释「它扫 apps/workbench-go 里 Go 文件头部的注释」被误判成读 Go 的守卫。
注释是描述，不是行为——所以只看 `#` 之前的代码部分，并跳过三引号块。

**证明什么**：所有读 Go 的守卫都有明确的归属结论（在分片里，或有书面排除理由）。

**不能证明什么**：不判断排除理由写得对不对（那要靠人读）；
不覆盖「路径完全由变量拼出、两段字面量都不出现」的写法。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402
import check_gate_scopes as scopes  # noqa: E402

# 读 Go、但不归 go 分片：每条都要写触发条件，否则以后没人知道为什么排除。
NOT_GO_SCOPE = {
    "check_capability_reality.py": "文档声称 vs 实现存在——由文档改动触发",
    "check_clip_parity.py": "Kotlin ↔ TypeScript 剪藏规则表——由 shared/clip 触发",
    "check_doc_consistency.py": "文档与门禁文案一致——由文档改动触发",
    "check_doc_paths.py": "文档引用的仓库路径存在——由文档改动触发",
    "check_empty_scan_guards.py":
        "空扫描自检——由守卫判据的改动触发；它只是把 Go 目录移走再跑别的守卫，"
        "不编译也不跑 Go 测试，所以放 web 分片（Go 单测分片本来也跑不到它）。为使它有效，"
        "在 web 分片里加一步「扫描根失效时四个守卫都要报错」的下限检查",
    "check_doc_ui_phrases.py":
        "对账文档引用的界面按钮原文与源码文案——由文档或界面文案改动触发；"
        "它扫 Go 只为收 title: 一类原生窗口文案，不编译也不跑 Go 测试，放 web 分片就够",
    "check_no_auto_update.py":
        "隐私承诺的结构侧（更新 feed 键 / 自动更新依赖 / 广告 SDK）——由隐私页与去依赖的改动触发；"
        "它扫 Go 侧只为找有没有把 Sparkle 之类接进来，不编译也不跑 Go 测试，放 web 分片就够",
    "check_spec_status_claims.py":
        "规格开头的整体状态 vs 代码事实——由规格与文档改动触发；"
        "它读 Go 只为拿「表名 + 服务文件名」当实现线索（不编译、不跑 Go 测试），"
        "放 web 分片就够；表名来源是 schema.go，改表时 go 分片自己会跑 migrate 用例",
    "check_ui_entry_pointers.py":
        "界面/宿主里「从某菜单或托盘打开某功能」的指路是否指向真实入口——由界面与文案改动触发；"
        "它扫 Go 只为读宿主侧的用户文案（托盘是否存在、菜单项是否存在），不编译也不跑 Go 测试，"
        "放 web 分片就够；菜单项清单由它自己维护，菜单改动时 check_shortcut_parity 会同时在 go 分片报出差异",
    "check_background_assets.py":
        "前端主题资源 ↔ 嵌入目录是否一致——由 shared/assets 与改前端的改动触发；"
        "它只读 apps/workbench-go/assets/dist 这个**构建产物目录**（不编译 Go、不读 Go 源码），"
        "在 web 分片跑就够了，放进 go 分片会让资源改动也拖慢 Go 那一半",
}

PATH_LITERAL = "apps/workbench-go"
PATH_FRAGMENTS = ('"apps"', '"workbench-go"')
TRIPLE = '"""'


def code_only(text: str) -> str:
    """去掉文档字符串与行尾注释，只留代码。注释里提到路径不等于读它。"""
    lines = text.splitlines()
    kept = []
    in_doc = False
    for line in lines:
        stripped = line.strip()
        # 文档字符串开关：同一行出现两次视为开合在同一行（如单行 doc），否则翻转状态。
        if TRIPLE in stripped:
            if stripped.count(TRIPLE) % 2 == 1:
                in_doc = not in_doc
            continue
        if in_doc:
            continue
        code = line.split("#", 1)[0]
        if code.strip():
            kept.append(code)
    return "\n".join(kept)


def reads_go(path: Path) -> bool:
    text = code_only(path.read_text(encoding="utf-8", errors="ignore"))
    if PATH_LITERAL in text:
        return True
    return all(fragment in text for fragment in PATH_FRAGMENTS)


def main() -> int:
    listed = set(scopes.GO_SCOPE_GUARDS)
    excluded = set(NOT_GO_SCOPE)
    # 排除自身：本文件也含 "apps/workbench-go" 字面量，它不是被检查的对象。
    readers = sorted(p.name for p in (ROOT / "tools").glob("check_*.py")
                     if p.name != Path(__file__).name and reads_go(p))
    problems = [name for name in readers if name not in listed and name not in excluded]
    if problems:
        for name in problems:
            emit(f"::error::{name} 读 Go 代码，但既不在 GO_SCOPE_GUARDS 也不在 NOT_GO_SCOPE——"
                 "请决定它该在哪个分片跑，并写进对应清单", file=sys.stderr)
        return 1
    # 计数口径：分母是「读 Go 的守卫」，分子只数读 Go 且在清单里的那些——
    # 第一版用了 len(listed)，把「在清单里但不读 Go」的也数进去，10+4 会大于 13。
    in_scope = [n for n in readers if n in listed]
    excluded_readers = [n for n in readers if n in excluded]
    emit(f"归属结论完整：{len(readers)} 道读 Go 的守卫——"
         f"{len(in_scope)} 道在 go 分片、{len(excluded_readers)} 道有书面排除理由")
    orphans = sorted(listed - set(readers))
    if orphans:
        emit(f"注意：{', '.join(orphans)} 在 GO_SCOPE_GUARDS 里，但源码里找不到读 Go 的写法"
             "（可能已改名或不再读 Go）——不影响判定，但清单该跟着更新")
    return 0


if __name__ == "__main__":
    sys.exit(main())
