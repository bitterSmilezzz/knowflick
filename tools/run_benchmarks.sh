#!/usr/bin/env bash
# 数据层基准（批 3-D2）：与 docs/workbench_RELEASE_0.9.0-rc2.md 性能段同口径。
#
# 为什么单独一个脚本：基准数字只写进文档是不够的——
# 下一次改动后没人会记得怎么复现，于是「优化」又回到凭感觉。
# 这里固定规模与轮数，让不同时间点的数字可比。
#
# 用法：tools/run_benchmarks.sh
#   BENCHTIME 可选，默认 200x（固定轮数，不是自适应；跨机器比较要写清轮数）
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"

# 注：-run XXX 让所有普通用例跳过，只跑基准。
go test -run XXX -bench "BenchmarkUpsertNote|BenchmarkFilterNotes|BenchmarkSearchNotes" \
  -benchtime "${BENCHTIME:-200x}" -count=1 ./internal/library/

echo
echo "规模：每项先造 1,000 篇笔记（benchNoteCount）；数字超过基线 2 倍要先查原因再下结论。"
