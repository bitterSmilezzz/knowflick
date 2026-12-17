# PoC 实测结果记录（R0）

日期：2026-12-16 · 状态：持续更新（仅记录已在本机跑出的可复现结果，不代表整个计划完成）。

## P-02 本地持久化任务队列

- 实现：`apps/workbench-go/internal/taskqueue`（`queue.go` / `runner.go`），并已并入 `apps/workbench-go/internal/library/schema.go` 迁移事务（ADR-0045）。
- 覆盖能力：
  - 幂等入队（`IdempotencyKey` 部分唯一索引）、`EnqueueTx` 与业务写入同事务；
  - 优先级 + 到期时间排序领取、租约与心跳、过期租约回收（达上限转 dead）；
  - 指数退避重试、取消、进度/状态查询、并发领取不重复；
  - Runner：并发 worker、handler 注册、panic 捕获为失败、优雅停止时在途任务重新排队。
- 验证命令与结果（2026-12-16 本机）：
  - `cd apps/workbench-go && go test -race ./internal/taskqueue/...` → PASS（队列 9 例 + Runner 5 例）
  - `go test ./internal/taskqueue/... ./internal/library/...` → PASS
  - `go vet` / `gofmt` → 通过
- 结论：**通过**。作为后续抓取/转写/嵌入/同步等后台任务的统一底座；业务 handler 尚未接入各服务。

## P-01 向量索引（IVF PoC）

- 实现：`apps/workbench-go/internal/vectorindex`（`ExactSearch` 精确基线 + `Build/Search` IVF k-means 索引），并集成到 `apps/workbench-go/internal/library/note_chunk_ivf.go`（`SearchNoteChunksVectorIndexed`，带缓存与指纹重建）。
- 召回率验证（合成聚类数据 16 簇 × 120 条、32 维、nlist=16、nprobe=8、40 个查询）：
  - 近似相对精确 top-10 平均召回率 ≥ 0.9（测试断言，2026-12-16 通过）；
  - 全探测（nprobe = nlist）时结果与精确检索逐位一致（测试断言）；
  - 固定种子构建结果确定；零向量/重复向量/维度不一致校验通过。
- 20k × 64 维基准（本机 Apple M5，`go test ./internal/vectorindex -run '^$' -bench . -benchtime=2x -benchmem`）：

| 操作 | 耗时 | 内存分配 |
| --- | --- | --- |
| ExactSearch（全量 cosine） | 约 4.11 ms/op | 5.45 MB/op · 20,005 allocs |
| IVFSearch（nlist=64、nprobe=8） | 约 0.35 ms/op | 120 KB/op · 16 allocs |
| Build（4 次迭代） | 约 0.22 s | 6.75 MB/op |

- 结论：**通过（PoC 阶段）**。IVF 在该基准上约快 12 倍；完整 10 万切片 / 1536 维基准与真实嵌入分布下的召回仍需在基准项目上补测（NFR 待校准）。缓存索引目前按全量向量常驻内存，内存预算需在 WP-11 进一步评估。

## P-03 媒体分片与可断点转码

- 实现：`apps/workbench-go/internal/mediapipe/chunked.go`（`PlanAudioChunks` 规划、`ChunkFFmpegArgs` 单段参数、`TranscodeAudioChunked` 逐片转码 + 每片原子落盘 `transcode-manifest.json` + 已转分片 SHA-256/大小校验；失败/中断/篡改后仅补做未完成或校验不一致的分片；清单文件名校验防路径穿越）。
- 实测（2026-12-16 本机 Apple M5，真实 ffmpeg 8.0.1，`KF_POC_MEDIA_DIR=.scratch/media-poc go test ./internal/mediapipe -run TestPocMedia -v`）：
  - 合成 3 小时音频源（16 kHz 单声道 Opus 16 kbps，29 MB）；
  - 按 10 分钟分段 → 18 片；整轮分片转码 **47.14s**，输出 45.7 MB；`ffprobe` 累加各片时长 **10800.12s**（与 10800s 差 0.12s，无缺口）；
  - 单片 10 分钟 ffmpeg 进程峰值 RSS **16.7 MB**（2.51s），Go 堆分配增量 **1.00 MB**——内存不随总时长增长；
  - 断点续转：删除 1 片后重跑，只补做该片（**2.58s**）并通过哈希校验。
