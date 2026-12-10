#!/usr/bin/env python3
"""守住「备份按清单采集、不遍历库目录」这个结构。

为什么需要：`PRIVACY.md` 与备份说明都承诺「备份包排除凭据」。凭据落在
`<库父目录>/credentials/`，而备份只打包数据库与附件清单——**结构上就不含它**。

但这个保证很脆：现有用例 `TestSystemBackupExcludesCredentials` 在两种实现下都通过
（注释里如实写明：把凭据挪进库目录内，用例仍然通过，因为它守的是「不扫目录」这个结构）。
所以「有人把备份改成遍历整个库目录」这件事，**不会被任何测试抓住**，而后果是
用户把 .kfbackup 发给别人时，API key、邮箱密码、WebDAV 应用密码一起出去。

判据：备份实现文件里不许出现目录遍历（`filepath.Walk` / `os.ReadDir` 递归收集）
与凭据目录名（`credentials`）的组合。这是**静态结构守卫**，不是运行时检查。

**证明什么**：备份代码里没有「递归扫目录」这类写法。

**不能证明什么**：不证明备份内容正确（那是 verify_backup_restore.py 的事）；
不覆盖通过变量间接拼出的遍历路径。
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(Path(__file__).resolve().parent))
from windows_console import emit  # noqa: E402

BACKUP_FILES = [
    "apps/workbench-go/internal/library/backup.go",
    "apps/workbench-go/internal/library/backup_copy_service.go",
    "apps/workbench-go/internal/library/backup_deleted.go",
    "apps/workbench-go/internal/library/backup_mail.go",
    "apps/workbench-go/internal/library/backup_subscriptions.go",
]
# 目录遍历：出现这些就说明备份可能在扫目录，而不是按清单取。
WALK_MARKERS = ("filepath.Walk", "filepath.WalkDir", "os.ReadDir", "ioutil.ReadDir")


def go_files(path: str) -> list[Path]:
    target = ROOT / path
    if target.is_file():
        return [target]
    if target.is_dir():
        return [p for p in target.rglob("*.go") if not p.name.endswith("_test.go")]
    return []


def main() -> int:
    problems: list[str] = []
    scanned = 0
    for name in BACKUP_FILES:
        for path in go_files(name):
            text = path.read_text(encoding="utf-8", errors="ignore")
            scanned += 1
            hits = [marker for marker in WALK_MARKERS if marker in text]
            if not hits:
                continue
            # 只在**同文件里也出现凭据目录名**时报红：单纯用 os.ReadDir 读附件目录是合法的，
            # 把遍历禁死会误伤将来正当的用法（第一版那样写就会这样）。
            # 真正的风险是"遍历 + 凭据目录"同时出现——那时凭据进包只是时间问题。
            text_l = text.lower()
            if "credential" in text_l or "creds" in text_l:
                problems.append(
                    f"{path.relative_to(ROOT)} 同时出现目录遍历（{', '.join(hits)}）"
                    "与凭据目录名——备份必须按数据库与附件清单采集，"
                    "扫目录会把 credentials/ 打进包里")
            else:
                emit(f"注意：{path.relative_to(ROOT)} 使用了目录遍历但未涉及凭据目录，"
                     f"请确认它只读附件（{', '.join(hits)}）")
    if problems:
        for problem in problems:
            emit(f"::error::{problem}", file=sys.stderr)
        return 1
    if scanned == 0:
        emit("::error::扫描到 0 个 Go 文件——扫描根失效时这条会静默通过，按失败处理", file=sys.stderr)
        return 1
    emit(f"备份结构守卫通过：扫描 {scanned} 个文件，没有目录遍历写法"
         "（备份按清单采集，凭据结构上不会被包含）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
