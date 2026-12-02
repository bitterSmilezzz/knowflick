#!/usr/bin/env bash
# 用 rclone 起一个**独立实现的** WebDAV 服务端，跑桌面同步引擎的端到端验收。
#
# 为什么需要它：我们已有的三档服务端分别是
#   1. 自写的 MiniWebDavServer / 假适配器（最弱：不校验报文）；
#   2. `x/net/webdav`（Go 生态参考实现）；
#   3. rclone —— **完全独立的第三方实现**，报文字节、状态码、目录列举行为都由它决定。
# 只有 2+3 都过，「协议兼容」才算有证据。真实 Nextcloud 仍需另验（本机没有）。
#
# 用法：
#   ./tools/verify_rclone_webdav.sh
#
# 需要 rclone：`brew install rclone`。没装就明确报错退出，不静默跳过。
#
# 端口固定 18760 而不是随机：随机端口在 macOS 上起停之间偶发 TIME_WAIT 占用；
# 固定端口失败时错误信息也更直接（「端口被谁占了」一眼可查）。
# 用的是 127.0.0.1 而不是 localhost：rclone 默认只绑 IPv4。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PORT="${KF_RCLONE_PORT:-18760}"
USER_NAME="knowflick"
# 口令是本地一次性验收用的固定值，不是任何真实凭据。
PASS_WORD="rclone-fixture-pass"
REMOTE_DIR="$(mktemp -d -t "kf-rclone.XXXXXX")"
LOG="$(mktemp -t "kf-rclone-server.XXXXXX.log")"
PID=""

cleanup() {
  if [ -n "${PID}" ] && kill -0 "${PID}" 2>/dev/null; then
    kill "${PID}" 2>/dev/null || true
    for _ in $(seq 1 20); do
      kill -0 "${PID}" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "${PID}" 2>/dev/null || true
  fi
  rm -rf "${REMOTE_DIR}"
  rm -f "${LOG}"
}
trap cleanup EXIT

if ! command -v rclone >/dev/null 2>&1; then
  echo "::error::未安装 rclone——用 brew install rclone 后再跑；这一档不能静默跳过" >&2
  exit 3
fi

echo "rclone $(rclone version | head -1 | cut -d\  -f2) · 目录 ${REMOTE_DIR} · 端口 ${PORT}"

# --vfs-cache-mode off：我们要的是**直通**磁盘，不要 rclone 的缓存层
# （缓存会让「上传成功」变成「进缓存」，验收就失去意义）。
rclone serve webdav "${REMOTE_DIR}" \
  --addr "127.0.0.1:${PORT}" \
  --user "${USER_NAME}" \
  --pass "${PASS_WORD}" \
  --vfs-cache-mode off \
  >"${LOG}" 2>&1 &
PID=$!

# 等就绪：只认 PROPFIND 真的回 207，不认日志里出现某个字符串。
READY=""
for _ in $(seq 1 150); do
  if ! kill -0 "${PID}" 2>/dev/null; then
    echo "::error::rclone 起不来，日志如下" >&2
    tail -20 "${LOG}" >&2 || true
    exit 4
  fi
  status="$(curl -s -o /dev/null -w "%{http_code}" -X PROPFIND \
    -u "${USER_NAME}:${PASS_WORD}" -H "Depth: 1" \
    "http://127.0.0.1:${PORT}/" || true)"
  if [ "${status}" = "207" ]; then
    READY="1"
    break
  fi
  sleep 0.2
done
if [ -z "${READY}" ]; then
  echo "::error::rclone 未在端口 ${PORT} 就绪（PROPFIND 没回 207）" >&2
  tail -20 "${LOG}" >&2 || true
  exit 5
fi
echo "rclone WebDAV 已就绪：http://127.0.0.1:${PORT}/"

export KF_RCLONE_WEBDAV_URL="http://127.0.0.1:${PORT}/"
export KF_RCLONE_WEBDAV_USER="${USER_NAME}"
export KF_RCLONE_WEBDAV_PASS="${PASS_WORD}"

cd "${ROOT}/apps/workbench-go"
go test ./internal/library \
  -run "TestSyncThroughRcloneWebDAV|TestTombstoneThroughRcloneWebDAV" \
  -count=1 -v
