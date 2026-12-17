# 实施进展看板（对四场景方案）

更新：2026-12-16。仅记录已经落库并有测试证据的切片；`docs/product/plans/2026-12-16/` 中未列出的 WP 仍为未开始/进行中。

## 已完成/已落地的地基切片

| WP / PT | 内容 | 代码落点 | 证据 |
| --- | --- | --- | --- |
| WP-02 / P-02 | SQLite 持久化任务队列 + 并发 Runner（租约/心跳/退避/dead/取消/幂等/事务入队） | `apps/workbench-go/internal/taskqueue/`；`docs/adr/0045-local-task-queue.md` | `go test -race ./internal/taskqueue/...`；`POC-RESULTS.md` |
| WP-02 接线 | `jobs` 表进入 library 迁移事务 | `apps/workbench-go/internal/library/schema.go` | `internal/library/taskqueue_schema_test.go` |
| WP-01 | 碎片来源元数据（URL 规范化/意图/状态/去重查询）+ 捕获事务管线（笔记+碎片+抓取任务）+ Wails 服务入口 | `apps/workbench-go/internal/fragments/`、`apps/workbench-go/internal/library/capture_fragment.go`、`apps/workbench-go/capture_service.go` | `internal/fragments/url_test.go`、`internal/library/fragments_schema_test.go`、`internal/library/capture_fragment_test.go` |
| WP-05 | 前端碎片捕获弹层、`capture_fragment` 桥接、`RecordModes` 入口、Workspace 接线、NotesView 重载/打开修复 | `apps/workbench/src/domain/fragment.ts`、`apps/workbench/src/ui/workspace/FragmentCaptureDialog.tsx`、`store.ts`、`commandTable.ts`、`Workspace.tsx`、`NotesView.tsx` | 新增/相关 4 个 Vitest 文件 11 passed；`tsc --noEmit`；eslint 0 errors |
| WP-01 | 转写分段与运行记录（多版本/重转写不覆旧/级联删除） | `apps/workbench-go/internal/transcripts/` | `internal/library/transcripts_schema_test.go` |
| WP-01 | 产物溯源元数据（template/model/based_on/status/generated_at，老库补列） | `apps/workbench-go/internal/artifacts/artifacts.go`、`internal/library/schema.go` | `internal/artifacts/artifacts_test.go` |
| WP-01/WP-08 | 学习域：学习目标、大纲节点树（防成环）、覆盖映射与汇总 | `apps/workbench-go/internal/learning/` | `internal/library/learning_schema_test.go` |
| WP-08 | 题库（单选/多选/判断/主观）+ 不可变作答事件 + 错题本派生查询 | `apps/workbench-go/internal/questions/` | `internal/library/questions_schema_test.go` |
| WP-06 | 信息流来源配置（凭据引用/状态/游标）+ 轻量条目（GUID/URL 去重、保留阅读状态） | `apps/workbench-go/internal/feeds/` | `internal/library/feeds_schema_test.go` |
| WP-03 | 内容寻址媒体 blob 存储（SHA-256 去重/引用计数/校验/清理） | `apps/workbench-go/internal/blobstore/` | `internal/library/blobstore_schema_test.go` |
| WP-04 / P-01 | 向量检索 PoC（精确 / IVF k-means）并接入笔记分块检索（索引缓存+指纹重建）+ 服务入口 | `apps/workbench-go/internal/vectorindex/`、`internal/library/note_chunk_ivf.go`、`vector_service.go` | `internal/vectorindex/index_test.go`、`internal/library/note_chunk_ivf_test.go`；`POC-RESULTS.md` |
| WP-04 | 前端分块向量检索接入索引版并修复 `note_search_chunks_vector` 桥接参数错位（精确版作回退） | `apps/workbench/src/ui/BrainViews.tsx`、`src/shell/store.ts`、`src/shell/bridge/commandTable.ts` | `src/shell/bridge/noteChunkVector.test.ts`（2 passed） |
| WP-06 | RSS 2.0 / Atom 解析（HTML 清洗、相对链接、日期/哈希）+ `IngestFeed`；`feed.poll` 轮询处理器（HTTPFetcher、状态回写、401→unauthorized、队列 Runner 端到端） | `apps/workbench-go/internal/feeds/rss.go`、`internal/feeds/poller.go` | `internal/feeds/rss_test.go`、`internal/feeds/poller_test.go` |
| WP-07 | 会议纪要：3 种模板 + 提示词构造（时间段/附件/防编造约束）+ `meeting.minutes` 任务处理器 + 产物溯源写回 + 跨来源最新转写查询 | `apps/workbench-go/internal/meeting/`、`internal/transcripts/transcripts.go` | `internal/meeting/meeting_test.go`、`internal/library/meeting_test.go`、`internal/library/meeting_handler_test.go` |
| WP-07 | `meeting.transcribe` 任务处理器（注入转写实现 → 保存转写版本；单段 0..audioMs，时间戳分段待 ASR 层升级）与测试；`meeting` 补跨来源最新转写 | `apps/workbench-go/internal/meeting/transcribe.go`、`internal/transcripts/transcripts.go` | `internal/library/meeting_transcribe_test.go` |
| WP-08 | 考试倒排学习计划：`BuildPlan`（基础/强化/冲刺阶段、每日学/练/复习、全覆盖自动扩容）、`SavePlan/GetPlan/SetTaskStatus/RecordAdjustment/ListAdjustments`、三张表并入迁移 | `apps/workbench-go/internal/learning/plan.go` | `internal/library/learning_plan_test.go` |
| WP-03 | 媒体纯逻辑：长音频分段规划 `PlanAudioChunks`、FFmpeg Opus/AAC 参数构造 `FFmpegAudioArgs`、配额 `QuotaUsage`；转码执行封装 `TranscodeAudio`（可注入 runner） | `apps/workbench-go/internal/mediapipe/` | `internal/mediapipe/mediapipe_test.go` |
| WP-05 | `capture.fetch` 处理器（HTML 元数据抽取包 `webmeta` + 抓取补全笔记标题/摘要与碎片站点/作者，保留用户标题） | `apps/workbench-go/internal/webmeta/`、`internal/library/capture_handler.go` | `internal/webmeta/webmeta_test.go`、`internal/library/capture_handler_test.go` |
| WP-02/06/07 | 库级任务运行时接入 PreviewService 生命周期：注册 `capture.fetch`/`feed.poll`/`meeting.transcribe`/`meeting.minutes`，切换资料库优雅停止；会议模型/本地 Whisper 适配 | `apps/workbench-go/task_runtime.go`、`preview.go`、`meeting_wiring.go`、`meeting_service.go`、`feed_service.go` | `task_runtime_test.go`、`meeting_wiring_test.go`、`internal/library/feed_handler_test.go`、`meeting_enqueue_test.go` |
| WP-08 | 学习计划生成/持久化/调整记录 + 学习域与题库服务层（Library 包装、PreviewService、camelCase JSON 标签）+ 前端领域类型与桥接封装 | `apps/workbench-go/internal/learning/plan.go`、`internal/library/learning_api.go`、`questions_api.go`、`learning_service.go`、`questions_service.go`；`apps/workbench/src/domain/learning.ts`、`feeds.ts`、`store.ts`、`commandTable.ts` | `internal/library/learning_plan_test.go`、`learning_api_test.go`、`questions_api_test.go`、`feeds_api_test.go`；`learningBridge.test.ts`、`feedsBridge.test.ts`、`serviceTriggers.test.ts` |
| WP-06 | 信息流服务层（来源管理/条目列表/状态/计数）与前端桥接 | `apps/workbench-go/internal/library/feeds_api.go`、`feeds_service.go`；`apps/workbench/src/domain/feeds.ts` | `internal/library/feeds_api_test.go`、`src/shell/bridge/feedsBridge.test.ts` |
| WP-06 | 收藏条目提升为碎片：`PromoteFeedItem`（走捕获事务管线、相同 URL 去重合并、条目状态置 saved）+ `feeds.GetItem` + 服务入口 + 前端桥接 | `apps/workbench-go/internal/library/feed_promote.go`、`feed_promote_service.go`、`internal/feeds/feeds.go`；`apps/workbench/src/shell/store.ts`、`commandTable.ts` | `internal/library/feed_promote_test.go`；`feedsBridge.test.ts` 更新 |
| WP-06 | 到期订阅自动调度：`EnqueueDueFeedPolls`（按刷新间隔入队、跳过已有 queued/running 的源）+ 运行时 5 分钟定时器 | `apps/workbench-go/internal/library/feed_due.go`、`task_runtime.go`、`preview.go` | `internal/library/feed_due_test.go` |
| WP-06 | 信息流摘要：每日/每周提示词构建 + `feed.digest` 处理器 + 摘要 artifact 溯源写回 + 服务入口/前端触发（运行时复用模型端点） | `apps/workbench-go/internal/feeds/digest.go`、`digest_handler.go`；`internal/library/feed_digest_handler.go`、`feed_digest_service.go` | `internal/library/feed_digest_test.go`、`feed_digest_handler_test.go`；`serviceTriggers.test.ts` |
| WP-08 | 模考：组卷/提交/客观题自动判分/主观题自评/不可变作答事件/错题本更新 + 服务层 + 前端领域类型与桥接 | `apps/workbench-go/internal/questions/exam.go`、`internal/library/exam_api.go`、`exam_service.go`；`apps/workbench/src/domain/learning.ts` | `internal/library/mock_exam_test.go`、`exam_api_test.go`；`learningBridge.test.ts` |
| WP-08 | AI 导师：提示词构建（问答/换方式解释/错题讲解）+ `learning.tutor` 处理器 + `tutor_answer` 产物 + 服务入口/前端触发 | `apps/workbench-go/internal/learning/tutor.go`、`tutor_handler.go`；`internal/library/learning_tutor_handler.go`、`learning_tutor_service.go` | `internal/learning/tutor_test.go`、`internal/library/tutor_test.go`、`learning_tutor_test.go`；`learningBridge.test.ts` |
| WP-09 | 同步 v2 契约：批量分片 zip 打包/解包（manifest + SHA-256/大小/路径校验）与媒体 blob 清单（校验/去重/缺失计算） | `apps/workbench-go/internal/syncbatch/` | `internal/syncbatch/batch_test.go` |
| WP-09 | 同步 v2 媒体 blob 分块：`SplitBlob` / `ReassembleBlob`（偏移/长度/SHA-256/连续性与总大小校验） | `apps/workbench-go/internal/syncbatch/blob.go` | `internal/syncbatch/batch_test.go` |
| WP-08 | 权威内容候选发现：来源等级/标签/权重、候选校验与排序、候选提示词与 JSON 解析（最多 8 条、默认未确认） | `apps/workbench-go/internal/learning/authority.go` | `internal/learning/authority_test.go` |
| WP-08 | 掌握度/就绪度估计：覆盖状态权重、按节点权重加权评分、薄弱节点排序与免责声明 + Library/PreviewService 入口 + 前端桥接 | `apps/workbench-go/internal/learning/progress.go`、`internal/library/learning_api.go`、`learning_service.go`；`apps/workbench/src/domain/learning.ts`、`store.ts`、`commandTable.ts` | `internal/learning/progress_test.go`、`learning_api_test.go`；`learningBridge.test.ts` |
| WP-08 | 学习计划进度汇总：按任务状态与天数统计完成率（含跳过项）、Library/PreviewService 入口与前端桥接 | `apps/workbench-go/internal/learning/plan_progress.go`、`internal/library/learning_plan_progress.go`、`learning_service.go`；`apps/workbench/src/domain/learning.ts`、`store.ts`、`commandTable.ts` | `internal/learning/plan_progress_test.go`、`internal/library/learning_api_test.go`；`learningBridge.test.ts` |
| WP-03 | `media.transcode` 任务处理器（库内相对路径约束/参数校验/输出目录）+ 服务入口/前端触发 + 运行时注册（真实 ffmpeg） | `apps/workbench-go/internal/library/media_transcode_handler.go`、`media_transcode_service.go`、`task_runtime.go` | `internal/library/media_transcode_test.go`；`serviceTriggers.test.ts` |
| 质量 | 修复 `taskqueue/runner.go` 4 处 `%w` 违背全中文错误守卫；补覆盖率测试使前端覆盖率恢复基线；修正方案文档对 ADR-0044 状态的表述 | `internal/taskqueue/runner.go`、`docs/product/plans/2026-12-16/01-PRD-REQUIREMENTS.md`、`README.md`；`src/domain/subscription.extra.test.ts`、`coverageExtras.test.ts` | `./tools/verify_workbench.sh go` 与 `web` 均通过（覆盖率 52.89%→修复通过） |

