#!/usr/bin/env bash
# macOS arm64 真机验收里**可以自动取证**的部分（E3）。
#
# 本仓的真机证据只认三种：AX 树里的文本/计数、文件系统、数据库。
# 截图只当辅助——视觉模型读截图会编造（AGENTS.md 有实测记录）。
#
# 覆盖：
#   1. 安装包能装、签名有效、首启建库（quick_check=ok，user_version 已盖章）
#   2. 单实例：第二个实例退出码 0，只剩一个进程，且屏幕上**真的有一个窗口**（不是「没崩」）
#   3. 跨应用 ⌥Space 唤起：先让别的 App 成为前台，再发真按键，胶囊窗口必须出现
#
# **窗口判据走 CG 层（onScreenOnly），不走 AX 的 AXWindows**（2026-12-10 实测）：
# 本应用的 AXWindows 返回 1 项，但那一项 CFEqual(app, win)==true，就是应用元素本身
# （role=AXApplication，AXPosition/AXSize 都是 kAXErrorNoValue）。也就是说
# 「AXWindows >= 1」这台机器上永远成立，早先把它当「窗口存在」的判据没有分辨力。
# 对照：Finder 的 AXWindows 是 CFEqual==false 的真窗口，TextEdit 未开窗时是 0 项；
# CG onScreenOnly 下 KnowFlick=1、TextEdit=0，有分辨力。
#
# 不覆盖（必须真人）：通知横幅、Finder 物理拖拽、VoiceOver 朗读、标点挤压眼判。
#
# **「首启五步闭环」不在这里，但它也**不是**必须真人**：`tools/verify_firstrun_five_steps.sh`
# 走真实服务层跑「导入素材 → 转卡 → 取牌堆 → 评分落库 → 导出备份」，2026-12-14 实测 PASS。
# 原注释把它列进「必须真人」是错的——那会让接手人去做已经能自动验的事。
#
# 用法：tools/verify_macos_acceptance.sh [--dmg <路径>] [--reinstall-only]
# --reinstall-only：在隔离目录重装应用，用安装包内的 CLI 读回同一资料库。
#   不给 --dmg 时现场构建（tools/package_workbench_go.sh）。
# 退出码：
#   0  全部可自动项通过
#   1  有断言失败（真问题）或环境不满足（macOS 版本/架构/已有实例在跑）
#   2  有项被跳过、其余通过（例如 ⌥Space 因会话不接收注入按键而 SKIP）
#
# 2 不是失败，也不能当成通过：`PASS（含跳过项）` 那行会把跳过了哪项点名，
# 计划文档与交付说明里必须照抄这个状态，不能只说「通过」。
set -euo pipefail

# 结束一个实例并**等它真的退出**。
#
# 为什么必须等：只发 TERM 就返回，脚本随后删掉 TMP，进程却还在握锁——
# 实测留下一个 PPID 已变 1、命令行仍指向已删除路径的孤儿，8 小时都占着单实例锁
# （下一次验收因此被前置检查挡下，而 `--reinstall-only` 连前置检查都跳）。
# 兜底 KILL 是必须的：截图/合成录音这类要权限的实例会忽略 TERM。
end_instance() {
  local pid="$1" waited=0
  kill "${pid}" 2>/dev/null || return 0
  while kill -0 "${pid}" 2>/dev/null && [ "${waited}" -lt 40 ]; do
    sleep 0.25
    waited=$((waited + 1))
  done
  kill -0 "${pid}" 2>/dev/null && kill -9 "${pid}" 2>/dev/null || true
  waited=0
  while kill -0 "${pid}" 2>/dev/null && [ "${waited}" -lt 20 ]; do
    sleep 0.25
    waited=$((waited + 1))
  done
  return 0
}

