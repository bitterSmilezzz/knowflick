#!/usr/bin/env bash
# 断言 go test 的 -run 模式确实匹配到了用例。
#
# 为什么需要：go test 在 -run 写错成不存在的名字时**返回 0**，只打印 "[no tests to run]"——
# 门禁会因此显示绿色，而那条步骤其实什么都没验。2026-12-09 实测：把首启五步的 -run
# 改成 TestNoSuchTestExists，命令仍然 exit 0，我第一次跑时差点把它当成"验过了"。
#
# 用法：tools/assert_go_test_matched.sh <TestName> [包路径，默认 .]
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [ $# -lt 1 ]; then
  echo "::error::用法：assert_go_test_matched.sh <TestName> [包路径]" >&2
  exit 2
fi
name="$1"
pkg="${2:-.}"

cd "$ROOT/apps/workbench-go"
out="$(go test -count=1 -list "^${name}$" "$pkg" 2>/dev/null || true)"
if ! printf "%s\n" "$out" | grep -qx "${name}"; then
  echo "::error::go test -list 没找到用例 ${name}（${pkg}）——门禁里 -run 写错会静默通过" >&2
  printf "%s\n" "$out" >&2
  exit 1
fi
echo "用例存在：${name}"
