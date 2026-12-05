#!/usr/bin/env bash
# E1 的跨进程解密验收：推端与拉端是**两个独立的 go test 进程**。
#
# 与 verify_sync_encryption_e2e.sh 的差别：那个在同一进程里建两个库，能证明「库与凭据绑定」，
# 但共享同一份进程内状态。这条让第二个进程从**磁盘**读回口令、重新派生密钥，
# 更接近「另一台设备解密」的真实形态。
#
# 服务端默认用 wsgidav（异构 + Basic 认证）；没有它就退回 rclone 并说明。
# 退出码：0 通过；1 失败；2 环境缺依赖（不能当成通过）。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d "${TMPDIR:-/tmp}/kf-crossproc.XXXXXX")"
PID=""
cleanup() { if [ -n "${PID}" ] && kill -0 "${PID}" 2>/dev/null; then kill "${PID}" 2>/dev/null || true; wait "${PID}" 2>/dev/null || true; fi; rm -rf -- "${TMP}"; }
trap cleanup EXIT

PORT="$("${PYTHON:-python3}" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()')"
URL="http://127.0.0.1:${PORT}/"
SERVER_DIR="${TMP}/remote"
mkdir -p "${SERVER_DIR}"
USERNAME="" PASSWORD=""

WSGIDAV_BIN="${KF_SYNC_E2E_WSGIDAV_BIN:-${ROOT}/.scratch/review/wsgidav-venv/bin/wsgidav}"
if [ -x "${WSGIDAV_BIN}" ]; then
  USERNAME="alice"; PASSWORD="s3cret"
  cat > "${TMP}/wsgidav.yaml" <<YAML
host: 127.0.0.1
port: ${PORT}
provider_mapping:
  "/": "${SERVER_DIR}"
simple_dc:
  user_mapping:
    "*":
      "${USERNAME}":
        password: "${PASSWORD}"
YAML
  "${WSGIDAV_BIN}" --config "${TMP}/wsgidav.yaml" >"${TMP}/server.log" 2>&1 &
  PID=$!
  SERVER_NAME="wsgidav"
elif command -v rclone >/dev/null 2>&1; then
  rclone serve webdav "${SERVER_DIR}" --addr "127.0.0.1:${PORT}" --config /dev/null >"${TMP}/server.log" 2>&1 &
  PID=$!
  SERVER_NAME="rclone"
else
  echo "SKIP 既没有 wsgidav 也没有 rclone，跑不了跨进程验收" >&2
  exit 2
fi

ready=0
for _ in $(seq 1 200); do
  if ! kill -0 "${PID}" 2>/dev/null; then echo "FAIL 服务提前退出：" >&2; tail -10 "${TMP}/server.log" >&2; exit 1; fi
  code="$(curl -sS -m 2 -o /dev/null -w "%{http_code}" -X PROPFIND -H "Depth: 0" "${URL}" 2>/dev/null || echo 000)"
  if [ "${code}" != "000" ]; then ready=1; break; fi
  sleep 0.2
done
[ "${ready}" -eq 1 ] || { echo "FAIL 服务 40 秒内没响应" >&2; tail -10 "${TMP}/server.log" >&2; exit 1; }
echo "服务端：${SERVER_NAME}（${URL}）"

SENDER_DIR="${TMP}/sender"
RECEIVER_DIR="${TMP}/receiver"
mkdir -p "${SENDER_DIR}" "${RECEIVER_DIR}"
PASS="$("${PYTHON:-python3}" -c 'import secrets; print(secrets.token_hex(24))')"

ENVV=(KF_CROSS_WEBDAV_URL="${URL}" KF_CROSS_SENDER_DIR="${SENDER_DIR}" KF_CROSS_RECEIVER_DIR="${RECEIVER_DIR}" KF_CROSS_PASSPHRASE="${PASS}" KF_SYNC_E2E_USERNAME="${USERNAME}" KF_SYNC_E2E_PASSWORD="${PASSWORD}")

echo "· 进程 A：建库、设口令、加密推送"
if ! ( cd "${ROOT}/apps/workbench-go" && env "${ENVV[@]}" go test -count=1 -timeout 180s -v -run '^TestCrossProcessPushSide$' ./internal/syncback/ ); then
  echo "::error::进程 A（推送）失败" >&2; exit 1
fi

echo "· 进程 B：全新库、从磁盘读回口令、解密拉取"
# 把口令凭据写进接收端目录这一步也在**独立进程**里做：脚本本身不碰 Go 的凭据层约定。
if ! ( cd "${ROOT}/apps/workbench-go" && env "${ENVV[@]}" go test -count=1 -timeout 180s -v -run '^TestCrossProcessPullSide$' ./internal/syncback/ ); then
  echo "::error::进程 B（解密拉取）失败" >&2; exit 1
fi

echo "PASS：两个独立进程完成「加密推送 → 磁盘读回口令 → 解密拉取并读回最新正文」"
