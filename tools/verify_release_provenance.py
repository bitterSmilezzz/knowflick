#!/usr/bin/env python3
"""核对已发布产物「来源可验证」与「产物完整」这两件**不同**的事。

为什么分开：0.1.0 的 DMG 与 Release 记录的 SHA-256 **完全一致**（产物本身没被动过），
但 `gh attestation verify` 对它返回 404——那个版本压根没产生 provenance。
把两者混成一句「产物可验证」，会得出两种相反的错结论：
把完整性当来源证据，或者把「核对不了来源」误报成「产物坏了」。

发布 workflow 里有 `actions/attest` 这一步，但**没有任何一步在发布之后真的跑过 verify**。
0.1.0 就是这么漏掉的：上传成功、命令验不通、没人发现。这条工具补的就是这一步。

判据：
  - 完整性：本地下载文件的 SHA-256 必须等于 Release 记录的 digest；
  - 来源：`gh attestation verify` 必须成功。
历史版本验不通**不算回归失败**（追溯不了），但必须被列出来，不能静默。
只有 `--require` 点名的版本必须两项都过——发布流程里指向刚发布的那一个。

用法：
  python3 tools/verify_release_provenance.py --require workbench-v0.9.0-rc2
  python3 tools/verify_release_provenance.py --all      # 审计所有历史版本

**证明什么**：某个 Release 的 macOS arm64 DMG —— 下载后字节与 Release 记录的 digest 一致，
且 `gh attestation verify` 通过（即确由本仓 CI 在该 tag 上构建）。

**不能证明什么**：
- 不覆盖 Windows / Linux 产物（ADR-0044 下暂缓，本仓不产出）；
- 不覆盖「产物与本 tag 的源码是否一致」——attestation 绑的是构建 workflow 与 commit，
  不是源码审阅；
- 不证明产物**安全**或有签名（ad-hoc 签名仍在，公证没有）；
- 历史版本 404 是追溯不了，不说明当时构建有问题。

上传后立刻核对时，来源证明可能还没传播完，verify 会短暂返回「没有 attestation」。
因此 `--attestation-retries`（默认 3，退避 5 秒起）只对**这一种**可传播的失败重试，
次数有上限；其它失败（token 权限、网络、产物不符）立刻判红，不重试也不掩盖。
重试不能消除「刚发布的产物在传播完成前确实查不到」这个事实，只是不把它误报成产物坏。
"""
import argparse
import hashlib
import json
import os
import subprocess
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

REPO = "bitterSmilezzz/knowflick"


def gh(args: list[str], timeout: int = 900) -> subprocess.CompletedProcess:
    return subprocess.run(["gh", *args], capture_output=True, text=True, timeout=timeout)


def released_tags() -> list[str]:
    result = gh(["release", "list", "--repo", REPO, "--limit", "100", "--json", "tagName",
                 "--jq", ".[].tagName"])
    if result.returncode != 0:
        raise RuntimeError(result.stderr.strip()[:300])
    return sorted(tag for tag in result.stdout.split() if tag.startswith("workbench-v"))


def asset_of(tag: str) -> dict | None:
    result = gh(["release", "view", tag, "--repo", REPO, "--json", "assets"])
    if result.returncode != 0:
        return None
    for asset in json.loads(result.stdout).get("assets", []):
        if asset.get("name", "").endswith("macos-arm64.dmg"):
            return asset
    return None


def sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def attestation(state: str) -> bool:
    """只看「这次失败是不是可能自己恢复」。

    GitHub 在 provenance 尚未传播完时，`gh attestation verify` 报的是
    「no attestation found / HTTP 404」——这一类等一会儿会好；权限或网络问题不会。
    分开判断是为了不把偶发传播延迟当成产物有问题，也不把真问题当偶发。
    """
    lowered = state.lower()
    return ("no attestation" in lowered or "404" in lowered
            or "not found" in lowered)