# 找出**本脚本**留下的实例。
#
# 判据两条并列，缺一漏杀（实测）：① 隔离数据根仍指向本脚本的 kf-mac-accept 前缀；
# ② 命令行指向**仓库内的 .scratch 验收目录**——TMP 被删之后，孤立实例的环境变量
# 可能还带着老路径，也可能已经被 `open --env` 之外的路径覆盖，只认前缀会漏。
# 用户自己打开的实例两条都不满足，绝不会被误杀。
is_own_instance() {
  case "${1:-}" in
    *KNOWFLICK_DEBUG_DATA_ROOT=*kf-mac-accept.*|*/\.scratch/macos-release/*/KnowFlick.app/*) return 0 ;;
  esac
  return 1
}

own_instances() {
  for pid in $(pgrep -x KnowFlick); do
    local command
    command="$(ps eww -o command= -p "${pid}" 2>/dev/null || true)"
    is_own_instance "${command}" && printf '%s\n' "${pid}"
  done
}

# shortcut_registration_status <logdir>：读应用自己的按天日志，回答「全局快捷键注册有没有报错」。
#
#   failed  = 日志里有「全局快捷键未注册」（`main.go` 注册失败时 `log.Printf` 的那一句）
#   ok      = 有日志、且没有那一句（负向判据：**只有失败才写**）
#   unknown = 找不到日志——「没读到」不等于「没失败」，必须单独一种状态
#
# 为什么单列出来（2026-12-15）：上一版的标准输出直接写「可自动的部分已核：应用日志里没有
# 『全局快捷键未注册』→ 注册本身是成功的」，而脚本**从不打开任何日志**——那是一条没验过的
# 结论，正是本仓明令禁止的伪证据（「判据要能覆盖目标」）。现在这句话的依据由本函数给出，
# 自检用三个方向的日志夹具钉住它。
shortcut_registration_status() {
  local dir="$1" newest
  newest="$(ls -t "${dir}"/knowflick-*.log 2>/dev/null | head -1 || true)"
  [ -n "${newest}" ] || { printf 'unknown\n'; return 0; }
  if grep -q "全局快捷键未注册" "${newest}" 2>/dev/null; then
    printf 'failed\n'
  else
    printf 'ok\n'
  fi
}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DMG=""
REINSTALL_ONLY=0
while [ $# -gt 0 ]; do
  case "$1" in
    --dmg) DMG="${2:?--dmg 需要值}"; shift 2 ;;
    --reinstall-only) REINSTALL_ONLY=1; shift ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

[ "$(uname -s)" = "Darwin" ] || { echo "仅支持 macOS" >&2; exit 2; }
[ "$(uname -m)" = "arm64" ] || { echo "ADR-0044 只发 macOS arm64；当前 $(uname -m)" >&2; exit 2; }
# 清理**无条件**执行，只有「拒绝别人的实例」这一条才看 --reinstall-only。
#
# 为什么分开：原来整段被 `[ "$REINSTALL_ONLY" -eq 0 ]` 短路，于是
# `--reinstall-only` 跑完留下的孤儿既没人清、也不报错，一直握着单实例锁
# （2026-12-09 实测 8 小时后才发现）。重装验证同样需要干净的进程起点。
ORPHANS="$(own_instances | tr '\n' ' ')"
if [ -n "${ORPHANS}" ]; then
  echo "- 清理上次验收残留（带隔离数据目录的实例）：${ORPHANS}"
  for pid in ${ORPHANS}; do
    end_instance "${pid}"
  done
fi
if [ "$REINSTALL_ONLY" -eq 0 ] && pgrep -x KnowFlick >/dev/null 2>&1; then
  echo "已有 KnowFlick 在运行（不是本脚本的残留），先退出它：进程计数会混入验收" >&2
  exit 2
fi

TMP="$(mktemp -d "${TMPDIR:-/tmp}/kf-mac-accept.XXXXXX")"
DEAD_MOUNT=""
SKIPPED=""
cleanup() {
  if [ -n "${DEAD_MOUNT}" ]; then hdiutil detach "${DEAD_MOUNT}" -quiet 2>/dev/null || true; fi
  # 用环境变量里的隔离根定位实例，而不是匹配命令行路径：
  # `open -n --env` 启动的进程命令行是 **Applications/KnowFlick.app**，
  # 与 "${TMP}/KnowFlick.app" 不同，旧写法 pkill -f 实测漏杀，
  # 留下一个 TMP 已被删、仍持有单实例锁的孤儿进程（79 分钟后才发现）。
  for pid in $(own_instances); do
    end_instance "${pid}"
  done
  # 清理历史遗留：TMPDIR 下没人再持有时目录可以安全删除。
  for old in "${TMPDIR:-/tmp}"/kf-mac-accept.*; do
    [ -d "${old}" ] || continue
    [ "${old}" = "${TMP}" ] && continue
    grep -qs . <<<"$(pgrep -f "${old}" 2>/dev/null)" && continue
    rm -rf -- "${old}"
  done
  rm -rf -- "${TMP}"
  # swiftc 的 ASCII 临时目录：原来是另一个 EXIT trap，被上面那个覆盖掉了。
  [ -n "${SWIFT_TMP:-}" ] && rm -rf -- "${SWIFT_TMP}"
  return 0
}
trap cleanup EXIT

if [ -z "${DMG}" ]; then
  echo "- 现场构建安装包"
  mkdir -p "${TMP}/dist"
  if ! "$ROOT/tools/package_workbench_go.sh" --out "${TMP}/dist" >"${TMP}/package.log" 2>&1; then
    echo "FAIL：打包失败" >&2; tail -20 "${TMP}/package.log" >&2; exit 1
  fi
  DMG="$(find "${TMP}/dist" -maxdepth 1 -name "*.dmg" | head -1)"
fi
[ -f "${DMG}" ] || { echo "找不到安装包：${DMG}" >&2; exit 1; }

echo "- 校验并安装 DMG"
hdiutil verify "${DMG}" >"${TMP}/dmg-verify.log" 2>&1 || { echo "FAIL：DMG 校验失败" >&2; exit 1; }
mkdir "${TMP}/mount"
BIN="${TMP}/KnowFlick.app/Contents/MacOS/KnowFlick"
install_copy() {
  hdiutil attach "${DMG}" -readonly -nobrowse -mountpoint "${TMP}/mount" -quiet
  DEAD_MOUNT="${TMP}/mount"
  ditto "${TMP}/mount/KnowFlick.app" "${TMP}/KnowFlick.app"
  hdiutil detach "${TMP}/mount" -quiet
  DEAD_MOUNT=""
  codesign --verify --deep --strict "${TMP}/KnowFlick.app" || { echo "FAIL：签名校验失败" >&2; exit 1; }
  local arch
  arch="$(file -b "${BIN}")"
  case "${arch}" in *arm64*) ;; *) echo "FAIL：二进制不是 arm64：${arch}" >&2; exit 1 ;; esac
}
install_copy

# 品牌收口（WP1）与许可正文随包分发（WP9）：这两条此前只在发布记录里写「已完成」，
# 没有任何东西会在产物变化后重新检查——改个名字、漏拷许可文件，谁都发现不了。
echo "- 产物品牌与随包许可"
APP_NAME="$(basename "$(find "${TMP}" -maxdepth 1 -name '*.app' -print -quit)")"
[ "${APP_NAME}" = "KnowFlick.app" ] || { echo "FAIL：DMG 里的 app 名应为 KnowFlick.app，实际 ${APP_NAME}" >&2; exit 1; }
[ -x "${BIN}" ] || { echo "FAIL：可执行文件名应为 KnowFlick（在 Contents/MacOS/ 下）" >&2; exit 1; }
BUNDLE_NAME="$(/usr/libexec/PlistBuddy -c "Print :CFBundleName" "${TMP}/KnowFlick.app/Contents/Info.plist")"
[ "${BUNDLE_NAME}" = "KnowFlick" ] || { echo "FAIL：CFBundleName 应为 KnowFlick，实际 ${BUNDLE_NAME}" >&2; exit 1; }
[ -s "${TMP}/KnowFlick.app/Contents/Resources/KnowFlick-Licenses.txt" ] || { echo "FAIL：缺少随包许可正文 KnowFlick-Licenses.txt" >&2; exit 1; }
if strings "${BIN}" | grep -qE 'KnowFlick preview|预览版|Go 版'; then
  echo "FAIL：二进制里仍有用户可见的 preview / 预览版 / Go 版 字样" >&2
  exit 1
fi
echo "  ok app 名、二进制名、CFBundleName 一致，许可正文随包，无 preview 残留"

if [ "$REINSTALL_ONLY" -eq 1 ]; then
  export KNOWFLICK_DEBUG_DATA_ROOT="${TMP}/data"
  DB="${KNOWFLICK_DEBUG_DATA_ROOT}/store/knowflick.db"
  (cd "${ROOT}/apps/workbench-go" && KF_CLI_MAKE_LIB="${DB}" go test -count=1 -timeout=60s -run '^TestZZGenerateRealLibraryForManualCLI$' ./internal/cli)
  for kind in notes cards; do
    "${BIN}" "${kind}" -library "${DB}" >"${TMP}/before-${kind}.json"
  done
  shasum -a 256 "${DB}" >"${TMP}/db.sha256"
  mv "${TMP}/KnowFlick.app" "${TMP}/first-copy.app"
  test ! -e "${TMP}/KnowFlick.app"
  test -s "${DB}"
  install_copy
  for kind in notes cards; do
    "${BIN}" "${kind}" -library "${DB}" >"${TMP}/after-${kind}.json"
    cmp "${TMP}/before-${kind}.json" "${TMP}/after-${kind}.json"
    python3 -c 'import json, sys; assert json.load(sys.stdin)[sys.argv[1]], sys.argv[1]' "${kind}" <"${TMP}/after-${kind}.json"
  done
  shasum -a 256 -c "${TMP}/db.sha256"
  test "$(sqlite3 -readonly "${DB}" 'PRAGMA integrity_check;')" = ok
  echo "PASS：隔离目录重装前后笔记、卡片与数据库哈希一致，integrity_check=ok"
  exit 0
fi

echo "- 隔离数据目录首启"
DB="${TMP}/data/store/knowflick.db"
# 护栏：绝不能把验收写进用户的真实数据目录。
# 这条不是洁癖——实测有一次启动没带隔离参数，就在 ~/Library/Application Support/KnowFlick
# 下建了库和日志。用户库里可能有真实笔记，一次误写就是数据事故。
#
# **但护栏的判据要针对风险本身**：本脚本之后每一步都用 `KNOWFLICK_DEBUG_DATA_ROOT=${TMP}/data`
# 启动，从不写用户库，所以"用户库有真实内容"并不构成风险——按旧判据一律拒绝，
# 会让这台机器上的安装验收永远跑不了（2026-12-09 实测被挡住一次）。
# 真正的风险是"漏带隔离参数"，那由启动点逐个检查；这里只保留一条**只读提示**，
# 并在真的会写用户库的模式（当前没有）下才拒绝。
USER_DATA="$HOME/Library/Application Support/KnowFlick"
if [ -e "${USER_DATA}/store/knowflick.db" ]; then
  # 判据不能只看 notes：本机实测 notes=0 但 materials=3、cards=2（2026-12-09），
  # 只查笔记会把"已经有真实剪藏与卡片的机器"判成空库而放行。这里把用户内容表都数一遍。
  user_counts="$(sqlite3 -readonly "${USER_DATA}/store/knowflick.db" \
    "SELECT (SELECT count(*) FROM notes) || '|' || (SELECT count(*) FROM materials) || '|' || (SELECT count(*) FROM cards);" \
    2>/dev/null || echo "?")"
  echo "提示：用户真实数据目录已存在（notes|materials|cards=${user_counts}）。本脚本通过 KNOWFLICK_DEBUG_DATA_ROOT 隔离，不会写入它。"
  if [ "${user_counts}" = "?" ]; then
    echo "::error::读不出用户库的内容计数——无法判断这台机器上有没有真实数据，拒绝继续" >&2
    exit 1
  fi
  if [ "${user_counts}" != "0|0|0" ]; then
    # 只提示不拒绝：本脚本全程隔离（见上面的说明），写不到用户库。
    # 拒绝反而会让"机器上有真实数据"变成"安装验收永远跑不了"。
    echo "  注意：这台机器上有真实内容（notes|materials|cards=${user_counts}），本次全程隔离，不会动它。"
  fi
fi
open -n --env "KNOWFLICK_DEBUG_DATA_ROOT=${TMP}/data" "${TMP}/KnowFlick.app"
READY=0
for _ in $(seq 1 60); do
  if [ -s "${DB}" ] && [ "$(sqlite3 -readonly "${DB}" "PRAGMA quick_check;" 2>/dev/null || true)" = "ok" ]; then READY=1; break; fi
  sleep 0.5
done
[ "${READY}" -eq 1 ] || { echo "FAIL：30 秒内没有建出可用资料库" >&2; exit 1; }
VERSION="$(sqlite3 -readonly "${DB}" "PRAGMA user_version;")"
[ "${VERSION}" -ge 1 ] || { echo "FAIL：新建库没盖章 user_version（得到 ${VERSION}）" >&2; exit 1; }
echo "  ok 资料库 quick_check=ok，user_version=${VERSION}"

echo "- 单实例与窗口存在性"
pgrep -x KnowFlick >/dev/null 2>&1 || { echo "FAIL：应用没在运行" >&2; exit 1; }

# 锁屏要先认出来，否则后面几项会给出**假结论**（2026-12-11 实测）：
# 锁屏时窗口照样被创建（CG onScreenOnly 立刻就有 1 个），但被遮挡的 WebView 不渲染内容——
# AX 树到 20 秒仍然只有 139 个菜单节点、nonMenuNodes=1，而且 activate 也拽不回前台
# （实测 frontmost 一直是 com.apple.loginwindow）。
# 于是「窗口数 >= 1 通过」这一项在锁屏下**永远通过**，而它本该说明的东西什么都没说明。
# 判据沿用仓库里已有的一条（real_app_pages.mjs / desktop_external_write_smoke.mjs）：
# 正常会话里 CGSSessionScreenIsLocked **根本不出现**，出现且有值就是锁着。
# 抽成函数是为了让自检能在干净 bash 里替换它并测两个方向
# （键存在但为 0 = 未锁屏；不返回 = 不是 macOS 或读不到字典 -> 按未知处理，不阻塞）。
session_locked() {
python3 - <<'PY' 2>/dev/null || return 1
import ctypes, ctypes.util
cg = ctypes.CDLL(ctypes.util.find_library("CoreGraphics"))
cf = ctypes.CDLL(ctypes.util.find_library("CoreFoundation"))
if not cg or not cf:
    raise SystemExit(1)
# CGSessionCopyCurrentDictionary 返回 CFDictionaryRef（+0，需 CFRelease）；
# 正常会话里 CGSSessionScreenIsLocked **根本不出现**，出现且有值才表示锁着。
cg.CGSessionCopyCurrentDictionary.restype = ctypes.c_void_p
ref = cg.CGSessionCopyCurrentDictionary()
if not ref:
    raise SystemExit(1)
cf.CFStringCreateWithCString.restype = ctypes.c_void_p
cf.CFStringCreateWithCString.argtypes = [ctypes.c_void_p, ctypes.c_char_p, ctypes.c_uint32]
skey = cf.CFStringCreateWithCString(None, b"CGSSessionScreenIsLocked", 0x08000100)
cf.CFDictionaryGetValue.restype = ctypes.c_void_p
cf.CFDictionaryGetValue.argtypes = [ctypes.c_void_p, ctypes.c_void_p]
val = cf.CFDictionaryGetValue(ref, skey)
if not val:
    print(0)
    raise SystemExit(0)
cf.CFNumberGetValue.restype = ctypes.c_int
cf.CFNumberGetValue.argtypes = [ctypes.c_void_p, ctypes.c_int32, ctypes.c_void_p]
got = ctypes.c_int(0)
ok = cf.CFNumberGetValue(val, 9, ctypes.byref(got))  # kCFNumberIntType
print(got.value if ok else 1)
PY
}
LOCKED="$(session_locked || echo unknown)"
if [ "${LOCKED:-}" = "1" ]; then
  echo "SKIP：屏幕处于锁屏状态——窗口会被创建但 WebView 内容不渲染，"
  echo "      「窗口数 >= 1」在锁屏下永远成立、说明不了任何事（实测 20 秒仍 nonMenuNodes=1）。" >&2
  echo "      请解锁后重跑；本次可自动项【未】验证，不能记成通过。" >&2
  exit 2
fi
sleep 3
# 第二个实例会在拿到单实例锁前打开日志，启动时也要使用隔离目录。
KNOWFLICK_DEBUG_DATA_ROOT="${TMP}/data" "${TMP}/KnowFlick.app/Contents/MacOS/KnowFlick" >"${TMP}/second.log" 2>&1 &
KILLER=$!
for _ in $(seq 1 50); do kill -0 "${KILLER}" 2>/dev/null || break; sleep 0.2; done
if kill -0 "${KILLER}" 2>/dev/null; then echo "FAIL：第二个实例 10 秒内没退出" >&2; kill "${KILLER}" 2>/dev/null || true; exit 1; fi
set +e
wait "${KILLER}"
SECOND_EXIT=$?
set -e
[ "${SECOND_EXIT}" -eq 0 ] || { echo "FAIL：第二个实例退出码 ${SECOND_EXIT}" >&2; exit 1; }
COUNT="$(pgrep -x KnowFlick | wc -l | tr -d " ")"
[ "${COUNT}" -eq 1 ] || { echo "FAIL：进程数 ${COUNT}，期望 1" >&2; exit 1; }

AX="${TMP}/ax_probe"
KEYINJECT="${TMP}/ax_key"
# swiftc 在本机实测**不能**用非 ASCII 的 TMPDIR：Swift 6.4.2 会以 133（Trace/BPT trap: 5）崩溃，
# 而默认目录与 ASCII 路径都正常。TMPDIR 可能被外部设成含中文的路径（本仓 .scratch 就在中文目录下），
# 那种情况下报"需要 Xcode 命令行工具"会把环境问题误标成工具链缺陷——所以编译时改用 ASCII 临时目录。
SWIFT_TMP="/tmp/kf-swift-build.$$"
mkdir -p "${SWIFT_TMP}"
# **不要再单独设 EXIT trap**：bash 的 EXIT trap 只有最后一个生效，这一行曾经把
# 上面的 `trap cleanup EXIT` 整个覆盖掉——于是完整路径跑完从不清理实例，
# 留下握着单实例锁的孤儿（2026-12-09 实测 8 小时没发现；本轮实跑又复现了一次，
# PID 33989）。swift 临时目录的清理并入 cleanup()。
swift_compile() {
  local src="$1" out="$2"
  TMPDIR="${SWIFT_TMP}" swiftc -O "${src}" -o "${out}"
}
if ! swift_compile "${ROOT}/tools/ax_probe_macos.swift" "${AX}" 2>"${TMP}/swiftc.log"; then
  echo "FAIL：AX 探针编译失败（exit=$?；见下，非 ASCII TMPDIR 已规避）" >&2
  tail -5 "${TMP}/swiftc.log" >&2; exit 1
fi
if ! swift_compile "${ROOT}/tools/ax_key_macos.swift" "${KEYINJECT}" 2>>"${TMP}/swiftc.log"; then
  echo "SKIP：按键注入器编译失败，⌥Space 唤起这项无法自动判定" >&2; exit 2
fi
BUNDLE="$(/usr/libexec/PlistBuddy -c "Print :CFBundleIdentifier" "${TMP}/KnowFlick.app/Contents/Info.plist")"
# 窗口存在性走 **CG 层**，不走 AX 的 AXWindows。
# 2026-12-10 实测：本应用的 AXWindows 返回 1 项，但那一项满足 CFEqual(app, win)==true
# ——它就是应用元素本身（role=AXApplication、AXPosition/AXSize 都是 kAXErrorNoValue）。
# 所以「AXWindows 数量 >= 1」在这台机器上永远成立，等于没有判据。
# 对照：同一探针读 Finder 是 CFEqual==false 的真窗口；TextEdit 未开窗时 0 项。
# CG 的 onScreenOnly 有分辨力：KnowFlick=1、TextEdit=0。
WCOUNT="$("${AX}" "${BUNDLE}" cgwindows 2>/dev/null | sed -n "s/cgcount=//p")"
[ "${WCOUNT:-0}" -ge 1 ] || { echo "FAIL：进程在但屏幕上没有任何窗口（启动失败会被误判成通过）" >&2; exit 1; }
AXCOUNT="$("${AX}" "${BUNDLE}" windows 2>/dev/null | sed -n "s/count=//p")"
echo "  ok 单实例：第二实例退出码 0，进程数 1，屏幕上窗口数 ${WCOUNT}（AX 窗口项 ${AXCOUNT:-?}，含应用自身，仅作记录）"

echo "- 胶囊窗口可创建性（菜单栏路径，不依赖合成按键）"
# 这一项与 ⌥Space 独立：它验的是「胶囊窗口能不能被创建」，按键只是触发方式之一。
# 走菜单项 AXPress：不需要窗口在前台，也不受「鼠标/键盘事件只发给前台应用」那条坑影响。
#
# **2026-12-10 实测更正**：这里原来按的是「快速捕捉」，而整个菜单栏根本没有这个项——
# 把真实菜单 dump 出来是 Apple / KnowFlick / 文件 / 编辑 / 视图 / 窗口 / 帮助，
# 文件菜单里只有「记录 / 导入文件… / 导出备份…」。同时 ax_press 把单个 AXMenuBar 元素
# （typeID 77）强转成 [AXUIElement]，永远失败，于是两个完全不同的原因
# （工具缺陷、菜单项不存在）都被写成「读不到菜单栏（AX 授权未覆盖）→ SKIP」。
# 现在 ax_press 用退出码区分：3 = 菜单里没有这一项（产品缺口，不能记 SKIP）。
#
# 另一条前提也没成立：菜单里的「记录」走的是**界面内捕捉面板**（前端 setCapture），
# 不是原生胶囊窗口——实测按完之后 CG 屏幕上仍只有主窗口。
# 胶囊的真实入口只有两条：⌥Space 全局快捷键、设置页「打开闪念胶囊」。
CAPSULE_ENTRY=""
CAPSULE_PRESS_FAIL=""
if ! swift_compile "${ROOT}/tools/ax_press_macos.swift" "${TMP}/ax_press" 2>>"${TMP}/swiftc.log"; then
  CAPSULE_PRESS_FAIL="编译失败"
else
  for entry in "快速捕捉" "闪念胶囊" "打开闪念胶囊"; do
    # set -e 下必须先吞掉失败再取码：直接执行命令再读 $? 时，非零会让脚本立刻退出
    # （实测第一次就把整脚本打断在 exit 3）。用「|| rc=$?」才拿得到真实退出码。
    rc=0
    "${TMP}/ax_press" "${BUNDLE}" "${entry}" >"${TMP}/press.log" 2>&1 || rc=$?
    if [ "${rc}" -eq 0 ]; then CAPSULE_ENTRY="${entry}"; break; fi
    if [ "${rc}" -eq 2 ] || [ "${rc}" -eq 4 ]; then CAPSULE_PRESS_FAIL="AXPress 不可用（rc=${rc}）"; break; fi
    # rc=3：菜单里没有这一项，试下一个入口。
  done
fi
if [ -n "${CAPSULE_PRESS_FAIL}" ]; then
  echo "  SKIP：胶囊窗口可创建性无法自动判定（${CAPSULE_PRESS_FAIL}，见 ${TMP}/press.log）" >&2
  SKIPPED="$SKIPPED 胶囊窗口可创建性"
elif [ -n "${CAPSULE_ENTRY}" ]; then
  CAPSULE_WIN=0
  for _ in $(seq 1 20); do
    # 判据同主窗口：CG onScreenOnly 里出现不止一个窗口（胶囊是新窗口）。
    nown="$("${TMP}/ax_probe" "${BUNDLE}" cgwindows 2>/dev/null | sed -n "s/cgcount=//p")"
    if [ "${nown:-0}" -ge 2 ]; then CAPSULE_WIN=1; break; fi
    sleep 0.25
  done
  if [ "${CAPSULE_WIN}" -ne 1 ]; then
    echo "FAIL：菜单项「${CAPSULE_ENTRY}」已按下，但屏幕上仍只有一个窗口（胶囊没被创建）" >&2
    "${TMP}/ax_probe" "${BUNDLE}" cgwindows >&2 || true
    exit 1
  fi
  echo "  ok 菜单项「${CAPSULE_ENTRY}」触发后屏幕上出现第二个窗口（胶囊）"
else
  # 菜单栏里**任何**胶囊入口都不存在。这是产品现状，不是环境限制：
  # 不计入通过，也不记成 SKIP 那种「环境不满足」，而是明确写缺口，并让这一项留在未验。
  echo "  NOTE：菜单栏里没有胶囊入口（实测文件菜单只有 记录/导入文件…/导出备份…）。"
  echo "        胶囊只有两条路：⌥Space、设置页「打开闪念胶囊」。这一项因此无可自动判定的触发方式。"
  SKIPPED="$SKIPPED 胶囊窗口可创建性（菜单无入口）"
fi

echo "- 跨应用 ⌥Space 唤起"
# 前台必须是别的 App：本应用在前台时走的是另一条路径，验不到「跨应用」。
osascript -e 'tell application "Finder" to activate' >/dev/null 2>&1 || true
sleep 1
FRONT="$("${AX}" x frontmost)"
if [ "${FRONT}" = "${BUNDLE}" ]; then echo "FAIL：没能把前台换成别的 App（需要辅助功能权限）" >&2; exit 2; fi
# 合成按键先做一次**系统级自检**：这台机器上实测 ⌘Space 唤不出 Spotlight，
# 说明当前会话不接收注入的全局快捷键事件（不是本应用的缺陷，也不是键盘映射错）。
#
# **2026-12-11 解锁态复测：结论不变，且对照更强**。当时怀疑是锁屏导致，解锁后重做：
#   AXIsProcessTrusted = True（授权确实在）；
#   ⌘Tab 发下去前台应用**完全没变**（前后都是同一个进程）——连系统级快捷键都收不到；
#   ⌘3 在应用前台时按下去也没有切页，应用在后台时也切不到前台。
# 所以「注入的合成按键驱动不了应用」是**会话/焦点层面**的事实，与锁屏无关，
# 也不是本应用的快捷键注册问题。这一项只能真人按一次。
# 不先自检就直接断言「⌥Space 没反应 = 产品坏了」，会把环境限制记成产品缺陷。
# **两个前提分两个变量**（2026-12-15 更正）：
#   FINDER_FRONT=1：前台真的是别的 App，「跨应用」这个前提才成立；
#   SELFCHECK=1：注入的按键真的被系统接收（⌘Space 改得动前台），才有资格去判 ⌥Space。
# 上一版只有一个 SELFCHECK：Finder 没到前台时也落进「会话不接收注入按键」那个分支，
# 于是**跳过项被记两次**，还打出一句当时**根本没测过**的结论。没测到的事不写成结论。
FINDER_FRONT=0
SELFCHECK=0
osascript -e 'tell application "Finder" to activate' >/dev/null 2>&1 || true
# **先确认 Finder 真的到前台了再发键**（2026-12-14 实测）：osascript activate 会静默失败
# （实测当时前台仍是 Tabbit Browser），于是下面的自检读到另一个 App，判据就失效了。
# 自检本身不可靠，会把「环境不接收注入按键」错记成「产品没响应」。
for _ in $(seq 1 10); do
  [ "$("${AX}" x frontmost 2>/dev/null)" = "com.apple.finder" ] && { FINDER_FRONT=1; break; }
  sleep 0.5
done
if [ "${FINDER_FRONT}" -ne 1 ]; then
  echo "SKIP：没能让 Finder 到前台（当前 $("${AX}" x frontmost 2>/dev/null)，osascript activate 静默失效）。" >&2
  echo "      跨应用 ⌥Space 要求「前台是别的 App」；前提没成立，本项**什么都没测到**，不据此判定应用。" >&2
  SKIPPED="${SKIPPED} ⌥Space唤起（前台切换失败）"
else
  sleep 1
  "${TMP}/ax_key" 49 cmd >/dev/null 2>&1 || true   # ⌘Space
  sleep 1
  if [ "$("${AX}" x frontmost)" != "${FRONT}" ]; then SELFCHECK=1; fi
fi
if [ "${FINDER_FRONT}" -eq 1 ] && [ "${SELFCHECK}" -ne 1 ]; then
  echo "SKIP：当前会话不接收注入的全局快捷键（自检：前台为 Finder 时发 ⌘Space，前台没有变化——" >&2
  echo "      环境限制，不是本应用缺陷）。解锁态复测同样如此，这一项只能真人按一次。" >&2
  echo "  ⌥Space 唤起这一项必须由真人在真键盘上确认一次：不能记失败，也不能记通过。" >&2
  SKIPPED="${SKIPPED} ⌥Space唤起（会话不接收注入按键）"
fi
if [ "${FINDER_FRONT}" -eq 1 ] && [ "${SELFCHECK}" -eq 1 ]; then
if ! { cliclick kd:alt && cliclick kp:space && cliclick ku:alt; } >"${TMP}/cliclick.log" 2>&1; then
  cliclick ku:alt >/dev/null 2>&1 || true
  echo "FAIL：发送 ⌥Space 失败：" >&2
  tail -3 "${TMP}/cliclick.log" >&2
  exit 1
fi
CAPSULE=0
TITLES=""
for _ in $(seq 1 40); do
  # 与主窗口同一判据：CG onScreenOnly。AX 的 AXWindows 在本应用里返回的是应用自身，
  # 靠它 grep 窗口标题永远看不到「快速捕捉」——那不是胶囊没被创建，是判据无效。
  TITLES="$("${AX}" "${BUNDLE}" cgwindows 2>/dev/null || true)"
  nown="$(printf "%s" "${TITLES}" | sed -n "s/cgcount=//p")"
  if [ "${nown:-0}" -ge 2 ]; then CAPSULE=1; break; fi
  sleep 0.25
done
if [ "${CAPSULE}" -ne 1 ]; then
  # **不能记 FAIL**（2026-12-14 查源码后更正）：Wails 的全局热键走 Carbon
  # `RegisterEventHotKey`（`wails/v3/pkg/application/global_shortcut_darwin.go`），
  # 那是系统级 HID 热键注册，**不经过普通事件队列**；而 cliclick 发的是合成事件，
  # Carbon 不会把它当成热键触发。所以「模拟按 ⌥Space 没弹出胶囊」既不是产品缺陷，
  # 也不能反过来当通过——它只是这条自动化路径对这类热键本来就无效。
  #
  # 可自动的那部分（注册有没有报错）**必须真去读日志**，不能靠嘴说（2026-12-15 更正）。
  # 三种状态分开处理：注册失败是真缺陷（FAIL）；日志干净是 SKIP 且说明依据；
  # 找不到日志是「没核到」，也不能写成「注册成功」。
  SHORTCUT_STATUS="$(shortcut_registration_status "${TMP}/data/logs")"
  case "${SHORTCUT_STATUS}" in
    failed)
      echo "FAIL：应用日志里有「全局快捷键未注册」——注册本身失败了，⌥Space 在这台机器上唤不出胶囊。" >&2
      echo "      这不是「合成事件无效」，是真缺陷（日志目录：${TMP}/data/logs）。" >&2
      exit 1
      ;;
    ok)
      echo "SKIP：模拟按 ⌥Space 后胶囊没出现，但**这条判据对 Carbon 全局热键无效**——" >&2
      echo "      Wails 用 RegisterEventHotKey（系统级 HID 热键，不经普通事件队列），合成事件驱动不了它。" >&2
      echo "      已核的另一半：应用日志里没有「全局快捷键未注册」→ 注册本身没报错（负向判据，只有失败才写）。" >&2
      echo "      首次按键是否真弹出仍需真人按一次（不能记失败，也不能记通过）。" >&2
      SKIPPED="${SKIPPED} ⌥Space唤起（合成事件对 Carbon 热键无效）"
      ;;
    *)
      echo "SKIP：模拟按 ⌥Space 后胶囊没出现，且**找不到应用日志**（${TMP}/data/logs）——" >&2
      echo "      注册是否成功无从核对（「没读到」不等于「没失败」）。" >&2
      echo "      首次按键是否真弹出仍需真人按一次（不能记失败，也不能记通过）。" >&2
      SKIPPED="${SKIPPED} ⌥Space唤起（无日志可核注册状态）"
      ;;
  esac
fi
if [ "${CAPSULE}" -eq 1 ]; then
  echo "  ok 前台为 ${FRONT} 时按下 ⌥Space，屏幕上出现第二个窗口（胶囊）"
fi
fi

# 汇总：不因为一项 SKIP 就丢掉前面已经拿到的结论。
if [ -n "${SKIPPED:-}" ]; then
  echo "PASS（含跳过项）：安装/首启建库、单实例（含屏幕上窗口存在）两项自动取证通过；跳过：${SKIPPED}"
else
  echo "PASS：安装/首启建库、单实例（含屏幕上窗口存在）、跨应用 ⌥Space 唤起 三项自动取证通过"
fi
echo "未覆盖（必须真人）：通知横幅、Finder 物理拖拽、VoiceOver 朗读、标点挤压眼判"
echo "（首启五步业务闭环由 tools/verify_firstrun_five_steps.sh 自动验，不在此列）"
# 有跳过项就退 2：0 必须是「全部可自动项都真的通过」。
if [ -n "${SKIPPED:-}" ]; then exit 2; fi
