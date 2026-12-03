#!/usr/bin/env python3
"""check_data_entry.py 的反向测试：确认它真的抓得住「绕开领域层」。

为什么要有：守卫写完后显示「通过」是常态，但「通过」不等于「在守东西」。
这里用一个**临时界面文件**制造违规，确认它报红，再删掉确认恢复。
临时文件放在 apps/workbench/src/ui/ 下并以 zz 开头，用完立刻删除（不入库）。
"""

import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
CHECK = ROOT / "tools" / "check_data_entry.py"
PROBE = ROOT / "apps" / "workbench" / "src" / "ui" / "zzDataEntryProbe.ts"

PROBE_SOURCE = """
import { noteUpsert } from "../shell/store";

export async function bypass(note: unknown) {
  await noteUpsert(note as never);
}
"""


def run() -> tuple[int, str]:
    r = subprocess.run([sys.executable, str(CHECK)], capture_output=True, text=True)
    return r.returncode, r.stdout + r.stderr


def main() -> int:
    base, out = run()
    if base != 0:
        print("仓库当前不该报红，实际：")
        print(out)
        return 1
    if PROBE.exists():
        print(f"探针文件已存在，先清理：{PROBE}")
        PROBE.unlink()

    try:
        PROBE.write_text(PROBE_SOURCE, encoding="utf-8")
        code, text = run()
        # 制造违规之后**必须**报红（returncode != 0）。
        if code == 0:
            print("制造绕开后仍然通过——守卫没在守东西：")
            print(text)
            return 1
        if "noteUpsert" not in text:
            print("报红了但没指名是哪个符号，定位不了：")
            print(text)
            return 1
    finally:
        if PROBE.exists():
            PROBE.unlink()

    code, text = run()
    if code != 0:
        print("删掉探针后仍然报红——有残留：")
        print(text)
        return 1
    print("反向测试通过：临时违规会报红并指名符号，删除后恢复通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
