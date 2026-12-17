#!/usr/bin/env bash
# AI 引用依据回归：导师回答中的「[来源：标题]」必须能对应实际提供的参考资料，
# 编造引用阻断落产物；评测夹具纯本地可复跑（不依赖真实模型端点）。
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"
go test ./internal/learning -run TestUnsupportedTutorCitationsEvalSet -v
go test ./internal/library -run 'TestGenerateTutorAnswerBlocksFabricatedCitations|TestGenerateTutorAnswerPersistsArtifact' -v
