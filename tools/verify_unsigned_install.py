#!/usr/bin/env python3
"""验证「无签名安装指南」里那两步在本机真的成立，而不是只在文档里成立。

WP11 的验收写着「新用户照指南三步内装好」，而指南的核心主张是两句话：
  1. 未公证的包会被 Gatekeeper 拦下；
  2. 右键打开 / `xattr -dr com.apple.quarantine` 之后能正常启动。
这两句话此前**从没被执行过**——装的是 curl 下载的包（没有隔离属性），
所以「会被拦下」这一步根本没发生，指南等于没验。

这条工具把两件事分开测，因为它们其实是两件事：
  - `spctl --assess` 看的是**代码签名与公证**（本仓 ad-hoc 签名，必然 rejected）；
  - 真正决定能不能启动的是**隔离属性**（浏览器下载才带）。
清掉隔离属性后 spctl 仍然 rejected，应用却能正常建库启动——把这两者混成一句
「验不过就是装不上」，会让用户以为指南里的办法没用。

**证明什么**：给已发布产物打上浏览器下载的隔离属性后，spctl 判 rejected，
而 `xattr -dr` 之后应用能启动并建出资料库；指南里那条终端命令确实有效。

**不能证明什么**：右键「打开」那条 GUI 路径（需要真人点系统弹窗，自动化拿不到）；
「系统设置 → 仍要打开」同理。所以本工具只覆盖三条里**唯一可自动化**的那条。

用法：
  python3 tools/verify_unsigned_install.py --app /path/to/KnowFlick.app
  python3 tools/verify_unsigned_install.py --dmg <已发布 DMG>
"""
import argparse
import os
import shutil
import subprocess
import sys
import tempfile
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

QUARANTINE = "com.apple.quarantine"
BROWSER_VALUE = "0081;00000000;Safari;"


def attach(dmg: Path, mount: Path) -> None:
    mount.mkdir(parents=True, exist_ok=True)
    result = subprocess.run(["hdiutil", "attach", "-nobrowse", "-readonly",
                             "-mountpoint", str(mount), str(dmg)],
                            capture_output=True, text=True)
    if result.returncode != 0:
        raise RuntimeError(f"挂载失败：{result.stderr.strip()[:300]}")


def detach(mount: Path) -> None:
    subprocess.run(["hdiutil", "detach", str(mount)], capture_output=True, text=True)


def app_from_dmg(dmg: Path, workdir: Path) -> Path:
    mount = workdir / "mount"
    attach(dmg, mount)
    try:
        apps = sorted(p for p in mount.glob("*.app"))
        if not apps:
            raise RuntimeError("DMG 里没有 .app")
        target = workdir / apps[0].name
        shutil.copytree(apps[0], target, symlinks=True)
        return target
    finally:
        detach(mount)


def xattr_value(app: Path) -> str | None:
    result = subprocess.run(["xattr", "-p", QUARANTINE, str(app)],
                            capture_output=True, text=True)
    return result.stdout.strip() if result.returncode == 0 else None


def set_quarantine(app: Path) -> None:
    subprocess.run(["xattr", "-w", QUARANTINE, BROWSER_VALUE, str(app)],
                   capture_output=True, text=True, check=True)


def clear_quarantine(app: Path) -> None:
    """指南里那条命令：递归清除整个 bundle。"""
    subprocess.run(["xattr", "-dr", QUARANTINE, str(app)], capture_output=True, text=True)


def gatekeeper_verdict(app: Path) -> tuple[bool, str]:
    """spctl 只看签名/公证，与「能不能启动」不是同一件事。"""
    result = subprocess.run(["spctl", "--assess", "--type", "execute",
                             "--verbose=4", str(app)], capture_output=True, text=True)
    combined = (result.stdout + result.stderr).strip()
    return result.returncode == 0, combined.splitlines()[-1] if combined else ""


