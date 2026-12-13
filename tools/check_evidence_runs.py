#!/usr/bin/env python3
"""证据表里「这一轮验过某个提交」的说法，必须能在那一轮的历史里找得到。

为什么：证据表的每一行都是一次「云端已验证」的声明。但 **run 的 headSha 不等于它验过的提交**——
headSha 只是那一轮的分支顶端。我两次把「写这一行时手上的最新提交」当成「那一轮验过的提交」
（2026-12-09 实测）：
  · `eaaa36e8` 被写进 run 48180820313，而那一轮的顶端是 `cbadfc51`；
  · `be3322f2` 被写进 run 48168438002，而那一轮的顶端是 `1e1306b3`。
两轮的 conclusion 都是 success，所以从「run 绿不绿」根本看不出来——只有比对祖先关系才会露。
这类假绿比「把 cancelled 记成通过」更隐蔽：run 是真的，只是它没验过你写的那个人。

判据（宽松但可判）：行里声称的提交必须是该 run 的 headSha **本身或它的祖先**。
- 是 headSha 本身 → 那一轮就是验它；
- 是祖先 → 也算覆盖（那一轮的分支顶端更新，同一份代码里包含它）；
- 不是祖先 → 报红并点名「这一轮没验过它」。

**这个工具只能证明「那一轮的历史包含该提交」，不能证明那一轮的结论适用于它**——
例如某轮在提交 X 之后才失败，X 本身仍是绿的，这需要读 job 的失败点，工具看不出来。

只在**本机**跑：它要 `gh` 与网络（读各 run 的 headSha）。CI 里没有 token，
所以它不进 `tools/verify_workbench.sh`；纯判据逻辑由 `test_check_evidence_runs.py` 守住。

用法：
  python3 tools/check_evidence_runs.py                  # 核整张证据表
  python3 tools/check_evidence_runs.py --branch <分支>
"""
import argparse
import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

EVIDENCE = ROOT / "docs" / "EVIDENCE_E1_E2_LOCAL_2026-12-05.md"
# 两种列序都要认（2026-12-12 补）：证据表先后用过
#   ① `| \`sha\`（日期） | [run](…) | 结论 |`   ← 早期格式
#   ② `| 描述 | [run](…) | \`sha\` 结论 |`   ← 现在的格式
# 第一版只认 ①，于是 ② 的行**一条都没被解析**：守卫照样打印「182 行全部核过」，
# 而 202 条带 run 链接的行里有 20 条（1091–1111 连续段）从未参与核对——
# 比漏报本身更糟的是它说自己核过了。所以两条正则都列，且 parse_rows 之外
# 另有一条断言「带 run 链接的行必须全部被解析」（见 coverage_gap）。
ROW = re.compile(
    r"\|\s+`([0-9a-f]{8})`.*?\[(\d+)\]\(https://github\.com/\S+/actions/runs/(\d+)\)"
)
# 列序 ②：run 链接在前，SHA 在后（可带反引号，也可能裸写）。
ROW_LINK_FIRST = re.compile(
    r"\[(\d+)\]\(https://github\.com/\S+/actions/runs/(\d+)\)\s*\|\s*`?([0-9a-f]{8})`?"
)
_RUN_LINK = re.compile(r"https://github\.com/\S+/actions/runs/(\d+)")
# 行内出现的短提交号（8 位、带反引号）。多 run 行按它做位置配对。
_SHA_AFTER_CELL = re.compile(r"`([0-9a-f]{8})`")

# 声称「这一轮是绿的」的判据：只看**结论段开头**，不在全文找关键词。
#
# 2026-12-10 实测踩到：第一版用 `全绿|通过|success` 全文匹配，把八行**诚实的失败记录**
# 全部误报——那些行写着「**失败（真实红灯）**：……不是通过也不是失败」「**被取消**……」，
# 里面的「通过」出现在否定语境里。判据必须看结论段是**以什么开头**：
#   · 以「**失败**」「**被取消**」「失败」「被取消」开头 → 如实记录，不查；
#   · 以「四项全绿」「全绿」「通过」开头 → 声称绿，才去核 conclusion。
CLAIM_GREEN = re.compile(r"^\s*\*?\*(?:四项)?全绿|^\s*通过", re.I)
# 明确记录为失败/取消的写法（优先级高于 CLAIM_GREEN，避免「失败：…不是通过」被误判）。
CLAIM_BAD = re.compile(r"^\s*\*?\*?(?:失败|被取消|取消)")