- 单元测试（始终运行）：`go test ./internal/mediapipe/...` 覆盖分段规划、参数构造、失败续转、篡改检测、取消与输出校验。结论：**通过（合成音频实测）**；真实 3h 会议录音仍需在 D1 真机验收。

## P-04 同步 v2（批量打包 + 媒体 blob 通道）

- 实现：`apps/workbench-go/internal/library/sync_v2.go`（`PushV2` 把多个分片确定性打包为 `batch-<摘要>.zip` 上传、远端已有分片跳过、协议标记 `protocol-v2.json`；`PullV2` 同时兼容旧散装分片与批量包，逐条做摘要/结构/冲突校验；重放幂等）、`sync_blob.go`（`PushMediaBlobs` 内容寻址分块上传、已有块跳过、全部块就绪后最后上传清单；`PullMediaBlobs` 按清单分块下载、重组校验后写入 blobstore；缺块/篡改/总大小不符明确失败）、服务入口 `RunSyncV2`（真实 WebDAV 往返测试）。
- 验证：`go test ./internal/library -run TestSyncV2` 与 `go test . -run TestRunSyncV2` 全部通过；覆盖批量包重放幂等、旧客户端仍可读散装分片、损坏包/篡改/错误口令报错、断点续传只补缺块、重复推送零重传、加密适配器（ShardSealer）下批量包与媒体分块都不含明文。
- Android/Kotlin 侧对等（D-01）：已完成同步 v2 批量分片推送/拉取与 E2EE 容器（Argon2id+AES-256-GCM，跨端夹具由 Go `TestDecryptAndroidE2EEVector` 与 Kotlin `SyncE2eeTest` 双向验证）；真实外部对象存储验收仍未做。

## P-05 外部连接器

- 实现：`apps/workbench-go/internal/feeds/x.go`（X 官方 API v2 只读用户时间线：用户名解析 → 时间线分页、`since_id` 增量、`pagination_token` 防循环；Bearer Token 仅进 Authorization 头，不进 URL/错误/日志；401/403→未授权、429→限流并解析重置时间、404/解析失败分类）、`poller.go` 按来源类型分发（RSS/Atom/金融公开 RSS + X），新增 `rate_limited` 来源状态；`feed_service.go` 提供 `WriteFeedCredential` 按命名凭据文件保存（0600，不进导出）。
- 验证：`go test ./internal/feeds/...` 通过；夹具覆盖分页/游标/增量/去重/未授权/限流（状态与错误不含令牌）/缺凭据/非法账号名；RSS 抓取 429 同样映射 `rate_limited`。
- 未做：真实 X API 凭据联调（需所有者 D-03 决定）、金融专用 API 连接器（当前按 RSS/Atom 公开源支持）。

## P-01 补充：10 万切片 × 1536 维全尺寸基准（WP-04）

- 命令：`KF_POC_VECTOR=1 go test ./internal/vectorindex -run TestPocVectorIndex100k1536 -v -timeout 10m`（合成 64 簇 × 1563 条、1536 维、nlist=64、nprobe=8、4 次迭代）。
- 结果（2026-12-16 本机 Apple M5）：建索引 **81.68s**；50 次查询 **p50 31.6ms / p95 35.4ms / max 40.8ms**（NFR-PERF-05 目标 p95 ≤300ms 达标）；对 20 个查询与精确流式 top-10 对照 **平均召回@10 = 1.000**；Go 堆分配增量约 1.19 GB（索引保留归一化向量）。
- 未做：真实嵌入分布下的召回校准与嵌入模型版本/重建进度 UI。

## NFR-PERF-04 全尺寸全文搜索基准（1 万笔记 / 10 万切片）

- 命令：`KF_POC_FTS=1 go test ./internal/library -run TestPocFullTextSearch10kNotes100kChunks -v -timeout 10m`（合成 10,000 篇笔记 × 10 分块 = 100,000 切片，FTS5 索引全文）
- 结果（2026-12-17 本机）：造数 1.12s；笔记全文搜索（高频词概念，40 次）p50 **35ms** / p95 **36ms** / max 37ms；分块搜索（`needle`，40 次）p50 **20.3ms** / p95 **23.6ms** / max 29.1ms——均远低于 NFR-PERF-04 的 p95 ≤300ms 目标。
- 未做：真实笔记文本分布与真实用户查询 mix 下的校准；写入/重建 FTS 的吞吐基准。

