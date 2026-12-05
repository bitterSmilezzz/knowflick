#!/usr/bin/env bash
# E1 的端到端验收探针：真实 HTTP + 真实文件系统落盘 + 独立进程的 WebDAV 服务。
#
# 覆盖四件事（详见 internal/syncback/webdav_sync_e2e_test.go 的注释）：
#   旧明文分片同名就地加密、新推送全是密文、服务端目录搜不到正文原文、
#   另一个库用同一口令能解密、错口令明确失败。
#
# **不覆盖**：Nextcloud / S3 这类异构实现（本脚本用的 rclone v1.76 内部同样是
# golang.org/x/net/webdav）、公网与真实证书鉴权、外部密码学评审。
#
# 用法：tools/verify_sync_encryption_e2e.sh
#   KF_SYNC_E2E_DAV_BIN   指定服务端可执行文件（默认 PATH 上的 rclone）
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DAV_BIN="${KF_SYNC_E2E_DAV_BIN:-rclone}"
if ! command -v "${DAV_BIN}" >/dev/null 2>&1; then
  echo "::error::找不到 WebDAV 服务端 ${DAV_BIN}——装一个真实服务的 WebDAV 实现再跑（rclone serve webdav 是最省事的）" >&2
  exit 1
fi

TMP="$(mktemp -d "${TMPDIR:-/tmp}/kf-sync-e2e.XXXXXX")"
SERVER_DIR="${TMP}/remote"
mkdir -p "${SERVER_DIR}"
LOG="${TMP}/server.log"
DEAD_PID=""
cleanup() {
  if [ -n "${DEAD_PID}" ] && kill -0 "${DEAD_PID}" 2>/dev/null; then
    kill "${DEAD_PID}" 2>/dev/null || true
    wait "${DEAD_PID}" 2>/dev/null || true
  fi
  rm -rf -- "${TMP}"
}
trap cleanup EXIT

# 端口先由系统分配再交给服务端：写死端口会在并行跑时撞车（本仓曾因此误判成「服务端不支持」）。
PORT="$("${PYTHON:-python3}" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
URL="http://127.0.0.1:${PORT}/"

"${DAV_BIN}" serve webdav "${SERVER_DIR}" --addr "127.0.0.1:${PORT}" --config /dev/null >"${LOG}" 2>&1 &
DEAD_PID=$!

ready=0
for _ in $(seq 1 150); do
  if ! kill -0 "${DEAD_PID}" 2>/dev/null; then
    echo "::error::WebDAV 服务提前退出，日志：" >&2
    cat "${LOG}" >&2
    exit 1
  fi
  if grep -q "127.0.0.1:${PORT}" "${LOG}" 2>/dev/null; then ready=1; break; fi
  sleep 0.1
done
if [ "${ready}" -ne 1 ]; then
  echo "::error::WebDAV 服务 15 秒内没有监听 ${URL}，日志：" >&2
  cat "${LOG}" >&2
  exit 1
fi

cd "${ROOT}/apps/workbench-go"
KF_SYNC_E2E_WEBDAV_URL="${URL}" KF_SYNC_E2E_SERVER_DIR="${SERVER_DIR}" \
  go test -count=1 -timeout 120s -v -run '^TestWebDAVSyncEncryptionEndToEnd$' ./internal/syncback/