def parse_rows(text: str) -> list[tuple[str, str, int, str]]:
    """抽出 (提交短号, 链接文字里的 run id, 行号, URL 里的 run id)。

    链接文字与 URL 对不上时，两处都要带回去：2026-12-09 我做反向验证时只改了文字、
    守卫只读 URL，差点就没被抓住——读者看见的却是文字那个号。
    """
    found = []
    for number, line in enumerate(text.splitlines(), 1):
        match = ROW.search(line)
        if match:
            found.append((match.group(1), match.group(2), number, match.group(3)))
            continue
        # 列序 ②：run 在前、SHA 在后。反引号是可选的——裸写也认，
        # 但**必须**是同一条行里的那个 SHA，不跨行、不按「出现的第一个 8 位」猜。
        match2 = ROW_LINK_FIRST.search(line)
        if match2:
            # 一行里可以有**多个** run 与多个提交（「A/B 两轮各四项全绿」那种写法，
            # 实测 7 行）。只取第一对会把第二个 run 配给第一个提交——守卫于是报
            # 「这一轮没验过它」，而其实配对只是被我拆错了。多 run 行按**位置**一一对应：
            # 第 k 个 run ↔ 第 k 个 SHA；数量对不上就整行略过交给 coverage_gap 报出来。
            runs = [m.group(1) for m in _RUN_LINK.finditer(line)]
            shas = _SHA_AFTER_CELL.findall(line)
            if len(runs) == len(shas) and len(runs) > 1:
                for run_id, sha in zip(runs, shas):
                    found.append((sha, run_id, number, run_id))
            else:
                found.append((match2.group(3), match2.group(1), number, match2.group(2)))
    return found


def coverage_gap(text: str) -> list[int]:
    """带 run 链接、却没被 parse_rows 认出的行号。

    为什么需要这条：`audit` 只会核它**解析到**的行，未解析的行不会被报成任何问题。
    2026-12-12 实测——列序改了之后 20 条行静默退出核对，而工具照样打印
    「182 行全部核过」。漏报不稀奇，**说「全部核过」才是真问题**。
    """
    parsed = {row[2] for row in parse_rows(text)}
    return [
        number
        for number, line in enumerate(text.splitlines(), 1)
        if _RUN_LINK.search(line) and number not in parsed
    ]


def audit(entries, heads, resolve, is_ancestor, claims=None, lookup=None):
    """返回分类后的失败清单；四个依赖全部注入，便于脱离网络测试。

    claims: {行号: 行文}，用于核对「声称绿而实际红」——缺省空字典，
    旧调用方式仍然可用（不因新增一类检查破坏既有测试）。

    entries: [(sha, run_id, lineno)]
    heads:   {run_id: headSha}
    resolve: sha -> 完整 sha 或 None
    is_ancestor: (sha, head) -> bool
    """
    claims = claims or {}
    mismatched, missing_run, missing_sha, not_covered, wrongly_green = [], [], [], [], []
    for sha, text_run_id, number, run_id in entries:
        # run_id 取 URL 里的那个：它才是真实 run；链接文字只用于核对读者看到的号。
        if text_run_id != run_id:
            mismatched.append((sha, text_run_id, run_id, number))
        info = heads.get(run_id)
        if info is None and lookup is not None:
            # `run list --limit 200` 只覆盖最近 200 轮；分支上轮次一多，早先的行会被挤出窗口。
            # 那时 heads 里没有，但 run 本身存在（实测 47561951557 与 47563707589 都能被
            # `gh run view` 读到 conclusion=success）。查询窗口的局限不该被报成证据造假。
            info = lookup(run_id)
        if info is None:
            missing_run.append((sha, run_id, number))
            continue
        # **两种格式都接受**（2026-12-10）：旧用例注入的是 {run_id: headSha} 字符串，
        # 新增了 conclusion 之后 remote_heads 返回 {run_id: {...}} 字典。
        # 判据只依赖 headSha 时不该强迫所有既有用例改格式——那会让改动波及无关测试。
        if isinstance(info, str):
            head, conclusion = info, ""
        else:
            head, conclusion = info["headSha"], info.get("conclusion") or ""
        full = resolve(sha)
        if full is None:
            missing_sha.append((sha, run_id, number))
            continue
        if not is_ancestor(full, head):
            not_covered.append((sha, run_id, number, head[:8]))
        # **声称绿而实际红**（2026-12-10 新增）：行文说「全绿」/「通过」，
        # 而那一轮的 conclusion 不是 success。诚实写成「失败」的行不在此列
        # （那是如实记录，证据表里本来就有，见 9fdd9c41 那行）。
        # 先看是不是显式记录了失败/取消：那种行文里常有「不是通过」这类否定词，
        # 一律不再按 CLAIM_GREEN 判（否者会把诚实记录当假绿）。
        # 表格行形如 `| sha | [n](url) | 结论 |`——以 `|` 结尾，所以 `split("|")[-1]`
        # 取到的是**空串**（2026-12-10 自检第一版就栽在这里：声称全绿的行抓不到）。
        # 结论是第 4 段（索引 3），去掉两侧空白与可能的反引号。
        parts = claims.get(number, "").split("|") if claims else []
        verdict = parts[3].strip() if len(parts) > 3 else ""
        is_bad = bool(CLAIM_BAD.search(verdict))
        claimed_green = (not is_bad) and bool(CLAIM_GREEN.search(verdict))
        # conclusion 为空表示调用方没提供（旧格式）；那种情况不判「声称绿而实际红」，
        # 免得凭空臆断——只有明确读到非 success 才报。
        if claimed_green and conclusion and conclusion != "success":
            wrongly_green.append((sha, run_id, number, conclusion))
    return mismatched, missing_run, missing_sha, not_covered, wrongly_green