def launches_and_builds(app: Path, data_root: Path, timeout: int) -> tuple[bool, str]:
    """真实启动一次，看到库文件出现才算「能装好」。"""
    if data_root.exists():
        shutil.rmtree(data_root)
    binary = app / "Contents" / "MacOS" / (app.name.removesuffix(".app"))
    if not binary.exists():
        candidates = sorted((app / "Contents" / "MacOS").glob("*"))
        binaries = [c for c in candidates if c.is_file() and os.access(c, os.X_OK)]
        if not binaries:
            return False, "app 里找不到可执行文件"
        binary = binaries[0]
    env = dict(os.environ, KNOWFLICK_DEBUG_DATA_ROOT=str(data_root))
    with open(os.path.join(tempfile.gettempdir(), "kf-unsigned-install.log"), "wb") as log:
        process = subprocess.Popen([str(binary)], env=env, stdout=log, stderr=log)
    db = data_root / "store" / "knowflick.db"
    try:
        for _ in range(timeout * 2):
            if db.exists() and db.stat().st_size > 0:
                # 让它在窗口起来之后再退，避免「刚建完库就被杀」掩盖启动失败。
                time.sleep(2)
                return True, f"建出资料库 {db.stat().st_size} 字节"
            if process.poll() is not None:
                break
            time.sleep(0.5)
        return False, "进程退出或超时都没建出资料库"
    finally:
        if process.poll() is None:
            process.terminate()
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(timeout=5)


def main() -> int:
    parser = argparse.ArgumentParser(description="验证无签名安装指南的核心两步")
    source = parser.add_mutually_exclusive_group(required=True)
    source.add_argument("--app", help="已解出的 .app")
    source.add_argument("--dmg", help="已发布的 DMG（会挂载取出 .app）")
    parser.add_argument("--timeout", type=int, default=45, help="等待建库的秒数")
    parser.add_argument("--keep", action="store_true", help="保留解包目录")
    args = parser.parse_args()

    workdir = Path(tempfile.mkdtemp(prefix="kf-unsigned-"))
    problems: list[str] = []
    try:
        if args.dmg:
            dmg = Path(os.path.expanduser(args.dmg)).resolve()
            if not dmg.exists():
                emit(f"::error::找不到 DMG：{dmg}", file=sys.stderr)
                return 1
            app = app_from_dmg(dmg, workdir)
        else:
            app = Path(os.path.expanduser(args.app)).resolve()
            if not app.exists():
                emit(f"::error::找不到 .app：{app}", file=sys.stderr)
                return 1

        # 1) 浏览器下载才带隔离属性——用 curl 下载的包没有它，
        #    直接在那种包上测「会被拦下」，测的其实是一个不存在的场景。
        initial = xattr_value(app)
        if initial is not None:
            emit(f"注意：起始就有隔离属性（{initial}），本次会重打成浏览器下载的形态")
        set_quarantine(app)
        if xattr_value(app) is None:
            problems.append("打上隔离属性失败，后续判定不可信")

        # 2) 未公证 + 隔离 → 指南说会被拦下；这里只验「签名/公证这一层」的判定。
        accepted, verdict = gatekeeper_verdict(app)
        if accepted:
            problems.append("spctl 竟然接受（说明这个包已签名/公证，本工具的判据不适用）")
        emit(f"spctl 判定：{'接受' if accepted else '拒绝'}（{verdict}）")

        # 3) 指南第 3 条：清掉隔离属性后应当能正常启动并建库。
        clear_quarantine(app)
        if xattr_value(app) is not None:
            problems.append("xattr -dr 没能清掉隔离属性——指南那条命令在这种情况下无效")
        still_accepted, still_verdict = gatekeeper_verdict(app)
        # 这一条不是失败：spctl 看的是签名与公证，与隔离属性无关。
        emit(f"清掉隔离属性后 spctl 判定：{'接受' if still_accepted else '拒绝'}"
             f"（{still_verdict}）——它仍在看签名/公证，与能否启动不是同一件事")

        ok, detail = launches_and_builds(app, workdir / "data", args.timeout)
        if not ok:
            problems.append(f"清掉隔离属性后仍然没能启动：{detail}")
        emit(f"启动结果：{'成功，' + detail if ok else '失败，' + detail}")

        if problems:
            for problem in problems:
                emit(f"::error::{problem}", file=sys.stderr)
            return 1
        emit("指南的核心两步成立：未公证会被拦；xattr -dr 之后能启动并建库")
        emit("未覆盖：右键「打开」与「系统设置 → 仍要打开」两条 GUI 路径（需真人点系统弹窗）")
        return 0
    except (RuntimeError, subprocess.SubprocessError) as error:
        emit(f"::error::{error}", file=sys.stderr)
        return 1
    finally:
        if args.keep:
            emit(f"临时目录保留：{workdir}")
        else:
            shutil.rmtree(workdir, ignore_errors=True)


if __name__ == "__main__":
    sys.exit(main())
