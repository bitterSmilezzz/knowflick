#!/usr/bin/env bash
# 同步 v2 契约回归：批量打包/媒体 blob 纯协议、WebDAV 往返、加密适配器、转写分段同步、安卓推上来的题目与作答事件同步。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"
echo "== 同步批量/媒体 blob 契约（syncbatch） =="
go test ./internal/syncbatch -v
echo "== 同步 v2 引擎/服务/加密/转写分段策略 =="
go test ./internal/library -run 'TestSyncV2|TestRunSyncV2|TestBackfillSyncStateIncludesTranscripts|TestPullV2AppliesAndroidPushedQuestion|TestSyncV2CarriesQuestionAttempts|TestPullV2DefersAttemptUntilQuestionArrives' -v
