#!/usr/bin/env bash
# WebDAV 在**真实 Nextcloud 风格前缀**下的验收（E1 的另一条腿）。
#
# Nextcloud 的地址形如 /remote.php/dav/files/<user>/KnowFlick%20Sync/，
# 而 PROPFIND 响应里的 href 也会带这一整段（含百分号转义与空格）。
# 手写 XML 能编出这种样例，但真实服务端「返回什么前缀」是它自己决定的
# （实测 rclone 会原样带上 --baseurl 那段）。
#
# 用法：tools/verify_webdav_prefix_e2e.sh  （0 通过 / 1 失败 / 2 缺 rclone）
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
command -v rclone >/dev/null 2>&1 || { echo "SKIP 没有 rclone" >&2; exit 2; }

TMP="$(mktemp -d "${TMPDIR:-/tmp}/kf-nc.XXXXXX")"
PID=""
cleanup() {
  if [ -n "${PID}" ] && kill -0 "${PID}" 2>/dev/null; then
    kill "${PID}" 2>/dev/null || true
    wait "${PID}" 2>/dev/null || true
  fi
  rm -rf -- "${TMP}"
}
trap cleanup EXIT
mkdir -p "${TMP}/remote"

printf "%s\n" "import socket; s=socket.socket(); s.bind((chr(49)+chr(50)+chr(55)+chr(46)+chr(48)+chr(46)+chr(48)+chr(46)+chr(49),0)); print(s.getsockname()[1]); s.close()" > "${TMP}/port.py"
PORT="$("${PYTHON:-python3}" "${TMP}/port.py")"
# 两个前缀要分开：`--baseurl` 收的是**未编码**的空格，而请求 URL 用 `%20`。
# 两边都写 %20 会 404（实测踩过：baseurl 被当成字面路径去匹配）。
PREFIX_RAW="/remote.php/dav/files/alice/KnowFlick Sync"
PREFIX_ENC="/remote.php/dav/files/alice/KnowFlick%20Sync"

rclone serve webdav "${TMP}/remote" --addr "127.0.0.1:${PORT}" --baseurl "${PREFIX_RAW}" --config /dev/null >"${TMP}/server.log" 2>&1 &
PID=$!

ready=0
for _ in $(seq 1 100); do
  if ! kill -0 "${PID}" 2>/dev/null; then
    echo "FAIL 服务退出：" >&2
    tail -10 "${TMP}/server.log" >&2
    exit 1
  fi
  if grep -q "127.0.0.1:${PORT}" "${TMP}/server.log" 2>/dev/null; then ready=1; break; fi
  sleep 0.2
done
[ "${ready}" -eq 1 ] || { echo "FAIL 服务没起来" >&2; tail -5 "${TMP}/server.log" >&2; exit 1; }

URL="http://127.0.0.1:${PORT}${PREFIX_ENC}/"

echo "- 先确认服务端真的会返回带前缀的 href"
curl -sS -m 5 -X PROPFIND -H "Depth: 0" "${URL}" -o "${TMP}/probe.xml" -w "" || true
# **期望值必须是写死的常量，不能复用喂给 --baseurl 的变量**（2026-12-10 实测）：
# 原先这句 grep 查的是 ${PREFIX_RAW} 里的同一段文本，于是「改掉前缀」时
# 服务端参数与断言一起变，断言成了同义反复——把 alice 改成 MUTATED 仍然 PASS。
# 现在比对一个字面量；将来换用户名只改这两行，且改错立刻红。
EXPECT_PREFIX="remote.php/dav/files/alice/KnowFlick%20Sync"
if ! grep -qF "${EXPECT_PREFIX}" "${TMP}/probe.xml" 2>/dev/null; then
  echo "FAIL 服务端响应里没有预期前缀 ${EXPECT_PREFIX}，前缀这条验不了" >&2
  head -c 300 "${TMP}/probe.xml" >&2
  exit 1
fi
echo "  服务端返回的 href 确实带 /${EXPECT_PREFIX}"

cd "${ROOT}/apps/workbench-go"
KF_WEBDAV_PREFIX_URL="${URL}" go test -count=1 -timeout 120s -v -run "^TestWebDAVNextcloudStylePrefix$" ./internal/syncback/

echo "PASS：WebDAV 在真实 Nextcloud 风格前缀下通过（上传 / 列举 / 读回）"