| WP-03 | 可断点分片转码：`PlanAudioChunks` / `ChunkFFmpegArgs` / `TranscodeAudioChunked`（逐片原子清单、失败续转、篡改重做、路径校验）；P-03 3h 真实 ffmpeg 实测归档 | `apps/workbench-go/internal/mediapipe/chunked.go`、`POC-RESULTS.md` | `internal/mediapipe/chunked_test.go`、`poc_test.go`（`KF_POC_MEDIA_DIR`） |
| WP-03 | 图片缩略图（JPEG 面积平均缩放/像素上限）+ 媒体配额统计（原件/派生/可清理）+ 派生清理（仅未引用派生件）+ 服务入口 | `apps/workbench-go/internal/mediapipe/thumbnail.go`、`internal/library/media_api.go`、`media_storage_service.go` | `internal/mediapipe/thumbnail_test.go`、`internal/library/media_api_test.go` |
| WP-04 | 10 万切片 × 1536 维全尺寸基准（建索引 81.68s、查询 p95 35.4ms、召回@10=1.000）归档 | `apps/workbench-go/internal/vectorindex/poc_test.go`、`POC-RESULTS.md` | `KF_POC_VECTOR=1 go test ./internal/vectorindex -run TestPocVectorIndex100k1536` |
| WP-06 | X 官方 API v2 连接器（分页/since_id/限流重置/错误分类/令牌不泄漏）；轮询按来源分发、新增 `rate_limited`；信息流凭据保存服务入口 | `apps/workbench-go/internal/feeds/x.go`、`poller.go`、`feeds.go`、`feed_service.go` | `internal/feeds/x_test.go`、`poller_test.go` |
| WP-06/07/08 | 前端场景页：信息流（订阅/凭据/拉取/摘要/条目状态/提升碎片）、备考计划（目标/计划/就绪度/权威候选确认导入）、会议（转写/纪要/导出会议包）；并接入工作台应用分组导航 | `apps/workbench/src/ui/workspace/FeedsView.tsx`、`ExamPrepView.tsx`、`MeetingView.tsx`、`Workspace.tsx` | `FeedsView.test.tsx`、`ExamPrepView.test.tsx`、`MeetingView.test.tsx`、`domain/scenes.test.ts` |
| WP-07 | 会议附件聚合（正文引用附件→素材文本/附件索引→纪要提示词；无转写仅有附件也可生成）+ 会议笔记包导出（正文/转写/纪要/媒体附件/清单/README）+ 服务入口 | `apps/workbench-go/internal/meeting/attachments.go`、`handler.go`、`internal/library/meeting_export.go`、`meeting_pack_service.go` | `internal/meeting/attachments_test.go`、`internal/library/meeting_attachments_test.go`、`meeting_export_test.go` |
| WP-08 | 权威候选持久化与任务处理器（提示词→解析→pending 入库；解析失败降级草稿产物保留原文）+ 确认导入笔记/忽略 + 服务入口与前端触发 | `apps/workbench-go/internal/learning/candidates.go`、`internal/library/learning_candidates_api.go`、`learning_candidates_service.go`；`task_runtime.go` 注册 | `internal/library/learning_candidates_test.go`、`learningBridge.test.ts` 扩展 |
| WP-09 | 同步 v2 接入引擎：`PushV2`/`PullV2`（批量 zip、与旧散装分片兼容、重放幂等、篡改检测）+ 媒体 blob 分块通道 `PushMediaBlobs`/`PullMediaBlobs`（断点续传/损坏检出/不重复上传）+ 服务入口 `RunSyncV2` + WebDAV 往返测试 + 加密适配器兼容 | `apps/workbench-go/internal/library/sync_v2.go`、`sync_blob.go`、`sync_service.go` | `internal/library/sync_v2_test.go`、`sync_v2_service_test.go`；`POC-RESULTS.md` |
| WP-03/06/07/08 前端桥接 | 新增同步 v2 / 信息流凭据 / 权威候选 / 会议包导出 / 媒体配额/缩略图/清理命令与 store 封装、领域类型与纯函数 | `apps/workbench/src/shell/bridge/commandTable.ts`、`store.ts`；`domain/learning.ts`、`media.ts`、`scenes.ts` | `shell/bridge/newFeaturesBridge.test.ts`、`domain/media.test.ts`、`domain/scenes.test.ts` |
| WP-03/05 | 媒体存储页（配额/原件与派生统计/可清理项/清理派生/生成缩略图）+ 场景动作集中到 repository 领域组合层（界面不直接 import store） | `apps/workbench/src/ui/workspace/MediaStorageView.tsx`、`repository.ts`、`Workspace.tsx` | `MediaStorageView.test.tsx`、`check_data_entry.py` |

