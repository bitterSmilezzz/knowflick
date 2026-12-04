#!/usr/bin/env python3
"""check_data_entry.py 的反向测试：确认它真的抓得住三类越界。

为什么要有：守卫写完后显示「通过」是常态，但「通过」不等于「在守东西」。
这里为每条规则各造一次违规，确认**必须**报红并点名，再删掉确认恢复。

五条探针（每条覆盖一个真实分支，不是重复造同一处）：
1. 界面直接调用已包装命令（绕开领域层）；
2. `inShell` 从 `shell/store` 取：跨目录写法（`../shell/store`）；
3. 同上但**同目录写法**（`./store`）且在多行 import 块里——第一版守卫两种都漏；
4. 白名单新增违规文件（extra 分支）；
5. 白名单留着已迁完文件（gone 分支）。

临时文件放 src 下并以 zz 开头，用完立刻删除（不入库）。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "apps" / "workbench" / "src"
CHECK = ROOT / "tools" / "check_data_entry.py"

PROBE = SRC / "ui" / "zzDataEntryProbe.ts"
PROBE_SOURCE = """
import { noteUpsert } from "../shell/store";

export async function bypass(note: unknown) {
  await noteUpsert(note as never);
}
"""

INSHELL_PROBE = SRC / "ui" / "zzInShellProbe.ts"
INSHELL_PROBE_SOURCE = """
import {
  inShell,
  dbListUnembeddedCardIds,
} from "../shell/store";

export function where() {
  return inShell();
}
"""

DOT_PROBE = SRC / "shell" / "zzInShellDotStoreProbe.ts"
DOT_PROBE_SOURCE = """
import {
  inShell,
} from "./store";

export function where() {
  return inShell();
}
"""

OPEN_PROBE = SRC / "ui" / "zzOpenExternalProbe.ts"
OPEN_PROBE_SOURCE = """
import { openExternalUrl } from "../shell/store";

export async function go(u: string) {
  await openExternalUrl(u);
}
"""

ALREADY_MIGRATED = "ui/workspace/ListHeader.tsx"
STILL_PENDING = "ui/workspace/CreativeView.tsx"

def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr

def probe_red(path: Path, source: str, needle: str, label: str) -> int:
    """写探针 -> 期望报红并点名 -> 删除。返回 0 表示通过。"""
    try:
        path.write_text(source, encoding="utf-8")
        code, text = run()
        if code == 0:
            print(label + "：制造违规后仍然通过——这条规则没在守：")
            print(text)
            return 1
        if needle not in text:
            print(label + "：报红了但没点名（找 " + needle + "）：")
            print(text)
            return 1
    finally:
        if path.exists():
            path.unlink()
    return 0

def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1
    for p in (PROBE, INSHELL_PROBE, DOT_PROBE, OPEN_PROBE):
        if p.exists():
            print("探针已存在，先清理：" + str(p))
            p.unlink()

    if probe_red(PROBE, PROBE_SOURCE, "noteUpsert", "绕开领域层") != 0:
        return 1
    if probe_red(INSHELL_PROBE, INSHELL_PROBE_SOURCE, "zzInShellProbe", "inShell 从 ../shell/store 取") != 0:
        return 1
    if probe_red(DOT_PROBE, DOT_PROBE_SOURCE, "zzInShellDotStoreProbe", "inShell 从 ./store 取") != 0:
        return 1
    # 平台能力的第二个符号：openExternalUrl 同样不许从命令门面取。
    if probe_red(OPEN_PROBE, OPEN_PROBE_SOURCE, "zzOpenExternalProbe", "openExternalUrl 从 store 取") != 0:
        return 1

    guard = CHECK.read_text(encoding="utf-8")

    # 3a：白名单留着已迁完的文件（gone 分支）。
    anchor = "STORE_IMPORT_ALLOWED: dict[str, str] = {\n"
    if anchor not in guard:
        print("白名单定义行找不到，测试过期")
        return 1
    stale_line = '    "' + ALREADY_MIGRATED + '": "待迁（C3 后续批次）",\n'
    try:
        CHECK.write_text(guard.replace(anchor, anchor + stale_line, 1), encoding="utf-8")
        code, text = run()
        if code == 0:
            print("白名单留着已迁完文件仍然通过——「过期未删」没在守：")
            print(text)
            return 1
        if ALREADY_MIGRATED not in text:
            print("报红了但没点名过期条目：")
            print(text)
            return 1
    finally:
        CHECK.write_text(guard, encoding="utf-8")

    # 3b：把仍待迁的文件移出白名单（extra 分支）。
    entry = '    "' + STILL_PENDING + '": "待迁（C3 后续批次）",\n'
    if entry not in guard:
        print("白名单里找不到 " + STILL_PENDING + "，测试过期")
        return 1
    try:
        CHECK.write_text(guard.replace(entry, "", 1), encoding="utf-8")
        code, text = run()
        if code == 0:
            print("把仍 import store 的文件移出白名单仍然通过——「新增违规」没在守：")
            print(text)
            return 1
        if STILL_PENDING not in text:
            print("报红了但没点名新增者：")
            print(text)
            return 1
    finally:
        CHECK.write_text(guard, encoding="utf-8")

    code, text = run()
    if code != 0:
        print("恢复后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：绕开领域层 / inShell 两种写法 / openExternalUrl 从 store 取 / 白名单新增 / 白名单过期，六条探针都报红并点名；清理后恢复通过")
    return 0

if __name__ == "__main__":
    sys.exit(main())
