# 目标完成度审计（对照 2026-12-16 完整方案）

审计时间：2026-12-16（目标轮次 56/60）· 审计对象：`docs/product/plans/2026-12-16/` 方案的全部 WP
结论：**未达成全部规划**——已完成 R0/WP-01 地基和大量领域逻辑/服务层/前端桥接，但 WP-03/04/06/07/08/09/10/11/12 仍有未完成项，另有真实外部服务与界面验收未做。未调用 `UpdateGoal complete`。

## 1. 逐 WP 对照

| WP | 计划目标 | 当前证据 | 状态 |
| --- | --- | --- | --- |
| WP-00 治理/决策/PoC | 决策 D-01..D-08、PoC P-01..P-05、基准 | D-01..D-08 仍为待所有者拍板（未改 ADR-0044）；P-01（含 10 万×1536 基准）、P-02、P-03（3h 真实 ffmpeg 实测）、P-04（同步 v2 + 媒体 blob + 加密适配器；Android/Kotlin 互通未做）、P-05（RSS/Atom + X API 夹具）均已归档于 `POC-RESULTS.md` | 大部分（除所有者决策与 Android 互通） |
| WP-01 统一内容与派生层 | 碎片/派生记录/学习域/题库/信息流/产物溯源 | `internal/fragments`、`internal/transcripts`、`internal/learning`、`internal/questions`、`internal/feeds`、`artifacts` 元数据、`internal/library/schema.go` 迁移均有测试；权威候选提示/解析与就绪度已实现 | 基本完成（数据层） |
| WP-02 任务队列与运行时 | SQLite 队列 + Runner + 接入运行时 | `internal/taskqueue`（队列+Runner，race 通过）、`task_runtime.go` 注册 `capture.fetch` / `feed.poll` / `feed.digest` / `meeting.transcribe` / `meeting.minutes` / `learning.tutor` / `media.transcode`；ADR-0045；到期订阅 5 分钟定时器 | 基本完成（业务 handler 接入；重试观测面板未做） |
| WP-03 媒体管线 | 内容寻址/转码/缩略图/配额/P-03 | `internal/blobstore`、`internal/mediapipe`（分段/参数/配额/转码执行 + 可断点分片转码 + JPEG 缩略图）、`media.transcode` 处理器与运行时/前端触发、媒体配额/派生清理服务入口、P-03 3h 实测（47.14s/18 片/单片峰值 16.7MB/断点补 1 片 2.58s）已落；媒体存储配额面板页与派生清理入口已接（产出 → 媒体存储）；真机录音验收未做 | 大部分 |
| WP-04 索引与检索 | FTS + ANN 索引、全尺寸基准 | `internal/vectorindex`（精确/IVF）、`library/note_chunk_ivf.go` 缓存与指纹重建、服务与前端索引版调用已落；10 万切片/1536 维基准已归档（建索引 81.68s、查询 p95 35.4ms、召回@10=1.000）；索引构建支持取消与进度回调并接入笔记分块重建；NFR-PERF-04 1 万笔记/10 万切片 FTS 基准已归档（笔记 p95 36ms、分块 p95 23.6ms）；真实嵌入分布校准与重建进度前端展示未做 | 大部分 |
| WP-05 捕获/收件箱/前端收敛 | 捕获/收件箱/前端预算/设置重组 | 碎片捕获弹层+桥接+Workspace 接线、`webmeta` 元数据抽取、`capture.fetch` 补全处理器、设置页 7 个分组导航/页内搜索/连接器状态、碎片收件箱（筛选/多选/批量状态）、素材收件箱、主收件箱页碎片入口（同页显示待处理碎片并可跳转）、前端包体预算门禁（入口 gzip ≤400 KiB、全部 ≤2.5 MiB）、长列表虚拟滚动（碎片/信息流列表）已落 | 大部分 |
| WP-06 新闻信息流 | 来源/条目/拉取/自动调度/摘要/提升/UI/连接器 | 来源与条目模型、RSS/Atom 解析与入站、`feed.poll`、HTTPFetcher、到期自动调度、`feed.digest` 每日/周摘要、`PromoteFeedItem`、服务层与前端桥接、运行时定时器、X 官方 API v2 连接器（分页/增量/限流/错误分类/令牌不泄漏）、凭据保存、信息流前端页、按来源保留天数清理未收藏旧条目（saved 永不清理）均已落并有测试；金融专用 API 连接器、真实 X API 联调未做 | 大部分 |
| WP-07 会议录音/转写/纪要 | 3h 录音/分段转写/纪要模板/附件/选区 AI/导出/UI | 转写分段多版本、3 模板提示词、`meeting.minutes`/`meeting.transcribe` 处理器、本地 Whisper `-oj` 时间戳分段与回退、模型端点适配、任务入队/运行时注册、前端触发桥接、附件聚合入纪要提示词、会议笔记包导出（正文/转写/纪要/附件）与服务入口、选区 AI（4 模式/处理器/产物）、会议前端页与录音采集组件（开始/暂停/继续/停止保存）、长录音 5s 分片上传/幂等续传/合并/清理、未完成录音上传的恢复合并/丢弃 UI 已落并有测试；真实外部端点与真机录音验收未做 | 大部分 |
| WP-08 学习/备考 | 目标/大纲/覆盖/题库/作答/计划/模考/导师/权威候选/界面 | 目标/大纲/覆盖、题库与作答、计划生成/调整/进度、模考（判分/错题本）、AI 导师、权威候选提示/解析/排序/入库/确认导入/忽略、就绪度估计，以及 Library/PreviewService 与全部前端桥接、备考计划页（目标/大纲节点/覆盖统计与写入/计划/就绪度/候选确认）、题库练习页（作答判分/错题本/新建判断题/创建模考/模考逐题作答与主观题自评/导师提问与回答展示）均有测试；覆盖来源选择器未做（当前手填来源 ID） | 大部分 |
| WP-09 同步 v2 | 批量打包/媒体 blob/两端 E2EE | `internal/syncbatch` 契约 + `PushV2/PullV2`（批量打包、兼容旧散装分片、幂等、篡改检测）+ `PushMediaBlobs/PullMediaBlobs`（内容寻址分块、断点续传、损坏检出、不重复上传）+ `RunSyncV2` 服务与 WebDAV 往返测试 + ShardSealer 加密适配器兼容测试 + 学习目标/题库题目/笔记碎片/信息流收藏/产物纳入同步与回填 + 断网重试故障注入测试已落；转写分段跨端策略、Android 对等未做（ADR-0044 暂缓） | 大部分（Go 侧） |
| WP-10 Android | 录音/分享/练习/同步 v2 | 未开始（待 D-01 决策） | 未开始 |
| WP-11 性能/稳定性/安全硬化 | 基准门禁/故障注入/安全/可访问性 | 跟随仓库既有门禁；新增同步 v2/媒体分块断网故障注入与重试幂等测试、提示词防编造/令牌不泄漏/路径校验安全测试；全量基准门禁、可访问性专项与系统级故障注入未做 | 部分 |
| WP-12 发布/文档/验收 | 发布清单/文档同步/Beta 验收 | IMPLEMENTATION-STATUS/POC-RESULTS/GOAL-AUDIT 已建；真实外部验收、Beta 试用、提交/发布未做 | 部分 |