| WP-07 | 真实 ASR 时间戳分段：whisper-cli `-oj` JSON 解析（offsets/时间戳回退/零长钳制，txt 回退全文）；`meeting.transcribe` 逐段落库，空分段回退单段 | `apps/workbench-go/internal/asr/asr.go`、`internal/meeting/transcribe.go` | `internal/asr/segments_test.go`、`internal/library/meeting_transcribe_segments_test.go` |
| WP-07 | 选区 AI：4 模式（解释/补充/总结/分析）提示词（截断/防编造/推断标注）+ `meeting.selection_assist` 处理器 + 产物溯源 + 库层/服务入口/运行时注册 | `apps/workbench-go/internal/meeting/selection.go`、`internal/library/meeting_handler.go`、`selection_assist_service.go`、`task_runtime.go` | `internal/meeting/selection_test.go`、`internal/library/selection_assist_test.go` |
| WP-07 | 会议录音采集组件（麦克风权限/开始/暂停/继续/停止保存为库内音频并自动填入转写路径）+ 会议页「选区 AI」操作 | `apps/workbench/src/ui/workspace/MeetingRecorder.tsx`、`MeetingView.tsx`、`repository.ts` | `MeetingRecorder.test.tsx`、`MeetingView.test.tsx` |
| WP-08 | 题库练习页：题目/错题本/模考概览、选择题作答自动判分并记录作答事件、新建判断题、用现有题目创建模考、导师提问；纯判分函数 | `apps/workbench/src/domain/practice.ts`、`ui/workspace/PracticeView.tsx`、`repository.ts`、`Workspace.tsx` | `domain/practice.test.ts`、`PracticeView.test.tsx` |

