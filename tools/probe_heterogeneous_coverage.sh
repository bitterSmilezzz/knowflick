#!/usr/bin/env bash
# 反向探针：证明「异构服务端」这条覆盖是真的在守东西，不是摆样子。
#
# 做法：把 parsePropfind 临时改成**只认字面量 D:multistatus**（很多手写解析器/正则就这么写），
# 然后跑 E1 的两个服务端。预期：
#   wsgidav（自生成 ns0: 前缀）→ 必须红
#   rclone（本来就发 D:）      → 仍然绿
# 若两者都绿，说明异构那条覆盖**抓不住偏 x/net 的缺陷**，覆盖是假的——这个脚本会报红。
#
# 为什么不定成常驻门禁：它要改生产源码再还原（哪怕有备份），不适合塞进每次提交的门禁。
# 改 parsePropfind 的解析方式后，手动跑一次这条即可。
#
# 用法：tools/probe_heterogeneous_coverage.sh   （需要 wsgidav，见 verify_sync_encryption_e2e.sh 头部）
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SRC="${ROOT}/apps/workbench-go/internal/syncback/webdav.go"

if [ ! -f "${SRC}" ]; then echo "找不到 ${SRC}" >&2; exit 1; fi

BACKUP="$(mktemp -t kf-webdav.XXXXXX)"
restored=0
restore() {
  if [ "${restored}" -eq 0 ]; then
    cp "${BACKUP}" "${SRC}"
    restored=1
  fi
  rm -f "${BACKUP}"
}
trap restore EXIT

cp "${SRC}" "${BACKUP}"
# 在 parsePropfind 开头插入「只认 D: 前缀」的硬检查。原文必须能被定位，否则直接失败。
if ! grep -q "func parsePropfind(payload \[\]byte) (\[\]ObjectRef, error) {" "${SRC}"; then
  echo "::error::找不到 parsePropfind 的函数头，探针需要跟着实现改" >&2; exit 1
fi
python3 - "${SRC}" <<'PY'
import sys
p = sys.argv[1]
s = open(p, encoding="utf-8").read()
needle = "func parsePropfind(payload []byte) ([]ObjectRef, error) {"
inject = needle + '\n\tif !strings.Contains(string(payload), "D:multistatus") {\n\t\treturn nil, errors.New("PROBE：只认 D: 前缀")\n\t}'
if needle not in s:
    sys.exit("找不到 parsePropfind 函数头")
open(p, "w", encoding="utf-8").write(s.replace(needle, inject, 1))
PY

echo "· 探针已注入（只认 D: 前缀），开始跑两个服务端"
rc_wsgi=0; rc_rclone=0
./tools/verify_sync_encryption_e2e.sh --server wsgidav >/tmp/kf-probe-wsgi.log 2>&1 || rc_wsgi=$?
./tools/verify_sync_encryption_e2e.sh --server rclone  >/tmp/kf-probe-rclone.log 2>&1 || rc_rclone=$?

restore

echo "wsgidav 退出码=${rc_wsgi}（期望 1=红）；rclone 退出码=${rc_rclone}（期望 0=绿）"
fail=""
if [ "${rc_wsgi}" -ne 1 ]; then
  fail="${fail}\n- wsgidav 没有红：异构服务端抓不住「只认 D: 前缀」的缺陷，覆盖是假的"
fi
if [ "${rc_rclone}" -ne 0 ]; then
  fail="${fail}\n- rclone 不该红：它本来就发 D:，说明探针注入方式有问题（不是覆盖问题）"
fi
if [ -n "${fail}" ]; then
  echo "::error::异构覆盖探针未达到预期：" >&2
  printf "%b\n" "${fail}" >&2
  echo "--- wsgidav 日志尾部 ---" >&2; tail -6 /tmp/kf-probe-wsgi.log >&2
  echo "--- rclone 日志尾部 ---" >&2; tail -6 /tmp/kf-probe-rclone.log >&2
  exit 1
fi
echo "PASS：wsgidav 红、rclone 绿——异构覆盖确实在守东西"
