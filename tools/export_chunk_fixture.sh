#!/usr/bin/env bash
# 重新导出块切分的跨端对拍夹具（TS `sliceBlocks` ↔ Go `ChunkMarkdown`）。
#
# 何时必须跑：改了 `internal/library/chunker.go` 的切分规则之后。
# 跑完把 `apps/workbench/src/domain/__fixtures__/chunk-fixture.json` 一起提交，
# 然后 `npx vitest run src/domain/blockIdentity.crossend.test.ts` 确认两端仍一致。
#
# 不做成守卫的原因：夹具由 Go 生成，若两端同时改（改代码 + 重导夹具），
# 任何静态守卫都会放行；真正的保证是「改 Go 分块必须跑这条命令」的流程约定，
# 加上对拍测试在 CI 里跑（前端单测已覆盖）。
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
target="$root/apps/workbench/src/domain/__fixtures__/chunk-fixture.json"
mkdir -p "$(dirname "$target")"
(
  cd "$root/apps/workbench-go"
  KF_CHUNK_FIXTURE="$target" go test ./internal/library -run TestExportChunkFixture -count=1
)
echo "夹具已写入：$target"