| WP-09 | 学习目标、题库题目、笔记碎片、信息流收藏、认知产物纳入同步：载荷快照/回写/同步状态推进/回填；测试覆盖批量往返与幂等 | `apps/workbench-go/internal/library/sync_new_entities.go`、`sync_engine.go`、`learning_api.go`、`questions_api.go`、`feeds_api.go`、`artifacts.go`、`capture_fragment.go` | `internal/library/sync_new_entities_test.go` |
| WP-08 | 备考计划页增加大纲节点列表/覆盖统计/添加节点；题库练习页增加导师回答展示（读产物库 tutor_answer） | `apps/workbench/src/ui/workspace/ExamPrepView.tsx`、`PracticeView.tsx`、`repository.ts` | `ExamPrepView.test.tsx`、`PracticeView.test.tsx` |
| WP-11 | 同步 v2 断网故障注入测试：批量上传失败不确认、重试幂等且不重复对象；媒体分块中断后断点续传并完整可拉取 | `apps/workbench-go/internal/library/sync_v2_failure_test.go` | `TestSyncV2PushRetryAfterUploadFailureIsIdempotent` |
| WP-09 | 转写分段跨端同步策略：新增 `SyncKindTranscript`（按 note 聚合，每个 note+sourceRef 只同步最新 rev 的 run 与分段；历史 rev 保留本机不搬运；apply 校验笔记存在/分段归属运行清单并替换该 rev 分段；meeting.transcribe 成功后 `TouchSyncState`；`BackfillSyncState` 登记既有转写）；新增最新版本同步/第二版更新/回填测试 | `apps/workbench-go/internal/library/sync_new_entities.go`、`sync_engine.go`、`meeting_handler.go` | `sync_transcript_test.go` |
| WP-08 | 导师引用依据校验（本地评测夹具）：`UnsupportedTutorCitations` 提取回答中「[来源：标题]」并与实际参考资料比对（空标题口径同 BuildTutorPrompt 记「未命名资料」）；`GenerateTutorAnswer` 对编造引用直接拒绝且不落产物；新增 `tutor_grounding_test.go` 评测夹具（匹配/无资料/重复/空白引用）与 `tools/verify_ai_grounding.sh` | `apps/workbench-go/internal/learning/tutor.go`、`internal/library/tutor_grounding_test.go` | `go test ./internal/learning -run TestUnsupportedTutorCitationsEvalSet`、`TestGenerateTutorAnswerBlocksFabricatedCitations` |
| WP-11 | 媒体存储故障注入与孤儿文件清理：写入/重命名/元数据失败注入测试；元数据插入失败时回收刚落盘字节，避免无主媒体文件占空间；缺文件时同内容补写自愈且保留元数据 | `apps/workbench-go/internal/blobstore/blobstore.go`、`blobstore_test.go` | `go test ./internal/blobstore -v` |
| WP-11 | 磁盘满故障注入：SQLite `PRAGMA max_page_count` 注入真实 `SQLITE_FULL`（写入失败回滚、已有数据保留、quick_check 通过、解除上限后可继续写并重开正常）；备份包写入器中途 ENOSPC 时错误传播（不吞不 panic） | `apps/workbench-go/internal/library/disk_full_test.go`、`internal/archive/disk_full_test.go` | `go test ./internal/library -run TestSQLiteFullKeepsLibraryConsistent`、`go test ./internal/archive -run TestWriteSystemBackupV4PropagatesDiskFull` |
| WP-11 | 全尺寸基准入口与阈值断言：`run_benchmarks.sh` 新增 `KF_FULL_BENCH=1` 追加 FTS 1 万笔记/10 万切片与向量 10 万×1536 维场景基准；向量基准补 NFR-PERF-05 p95 ≤300ms 断言 | `tools/run_benchmarks.sh`、`apps/workbench-go/internal/vectorindex/poc_test.go` | `KF_FULL_BENCH=1 ./tools/run_benchmarks.sh` |
| WP-11 | 文本哈希嵌入分布校准：`TestPocVectorHashTextDistribution` 用本仓确定性字符 n-gram 哈希嵌入（1536 维）从 20 个中文主题生成 1 万条文档向量（非随机簇），实测建索引 4.99s、查询 p95 2.75ms、召回@10=1.000，断言召回≥0.9 与 p95≤300ms；并入 `KF_FULL_BENCH=1`；明确边界为字面分布非语义模型，真实 e5 权重校准仍可选 | `apps/workbench-go/internal/vectorindex/hash_distribution_poc_test.go`、`tools/run_benchmarks.sh` | `KF_POC_VECTOR_HASH=1 go test ./internal/vectorindex -run TestPocVectorHashTextDistribution -v` |

| WP-08 | 模考逐题作答与主观题自评：进入模考、逐题输入、客观题生成判分 JSON、主观题 0-1 自评、提交回执得分；纯函数构造提交契约 | `apps/workbench/src/domain/practice.ts`、`ui/workspace/PracticeView.tsx`、`repository.ts` | `domain/practice.test.ts`、`PracticeView.test.tsx` |

| WP-08 | 学习覆盖写入 UI：选择节点/来源类型（笔记/素材/卡片）/来源 ID/覆盖状态并记录，刷新覆盖统计 | `apps/workbench/src/ui/workspace/ExamPrepView.tsx`、`repository.ts` | `ExamPrepView.test.tsx` |

| WP-07 | 长录音分片上传/合并：后端按 uploadID+序号幂等落盘分片、缺片明确失败保留分片、最终合并为媒体附件并清理分片目录（64MB/分片 8MB 校验）；录音组件按 5s 分片串行上传并在停止时合并（32 kbps 控制 3h 体积） | `apps/workbench-go/internal/library/recording_upload.go`、`recording_service.go`；`apps/workbench/src/ui/workspace/MeetingRecorder.tsx`、`repository.ts` | `internal/library/recording_upload_test.go`、`MeetingRecorder.test.tsx` |

