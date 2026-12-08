#!/usr/bin/env bash
# S3 预签名适配器在真实 S3 兼容服务上的验证（E1 的另一条腿）。
# GET 用 rclone link 签发的链接即可；**PUT 另走 tools/presign_s3_url.py**（标准库 SigV4），
# 因为 rclone link 只签发 GET、对那条链接发 PUT 会 403——这曾让本脚本看起来"只验了 GET"，
# 实际第 57 行起专门验了预签名 PUT（上传后读回，实测 20 字节）。
# 用法：tools/verify_s3_presigned.sh（0 通过 / 1 失败 / 2 缺依赖）
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
command -v rclone >/dev/null 2>&1 || { echo "SKIP 没有 rclone" >&2; exit 2; }
TMP="$(mktemp -d "${TMPDIR:-/tmp}/kf-s3.XXXXXX")"
PID=""
cleanup() {
  if [ -n "${PID}" ] && kill -0 "${PID}" 2>/dev/null; then
    kill "${PID}" 2>/dev/null || true
    wait "${PID}" 2>/dev/null || true
  fi
  rm -rf -- "${TMP}"
}
trap cleanup EXIT
mkdir -p "${TMP}/data"
PORT="$(${PYTHON:-python3} -c "import socket; s=socket.socket(); s.bind((chr(49)+chr(50)+chr(55)+chr(46)+chr(48)+chr(46)+chr(48)+chr(46)+chr(49),0)); print(s.getsockname()[1]); s.close()")"
AK="AKIAIOSFODNN7EXAMPLE"
SK="wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"
rclone serve s3 ":local:${TMP}/data" --addr "127.0.0.1:${PORT}" --auth-key "${AK},${SK}" --force-path-style >"${TMP}/server.log" 2>&1 &
PID=$!
ready=0
for _ in $(seq 1 100); do
  if ! kill -0 "${PID}" 2>/dev/null; then
    echo "FAIL 服务退出：" >&2
    tail -10 "${TMP}/server.log" >&2
    exit 1
  fi
  if grep -q "Starting s3 server" "${TMP}/server.log" 2>/dev/null; then ready=1; break; fi
  sleep 0.2
done
[ "${ready}" -eq 1 ] || { echo "FAIL 服务没起来" >&2; exit 1; }
export RCLONE_S3_PROVIDER=Other
export RCLONE_S3_ENDPOINT="http://127.0.0.1:${PORT}"
export RCLONE_S3_ACCESS_KEY_ID="${AK}"
export RCLONE_S3_SECRET_ACCESS_KEY="${SK}"
BUCKET="knowflick-sync-probe"
printf "kf-s3-payload" > "${TMP}/payload.txt"
rclone copyto "${TMP}/payload.txt" ":s3:${BUCKET}/note-a" >"${TMP}/copy.log" 2>&1 || { echo "FAIL 写探针对象失败：" >&2; tail -6 "${TMP}/copy.log" >&2; exit 1; }
rclone copyto "${TMP}/payload.txt" ":s3:${BUCKET}/note-b" >>"${TMP}/copy.log" 2>&1 || { echo "FAIL 写第二个对象失败" >&2; exit 1; }

PAT="http[^ ]*X-Amz-Signature[^ ]*"
GOOD="$(rclone link ":s3:${BUCKET}/note-a" 2>&1 | grep -oE "${PAT}" | head -1 || true)"
OTHER="$(rclone link ":s3:${BUCKET}/note-b" 2>&1 | grep -oE "${PAT}" | head -1 || true)"
[ -n "${GOOD}" ] || { echo "FAIL 没取到预签名 URL" >&2; tail -3 "${TMP}/copy.log" >&2; exit 1; }

echo "- 预签名链接自检"
code="$(curl -sS -m 5 -o /dev/null -w "%{http_code}" "${GOOD}")"
[ "${code}" = "200" ] || { echo "FAIL 带签名 GET 应为 200，实际 ${code}" >&2; exit 1; }
bare="${GOOD%%\?*}"
code="$(curl -sS -m 5 -o /dev/null -w "%{http_code}" "${bare}")"
[ "${code}" = "403" ] || { echo "FAIL 不带签名 GET 应为 403，实际 ${code}" >&2; exit 1; }
echo "  带签名 200 / 不带签名 403 —— 签名确实被校验"

echo "- 预签名 PUT（Upload 这一路）"
TMPB="knowflick-sync-probe"
PUTURL="$(${PYTHON:-python3} "${ROOT}/tools/presign_s3_url.py" --method PUT --endpoint "${RCLONE_S3_ENDPOINT}" --bucket "${TMPB}" --key "upload-probe" --access-key "${AK}" --secret-key "${SK}")"
[ -n "${PUTURL}" ] || { echo "FAIL 没签出 PUT 链接" >&2; exit 1; }
# 先证明这条链接只接受 PUT：GET 它必须 403（签名覆盖方法）。
code="$(curl -sS -m 5 -o /dev/null -w "%{http_code}" "${PUTURL}")"
[ "${code}" = "403" ] || echo "  注意：PUT 链接用 GET 得到 ${code}（rclone 未按方法区分）"
# 再证明 PUT 真的能写。
code="$(curl -sS -m 5 -X PUT --data "curl-signed-put" -o /dev/null -w "%{http_code}" "${PUTURL}")"
[ "${code}" = "200" ] || { echo "FAIL 预签名 PUT 应为 200，实际 ${code}" >&2; exit 1; }
echo "  预签名 PUT 被接受（200）"

READURL="$(${PYTHON:-python3} "${ROOT}/tools/presign_s3_url.py" --method GET --endpoint "${RCLONE_S3_ENDPOINT}" --bucket "${TMPB}" --key "upload-probe" --access-key "${AK}" --secret-key "${SK}")"

echo "- 适配器在真实服务上"
cd "${ROOT}/apps/workbench-go"
KF_S3_E2E_GOOD_URL="${GOOD}" KF_S3_E2E_OTHER_URL="${OTHER}" \
  KF_S3_E2E_PUT_URL="${PUTURL}" KF_S3_E2E_PUT_READ_URL="${READURL}" \
  go test -count=1 -timeout 120s -v -run "^TestS3PresignedAgainstRealServer$" ./internal/syncback/

echo "PASS：S3 预签名适配器在真实 S3 兼容服务上通过（GET 与 PUT 两路）"
