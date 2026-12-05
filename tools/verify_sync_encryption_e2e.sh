#!/usr/bin/env bash
# E1 的端到端验收探针：真实 HTTP + 真实文件系统落盘 + 独立进程的 WebDAV 服务。
#
# 覆盖四件事（详见 internal/syncback/webdav_sync_e2e_test.go 的注释）：
#   旧明文分片同名就地加密、新推送全是密文、服务端目录搜不到正文原文、
#   另一个库用同一口令能解密、错口令明确失败。
#
# 两种服务端，默认都跑（判据同一份）：
#   1. wsgidav（`--server wsgidav`，默认）：**异构实现**——它自己生成 XML，命名空间前缀是
#      `ns0:`（不是 x/net 的 `D:`），还多带 quota-used-bytes / creationdate 等字段，
#      且默认强制 Basic 认证。这正是「换个实现就解析失败」那类问题唯一能被抓到的地方。
#   2. rclone（`--server rclone`）：独立进程 + 真实盘，但内部同样是 golang.org/x/net/webdav，
#      只能证明「独立进程」，不能证明异构。留着它是因为它不需要额外依赖。
#
# **不覆盖**：Nextcloud / S3 的真实产品行为、公网与真实证书、外部密码学评审。
#
# 用法：tools/verify_sync_encryption_e2e.sh [--server wsgidav|rclone] [--both]
#   退出码：0 全部通过；1 有断言失败；2 服务端缺依赖被跳过（**不能当成通过**）。
#
# wsgidav 是异构服务端，需要额外安装。装在隔离 venv 里（不要装进系统 python）：
#
#   python3 -m venv .scratch/review/wsgidav-venv
#   ./.scratch/review/wsgidav-venv/bin/pip install wsgidav cheroot
#
# 脚本会自动找 .scratch/review/wsgidav-venv/bin/wsgidav，也可以用 KF_SYNC_E2E_WSGIDAV_BIN 指定。
# 找不到时这条会记 SKIP 并退出 2——新克隆的机器要装一次才有异构覆盖。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_PARENT="$(dirname "${ROOT}")"

SERVERS="wsgidav"
case "${1:-}" in
  --server) SERVERS="${2:?--server 需要 wsgidav 或 rclone}" ;;
  --both) SERVERS="wsgidav rclone" ;;
  "") ;;
  *) echo "未知参数：$1" >&2; exit 2 ;;
esac

WSGIDAV_BIN="${KF_SYNC_E2E_WSGIDAV_BIN:-}"
if [ -z "${WSGIDAV_BIN}" ]; then
  for candidate in "${ROOT}/.scratch/review/wsgidav-venv/bin/wsgidav" "$(command -v wsgidav 2>/dev/null || true)"; do
    if [ -n "${candidate}" ] && [ -x "${candidate}" ]; then WSGIDAV_BIN="${candidate}"; break; fi
  done
fi
DAV_BIN="${KF_SYNC_E2E_DAV_BIN:-rclone}"

port_free() { "${PYTHON:-python3}" -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1]); s.close()'; }

# run_one <名称> <启动命令...>：起服务、等就绪、跑用例、清理。
run_one() {
  local name="$1"; shift
  local tmp
  tmp="$(mktemp -d "${TMPDIR:-/tmp}/kf-sync-${name}.XXXXXX")"
  local dir="${tmp}/remote"
  mkdir -p "${dir}"
  local port
  port="$(port_free)"
  local url="http://127.0.0.1:${port}/"
  local username="" password=""
  local pid=""
  cleanup_one() { if [ -n "${pid}" ] && kill -0 "${pid}" 2>/dev/null; then kill "${pid}" 2>/dev/null || true; wait "${pid}" 2>/dev/null || true; fi; rm -rf -- "${tmp}"; }

  case "${name}" in
    wsgidav)
      if [ -z "${WSGIDAV_BIN}" ] || [ ! -x "${WSGIDAV_BIN}" ]; then
        echo "SKIP ${name}：找不到 wsgidav（装进隔离 venv 后设 KF_SYNC_E2E_WSGIDAV_BIN）" >&2
        cleanup_one; return 2
      fi
      username="alice"; password="s3cret"
      cat > "${tmp}/wsgidav.yaml" <<YAML
host: 127.0.0.1
port: ${port}
provider_mapping:
  "/": "${dir}"
simple_dc:
  user_mapping:
    "*":
      "${username}":
        password: "${password}"
YAML
      "${WSGIDAV_BIN}" --config "${tmp}/wsgidav.yaml" >"${tmp}/server.log" 2>&1 &
      pid=$!
      ;;
    rclone)
      if ! command -v "${DAV_BIN}" >/dev/null 2>&1; then
        echo "SKIP ${name}：PATH 上没有 ${DAV_BIN}" >&2
        cleanup_one; return 2
      fi
      "${DAV_BIN}" serve webdav "${dir}" --addr "127.0.0.1:${port}" --config /dev/null >"${tmp}/server.log" 2>&1 &
      pid=$!
      ;;
    *) echo "未知服务端：${name}" >&2; cleanup_one; return 1 ;;
  esac

  # 就绪判定只认「HTTP 有响应」：401 也算就绪——鉴权是服务端的正常行为，不是没起来。
  local ready=0
  for _ in $(seq 1 200); do
    if ! kill -0 "${pid}" 2>/dev/null; then
      echo "FAIL ${name}：服务提前退出，日志：" >&2; tail -20 "${tmp}/server.log" >&2; cleanup_one; return 1
    fi
    local code
    code="$(curl -sS -m 2 -o /dev/null -w "%{http_code}" -X PROPFIND -H "Depth: 0" "${url}" 2>/dev/null || echo 000)"
    if [ "${code}" != "000" ]; then ready=1; break; fi
    if grep -q "127.0.0.1:${port}" "${tmp}/server.log" 2>/dev/null; then sleep 0.5; ready=1; break; fi
    sleep 0.2
  done
  if [ "${ready}" -ne 1 ]; then
    echo "FAIL ${name}：服务 40 秒内没有响应 ${url}，日志：" >&2; tail -20 "${tmp}/server.log" >&2; cleanup_one; return 1
  fi

  echo "=== ${name}（${url}） ==="
  local rc=0
  ( cd "${ROOT}/apps/workbench-go" && \
    KF_SYNC_E2E_WEBDAV_URL="${url}" KF_SYNC_E2E_SERVER_DIR="${dir}" \
    KF_SYNC_E2E_USERNAME="${username}" KF_SYNC_E2E_PASSWORD="${password}" \
    go test -count=1 -timeout 180s -v -run '^TestWebDAVSyncEncryptionEndToEnd$' ./internal/syncback/ ) || rc=$?
  cleanup_one
  return "${rc}"
}

failed=""
skipped=""
for server in ${SERVERS}; do
  set +e
  run_one "${server}"
  rc=$?
  set -e
  case "${rc}" in
    0) ;;
    2) skipped="${skipped} ${server}" ;;
    *) failed="${failed} ${server}" ;;
  esac
done

if [ -n "${failed}" ]; then
  echo "::error::E1 端到端验收失败：${failed}" >&2
  exit 1
fi
if [ -n "${skipped}" ]; then
  echo "E1 端到端验收：已通过的服务端全部判据命中；跳过（缺依赖）：${skipped}" >&2
  exit 2
fi
echo "E1 端到端验收通过：${SERVERS}"