| WP-06 | 信息流保留策略：按来源保留天数清理未收藏旧条目（saved 永不自动清理），接入运行时 5 分钟调度 | `apps/workbench-go/internal/feeds/retention.go`、`internal/library/feeds_api.go`、`task_runtime.go` | `internal/library/feeds_retention_test.go` |

| WP-05 | 设置页分组导航/页内搜索/连接器状态：7 个 data-group 分组按钮直达、关键词显隐分组、AI/同步/MCP 状态标签 | `apps/workbench/src/ui/workspace/SettingsNav.tsx`、`WorkspaceSettings.tsx` | `SettingsNav.test.tsx` |
| WP-07 | 未完成录音上传恢复 UI：后端列出/丢弃未完成分片上传（含 MIME 元数据），录音组件加载未完成上传并可「恢复合并/丢弃」 | `apps/workbench-go/internal/library/recording_upload.go`、`recording_service.go`；`apps/workbench/src/ui/workspace/MeetingRecorder.tsx`、`repository.ts` | `internal/library/recording_upload_test.go`、`MeetingRecorder.test.tsx` |

| WP-05 | 碎片收件箱页：碎片列表/类型与状态筛选/多选/单个归档与移回收件箱/批量归档与设为活跃；后端列表与状态更新（推进同步状态） | `apps/workbench-go/internal/library/fragments_api.go`、`fragments_service.go`；`apps/workbench/src/ui/workspace/FragmentsInboxView.tsx`、`Workspace.tsx` | `internal/library/fragments_api_test.go`、`FragmentsInboxView.test.tsx` |

| WP-04 | 索引构建进度与取消：`BuildWithContext` 支持取消检查与分阶段进度回调（构建结果与确定性保持不变），笔记分块 IVF 重建接入 ctx | `apps/workbench-go/internal/vectorindex/index.go`、`internal/library/note_chunk_ivf.go` | `internal/vectorindex/context_test.go` |

| WP-05 | 主收件箱页集成碎片入口：读取收件箱碎片显示待处理数与前 3 条，并可跳转碎片收件箱页；素材收件箱与碎片入口同页呈现 | `apps/workbench/src/ui/workspace/InboxFragmentsStrip.tsx`、`Workspace.tsx` | `InboxFragmentsStrip.test.tsx` |

| WP-05 | 前端包体预算门禁：go 分片构建后检查入口 JS gzip ≤400 KiB、全部 JS gzip ≤2.5 MiB，含变异自检并登记 workflow paths/分片归属 | `tools/check_bundle_budget.py`、`tools/test_check_bundle_budget.py`、`tools/verify_workbench.sh`、`.github/workflows/workbench.yml` | 实测入口 330.2 KiB / 全部 1.92 MiB 通过；`test_check_bundle_budget.py` |

| WP-05 | 长列表虚拟滚动：固定行高窗口计算（overscan/边界钳制）+ 虚拟列表组件，接入碎片收件箱与信息流条目列表 | `apps/workbench/src/domain/virtualList.ts`、`ui/workspace/VirtualizedList.tsx`、`FragmentsInboxView.tsx`、`FeedsView.tsx` | `domain/virtualList.test.ts`、`VirtualizedList.test.tsx` |

| WP-04 | NFR-PERF-04 全尺寸全文搜索基准：1 万笔记/10 万切片（默认跳过、可复跑），笔记搜索 p95 36ms、分块搜索 p95 23.6ms（目标 ≤300ms） | `apps/workbench-go/internal/library/fts_fullscale_poc_test.go`、`POC-RESULTS.md` | `KF_POC_FTS=1 go test ./internal/library -run TestPocFullTextSearch10kNotes100kChunks` |

| WP-06 | 信息流来源启停 UI：来源行显示已停用状态、停用后禁用拉取，支持启用/停用并保留游标与历史状态 | `apps/workbench/src/ui/workspace/FeedsView.tsx`、`repository.ts` | `FeedsView.test.tsx` |

| WP-08 | 学习覆盖来源选择器：从已有笔记/素材/卡片加载可选来源并按来源类型过滤，无可选项时回退手动输入 ID | `apps/workbench/src/ui/workspace/ExamPrepView.tsx`、`repository.ts` | `ExamPrepView.test.tsx` |

| WP-06 | 来源过滤规则：解析 filters_json 的 include/exclude 关键词（去重/小写/子串匹配），轮询写入前过滤并回报过滤数；非法规则写回 error | `apps/workbench-go/internal/feeds/filters.go`、`poller.go` | `internal/feeds/filters_test.go` |

| WP-06 | 信息流过滤规则编辑 UI：添加来源时可填包含/排除关键词（逗号分隔），生成 filters_json 并保存 | `apps/workbench/src/domain/feeds.ts`、`ui/workspace/FeedsView.tsx`、`repository.ts` | `domain/feeds.test.ts`、`FeedsView.test.tsx` |

| WP-12 | 四场景自动化验收：本地 httptest 模型端点 + RSS 源驱动会议（转写→纪要→选区 AI）、学习（权威候选→确认导入）、信息流（过滤→收藏→提升碎片）、同步 v2 往返闭环；自动验收入口文档 | `apps/workbench-go/internal/library/scenario_acceptance_test.go`、`AUTOMATED-ACCEPTANCE.md` | `go test ./internal/library -run TestFourScenarioAutomatedAcceptance -v` |

| WP-10（D-01 第一阶段） | Android 跨端契约对齐：Kotlin 实现同步 v2 批量分片（zip + manifest 校验）与媒体 blob 清单/分块重组（与 Go 同字段格式与校验口径），JVM 单元测试覆盖往返/篡改/非法路径 | `apps/android/shared-data/src/jvmAndAndroidMain/kotlin/com/knowflick/app/data/SyncBatchProtocol.kt` | `apps/android/shared-data/src/jvmTest/kotlin/com/knowflick/app/data/SyncBatchProtocolTest.kt` |

| WP-12 | 自动发布产物验收：`tools/package_workbench_go.sh --out .scratch/release-auto` 本地构建 macOS arm64 DMG（14 MB，ad-hoc 签名校验通过、`hdiutil verify` VALID，SHA-256 归档） | `tools/package_workbench_go.sh`（产物在 `.scratch/` 不入库） | 本地构建日志与 hdiutil verify |
| WP-12 | 发布验收清单：汇总自动门禁、可选真实凭据/真机验收、整机断电限制与回滚准备，并链接审计/实现状态/PoC 证据 | `docs/product/plans/2026-12-16/RELEASE-CHECKLIST.md` | 文档守卫通过 |