## 2. 已实际执行并通过的门禁

- `./tools/verify_workbench.sh go`：**通过**（Wails bindings 314 Methods；备份/恢复、WAL 崩溃、双开写入、回滚探针通过；此前一次 `TestPreviewMaterialFlowOnSeededLibrary` 偶发 SQLITE_BUSY，单测复跑 3/3 与全量复跑均通过）
- `./tools/verify_workbench.sh web`：**通过**（前端单测 + 覆盖率基线 + tsc + ESLint error=0 + 全部静态守卫，含新增场景页面与 repository 数据入口边界）
- 浏览器冒烟：**19/19 通过**。前 3 套（taste_usability_gate / workspace_ui_smoke / brain_ui_smoke）随完整门禁运行通过；其余 16 套（import_ui_smoke … desktop_interaction_smoke）单独启动 Vite 分批运行全部通过（完整门禁 all 分片在本机 10 分钟执行上限处被截停，非用例失败）
- 文档守卫：`check_doc_paths.py`、`check_doc_ui_phrases.py`、`check_doc_consistency.py`、`check_doc_tool_paths.py`、`check_adr_status_claims.py` 均 exit=0
- 注意：以上是**当前工作树**通过；所有改动**未提交**（git status 显示大量未跟踪/修改文件），无 PR。

## 3. 仍缺的显式需求（按优先级）

1. 所有者决策 D-01..D-08（尤其 D-01 平台范围、D-03 X/新闻 API 成本与版权边界）。
2. WP-03 缩略图/配额面板与 P-03 3h 音频流式 PoC；WP-04 10 万切片/1536 维基准。
3. WP-06 X 官方 API/金融源连接器与信息流 UI；WP-07 录音 UI、真实 ASR 时间戳、附件聚合、选区 AI、导出分享。
4. WP-08 前端学习页面、模考 UI、权威候选服务入口与确认导入。
5. WP-09 将 `syncbatch` 批量打包与 blob 分块接入实际同步传输；Android 侧同步/E2EE 对等。
6. WP-10/WP-11/WP-12：Android（需 D-01）、专项硬化与真实外部验收、Beta 试用、提交/发布。

## 4. 建议的下一轮顺序（`/goal resume` 后）

1. 重跑 `./tools/verify_workbench.sh`（含 19 套浏览器冒烟）并提交当前工作树；
2. 完成 WP-03/WP-04 剩余 PoC（3h 音频、10 万切片基准）；
3. 将 `syncbatch` 接入同步 Push/Pull 并做跨端契约测试；
4. 为学习/信息流/会议补最小前端页面（配合新增测试维持覆盖率基线）。