def report(failures) -> None:
    mismatched, missing_run, missing_sha, not_covered, wrongly_green = failures
    for sha, run_id, url_run_id, number in mismatched:
        emit(f"::error::第 {number} 行链接文字写 run {run_id}，URL 指向 {url_run_id}"
             f"——读者点进去看的是另一个 run，两处必须一致", file=sys.stderr)
    for sha, run_id, number in missing_run:
        # 刚 dispatch 的 run 可能还没进列表接口（实测隔十几秒才出现）——**这不算假绿**，
        # 等一下重跑即可。只有「稳定地查不到」才是问题。
        emit(f"::error::第 {number} 行声称 run {run_id} 验过 `{sha}`，但该分支下查不到这个 run"
             f"（若它是刚启动的一轮，等十几秒再跑一次）",
             file=sys.stderr)
    for sha, run_id, number in missing_sha:
        emit(f"::error::第 {number} 行声称 run {run_id} 验过 `{sha}`，但本机 git 里没有这个提交",
             file=sys.stderr)
    for sha, run_id, number, head in not_covered:
        emit(f"::error::第 {number} 行声称 run {run_id} 验过 `{sha}`，"
             f"但那一轮的顶端是 `{head}`——该提交不在它的历史里（这一轮没验过它）",
             file=sys.stderr)
    for sha, run_id, number, conclusion in wrongly_green:
        emit(f"::error::第 {number} 行写着「全绿/通过」，但 run {run_id} 的实际结论是 "
             f"{conclusion}——那一轮没通过，不能记成绿。"
             f"若确实失败了，把行文改成「**失败**」并写清根因（诚实记录也是合格证据）",
             file=sys.stderr)


def git(args: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True, timeout=120)


def resolve(sha: str) -> str | None:
    result = git(["rev-parse", "--verify", sha + "^{commit}"])
    return result.stdout.strip() if result.returncode == 0 else None


def is_ancestor(sha: str, head: str) -> bool:
    return git(["merge-base", "--is-ancestor", sha, head]).returncode == 0


def remote_heads(branch: str) -> dict[str, dict]:
    """"返回 {run_id: {"headSha": ..., "conclusion": ...}}。

    **2026-12-10 补 conclusion**：此前只取 databaseId,headSha，于是判据只能回答
    「这一轮的代码历史包含该提交」，**回答不了「那一轮到底绿没绿」**。
    症状：某行写着「四项全绿」，而那个 run 实际是 failure——旧守卫看不出来。
    证据表里已经有诚实写成「**失败**」的行（那是好的），缺的是抓「写绿却其实是红」。
    """
    result = subprocess.run(
        ["gh", "run", "list", "--branch", branch, "--limit", "200",
         "--json", "databaseId,headSha,conclusion"],
        capture_output=True, text=True, timeout=180,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip()[:300])
    return {
        str(run["databaseId"]): {"headSha": run["headSha"], "conclusion": run.get("conclusion") or ""}
        for run in json.loads(result.stdout)
    }


