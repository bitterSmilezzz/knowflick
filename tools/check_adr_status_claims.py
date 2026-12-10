#!/usr/bin/env python3
"""文档里对 ADR 状态的转述，必须与该 ADR 自己的状态行一致。

为什么需要（2026-12-10 实测）：
  · `docs/adr/0043-e2ee-kdf-decision.md` 首行写「**已接受并实现**（2026-12-02）」，
    实现也确实落地了（`internal/e2ee/e2ee.go` 有 `VersionArgon2id = 2`，Argon2id 派生 + 旧版本保留解密）；
  · 但 `docs/product/specs/P3-MULTIDEVICE-SPEC.md` §3 仍写「ADR 尚未被接受，本节仍处阻塞态；
    `internal/e2ee` 未做任何改动」，`docs/product/README.md` 仍写「E2EE 待批准 ADR-0043」。
  同仓两份文档对同一件事给出相反结论，读的人只能靠猜。这不是笔误——它会直接导致
  「本来可以开工的活被当成阻塞」或「还没拍板的事被当成已决」。

判据（宁可漏报也不误报）：
  · 只认能解析出状态行的 ADR（`状态：**…**`），没有状态行的不参与；
  · 只检查「已接受 / 已批准 / 已实现」这一类**正面**状态的 ADR——
    提案、待批、被替代的 ADR 被别的文档说成「阻塞」是对的，不该报红；
  · 只在**同一行**同时出现 ADR 编号与该 ADR 的「阻塞 / 待批准 / 未开工 / 未做任何改动 / 尚未」
    这类字样时才判红——跨行语义要判准就得写解析器，那是另一类工具的活。

证明什么：文档不会把「已落地的 ADR」说成仍然阻塞/待批。
不能证明什么：不检查「已实现」是否真的实现（那是代码与用例的事）；
不覆盖跨行、跨句、代词指代（如「上述决策仍未批准」）。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

ADR_DIR = ROOT / "docs" / "adr"
DOC_GLOBS = ("docs/**/*.md",)

# 正面状态：这些词说明 ADR 已经定下来（或已经做完）。
SETTLED = ("已接受", "已批准", "已实现", "已采纳")

# 「别的文档还在说**这个 ADR 本身**没定下来」的字样。
#
# 必须把「ADR 的状态」与「功能的实现状态」分开（2026-12-10 实测误报）：
# P3 状态表里写「同步通道加密未开工（不等于 ADR 未批准）」——这句话是**对的事实**
# （e2ee 确实还没接进同步分片），但第一版判据见到「未开工」就报红，逼着人把正确的话删掉。
# 所以这里只收「说 ADR 未定案」的词，不收「说功能没做完」的词；后者与本守卫无关。
STALE = (
    "尚未被接受",
    "尚未批准",
    "待批准",
    "未获批准",
    "仍待批准",
    "仍处阻塞",
    "仍然阻塞",
    "仍阻塞",
    "仍为阻塞",
    "未做任何改动",
)

# 但有一类「功能没做完」的话，若与 ADR 状态直接连在一起说，仍属口径错——
# 例如「ADR 尚未开工」。所以再补一条：ADR 编号紧邻这些词时也算。
ADR_THEN_UNSTARTED = re.compile(
    r"ADR-0?([0-9]{3,4}).{0,12}(未开工|尚未开工|未开始|尚未实现)"
)

ADR_MENTION = re.compile(r"ADR-0?([0-9]{3,4})")


def adr_status() -> dict[str, tuple[str, bool]]:
    """返回 {ADR 编号: (状态原文, 是否已定下来)}。"""
    result: dict[str, tuple[str, bool]] = {}
    for path in sorted(ADR_DIR.glob("*.md")):
        text = path.read_text(encoding="utf-8", errors="ignore")
        m = re.search(r"状态[：:]\s*\*\*(.*?)\*\*", text)
        if not m:
            continue
        raw = m.group(1)
        number = path.name[:4]
        settled = any(word in raw for word in SETTLED) and not raw.lstrip().startswith("提案")
        # 「已接受，但……已由 ADR-0002 替代」这类也算已定下来（它确实有结论）。
        result[number] = (raw, settled)
    return result


def problems() -> tuple[list[str], int]:
    status = adr_status()
    issues: list[str] = []
    checked = 0
    if not status:
        return ["docs/adr 里解析不出任何 ADR 状态行——守卫无法判定，按失败处理"], 0
    adr_dir_str = str(ADR_DIR)
    for pattern in DOC_GLOBS:
        for path in ROOT.glob(pattern):
            # **按目录比较，不要按字符串前缀**（2026-12-10 实测踩到）：
            # `docs/adr_status_probe_tmp.md` 的路径以 "docs/adr" 开头，用 startswith
            # 会把 docs/ 下的任何以 adr 开头的文件都当成 ADR 正文跳过——
            # 反向自检里三个变异全部漏报，就是这么来的。
            try:
                path.relative_to(ADR_DIR)
                continue  # ADR 自己的身体不用查（它就是权威）
            except ValueError:
                pass
            if path.name.endswith(".test.md"):
                continue
            for line_no, line in enumerate(path.read_text(encoding="utf-8", errors="ignore").splitlines(), 1):
                if not ADR_MENTION.search(line):
                    continue
                for number in ADR_MENTION.findall(line):
                    number = number.zfill(4)
                    entry = status.get(number)
                    if entry is None or not entry[1]:
                        continue
                    checked += 1
                    stale_hit = [w for w in STALE if w in line]
                    # 第二类：ADR 编号紧邻「未开工」这类词（如「ADR-0043 未开工」）。
                    # 单独的「功能未开工」不算——见 STALE 上方注释。
                    if not stale_hit and ADR_THEN_UNSTARTED.search(line):
                        stale_hit = [ADR_THEN_UNSTARTED.search(line).group(2)]
                    if stale_hit:
                        try:
                            shown = path.relative_to(ROOT)
                        except ValueError:
                            shown = path
                        issues.append(
                            f"{shown}:{line_no} 把 ADR-{number} 说成「{stale_hit[0]}」，"
                            f"但该 ADR 自己的状态是「{entry[0]}」——口径必须一致"
                        )
    return issues, checked


def main() -> int:
    issues, checked = problems()
    if issues:
        for issue in issues:
            emit(f"::error::{issue}", file=sys.stderr)
        return 1
    emit(f"文档对 ADR 状态的转述与 ADR 自身一致（核了 {checked} 处提及已定案的 ADR）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
