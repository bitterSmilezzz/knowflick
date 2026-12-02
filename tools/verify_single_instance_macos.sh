#!/usr/bin/env bash
# 验证 macOS 单实例：第二个实例必须快速退出，且只剩一个进程。
#
# 为什么用一个临时 .app 而不是裸二进制：
#   macOS 不允许没有 bundle 的进程自我激活，但单实例锁本身与 bundle 无关；
#   这里组装最小 .app，让被测对象与用户实际双击的安装包一致。
#
# 不验「窗口是否被前置」：macOS 14+ 已弃用 activateIgnoringOtherApps:，
#   自动化环境里 frontmost 不一定会切换，这一项只能在真机人工确认。
#
# 用法：./tools/verify_single_instance_macos.sh
# 退出码：0 通过；1 失败；2 环境不满足（非 macOS / 已有 KnowFlick 在跑）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "仅支持 macOS" >&2
  exit 2
fi

if pgrep -x KnowFlick >/dev/null 2>&1; then
  echo "已有 KnowFlick 在运行，请先退出再跑这条验证（否则进程计数会混入它）" >&2
  exit 2
fi

TMP="$(mktemp -d)"
APP="$TMP/KnowFlick.app"

cleanup() {
  pkill -f "$APP/Contents/MacOS/KnowFlick" 2>/dev/null || true
  rm -rf "$TMP"
}
trap cleanup EXIT

mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
(cd "$ROOT/apps/workbench-go" && go build -o "$APP/Contents/MacOS/KnowFlick" .)

# Info.plist 里的版本占位符必须替换：LaunchServices 不接受非法版本号，
# 不替换时 bundle 注册不上，第一个实例连激活都做不到。
sed -e 's/__VERSION__/0.0.0-test/' -e 's/__BUILD__/1/' "$ROOT/packaging/macos/Info.plist" > "$APP/Contents/Info.plist"
plutil -lint "$APP/Contents/Info.plist" >/dev/null

export KNOWFLICK_DEBUG_DATA_ROOT="$TMP/data"

# 第一个实例走 LaunchServices，和用户双击一致。
# --env 显式传隔离的数据目录：不能指望 open 一定继承调用方的环境，
# 否则验证会碰到用户真实的 ~/Library/Application Support/KnowFlick。
open -n --env "KNOWFLICK_DEBUG_DATA_ROOT=$TMP/data" "$APP"
for _ in $(seq 1 50); do
  pgrep -x KnowFlick >/dev/null 2>&1 && break
  sleep 0.2
done
if ! pgrep -x KnowFlick >/dev/null 2>&1; then
  echo "FAIL：第一个实例没有起来" >&2
  exit 1
fi

# 进程出现 ≠ 已经拿到锁、注册好「第二个实例」监听。
# 不等这一段，被测的「第二个」进程可能反而先抢到锁，变成真正的第一个实例。
sleep 4

# 第二个实例直接跑 bundle 里的二进制：这样能拿到退出码。
"$APP/Contents/MacOS/KnowFlick" >"$TMP/second.log" 2>&1 &
SECOND=$!
for _ in $(seq 1 50); do
  kill -0 "$SECOND" 2>/dev/null || break
  sleep 0.2
done
if kill -0 "$SECOND" 2>/dev/null; then
  echo "FAIL：第二个实例 10 秒内没有退出（单实例锁没生效）" >&2
  echo "--- 第二个实例日志 ---" >&2
  tail -5 "$TMP/second.log" >&2
  kill "$SECOND" 2>/dev/null || true
  exit 1
fi
set +e
wait "$SECOND"
SECOND_EXIT=$?
set -e

if [[ "$SECOND_EXIT" -ne 0 ]]; then
  echo "FAIL：第二个实例退出码 ${SECOND_EXIT}，期望 0" >&2
  exit 1
fi

COUNT="$(pgrep -x KnowFlick | wc -l | tr -d ' ')"
if [[ "$COUNT" -ne 1 ]]; then
  echo "FAIL：进程数 ${COUNT}，期望 1" >&2
  exit 1
fi

echo "PASS：第二个实例已退出（退出码 0），只剩 1 个 KnowFlick 进程"