def lookup_run(run_id: str) -> dict | None:
    """按 run id 精确查一轮；查不到就返回 None。

    **为什么要它（2026-12-10 实测）**：`run list --limit 200` 只覆盖最近 200 轮。
    分支上轮次一多，更早的行就被挤出窗口，守卫于是把「窗口外的真实 run」报成
    「该分支下查不到这个 run」——实测 47561951557 与 47563707589 都被这么误报过，
    而 `gh run view` 对两者都能读到 conclusion=success。
    分页窗口是查询工具的局限，不该变成「证据造假」的指控。

    返回体与 remote_heads 的 value 同形（含 headSha 与 conclusion），
    这样 audit 里两处来源可以互换。
    """
    # 重试一次（2026-12-13 实测）：网络抖动会 `gh` 直接非 0 退出，此前一律返回 None，
    # 于是**同一份证据表连跑两次会报出不同的行**——那说明报的是网络，不是数据。
    # 而报错措辞是「该分支下查不到这个 run」，接手人会以为证据造假。
    last_error = ""
    for attempt in range(2):
        result = subprocess.run(
            ["gh", "run", "view", run_id, "--json", "headSha,conclusion"],
            capture_output=True, text=True, timeout=120,
        )
        if result.returncode != 0:
            lines_out = (result.stderr or "").strip().splitlines()
            last_error = lines_out[-1] if lines_out else "gh 非 0 退出（无 stderr）"
            if attempt == 0:
                continue
            emit(f"::warning::查 run {run_id} 时 gh 失败（已重试一次）：{last_error}",
                 file=sys.stderr)
            return None
        try:
            data = json.loads(result.stdout)
        except json.JSONDecodeError:
            return None
        if not isinstance(data, dict) or not data.get("headSha"):
            return None
        return {"headSha": data["headSha"], "conclusion": data.get("conclusion") or ""}
    return None


def main(argv: list[str] | None = None) -> int:
    """argv 可注入：默认读 `sys.argv`，测试里传 `[]`。

    为什么（2026-12-12 CI 实测）：不带参数就 `sys.argv` 全用上，
    而 unittest 的进程 argv 里带着 `-p test_xxx.py`——argparse 认不出，
    直接 `SystemExit: 2`，整套自检在云端报 ERROR 而本机全绿（本机是直接
    `python3 tools/test_check_...py`，argv 干净，永远复现不出来）。
    """
    parser = argparse.ArgumentParser(description="核对证据表声称的提交是否真在那一轮历史里")
    parser.add_argument("--branch", default="workbench/p3-multidevice")
    args = parser.parse_args(argv)

    if not EVIDENCE.exists():
        emit(f"::error::找不到证据表：{EVIDENCE}", file=sys.stderr)
        return 1
    text = EVIDENCE.read_text(encoding="utf-8")
    # 漏核闸门排在**最前**：未解析的行不会被 audit 报成任何问题，
    # 于是漏检能一路走到「全部核过」那句话。它也不依赖网络，先跑不浪费。
    gap = coverage_gap(text)
    if gap:
        emit(f"::error::证据表有 {len(gap)} 行带 run 链接却解析不出来，它们从未参与核对："
             f"第 {', '.join(str(n) for n in gap[:12])}{'…' if len(gap) > 12 else ''} 行。"
             "改过列序或写法时，parse_rows 的正则要跟上——否则「全部核过」是假的。")
        return 1

    entries = parse_rows(text)
    if not entries:
        emit("::error::证据表里没有一行带提交号与 run 链接的记录", file=sys.stderr)
        return 1

    try:
        heads = remote_heads(args.branch)
    except RuntimeError as error:
        emit(f"::error::读不到运行列表（本机需 gh 已登录）：{error}", file=sys.stderr)
        return 1

    # 行文用于核对「声称绿而实际红」：把整张表按行号索引。
    claims = {
        number: line
        for number, line in enumerate(EVIDENCE.read_text(encoding="utf-8").splitlines(), 1)
    }
    failures = audit(entries, heads, resolve, is_ancestor, claims, lookup=lookup_run)
    if any(failures):
        report(failures)
        return 1

    exact = sum(1 for sha, run_id, *_ in entries if heads.get(run_id, {}).get("headSha", "").startswith(sha))
    emit(f"证据表 {len(entries)} 行全部核过：{exact} 行是那一轮的顶端本身，"
         f"{len(entries) - exact} 行是顶端之前的祖先提交——没有「声称验过、其实没验过」的提交。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