| WP-10（D-01 第二阶段） | Android 练习判分领域逻辑：单选/多选/判断自动判分 + 主观题参考作答与 0-1 自评（≥0.6 掌握），与桌面题库口径一致，JVM 测试 | `apps/android/domain/src/commonMain/kotlin/com/knowflick/app/domain/QuestionGrader.kt` | `apps/android/domain/src/jvmTest/kotlin/com/knowflick/app/domain/QuestionGraderTest.kt` |

| WP-10（D-01 第二阶段续） | Android 题库练习界面与本机持久化：`PracticeStore`（`store/practice.json` 原子写入、损坏返回失败、题目/作答校验、错题本按最近一次作答判定）+ 共享 `PracticeScreen`（全部/错题本筛选、判断/选择/多选/主观题作答与判分反馈、新建判断题、逐题导航）+ Deck 菜单「题库练习与错题本」入口 + ViewModel 接线；本机 SDK 下 `:app:compileDebugKotlin` 通过，共享模块 JVM 测试通过 | `apps/android/shared-data/.../PracticeStore.kt`、`shared-ui/.../PracticeScreen.kt`、`app/.../MainActivity.kt`、`KnowFlickViewModel.kt`、`DeckScreen.kt` | `PracticeStoreTest.kt`、`PracticeScreenTest.kt`、`QuestionGraderTest.kt` |
| WP-11 | 无障碍逐路由自动审计：新增 `tools/a11y_audit.js` 并在 `taste_usability_gate.mjs` 末尾遍历侧栏全部 26 条路由，检查可访问名称/表单标签/图片 alt/重复 id/正 tabindex/aria-hidden 内可聚焦/role=button 可键盘聚焦；修复知识问答输入框缺少 aria-label、设置页隐藏主题下拉缺少可访问名称并移出 tab 顺序；本地门禁通过 | `tools/taste_usability_gate.mjs`、`tools/a11y_audit.js`、`apps/workbench/src/ui/BrainViews.tsx`、`WorkspaceSettings.tsx` | `node tools/taste_usability_gate.mjs`（26 条路由全通过） |

| WP-10（D-01 第三阶段·原生录音） | Android 原生会议录音：`RecordingController`（MediaRecorder AAC/m4a，前台开始/暂停/继续/停止保存，短录音丢弃、退出清理半成品，应用私有 `recordings/` 列表/删除）+ `RecordingScreen`（运行时麦克风权限申请、计时、错误/保存提示、录音列表）+ `RECORD_AUDIO` 清单权限 + Deck 菜单「会议录音…」与 `MainActivity` 路由；本机 SDK 下 `:app:assembleDebug`、`:app:testDebugUnitTest` 与共享模块 JVM 测试通过；真机麦克风录音验收仍为可选项 | `apps/android/app/.../RecordingController.kt`、`ui/RecordingScreen.kt`、`AndroidManifest.xml`、`MainActivity.kt`、`DeckScreen.kt` | `./gradlew :app:assembleDebug :app:testDebugUnitTest :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test`（本机 SDK/JDK17） |

| WP-10（D-01 第四阶段·同步 v2 客户端） | Android 同步 v2 客户端对齐：`SyncBatchProtocol` 新增 `protocol-v2.json` 标记、`batchObjectName`/`isBatchName`（与 Go 同公式，黄金向量钉住）；`SyncEngine.pushV2` 把脏分片打成 `batch-<digest>.zip` 上传（幂等重试、无脏不推、确认基线）；`pull` 兼容解包批量包与旧散装分片（无效条目/损坏包明确失败、重复分片去重）；`KnowFlickViewModel` 同步切到 `pushV2`；新增 `SyncEngineV2Test` 4 例；本机共享模块 JVM 测试与 `:app:compileDebugKotlin` 通过；端到端加密（E2EE）客户端对等未做 | `apps/android/shared-data/.../SyncBatchProtocol.kt`、`SyncEngine.kt`、`app/.../KnowFlickViewModel.kt` | `SyncEngineV2Test.kt`、`SyncEngineTest.kt` |

