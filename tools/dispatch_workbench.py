#!/usr/bin/env python3
"""在开启云端门禁之前，先确认同分支没有正在跑的一轮。

为什么：`workbench.yml` 有 `concurrency: cancel-in-progress: true`，按 `workflow-ref` 分组。
后一轮启动会**取消**前一轮正在跑的 job——被取消的那轮既不是失败也不是通过，
但它占用的时间白花了，而且很容易被误记成"已验证"。
这条规则已经写进证据表两次，我仍然照犯了一次（`813560d8` 那轮就这样被取消）。

所以不靠记性，靠工具：dispatch 之前先跑这条，有在跑的就拦住。

用法：
  python3 tools/dispatch_workbench.py            # 预检 + 开启一轮
  python3 tools/dispatch_workbench.py --check    # 只预检，不开启
"""
import argparse
import subprocess
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

REPO = "bitterSmilezzz/knowflick"
WORKFLOW = "workbench.yml"
BRANCH = "workbench/p3-multidevice"
ACTIVE = ("queued", "in_progress", "waiting", "requested", "pending")


def gh(args: list[str]) -> subprocess.CompletedProcess:
    return subprocess.run(["gh", *args], capture_output=True, text=True, timeout=120)


def active_runs(branch: str) -> list[dict]:
    import json
    result = gh(["run", "list", "--workflow", WORKFLOW, "--branch", branch, "--limit", "5",
                 "--json", "databaseId,headSha,status,conclusion"])
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip()[:300])
    return [run for run in json.loads(result.stdout) if run.get("status") in ACTIVE]


def main() -> int:
    parser = argparse.ArgumentParser(description="门禁 dispatch 前的并发预检")
    parser.add_argument("--branch", default=BRANCH)
    parser.add_argument("--check", action="store_true", help="只预检，不开启")
    args = parser.parse_args()

    try:
        running = active_runs(args.branch)
    except RuntimeError as error:
        emit(f"::error::读不到运行列表：{error}", file=sys.stderr)
        return 1

    if running:
        # 这不是"建议稍后重试"，而是明确拒绝：现在开会取消正在跑的那一轮。
        for run in running:
            emit(f"::error::同分支已有运行中的一轮：{run['databaseId']}"
                 f"（{run['headSha'][:8]}，{run['status']}）。"
                 f"现在 dispatch 会按 cancel-in-progress 把它取消——等它跑完再来。",
                 file=sys.stderr)
        return 1
    emit(f"预检通过：{args.branch} 上没有运行中的一轮")
    if args.check:
        return 0

    result = gh(["workflow", "run", WORKFLOW, "--ref", args.branch])
    if result.returncode != 0:
        emit(f"::error::开启失败：{result.stderr.strip()[:300]}", file=sys.stderr)
        return 1
    emit(result.stdout.strip() or f"已开启 {WORKFLOW}（{args.branch}）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
