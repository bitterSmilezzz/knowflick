#!/usr/bin/env bash
# 跑全部浏览器冒烟。
#
# 为什么要单独一个脚本：这些都要真实浏览器（agent-browser）与运行中的 Vite，
# **CI 环境两者都没有**（CI 上它们只能 SKIP）。于是它们此前只在本机手动跑，
# 界面退化不会被 CI 拦住——这是已知盲区。
#
# 这个脚本把「手动逐个跑」变成「一条命令跑完」，并接到 verify_workbench.sh
# 末尾（本机有 agent-browser 时自动执行；CI 会跳过）。
#
# 用法：tools/run_all_smokes.sh
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

# 缺工具/缺服务时**默认失败**，不再 exit 0。
#
# 为什么改（2026-12-09 实测）：原先这里 `exit 0` 并打印一行 SKIP，于是
# 「本机 all 分片全绿」可能意味着**一套冒烟都没跑**——而门禁看着是绿的。
# CI 那份清单的注释写着「缺任何一套都算失败」，两边口径正好相反。
# 需要跳过时用 KF_ALLOW_SMOKE_SKIP=1 显式请求，并留下痕迹。
allow_skip() {
  if [ "${KF_ALLOW_SMOKE_SKIP:-0}" = "1" ]; then
    echo "SKIP $1（已显式请求 KF_ALLOW_SMOKE_SKIP=1）" >&2
    exit 0
  fi
  echo "::error::$1——门禁不能因此显示全绿；确认要跳过请设 KF_ALLOW_SMOKE_SKIP=1" >&2
  exit 1
}

if ! command -v agent-browser >/dev/null 2>&1; then
  allow_skip "浏览器冒烟需要 agent-browser，当前环境没有"
fi

# 需要 Vite 在跑（KNOWFLICK_UI_URL，默认 http://localhost:1420）
URL="${KNOWFLICK_UI_URL:-http://localhost:1420}"
# 重试几次：Vite 可能正在启动（刚重启就跑门禁会撞上），一次探测就放弃太脆。
vite_up=0
for _ in 1 2 3 4 5; do
  if curl -fsS --max-time 3 "$URL" >/dev/null 2>&1; then vite_up=1; break; fi
  sleep 2
done
if [ "$vite_up" -ne 1 ]; then
  allow_skip "浏览器冒烟需要运行中的 Vite（$URL 不通）"
fi

# 顺序有意：先跑便宜的（界面级），最后跑重的（桌面交互）。
SUITES=(
  taste_usability_gate
  workspace_ui_smoke
  brain_ui_smoke
  import_ui_smoke
  notes_ui_smoke
  notes_editor_smoke
  formula_diagram_smoke
  note_retrieval_smoke
  creative_smoke
  review_reminder_smoke
  goal_scope_smoke
  mailbox_ui_smoke
  review_ui_smoke
  scale_ui_smoke
  settings_plugins_smoke
  subscriptions_ui_smoke
  source_matrix_smoke
  usability_journey_smoke
  desktop_interaction_smoke
)

# 真机专有：需要**已安装并运行**的桌面客户端。浏览器冒烟与 CI 都没有这个条件，
# 所以单独列出——混进 SUITES 会让「套数」与「浏览器冒烟」这个说法都不准。
DESKTOP_ONLY_SUITES=(
  desktop_external_write_smoke
  project_memory_smoke
)

failed=0
expected=$(( ${#SUITES[@]} + ${#DESKTOP_ONLY_SUITES[@]} ))
ran=$expected
for suite in "${SUITES[@]}"; do
  script="tools/${suite}.mjs"
  # 缺少脚本 = 静默少跑一套（2026-12-09 改）。原先这里 continue 且不影响退出码，
  # 于是「全部通过」可能只跑了 17 套——套数也不核对。
  if [ ! -f "$script" ]; then
    echo "::error::清单里的 $script 不存在（这一套没跑）" >&2
    failed=1
    ran=$((ran - 1))
    continue
  fi
  printf '%-30s ' "$suite"
  # 单套超时：卡死的套件不该一直占着浏览器与内存（默认 300s，KF_SMOKE_TIMEOUT 可调）。
  if out="$(node tools/browser_resource_guard.mjs run node "$script" 2>&1)"; then
    echo "$out" | tail -2
  else
    echo "失败"
    echo "$out" | tail -20
    failed=1
  fi
done

# 真机专有那几套：需要已安装并运行的桌面客户端。
# 条件不满足时它们自己会 SKIP 并说明原因（不假装通过，也不假装失败）。
desktop_ran=0
desktop_skipped=0
for suite in "${DESKTOP_ONLY_SUITES[@]}"; do
  script="tools/${suite}.mjs"
  # 缺少脚本 = 静默少跑一套（2026-12-09 改）。原先这里 continue 且不影响退出码，
  # 于是「全部通过」可能只跑了 17 套——套数也不核对。
  if [ ! -f "$script" ]; then
    echo "::error::清单里的 $script 不存在（这一套没跑）" >&2
    failed=1
    ran=$((ran - 1))
    continue
  fi
  printf '%-30s ' "$suite"
  if out="$(node tools/browser_resource_guard.mjs run node "$script" 2>&1)"; then
    echo "$out" | tail -2
    # 这两套常在条件不满足时自己 SKIP（打印 SKIP 或「浏览器模式」）——
    # 那说明**没真验过**，不能算进「通过」的套数。
    if printf "%s" "$out" | grep -q "SKIP"; then
      desktop_skipped=$((desktop_skipped + 1))
    elif printf "%s" "$out" | grep -q "浏览器模式"; then
      desktop_skipped=$((desktop_skipped + 1))
    else
      desktop_ran=$((desktop_ran + 1))
    fi
  else
    echo "失败"
    echo "$out" | tail -20
    failed=1
  fi
done

if [ "$failed" -ne 0 ]; then
  echo "有冒烟套件失败" >&2
  exit 1
fi
if [ "$ran" -ne "$expected" ]; then
  echo "::error::清单有 $expected 套，实际只跑了 $ran 套——不许把少跑说成通过" >&2
  exit 1
fi
# 真机专有那两套若自己 SKIP，**不算通过**——2026-12-09 实测本机就是 19 通过 + 2 跳过，
# 而上一版收尾把这写成「21 套全部通过」，正是我们要防的那种假绿。
if [ "$desktop_skipped" -ne 0 ]; then
  echo "浏览器冒烟：${#SUITES[@]} 套浏览器级全部通过；真机专有 ${#DESKTOP_ONLY_SUITES[@]} 套中实跑 ${desktop_ran} 套、跳过 ${desktop_skipped} 套（跳过的没验过，不算通过）；串行、单套超时 ${KF_SMOKE_TIMEOUT:-300}s"
else
  echo "全部冒烟通过（$ran 套：浏览器 ${#SUITES[@]} + 真机专有 ${desktop_ran}；串行、单套超时 ${KF_SMOKE_TIMEOUT:-300}s）"
fi