| WP-10（D-01 第五阶段·同步 E2EE 客户端） | Android 同步 E2EE 对等：`SyncE2ee` 实现与 Go `internal/e2ee` 同容器格式（`KFENC` 头、Argon2id t=3/m=64MiB/p=4、AES-256-GCM、v1 历史解密兼容、会话级 Sealer/Decrypter 缓存与 v2 限制）；`SyncEngine` 增加 `passphrase`，上传前加密、下载解密、非容器旧明文透传；`SyncConfigStore`/`KnowFlickViewModel`/`NoteSyncPanel` 增加加密口令凭据（独立 Keystore 账号、不落配置）与界面状态提示；跨端夹具 `sync-e2ee-vectors.json`（Go/Kotlin/legacy 三方向）与 Go `TestDecryptAndroidE2EEVector` 互验；新增 `SyncE2eeTest` 与加密同步测试；`:app:assembleDebug`、共享模块 JVM 测试通过 | `apps/android/shared-data/.../SyncE2ee.kt`、`SyncEngine.kt`、`shared-ui/.../NoteSyncPanel.kt`、`app/.../KnowFlickViewModel.kt`、`apps/workbench-go/internal/e2ee/e2ee_android_parity_test.go` | `SyncE2eeTest.kt`、`SyncEngineV2Test.kt`、`TestDecryptAndroidE2EEVector` |
| WP-10 | Android 同步 v2 非 note 扩展实体安全跳过：桌面推送的题目/学习目标/信息流收藏/产物/转写分片不被误当笔记写入，也不记已处理（未来支持后可重新拉取）；`SyncEngineV2Test` 增加混合批量包用例 | `apps/android/shared-data/.../SyncEngine.kt`、`SyncEngineV2Test.kt` | `SyncEngineV2Test.pullSkipsExtendedDesktopEntitiesWithoutPollutingNotes` |
| WP-10（只读学习/信息流起步） | Android 同步扩展实体只读缓存与页面：`SyncExtrasStore`（`sync-extras.json` 原子落盘、损坏失败、同 kind+id 高修订覆盖低修订、展示标题/摘要解析题目/收藏/目标/产物/碎片/转写）；`SyncEngine` 在提供 extrasStore 时缓存支持的扩展实体并记回执（仍不写笔记库）；`KnowFlickViewModel` 同步后刷新、Deck 菜单「同步内容（只读）…」+ `SyncedExtrasScreen` 分组展示与刷新；测试新增 `SyncExtrasStoreTest` 与混合批量包缓存用例；本机共享测试 500 项与 `:app:compileDebugKotlin` 通过；完整学习/信息流交互界面仍待后续 | `apps/android/shared-data/.../SyncExtrasStore.kt`、`SyncEngine.kt`、`app/.../ui/SyncedExtrasScreen.kt`、`KnowFlickViewModel.kt`、`MainActivity.kt`、`DeckScreen.kt` | `SyncExtrasStoreTest.kt`、`SyncEngineV2Test.pullCachesExtendedEntitiesWhenExtrasStoreProvided` |
| WP-10（只读详情展开） | Android 同步内容只读页支持点按展开详情：`SyncExtrasStore.detailText` 按实体类型提取题目选项/答案/解析、收藏摘要/来源/链接、学习目标/科目/大纲来源、产物正文、碎片链接/意图/作者、转写时间戳分段（前 20 段并提示截断）；`SyncedExtrasScreen` 展开/收起与高亮；新增详情展开测试；本机共享测试 501 项与 `:app:compileDebugKotlin` 通过 | `apps/android/shared-data/.../SyncExtrasStore.kt`、`app/.../ui/SyncedExtrasScreen.kt` | `SyncExtrasStoreTest.detailTextExpandsSupportedEntities` |
| WP-10（只读页类型筛选） | Android 同步内容只读页增加按类型筛选（全部/题目/信息流收藏/学习目标/产物/笔记碎片/转写，带计数），切换筛选时收起展开详情；本机 `:app:compileDebugKotlin` 通过 | `apps/android/app/.../ui/SyncedExtrasScreen.kt` | `:app:compileDebugKotlin` |
| WP-10（SQLite 迁移起步） | Android 本地存储 SQLite 化第一步：新增 `SyncExtrasSink` 接口；`SyncExtrasStore` 实现接口并公开 `describe` 解析；`SqliteSyncExtrasStore` 用 SQLiteOpenHelper 建 `sync_extras` 表（主键 kind+id、高修订覆盖、原子事务），首次启动从旧 `store/sync-extras.json` 自动导入（失败不删旧文件），ViewModel 切换使用；新增 Robolectric 测试（迁移/高修订覆盖/重开共享）；核心卡片/笔记/同步状态仍为 JSON，后续继续迁移 | `apps/android/shared-data/.../SyncExtrasSink.kt`、`SyncExtrasStore.kt`、`app/.../data/SqliteSyncExtrasStore.kt`、`KnowFlickViewModel.kt` | `SqliteSyncExtrasStoreTest.kt`、`SyncExtrasStoreTest.kt` |
| WP-10（SQLite 迁移·题库练习） | 题库练习存储 SQLite 化：抽出 `PracticeSink` 接口与 `PracticeStore.validateQuestion`/`nextQuestionId` 复用校验；新增 `SqlitePracticeStore`（`practice_questions`/`practice_attempts` 两表、旧 `practice.json` 首次自动导入、事务写入、判分/错题本口径一致），ViewModel 切换；新增 Robolectric 测试迁移/新建/判分/错题本/重开；核心卡片/笔记/同步状态仍 JSON | `apps/android/shared-data/.../PracticeSink.kt`、`PracticeStore.kt`、`app/.../data/SqlitePracticeStore.kt`、`KnowFlickViewModel.kt` | `SqlitePracticeStoreTest.kt`、`PracticeStoreTest.kt` |
| WP-10（SQLite 迁移·同步状态） | 同步状态存储 SQLite 化：抽出 `SyncStateSink` 接口；`SyncEngine`/`SyncConflictResolver` 改依赖接口；新增 `SqliteSyncStateStore`（`sync_entities`/`sync_seen_shards` 两表、旧 `sync-state.json` 自动迁移、touch 递增置脏、acknowledge 写基线清脏且版本只增不减、墓碑 KEEP/SET/CLEAR 解析、回执去重与保留上限），ViewModel 切换；新增 Robolectric 测试迁移/墓碑/确认/回执/重开共享；核心卡片/笔记仍 JSON | `apps/android/shared-data/.../SyncStateSink.kt`、`SyncStateStore.kt`、`SyncEngine.kt`、`SyncConflictResolver.kt`、`app/.../data/SqliteSyncStateStore.kt`、`KnowFlickViewModel.kt` | `SqliteSyncStateStoreTest.kt`、`SyncStateStoreTest.kt` |
| WP-10（SQLite 迁移·离线队列） | 离线待回传队列 SQLite 化：抽出 `NoteOutboxSink` 接口；新增 `SqliteNoteOfflineOutbox`（`note_outbox` 表、旧 `note-offline-outbox.json` 自动迁移、去重/排序/清空、失败返回 false），ViewModel 切换；新增 Robolectric 测试迁移/去重/清空/重开；核心卡片/笔记仍 JSON | `apps/android/shared-data/.../NoteOutboxSink.kt`、`NoteOfflineOutbox.kt`、`app/.../data/SqliteNoteOfflineOutbox.kt`、`KnowFlickViewModel.kt` | `SqliteNoteOfflineOutboxTest.kt`、`NoteOfflineOutboxTest.kt` |
| WP-10（SQLite 迁移·卡库） | 卡库存储 SQLite 化：`CardStorage` 增加可插拔 `CardStorageBackend`（默认 JSON 文件后端完整保留原有轮转/损坏回退语义）与 `shared(dir, backendFactory)`；新增 `SqliteCardBackend`（`cards_local`/`card_kv` 两表，卡片整库事务替换、设置/语音/墓碑/搜索历史 KV，旧 JSON 五文件首次自动迁移），ViewModel 与桌面微件注入同一 SQLite 后端；新增 Robolectric 测试迁移/更新/设置/墓碑/搜索/重开；`:app:testDebugUnitTest` 全量通过 | `apps/android/shared-data/.../CardStorageBackend.kt`、`CardStorage.kt`、`app/.../data/SqliteCardBackend.kt`、`KnowFlickViewModel.kt`、`widget/WidgetCardRepository.kt` | `SqliteCardStorageTest.kt`、`CardStorageTest.kt`、`WidgetCardRepositoryTest.kt` |
| WP-10（SQLite 迁移·聊天会话） | 聊天会话存储 SQLite 化：抽出 `ChatSessionSink` 接口；新增 `SqliteChatSessionStorage`（`chat_sessions` 表、旧 `chat_sessions.json` 自动迁移、内存缓存/清除墓碑、空会话不落盘），`ChatStateHolder` 改依赖接口，ViewModel 切换；新增 Robolectric 测试迁移/保存/清空/重开；核心卡片/笔记仍 JSON | `apps/android/shared-data/.../ChatSessionSink.kt`、`ChatSessionStorage.kt`、`ChatStateHolder.kt`、`app/.../data/SqliteChatSessionStorage.kt`、`KnowFlickViewModel.kt` | `SqliteChatSessionStorageTest.kt` |
| WP-10（SQLite 迁移·笔记） | 笔记权威副本 SQLite 化：`NoteStorage` 增加可插拔 `NoteBackend`（默认文件后端保持既有语义）；新增 `SqliteNoteBackend`（`notes_local`/`note_revisions` 两表、seq 保序、整库事务替换、旧 `notes.local.json` 自动迁移），注解/历史/删除恢复/同步回退点快照与恢复复用原逻辑；ViewModel 注入 SQLite 后端；新增 Robolectric 测试迁移/编辑/快照恢复/删除恢复；核心 `CardStorage` 仍 JSON | `apps/android/shared-data/.../NoteBackend.kt`、`NoteStorage.kt`、`app/.../data/SqliteNoteBackend.kt`、`KnowFlickViewModel.kt` | `SqliteNoteStorageTest.kt`、`NoteStorageTest.kt` |
| WP-10（SQLite 迁移·冲突副本） | 同步冲突副本存储 SQLite 化：抽出 `SyncConflictSink` 接口；`SyncEngine`/`SyncConflictResolver` 改依赖接口；新增 `SqliteSyncConflictStore`（`sync_conflicts` 主键 kind+id、同一实体只保留最新一条、旧 `sync-conflicts.json` 自动迁移、记录/解决事务化），ViewModel 切换；新增 Robolectric 测试迁移/替换/解决/重开共享；核心卡片/笔记仍 JSON | `apps/android/shared-data/.../SyncConflictSink.kt`、`SyncConflictStore.kt`、`SyncEngine.kt`、`SyncConflictResolver.kt`、`app/.../data/SqliteSyncConflictStore.kt`、`KnowFlickViewModel.kt` | `SqliteSyncConflictStoreTest.kt`、`SyncConflictStoreTest.kt` |
| WP-10（SQLite 迁移·同步配置） | 同步配置存储 SQLite 化：抽出 `SyncConfigSink` 接口；新增 `SqliteSyncConfigStore`（`sync_config` 单行表、旧 `sync-config.json` 自动迁移、密码/加密口令仍只存 Keystore），ViewModel 切换；新增 Robolectric 测试迁移/保存/重开；核心卡片/笔记仍 JSON | `apps/android/shared-data/.../SyncConfigSink.kt`、`SyncConfigStore.kt`、`app/.../data/SqliteSyncConfigStore.kt`、`KnowFlickViewModel.kt` | `SqliteSyncConfigStoreTest.kt`、`SyncConfigStoreTest.kt` |

