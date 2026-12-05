#!/usr/bin/env bash
# 首启五步业务闭环的自动化验收（E3 里数据侧可自动取证的那部分）。
#
# 走真实服务层：导入素材 → 转成卡片 → 取复习牌堆 → 评分落库 → 导出备份包。
# 不覆盖必须真人的四项：通知横幅、Finder 物理拖拽、VoiceOver 朗读、标点挤压眼判。
#
# 用法：tools/verify_firstrun_five_steps.sh
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"
KF_FIRSTRUN_E2E=1 go test -count=1 -timeout 180s -v -run '^TestFirstRunFiveSteps$' .
