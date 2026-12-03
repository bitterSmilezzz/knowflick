#!/usr/bin/env bash
# 数据竞争检测（批 3-D1）：与 CI 的 go-race job 同口径。
#
# 为什么不用全仓 -race：会显著变慢（本机实测 library 包单项 54 秒），
# 而真正需要它的只有跨 goroutine 共享状态的那几个包。
# 这里列的就是 CI 跑的那一份，两边同源，避免「本地没跑、CI 才红」。
#
# 用法：tools/verify_go_race.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"

PACKAGES=(
  ./internal/library/
  ./internal/httpx/
  ./internal/mailschedule/
  ./internal/mailrunner/
  ./internal/e2ee/
  ./internal/creds/
)

echo "数据竞争检测：${#PACKAGES[@]} 个并发相关包"
# -timeout 比 CI 的 900s 更紧：本机跑不完说明有测试挂住了，不是「慢一点」。
go test -race -count=1 -timeout 900s "${PACKAGES[@]}"

echo "数据竞争检测通过"