| WP-10（D-01 录音分享增强） | Android 录音系统分享：`RecordingController.readRecording` 校验文件名并读取录音；`RecordingScreen` 录音列表新增「分享」按钮，复用 `ArchiveExportManager.createShareIntent`（FileProvider + Sharesheet，audio/mp4）并给失败提示；本机 `:app:compileDebugKotlin` 通过 | `apps/android/app/.../RecordingController.kt`、`ui/RecordingScreen.kt` | `:app:compileDebugKotlin` |

| WP-10（D-01 录音转写接入） | Android 录音转写：`AiService.transcribeAudio` 走用户自配 OpenAI 兼容端点 `/audio/transcriptions`（multipart file+model+response_format，鉴权沿用既有免密/本地口径，缺 text/空音频/HTTP 错误明确分类，URL 容忍 chat/completions 后缀），`transcriptionURL` 单测；`RecordingController.saveTranscript/readTranscript` 原子落盘同名 `.txt`；`RecordingScreen` 录音列表新增「转写」按钮、转写中状态与结果展示，`KnowFlickViewModel.transcribeRecording` 接线；新增 `AiServiceTranscribeTest` 3 例；本机共享测试 495 项与 `:app:compileDebugKotlin` 通过 | `apps/android/domain/.../ai/AiService.kt`、`app/.../RecordingController.kt`、`ui/RecordingScreen.kt`、`KnowFlickViewModel.kt`、`MainActivity.kt` | `AiServiceTranscribeTest.kt` |

## 尚未开始 / 仅部分完成（按方案顺序）

- WP-03：文档抽取/转码 UI 细节与真实录音设备验收；

- WP-04：真实嵌入分布召回校准与索引重建进度/取消的前端展示；
- WP-06：金融专用 API 连接器（公开 RSS/Atom 已支持）与真实 X API 联调；
- WP-07：真实 AI 端点联调上线；真实录音设备验收；

- WP-09：转写分段等派生数据的跨端同步策略；Android 侧同步/E2EE 对等（ADR-0044 暂缓）；
- WP-11：系统级故障注入与全量基准门禁（逐路由无障碍自动审计已落）；
- WP-10：Android 后续阶段——SQLite 存储迁移、学习/信息流完整交互界面；
- WP-11/WP-12：全面硬化、基准、发布验收与外部真实服务验收。

## 说明

- 以上为 **R0/WP-01 地基切片**，目标模块多为基础数据模型与单元/集成测试；尚未完成业务 handler、前端完整页面与真实外部服务验收。
- 所有新增测试均通过 `go test` / `go vet` / `gofmt`（Go）或 `vitest` / `tsc` / `eslint`（前端）；未改动的既有门禁未重跑全量套件。
