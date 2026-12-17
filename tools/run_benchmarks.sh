#!/usr/bin/env bash
# 数据层基准（批 3-D2）：与 docs/workbench_RELEASE_0.9.0-rc2.md 性能段同口径。
#
# 为什么单独一个脚本：基准数字只写进文档是不够的——
# 下一次改动后没人会记得怎么复现，于是「优化」又回到凭感觉。
# 这里固定规模与轮数，让不同时间点的数字可比。
#
# 用法：tools/run_benchmarks.sh
#   BENCHTIME 可选，默认 200x（固定轮数，不是自适应；跨机器比较要写清轮数）
#   KF_FULL_BENCH=1 可选，追加全尺寸场景基准（NFR-PERF-04 1 万笔记/10 万切片 FTS
#   与 NFR-PERF-05 10 万切片×1536 维向量索引；约 1–2 分钟、峰值约 1 GB 内存）
# 最近实测（2026-12-17，Apple M5，KF_FULL_BENCH=1，数值随机器负载波动，均满足断言阈值）：
# 首次 FTS p95 37ms / 20.6ms；复跑 56ms / 29.1ms；文本哈希分布 1 万×1536 召回 1.000、p95 2.75ms（复跑 4.17ms）；
# 向量建索引 46.76s、查询 p95 18.13ms、召回@10=1.000（记录见
# docs/product/plans/2026-12-16/POC-RESULTS.md）。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}/apps/workbench-go"

# 注：-run XXX 让所有普通用例跳过，只跑基准。
go test -run XXX -bench "BenchmarkUpsertNote|BenchmarkFilterNotes|BenchmarkSearchNotes" \
  -benchtime "${BENCHTIME:-200x}" -count=1 ./internal/library/

echo
echo "规模：每项先造 1,000 篇笔记（benchNoteCount）；数字超过基线 2 倍要先查原因再下结论。"

if [ "${KF_FULL_BENCH:-0}" = "1" ]; then
  echo
  echo "== 全尺寸场景基准：FTS 1 万笔记 / 10 万切片（NFR-PERF-04） =="
  KF_POC_FTS=1 go test -count=1 -timeout 10m ./internal/library/ -run '^TestPocFullTextSearch10kNotes100kChunks$' -v
  echo
  echo "== 全尺寸场景基准：向量 10 万切片 × 1536 维（NFR-PERF-05） =="
  KF_POC_VECTOR=1 go test -count=1 -timeout 10m ./internal/vectorindex/ -run '^TestPocVectorIndex100k1536$' -v
  echo
  echo "== 文本哈希嵌入分布校准（WP-11，1 万条×1536 维×20 主题） =="
  KF_POC_VECTOR_HASH=1 go test -count=1 -timeout 5m ./internal/vectorindex/ -run '^TestPocVectorHashTextDistribution$' -v
fi
