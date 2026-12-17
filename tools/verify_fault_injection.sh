#!/usr/bin/env bash
# WP-11 故障注入一键回归：媒体存储写失败、SQLite 磁盘满/写入强杀恢复/文件损坏检出与备份恢复、备份写入 ENOSPC、同步断网重试。
# 不依赖真实磁盘满/断网环境，可在任意机器重复运行。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"
echo "== 媒体存储写失败 / 重命名失败 / 元数据失败 / 缺文件自愈 =="
go test ./internal/blobstore -run '^TestPut' -v
echo "== SQLite SQLITE_FULL（max_page_count）、写入强杀恢复、文件损坏检出与备份恢复、同步 v2 故障重试 =="
go test ./internal/library -run 'TestSQLiteFullKeepsLibraryConsistent|TestSQLiteCrashRecoveryKeepsCommittedWrite|TestCorruptedDatabaseFileIsDetectedAndRecoverableFromBackup|TestRejectsMissingAndUnrelatedLibraries|TestSyncV2' -v
echo "== 备份包写入 ENOSPC 错误传播 =="
go test ./internal/archive -run TestWriteSystemBackupV4PropagatesDiskFull -v
