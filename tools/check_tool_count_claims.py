#!/usr/bin/env python3
"""守住「文档里写的工具数量必须与索引实际列出一致」。

为什么需要：差距表里写"18 个工具"，而索引实际已列到 20 个——因为我后来新增了两个守卫，
数字没跟着更新。这类**硬编码计数**最容易过期：没人会因为"数字不对"而报错，
读者却会拿它做判断（"只有 18 个，够用吗"）。

判据：扫描文档里形如「（N 个工具」或「N 个工具，索引」的表述，与
check_acceptance_index.py 实际解析出的工具数比对，不一致就报红。

**证明什么**：文档里声明的工具数与索引实际内容一致。

**不能证明什么**：
- 不检查其它形式的计数（如"41 道守卫"这类，会随新增守卫漂移，本文件不追）；
- 不判断工具本身是否有效；
- **不覆盖美术数量**（那由 check_dynamic_imports_declared 与人工核对分担，见下）。

`THIRD_PARTY_NOTICES.md` 里另有两处具体数字：「42 张」底图与「120 个」前端生产依赖。
前者 2026-12-09 实测 `ls shared/assets/bg/*.webp | wc -l` = 42，对得上；
后者由 `npm ls --omit=dev --all --parseable | wc -l` 得出（去掉首行项目根目录）。
这两个数字**没有自动化守卫**——它们随素材与依赖变化，加守卫会引入 npm/go 命令依赖，
让本机门禁变慢且不可离线跑。所以这里如实说明：**它们是人工核对的**。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

INDEX = ROOT / "docs" / "MACOS_ACCEPTANCE_INDEX.md"
CLAIM_FILES = (
    ROOT / "docs" / "MACOS_RELEASE_GAP_2026-12-09.md",
)
TOOL_REF = re.compile(r"tools/[A-Za-z0-9_./-]+")
CLAIM = re.compile(r"(\d+)\s*个工具")


# 第四节把 check_* 单列说明「它们不是这里的验收工具」，所以计数必须**只统计
# 第一、二节的验收条目**。原来数全文引用，一旦正文提到守卫就虚高——实测把工具路径
# 补全后从 22 变成 25，差的三处全是第四节正文（含证据表守卫与主题资源守卫），
# 那不是「工具数变了」，而是数法把说明文字算进了清单。
SECTION_END = "## 三、必须真人"


def actual_count() -> int:
    text = INDEX.read_text(encoding="utf-8")
    cut = text.find(SECTION_END)
    if cut < 0:
        cut = len(text)
    refs = sorted(set(TOOL_REF.findall(text[:cut])))
    return len(refs)


def main() -> int:
    actual = actual_count()
    problems = []
    for path in CLAIM_FILES:
        if not path.exists():
            continue
        text = path.read_text(encoding="utf-8")
        for match in CLAIM.finditer(text):
            claimed = int(match.group(1))
            if claimed != actual:
                line_no = text[:match.start()].count("\n") + 1
                problems.append(f"{path.name}:{line_no} 写 {claimed} 个工具，实际 {actual} 个")
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    emit(f"工具数量声明一致：索引实际 {actual} 个，文档里的计数都对得上")
    return 0


if __name__ == "__main__":
    sys.exit(main())
