#!/usr/bin/env python3
"""守住「打 tag 那一刻一定有发布说明可上传」，而不是静默退用自动生成的 notes。

为什么需要：`assemble_workbench_release.sh` 选说明的顺序是
「精确版本名 → 同名 -DRAFT → 都没有就 `--generate-notes`」。
前两档都有守卫（`check_release_notes_sections.py` 查待发布的那份三段齐全），
但**第三档没有任何守卫**：两份都不存在时它只打一行 `::warning::`，然后退用 GitHub 自动生成的 notes。
那一刻用户看到的 Release 页里**没有**「未签名说明 / 校验方法 / 回滚」三段——
而发布门槛第 7 条要求这些齐全。

判据：取 `apps/workbench/package.json` 的版本号，要求
`docs/workbench_RELEASE_<版本>.md` 或 `docs/workbench_RELEASE_<版本>-DRAFT.md` 至少存在一个。
这样「下一个要发的版本必须有说明」在打 tag 之前就成立，而不是发布时才发现。

**证明什么**：按当前 package.json 版本号，组装脚本能选中一份真实的说明文件。

**不能证明什么**：不证明那份说明的三段齐全（那是 check_release_notes_sections.py 的事，
且它只看 `Status: not released` 的文档）；不覆盖跨版本号的情况（版本号改了才生效）。
"""
import json
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402


def main() -> int:
    package = ROOT / "apps" / "workbench" / "package.json"
    try:
        version = json.loads(package.read_text(encoding="utf-8"))["version"]
    except (OSError, KeyError, json.JSONDecodeError) as error:
        emit(f"::error::读不到 apps/workbench/package.json 的版本号：{error}", file=sys.stderr)
        return 1
    docs = ROOT / "docs"
    release = docs / f"workbench_RELEASE_{version}.md"
    draft = docs / f"workbench_RELEASE_{version}-DRAFT.md"
    chosen = release if release.exists() else (draft if draft.exists() else None)
    if chosen is None:
        emit(f"::error::版本 {version} 没有任何发布说明："
             f"docs/workbench_RELEASE_{version}.md 与 docs/workbench_RELEASE_{version}-DRAFT.md 都不存在。",
             file=sys.stderr)
        emit("打 tag 时组装脚本会退用 --generate-notes，用户拿到的 Release 里就没有"
             "「未签名说明 / 校验方法 / 回滚」三段——发布门槛第 7 条要求这些齐全。",
             file=sys.stderr)
        return 1
    emit(f"发布说明可选中：{chosen.name}（按 package.json 的版本 {version}）")
    if chosen.name.endswith("-DRAFT.md"):
        emit("注意：当前用的是草稿。发布前记得把它改成正式文案并把顶部 Status 去掉。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