## 全量基准一键入口实测（WP-11，2026-12-17）

- 命令：`KF_FULL_BENCH=1 ./tools/run_benchmarks.sh`（本机 Apple M5）。
- 数据层基准（200x）：`BenchmarkUpsertNote` 约 0.99 ms/op、`BenchmarkFilterNotes` 约 1.41 ms/op、`BenchmarkSearchNotes` 约 2.70 ms/op。
- FTS 1 万笔记 / 10 万切片：造数 1.16s；笔记搜索 p95 **37ms**、分块搜索 p95 **20.6ms**（NFR-PERF-04 目标 ≤300ms，测试内断言）。
- 向量 10 万切片 × 1536 维（nlist=64、nprobe=8）：建索引 **46.76s**，查询 p50 16.1ms / p95 **18.13ms** / max 20.4ms，平均召回@10 **1.000**；测试已补 NFR-PERF-05 p95 ≤300ms 断言（召回 <0.9 也会失败）。
- 结论：**通过**。全尺寸场景可用一条命令复跑并自动判定阈值；真实嵌入分布校准与跨机器基线漂移监控仍待补。

## 文本哈希嵌入分布校准（WP-11，2026-12-17）

- 命令：`KF_POC_VECTOR_HASH=1 go test ./internal/vectorindex -run TestPocVectorHashTextDistribution -v`（也已并入 `KF_FULL_BENCH=1 ./tools/run_benchmarks.sh`）。
- 分布：20 个中文主题 × 500 条 = 10,000 条文档文本，经本仓确定性字符 n-gram 哈希嵌入（1536 维）生成向量；查询为同主题改写问句（共享主题词、非逐字拷贝），替代完全随机的高斯簇。
- 结果（本机 Apple M5）：生成 0.24s；建索引 **4.99s**（nlist=64、nprobe=8、4 次迭代）；查询 p50 **1.94ms** / p95 **2.75ms** / max 2.92ms；对 20 个查询与精确流式 top-10 对照平均召回@10 **1.000**；测试断言召回 ≥0.9 与 p95 ≤300ms。
- 边界：哈希嵌入是**字面**分布而非语义模型分布；本地 `multilingual-e5-small` 权重未下载，真实语义嵌入校准仍为可选验收。该基准可复现、可用于对比 IVF 参数变化。
- 复跑对照（同日同机，`KF_FULL_BENCH=1` 全脚本一次运行，负载不同）：FTS 笔记/分块 p95 **56ms / 29.1ms**；向量建索引 65.47s、查询 p95 **25.6ms**、召回 1.000；文本哈希分布建索引 6.55s、p95 **4.17ms**、召回 1.000。数值随机器负载波动，均满足测试内阈值断言。

## 尚缺的 PoC / 验收

- 真实外部服务验收：真实麦克风 3h 录音、真实 AI 端点联调、真实 X/WebDAV/S3 凭据、真实嵌入分布召回；
- Android 侧同步 v2 / E2EE 对等（需 D-01 修订 ADR-0044）。

## 变更记录

| 日期 | 内容 |
| --- | --- |
| 2026-12-16 | 首次归档 P-01/P-02 实测结果 |
| 2026-12-16 | 补 P-03 3h 真实 ffmpeg 分片转码实测、P-04 同步 v2 接入与测试、P-05 X 连接器夹具验证、P-01 全尺寸 10 万×1536 基准 |
| 2026-12-17 | 补全量基准一键入口 `KF_FULL_BENCH=1` 实测（FTS p95 37ms/20.6ms；向量建索引 46.76s、p95 18.13ms、召回 1.000）与向量 NFR-PERF-05 p95 断言 |
| 2026-12-17 | 补文本哈希嵌入分布校准基准（1 万条×1536 维×20 主题：建索引 4.99s、查询 p95 2.75ms、召回 1.000）并并入 `KF_FULL_BENCH=1` |
