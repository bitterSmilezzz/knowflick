#!/usr/bin/env python3
"""核对版本号在几个**必须一致**的地方是否真的同步。

为什么需要它（2026-12-11）：准备 rc3 时要改版本号，而版本出现在至少四处：

  · `apps/workbench/package.json` 的 `version`（唯一来源，打包脚本只认它）；
  · `apps/workbench/package-lock.json` 的两处 `version`（根与 `packages[""]`）；
  · 发布说明文件名 `docs/workbench_RELEASE_<版本>.md`（`check_release_notes_present` 会挑）；
  · 打包产物的文件名（由脚本按 package.json 拼，不单独存）。

现有守卫各自只管一段：`check_release_notes_present` 认发布说明、
`check_release_matrix` 认档位、`assemble_workbench_release.sh` 会在**打 tag 时**才发现版本不符
（实测过：tag 是 rc3、package.json 还是 rc2，组装直接失败）。
而 `package-lock.json` **没有任何守卫比对**——只改 package.json 的话，
`npm ci` 会因 lock 与 manifest 不一致而失败，或产物元数据与源码版本错位。

所以这里把「几处必须相等」写成一条可复跑的检查，在**改版本号的当场**就能发现漏改，
而不是等到打 tag 或云端安装时。

退出码：0 一致；1 不一致（逐条指出差在哪）；2 读不到文件。
"""
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "tools"))
from windows_console import emit  # noqa: E402

MANIFEST = ROOT / "apps" / "workbench" / "package.json"
LOCKFILE = ROOT / "apps" / "workbench" / "package-lock.json"
NOTES_DIR = ROOT / "docs"


def problems(manifest_version: str, lock_root: object, lock_pkg: object, notes: list[str],
             notes_dir: Path | None = None) -> list[str]:
    issues: list[str] = []
    if lock_root != manifest_version:
        issues.append(f"package-lock.json 的根 version 是 {lock_root!r}，与 package.json 的 {manifest_version!r} 不一致")
    if lock_pkg != manifest_version:
        issues.append(
            f'package-lock.json 的 packages[""] 版本是 {lock_pkg!r}，与 package.json 的 {manifest_version!r} 不一致'
        )
    # 发布说明：正式版应当有同名文件；预发布（带 -rcN）允许只有草稿。
    directory = NOTES_DIR if notes_dir is None else notes_dir
    formal = f"workbench_RELEASE_{manifest_version}.md"
    # 判「文件真的存在」而不是「名字在列表里」——列表由调用方给，可能是合成输入。
    if not (directory / formal).is_file() and not any("DRAFT" in name and (directory / name).is_file()
                                                      for name in notes):
        issues.append(f"版本是 {manifest_version}，但既没有 {formal}，也没有任何 *-DRAFT.md 发布草稿——"
                      "发布时 assemble_workbench_release.sh 会挑不到说明")
    return issues


def main() -> int:
    for path in (MANIFEST, LOCKFILE):
        if not path.is_file():
            emit(f"::error::读不到 {path}")
            return 2
    manifest_version = json.loads(MANIFEST.read_text(encoding="utf-8"))["version"]
    lock = json.loads(LOCKFILE.read_text(encoding="utf-8"))
    notes = sorted(p.name for p in NOTES_DIR.glob("workbench_RELEASE_*.md"))
    issues = problems(manifest_version, lock.get("version"),
                      (lock.get("packages") or {}).get("", {}).get("version"), notes)
    if issues:
        emit(f"版本 {manifest_version} 的同步检查有 {len(issues)} 处问题：")
        for issue in issues:
            emit(f"  - {issue}")
        emit("改版本号时这几处要一起改；只改 package.json 会让 npm ci 失败或产物元数据错位。")
        return 1
    emit(f"版本 {manifest_version}：package.json 与 package-lock.json 两处一致，发布说明可在 {len(notes)} 份中挑出。")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())