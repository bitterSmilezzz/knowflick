#!/usr/bin/env python3
"""核对**不可撤销的删除**在界面上都有二次确认。

背景：几处删除，只有两处有确认——
- 删除知识卡：二次点击确认（点一下变成「确认」，四秒后自动收回）；
- 删除认知产物：`window.confirm`；
- **删除订阅：没有**——一个「×」图标按钮，点一下订阅就永久消失
  （`db_delete_subscription` 是硬删除，没有回收站），
  而它就挨着「立即抓取」与开关，很容易误点；
- **清空手写笔迹**：也没有——一笔一下就没了，而「撤销」只退一笔。

**为什么用脚本守，而不是单测**：前端没有 DOM 测试环境
（`vite.config.ts` 是 `environment: "node"`，也没装 jsdom / testing-library），
服务端渲染看不到**点击之后**的状态——所以「点了直接删」的退化版本，
单测照样绿。脚本读源码，能看见接线。

判据：**点一下就直接做不可逆的事的点击处理器，它自己必须经由确认入口。**
不是「这个文件里有没有确认」——那样只要文件里别处有确认就糊弄过去了。

范围说明：这条查的是**界面入口**（用户点下去的那一下）。
更底层的存储调用在数据层，由界面入口挡在确认之后——不在本守卫范围内。
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
UI = ROOT / "apps/workbench/src/ui/workspace"

sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

# 点击处理器里出现这些，就是「点一下就不可逆」。
DESTRUCTIVE = re.compile(
    r"\b(onDelete|dbDelete\w*|deleteCard|deleteArtifact|deleteMaterial|"
    r"clearInk|clearAll|clearList|resetAll)\b"
)

# 与删除同级、但此前**不在视野里**的一类：恢复备份。
# 2026-12-10 实测：`restoreFromBackup` 有 3 个界面入口（拖放、设置页按钮、文件选择器），
# 全都**没有二次确认**；它按 id 合并且会替换设置、写库，属不可逆动作。
# 这里先把它纳入「不可逆动作」的识别范围，**但不改产品行为**——加不加确认是产品决策。
# 因此该名单与 CONFIRMATION 分开维护：扩识别范围不会立刻让守卫红，
# 由 KNOWN_UNCONFIRMED 显式登记，等产品决定后再收紧。
RESTORE = re.compile(
    r"\b(onRestore\w*|restoreFromBackup|restoreKfBackup|restoreMergeSnapshot)\b"
)

# 「点一下就没了、也没有撤销」的另一类：清空某个记录列表。
# 2026-12-10 实测：`onClearSearchHistory` 在 `ListHeader` 里是 `onClick={onClearSearchHistory}`，
# 而它的实现 `useSearchHistory.clear` 直接 `persist([])` 把历史存成空——无确认、无撤销。
# 原有 DESTRUCTIVE 只认 `clearList`/`clearAll`，漏了这种具体的 `clear*History`。
PURGE = re.compile(
    r"\b(onClear(Search|Recent|All)?History|clearSearchHistory|clearRecent\w*)\b"
)

# 已知「点了就做、但暂时不加确认」的入口：必须有书面理由，否则视为漏检。
# **2026-12-10 已清空**：四个登记过的入口现在都有二次确认，所以这张表回到空。
# 过程中纠正了一个错登记——`restoreMergeSnapshot` 一直就有 `window.confirm`
# （`WorkspaceSettings.tsx` 里处理器首行），上一轮把它写成「无二次确认」是判据只看
# onClick 外层接线、没进处理器体内造成的误记。其余三处是本轮补上的：
#   · `restoreFromBackup`（拖放 .kfbackup / 文件选择）——在处理器入口确认，带文件名；
#   · `onRestoreKfBackup`（设置页「从备份包恢复…」）——按钮确认后再选文件；
#   · `onClearSearchHistory`（「最近搜索」清空）——轻确认，写明不可恢复。
# 空表是有意的：以后**新增**的无确认恢复/清空入口会直接被点名报红，不再需要人工登记。
KNOWN_UNCONFIRMED: dict[str, str] = {}

# 二次确认的入口。**必须出现在这个处理器自己身上**。
CONFIRMATION = re.compile(
    r"(useDeleteConfirm\s*\(|deleteConfirmLabels\s*\(|window\.confirm\s*\(|"
    r"confirmDialog\s*\(|confirmDelete|confirm\.request\s*\(|requestDelete\s*\(|requestClear\s*\()"
)

# `onClick={...}` / `onClick={() => ...}` / `onClick={handler}`。
# 支持至少 4 层嵌套花括号（例如 onClick={() => { void (async () => { confirmDialog({ ... }) })() }}）。
def _match_braced(text: str, start: int) -> int | None:
    depth = 0
    for idx in range(start, len(text)):
        ch = text[idx]
        if ch == "{":
            depth += 1
        elif ch == "}":
            depth -= 1
            if depth == 0:
                return idx + 1
    return None


ON_CLICK_START = re.compile(r"onClick=")
ON_CLICK_IDENT = re.compile(r"[A-Za-z_$][\w.$]*")


def handlers(text: str):
    """逐个取出 onClick 处理器的代码（支持任意深度的嵌套花括号）。"""
    for match in ON_CLICK_START.finditer(text):
        pos = match.end()
        if pos < len(text) and text[pos] == "{":
            end = _match_braced(text, pos)
            if end is None:
                continue
            body = text[pos:end]
        else:
            ident = ON_CLICK_IDENT.match(text, pos)
            if not ident:
                continue
            body = ident.group(0)
        line = text[: match.start()].count("\n") + 1
        yield line, body


# 处理器里调用了某个本地函数时，要跟着看**那个函数**有没有确认。
LOCAL_CALL = re.compile(r"\b([A-Za-z_$][\w$]*)\s*\(")


def called_functions(text: str, body: str) -> list[str]:
    """取出处理器里调用的本地函数名（排除 React 与内建）。"""
    known = set(LOCAL_CALL.findall(text))
    used = [name for name in LOCAL_CALL.findall(body) if name in known]
    return used


def confirmed_in_targets(names, functions: dict[str, list[str]]) -> bool:
    """被调函数体里是否已经有二次确认（`window.confirm` / requestDelete 之类）。"""
    for name in names:
        body = functions.get(name)
        if not body:
            continue
        if CONFIRMATION.search("\n".join(body)):
            return True
    return False


def bare_body(body: str) -> str:
    """剥掉 onClick={...} 取出来的那一层花括号，得到处理器自己的代码。"""
    stripped = body.strip()
    if stripped.startswith("{") and stripped.endswith("}"):
        stripped = stripped[1:-1].strip()
    return stripped


def function_bodies(text: str) -> dict[str, list[str]]:
    """文件里每个本地函数体（按 `function 名(` 或 `const 名 = (` 找）。"""
    result: dict[str, list[str]] = {}
    lines = text.splitlines()
    for index, line in enumerate(lines):
        match = re.match(r"\s*(?:async\s+)?function\s+([A-Za-z_$][\w$]*)\s*\(", line)
        if not match:
            match = re.match(
            r"\s*const\s+([A-Za-z_$][\w$]*)\s*=\s*(?:async\s*)?(?:\([^)]*\)|[A-Za-z_$][\w$]*)\s*(?:=>|:\s*async)",
            line,
        )
        if not match:
            continue
        name = match.group(1)
        depth = 0
        body: list[str] = []
        for probe in lines[index:]:
            body.append(probe)
            depth += probe.count("{") - probe.count("}")
            if depth <= 0 and "{" in "".join(body):
                break
        result[name] = body
    return result


def main() -> int:
    problems: list[str] = []
    checked = 0

    for path in sorted(UI.glob("*.tsx")):
        if path.name.endswith(".test.tsx"):
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        lines = text.splitlines()
        functions = function_bodies(text)
        for lineno, body in handlers(text):
            checked += 1
            if CONFIRMATION.search(body):
                continue

            # 处理器自己可能就写着破坏性调用，也可能只是调一个本地函数
            # （删除产物的点击调的是 `remove(artifact)`，破坏性在 `remove` 里）。
            # 所以「破坏性」要在处理器**和它调用的函数**里一起找。
            called = [
                name
                for name in called_functions(text, body)
                if name not in ("setState", "useState", "useEffect", "useRef", "useMemo", "useCallback")
            ]
            targets = [body] + ["\n".join(functions[name]) for name in called if name in functions]

            # **先看处理器自己的内联体**：`onClick={() => { if (!window.confirm(...)) return; ... }}`
            # 这种写法里确认就在处理器上，不必再往下追。实测踩过：`onRestoreKfBackup`
            # 与 `onClearSearchHistory` 补上内联确认后，若判据只追「被调函数」就会一直报红。
            inline = bare_body(body)
            if CONFIRMATION.search(inline):
                continue

            # 恢复类入口：与删除同级检查，但按 KNOWN_UNCONFIRMED 登记。
            # 这样「又新增一个无确认的恢复入口」会被点名，而已登记的那个不报红。
            # 恢复入口有两种接线形态，都要认：
            #   ① onClick={() => { void restoreFromBackup(x); }}  —— 处理器体内直接调用；
            #   ② onClick={onRestoreKfBackup}                     —— 处理器体只是标识符名。
            # 实测踩过：只按 ① 找时，设置页那个恢复按钮完全不在视野里（found=0）。
            candidates = list(called)
            # 处理器体可能是 `{onRestoreKfBackup}`（**带花括号**，实测就是这个形态）、
            # `onRestoreKfBackup`、或 `{() => void restoreFromBackup(p)}`。
            # 先剥掉一层花括号，再按「裸标识符」或「体内调用」两种取。
            bare = body.strip()
            if bare.startswith("{") and bare.endswith("}"):
                bare = bare[1:-1].strip()
            if re.fullmatch(r"[A-Za-z_$][\w.$]*", bare):
                candidates.append(bare)
            else:
                candidates.extend(re.findall(r"[A-Za-z_$][\w.$]*", bare))
            # 清空记录类（如「清空最近搜索」）：与恢复同样按 KNOWN_UNCONFIRMED 登记，
            # 新出现的无确认清空入口会被点名。
            purge_hits = [
                name for name in candidates
                if PURGE.search(name) and name not in KNOWN_UNCONFIRMED
            ]
            if purge_hits and confirmed_in_targets(purge_hits, functions):
                purge_hits = []
            if purge_hits:
                problems.append(
                    f"{path.name}:{lineno} 调用清空入口 {purge_hits[0]} 却没有二次确认——"
                    f"清空记录不可撤销；要保留的话登记进 KNOWN_UNCONFIRMED 并写理由"
                )
                continue

            restore_hits = [
                name for name in candidates
                if RESTORE.search(name) and name not in KNOWN_UNCONFIRMED
            ]
            # 确认也可能写在**被调函数体内**（`restoreMergeSnapshot` 的 window.confirm
            # 就在函数首行，而 onClick 只写了 `() => void restoreMergeSnapshot(p)`）。
            # 只有「处理器与被调函数都没有确认」才算漏检。
            if restore_hits and confirmed_in_targets(restore_hits, functions):
                restore_hits = []
            if restore_hits:
                problems.append(
                    f"{path.name}:{lineno} 调用恢复入口 {restore_hits[0]} 却没有二次确认——"
                    f"恢复会写库且不可逆；要保留的话登记进 KNOWN_UNCONFIRMED 并写理由"
                )
                continue

            if not any(DESTRUCTIVE.search(target) for target in targets):
                continue

            # 确认必须在**其中之一**里。
            if any(CONFIRMATION.search(target) for target in targets):
                continue
            try:
                shown = path.relative_to(ROOT)
            except ValueError:
                shown = path
            problems.append(
                f"{shown}:{lineno} 的点击处理器直接做不可撤销的事，"
                f"没有经由二次确认：{lines[lineno - 1].strip()[:90]}"
            )

    if problems:
        emit("有不可撤销的操作缺二次确认：")
        for p in problems:
            emit(f"  - {p}")
        return 1

    if checked == 0:
        emit("::error::检查了 0 个点击处理器——界面目录失效时这条会静默通过，按失败处理", file=sys.stderr)
        return 1
    emit(f"不可撤销的删除都有二次确认：检查了 {checked} 个点击处理器")
    return 0


if __name__ == "__main__":
    sys.exit(main())
