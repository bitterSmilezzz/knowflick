#!/usr/bin/env bash
# 在**一台 Mac** 上出 arm64 与 x64 两档 macOS 产物。
#
# 为什么需要它：CI 的 macos runner 一般各出各的（macos-14 是 arm64、macos-13 是 x64），
# 但本地验收和「自己先装一遍」时，一台机器出两档更直接。
# Apple Silicon 交叉编译 darwin/amd64 是 Go 支持的（cgo 走 clang 的 -arch）。
#
# 用法：
#   ./tools/package_workbench_macos_both.sh            # 两档都出
#   ./tools/package_workbench_macos_both.sh arm64      # 只出 arm64
#   ./tools/package_workbench_macos_both.sh x64        # 只出 x64
#
# 产物在 dist/workbench/。签名仍是 ad-hoc（正式分发需 Developer ID + 公证，
# 未接入；所有者已决定 0.9 先不申请）。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WANT="${1:-both}"
case "$WANT" in
  both) TARGETS=("arm64" "x64") ;;
  arm64) TARGETS=("arm64") ;;
  x64) TARGETS=("x64") ;;
  *) echo "用法：${0} [both|arm64|x64]（收到：${WANT}）" >&2; exit 2 ;;
esac

if [ "$(go env GOOS)" != "darwin" ]; then
  echo "::error::这个脚本只在 macOS 上跑（当前 $(go env GOOS)）" >&2
  exit 3
fi

for target in "${TARGETS[@]}"; do
  case "$target" in
    arm64) goarch="arm64" ;;
    x64) goarch="amd64" ;;
  esac
  echo "=== 出 ${target}（GOARCH=${goarch}）==="
  # KF_TARGET_ARCH 由 build/package 两个脚本共同认，保证二进制与产物名一致。
  ( cd "$ROOT" && KF_TARGET_ARCH="$goarch" ./tools/package_workbench_go.sh )
  app="$ROOT/dist/workbench/KnowFlick.app/Contents/MacOS/KnowFlick"
  if [ -f "$app" ]; then
    echo "  二进制：$(file -b "$app")"
  fi
done

echo
echo "=== 结果 ==="
ls -1 "$ROOT/dist/workbench" | grep dmg || true