def check(tag: str, cache: Path, retries: int = 3, delay: float = 5.0) -> dict:
    """返回 {tag, asset, digest_match, verify_ok, note}。失败不抛，交给调用方决定严不严。"""
    asset = asset_of(tag)
    if not asset:
        return {"tag": tag, "asset": "", "digest_match": None, "verify_ok": None,
                "note": "Release 里没有 macOS arm64 DMG"}
    name = asset["name"]
    dmg = cache / name
    if not dmg.exists():
        fetch = gh(["release", "download", tag, "--repo", REPO, "--pattern", name,
                    "--dir", str(cache), "--clobber"])
        if fetch.returncode != 0:
            return {"tag": tag, "asset": name, "digest_match": None, "verify_ok": None,
                    "note": f"下载失败：{fetch.stderr.strip()[:160]}"}
    recorded = (asset.get("digest") or "").removeprefix("sha256:")
    digest_match = bool(recorded) and recorded == sha256(dmg)
    verify = gh(["attestation", "verify", str(dmg), "--repo", REPO])
    attempts = 1
    while verify.returncode != 0 and attempts <= retries and attestation(verify.stderr):
        emit(f"{tag}：来源证明暂时查不到（第 {attempts} 次），{delay:g} 秒后重试")
        time.sleep(delay)
        verify = gh(["attestation", "verify", str(dmg), "--repo", REPO])
        attempts += 1
    note = ""
    if verify.returncode != 0:
        note = (verify.stderr.strip().splitlines() or [""])[0][:160]
        if attempts > 1:
            note += f"（共试 {attempts} 次）"
    return {"tag": tag, "asset": name, "digest_match": digest_match,
            "verify_ok": verify.returncode == 0, "note": note}


def main() -> int:
    parser = argparse.ArgumentParser(description="核对已发布产物的完整性与来源可验证性")
    parser.add_argument("--require", action="append", default=[],
                        help="必须两项都通过的 tag（可重复）")
    parser.add_argument("--all", action="store_true", help="审计所有历史 workbench-v* 版本")
    parser.add_argument("--cache", default=str(Path(__file__).resolve().parent.parent
                                               / ".scratch" / "provenance"),
                        help="下载缓存目录")
    parser.add_argument("--attestation-retries", type=int, default=3,
                        help="来源证明尚未传播完时的重试次数（默认 3，只对可传播的失败生效）")
    parser.add_argument("--attestation-delay", type=float, default=5.0,
                        help="重试之间的等待秒数（默认 5）")
    args = parser.parse_args()

    if not args.require and not args.all:
        emit("::error::请用 --require <tag> 指定必须通过的版本，或用 --all 审计全部",
             file=sys.stderr)
        return 2

    try:
        tags = sorted(set(args.require) | (set(released_tags()) if args.all else set()))
    except RuntimeError as error:
        emit(f"::error::读不到 Release 列表：{error}", file=sys.stderr)
        return 1
    if not tags:
        emit("::error::没有任何 Workbench Release 可核对", file=sys.stderr)
        return 1

    cache = Path(os.path.expanduser(args.cache))
    cache.mkdir(parents=True, exist_ok=True)
    required = set(args.require)
    rows = [check(tag, cache, args.attestation_retries, args.attestation_delay) for tag in tags]
    for row in rows:
        integrity = "一致" if row["digest_match"] else "不一致或未知"
        origin = "可验证" if row["verify_ok"] else "不可验证"
        detail = f"（{row['note']}）" if row["note"] else ""
        emit(f"{row['tag']}：完整性={integrity}，来源={origin}{detail}")

    problems = []
    for row in rows:
        if row["digest_match"] is not True:
            problems.append(f"{row['tag']} 完整性核对未通过（{row['note'] or 'digest 不匹配'}）")
        if row["tag"] in required and not row["verify_ok"]:
            problems.append(f"{row['tag']} 是本次必须可验证的版本，但 provenance 验不通"
                            f"（{row['note']}）")
    # 历史版本验不通不报红（追溯不了），但必须点名——静默正是 0.1.0 被漏掉的原因。
    unverifiable = [row["tag"] for row in rows
                    if row["verify_ok"] is False and row["tag"] not in required]
    if unverifiable:
        emit("以下历史版本**无法**核验来源（不影响它们能用，但用户核对不了）："
             + "、".join(unverifiable))
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    verified = sum(1 for row in rows if row["verify_ok"])
    # 不要把「没报错」说成「全都可验证」：0.1.0 这类历史版本就是不可验证的，
    # 说成「都符合预期」等于把它的缺口盖上。
    emit(f"核对完成：{len(rows)} 个版本的产物完整性一致；其中 {verified} 个来源可验证"
         + (f"，{unverifiable and len(unverifiable) or 0} 个不可验证（见上）"
            if unverifiable else "，本次必须通过的版本全部可验证"))
    return 0


if __name__ == "__main__":
    sys.exit(main())
