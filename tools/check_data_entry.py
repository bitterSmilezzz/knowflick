#!/usr/bin/env python3
"""守「桥接门面」与「领域组合层」的职责边界（批 2-C3）。

为什么需要这条：界面层有两个数据入口——
  `shell/store.ts`（198 个导出）是**命令级桥接门面**，与 Go 服务方法一一对应；
  `ui/workspace/repository.ts`（47 个导出）是**领域组合层**，把多个命令拼成一次业务动作。
实测 60 个界面文件直接 import store、13 个走 repository。两者各有其位，不是重复实现
（同名导出重叠 0），但**没有任何守卫**防住「同一个业务动作两边各写一份」。

口径（宁可漏报也不误报）：
1. 只查一件事：界面层有没有**直接**调用「组合级」命令——即那些在 repository 里
   已被包装成业务动作的底层命令。直接调它们等于绕开领域层，读/写规则会分叉。
2. 只认 REPOSITORY_ONLY 里显式登记的符号，不靠文件名或正则猜语义。
3. 允许的例外必须显式登记并写明依据。

退出码 0 = 没有绕开；1 = 有界面文件直接调用了领域层已包装的命令。
"""

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

UI_DIR = ROOT / "apps" / "workbench" / "src" / "ui"

# 这些底层命令已经被 repository 包装成业务动作，界面**不应该**再直接调用。
# 只登记有明确业务语义的（读/写配对、必须成套使用的那种）。
REPOSITORY_ONLY = {
    "dbSaveMaterial": "storeMaterial 负责「落盘 + 派生索引」成套语义",
    "dbUpsertCard": "storeCard 负责版本与冲突处理，直接调会跳过版本检查",
    "noteUpsert": "repository 的写入路径统一处理修订与冲突，直接调会绕过",
    "kbAddNote": "知识库成员关系要成套维护（含恢复），见 kbRestoreMembership",
    "noteDelete": "删除要与墓碑/索引同步，repository 里是一步业务动作",
}

# 允许直接调用的界面文件（每处写明依据）。
ALLOWED = {
    "ui/workspace/repository.ts": "领域层本身，当然要直接调底层命令",
    "ui/workspace/Workspace.tsx": "壳层聚合入口；后续步骤会逐步收敛（见 C3 计划）",
}


def main() -> int:
    if not UI_DIR.exists():
        emit("找不到 apps/workbench/src/ui——路径变了，先修守卫")
        return 1
    problems: list[str] = []
    for path in sorted(UI_DIR.rglob("*.ts")) + sorted(UI_DIR.rglob("*.tsx")):
        if path.name.endswith(".test.ts") or path.name.endswith(".test.tsx"):
            continue
        rel = path.relative_to(ROOT / "apps" / "workbench" / "src").as_posix()
        if rel in ALLOWED:
            continue
        text = path.read_text(encoding="utf-8")
        # 只认「直接调用」形态：symbol(  —— import 本身不算。
        for symbol, why in REPOSITORY_ONLY.items():
            if re.search(rf"\b{symbol}\s*\(", text):
                problems.append(f"{rel} 直接调用了 {symbol}，绕开领域层（{why}）")
    if problems:
        emit("界面绕过领域层（同一个业务动作两边各写一份，规则会分叉）：")
        for item in problems:
            emit(f"  - {item}")
        return 1
    emit(f"界面层没有绕开领域层：{len(REPOSITORY_ONLY)} 条已包装命令都没有被直接调用")
    return 0


if __name__ == "__main__":
    sys.exit(main())
