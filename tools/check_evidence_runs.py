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
ROW = re.compile(
    r"\|\s+`([0-9a-f]{8})`.*?\[(\d+)\]\(https://github\.com/\S+/actions/runs/(\d+)\)"
)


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
    return found


def audit(entries, heads, resolve, is_ancestor):
    """返回分类后的失败清单；四个依赖全部注入，便于脱离网络测试。

    entries: [(sha, run_id, lineno)]
    heads:   {run_id: headSha}
    resolve: sha -> 完整 sha 或 None
    is_ancestor: (sha, head) -> bool
    """
    mismatched, missing_run, missing_sha, not_covered = [], [], [], []
    for sha, text_run_id, number, run_id in entries:
        # run_id 取 URL 里的那个：它才是真实 run；链接文字只用于核对读者看到的号。
        if text_run_id != run_id:
            mismatched.append((sha, text_run_id, run_id, number))
        head = heads.get(run_id)
        if head is None:
            missing_run.append((sha, run_id, number))
            continue
        full = resolve(sha)
        if full is None:
            missing_sha.append((sha, run_id, number))
            continue
        if not is_ancestor(full, head):
            not_covered.append((sha, run_id, number, head[:8]))
    return mismatched, missing_run, missing_sha, not_covered


def report(failures) -> None:
    mismatched, missing_run, missing_sha, not_covered = failures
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


def git(args: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(["git", *args], cwd=ROOT, capture_output=True, text=True, timeout=120)


def resolve(sha: str) -> str | None:
    result = git(["rev-parse", "--verify", sha + "^{commit}"])
    return result.stdout.strip() if result.returncode == 0 else None


def is_ancestor(sha: str, head: str) -> bool:
    return git(["merge-base", "--is-ancestor", sha, head]).returncode == 0


def remote_heads(branch: str) -> dict[str, str]:
    result = subprocess.run(
        ["gh", "run", "list", "--branch", branch, "--limit", "200",
         "--json", "databaseId,headSha"],
        capture_output=True, text=True, timeout=180,
    )
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip()[:300])
    return {str(run["databaseId"]): run["headSha"] for run in json.loads(result.stdout)}


def main() -> int:
    parser = argparse.ArgumentParser(description="核对证据表声称的提交是否真在那一轮历史里")
    parser.add_argument("--branch", default="workbench/p3-multidevice")
    args = parser.parse_args()

    if not EVIDENCE.exists():
        emit(f"::error::找不到证据表：{EVIDENCE}", file=sys.stderr)
        return 1
    entries = parse_rows(EVIDENCE.read_text(encoding="utf-8"))
    if not entries:
        emit("::error::证据表里没有一行带提交号与 run 链接的记录", file=sys.stderr)
        return 1

    try:
        heads = remote_heads(args.branch)
    except RuntimeError as error:
        emit(f"::error::读不到运行列表（本机需 gh 已登录）：{error}", file=sys.stderr)
        return 1

    failures = audit(entries, heads, resolve, is_ancestor)
    if any(failures):
        report(failures)
        return 1

    exact = sum(1 for sha, run_id, *_ in entries if heads[run_id].startswith(sha))
    emit(f"证据表 {len(entries)} 行全部核过：{exact} 行是那一轮的顶端本身，"
         f"{len(entries) - exact} 行是顶端之前的祖先提交——没有「声称验过、其实没验过」的提交。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
