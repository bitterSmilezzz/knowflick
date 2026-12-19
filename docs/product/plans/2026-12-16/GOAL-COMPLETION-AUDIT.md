# 目标完成度审计（对照 2026-12-16 完整方案）

审计时间：2026-12-17（持续更新）· 审计对象：`docs/product/plans/2026-12-16/` 方案的全部 WP
结论：**未达成全部规划**——D-01..D-08 已由所有者批准（ADR-0046，2026-12-17，全权委托自动化执行）；R0/WP-01 地基、WP-03/04/05/06/07/08/09 的核心闭环已落地；阶段性 PR #106–#150 已合入 main（`bc3b398e`）。WP-10 Android 分阶段恢复已完成契约对齐、判分逻辑、练习界面/持久化、原生会议录音/分享/转写接入、同步 v2 批量客户端（含 E2EE 容器、非 note 扩展实体安全跳过、同步内容只读页/筛选/详情/安全打开链接/同步题目导入本地题库，共享模块 JVM 测试 514 项通过、`:app:assembleDebug` 通过）；WP-11 已完成逐路由无障碍审计、媒体存储/备份/数据库磁盘写失败故障注入、SQLite 写入强杀恢复与数据库文件损坏检出/备份恢复注入（含一键回归）与全量基准入口实测（`KF_FULL_BENCH=1`，含文本哈希分布校准 1 万×1536 召回 1.000/p95 2.75ms）；WP-12 已补发布验收清单与自动安装包/DMG 校验；WP-09 已补转写分段跨端同步（最新 rev 按 note+sourceRef）；WP-08 已补导师引用依据校验与本地评测夹具。剩余：WP-10 后续阶段（Android 核心设备存储 SQLite 迁移——同步扩展缓存/题库已迁、学习/信息流交互——同步内容只读缓存/筛选/详情/安全打开链接/同步题目导入本地题库/本机题目写回桌面、作答事件跨端同步两端、同步内容保存为本地笔记均已落）、WP-11 真实整机断电/文件系统损坏级注入与本地 e5 语义嵌入权重校准（文本哈希分布校准已落）、WP-12 真实凭据/真机 Beta 可选验收、版本号/发布说明与正式发布流程，以及真实 AI 输出质量评测集的真实模型可选验收（引用依据夹具已本地可复跑）。未调用 `UpdateGoal complete`。

## 1. 逐 WP 对照

| WP | 计划目标 | 当前证据 | 状态 |
| --- | --- | --- | --- |
| WP-00 治理/决策/PoC | 决策 D-01..D-08、PoC P-01..P-05、基准 | **D-01..D-08 已批准（ADR-0046）**；P-01（含 10 万×1536 基准与 1 万笔记/10 万切片 FTS 基准）、P-02、P-03（3h 真实 ffmpeg 实测）、P-04（同步 v2 + 媒体 blob + 加密适配器；Android/Kotlin 互通待 WP-10）、P-05（RSS/Atom + X API 夹具）均已归档于 `POC-RESULTS.md` | 基本完成（Android 互通待 WP-10） |
| WP-01 统一内容与派生层 | 碎片/派生记录/学习域/题库/信息流/产物溯源 | `internal/fragments`、`internal/transcripts`、`internal/learning`、`internal/questions`、`internal/feeds`、`artifacts` 元数据、`internal/library/schema.go` 迁移均有测试；权威候选提示/解析与就绪度已实现 | 基本完成（数据层） |
| WP-02 任务队列与运行时 | SQLite 队列 + Runner + 接入运行时 + 按模块暂停/恢复 | `internal/taskqueue`（队列+Runner，race 通过）、`task_runtime.go` 注册 `capture.fetch` / `feed.poll` / `feed.digest` / `meeting.transcribe` / `meeting.minutes` / `learning.tutor` / `learning.authority_candidates` / `meeting.selection_assist` / `media.transcode`；ADR-0045；到期订阅与保留清理 5 分钟定时器 | 完成（失败重试观测面板已落：设置页「后台任务」） |
| WP-03 媒体管线 | 内容寻址/转码/缩略图/配额/P-03 | `internal/blobstore`、`internal/mediapipe`（分段/参数/配额/转码执行 + 可断点分片转码 + JPEG 缩略图）、`media.transcode` 处理器与运行时/前端触发、媒体配额/派生清理服务入口、P-03 3h 实测（47.14s/18 片/单片峰值 16.7MB/断点补 1 片 2.58s）已落；媒体存储配额面板页与派生清理入口已接（产出 → 媒体存储）；真机录音验收未做 | 大部分 |
| WP-04 索引与检索 | FTS + ANN 索引、全尺寸基准 | `internal/vectorindex`（精确/IVF）、`library/note_chunk_ivf.go` 缓存与指纹重建、服务与前端索引版调用已落；10 万切片/1536 维基准已归档（建索引 81.68s、查询 p95 35.4ms、召回@10=1.000）；索引构建支持取消与进度回调并接入笔记分块重建；NFR-PERF-04 1 万笔记/10 万切片 FTS 基准已归档（笔记 p95 36ms、分块 p95 23.6ms）；重建进度/取消的前端展示已落（设置页「笔记语义索引」面板），真实语义嵌入分布校准未做 | 大部分 |
| WP-05 捕获/收件箱/前端收敛 | 捕获/收件箱/前端预算/设置重组 | 碎片捕获弹层+桥接+Workspace 接线、`webmeta` 元数据抽取、`capture.fetch` 补全处理器、设置页 7 个分组导航/页内搜索/连接器状态、碎片收件箱（筛选/多选/批量状态）、素材收件箱、主收件箱页碎片入口（同页显示待处理碎片并可跳转）、前端包体预算门禁（入口 gzip ≤400 KiB、全部 ≤2.5 MiB）、长列表虚拟滚动（碎片/信息流列表）已落 | 大部分 |
| WP-06 新闻信息流 | 来源/条目/拉取/自动调度/摘要/提升/UI/连接器 | 来源与条目模型、RSS/Atom 解析与入站、`feed.poll`、HTTPFetcher、到期自动调度、`feed.digest` 每日/周摘要、`PromoteFeedItem`、服务层与前端桥接、运行时定时器、X 官方 API v2 连接器（分页/增量/限流/错误分类/令牌不泄漏）、凭据保存、信息流前端页（含来源启停）、按来源保留天数清理未收藏旧条目（saved 永不清理）、来源 include/exclude 过滤规则已落并有测试；金融专用 API 连接器、过滤规则编辑 UI、真实 X API 联调未做 | 大部分 |
| WP-07 会议录音/转写/纪要 | 3h 录音/分段转写/纪要模板/附件/选区 AI/导出/UI | 转写分段多版本、3 模板提示词、`meeting.minutes`/`meeting.transcribe` 处理器、本地 Whisper `-oj` 时间戳分段与回退、模型端点适配、任务入队/运行时注册、前端触发桥接、附件聚合入纪要提示词、会议笔记包导出（正文/转写/纪要/附件）与服务入口、选区 AI（4 模式/处理器/产物）、会议前端页与录音采集组件（开始/暂停/继续/停止保存）、长录音 5s 分片上传/幂等续传/合并/清理、未完成录音上传的恢复合并/丢弃 UI 已落并有测试；真实外部端点与真机录音验收未做 | 大部分 |
| WP-08 学习/备考 | 目标/大纲/覆盖/题库/作答/计划/模考/导师/权威候选/界面 | 目标/大纲/覆盖、题库与作答、计划生成/调整/进度、模考（判分/错题本）、AI 导师、权威候选提示/解析/排序/入库/确认导入/忽略、就绪度估计，以及 Library/PreviewService 与全部前端桥接、备考计划页（目标/大纲节点/覆盖统计与写入/计划/就绪度/候选确认）、题库练习页（作答判分/错题本/新建判断题/创建模考/模考逐题作答与主观题自评/导师提问与回答展示）、覆盖来源选择器（笔记/素材/卡片可选）均有测试；新增导师引用依据校验（「[来源：标题]」必须匹配实际资料，编造引用阻断且不落产物）与本地评测夹具 | 大部分 |
| WP-09 同步 v2 | 批量打包/媒体 blob/两端 E2EE | `internal/syncbatch` 契约 + `PushV2/PullV2`（批量打包、兼容旧散装分片、幂等、篡改检测）+ `PushMediaBlobs/PullMediaBlobs`（内容寻址分块、断点续传、损坏检出、不重复上传）+ `RunSyncV2` 服务与 WebDAV 往返测试 + ShardSealer 加密适配器兼容测试 + 学习目标/题库题目/笔记碎片/信息流收藏/产物纳入同步与回填 + 断网重试故障注入测试 + 转写分段同步策略（`SyncKindTranscript`：按 note+sourceRef 只同步最新 rev、apply 校验与回填、meeting 转写成功后标记同步）；Android 侧 v2 批量客户端与 E2EE 容器已对等（WP-10 阶段） | 基本完成 |
| WP-10 Android | 录音/分享/练习/同步 v2 | D-01 已批准分阶段恢复；第一阶段完成 Kotlin 同步 v2 批量分片/媒体 blob 契约与 JVM 测试（`SyncBatchProtocol.kt`/`SyncBatchProtocolTest.kt`）；第二阶段完成判分领域逻辑（`QuestionGrader`）、练习本机持久化（`PracticeStore`，损坏失败不覆盖）、共享练习界面 `PracticeScreen`（全部/错题本、作答判分、新建判断题）与 Deck 菜单/ViewModel 接线；第三阶段完成原生会议录音（`RecordingController` MediaRecorder AAC/m4a 开始/暂停/继续/停止与短录音丢弃/退出清理、`RecordingScreen` 权限申请与录音列表/删除、`RECORD_AUDIO` 权限、Deck 菜单「会议录音…」）；第四阶段完成同步 v2 客户端对齐（`batchObjectName`/`isBatchName`/`protocol-v2.json`、`pushV2` 批量打包幂等上传、`pull` 兼容批量包与旧散装分片、`KnowFlickViewModel` 切 `pushV2`、`SyncEngineV2Test`）；第五阶段完成同步 E2EE 客户端对等（`SyncE2ee` 与 Go 同容器格式、Argon2id+AES-256-GCM、v1 兼容、旧明文透传、口令凭据与界面状态、关闭通道加密入口、跨端夹具 Go/Kotlin 双向互验）；并安全跳过桌面扩展实体分片（非 note 不误当笔记写入、不记已处理），新增 `SyncExtrasStore` 只读缓存缓存题目/信息流收藏/学习目标/产物/碎片/转写并在「同步内容（只读）」页展示（支持按类型筛选、点按展开题目选项/答案解析、收藏摘要链接、转写时间戳分段等详情，并支持对同步题目做本地判分练习）；Android 本地存储 SQLite 化：同步扩展缓存、题库练习、同步状态、冲突副本、同步配置、离线待回传队列、聊天会话、笔记权威副本已切 SQLite（旧 JSON 自动迁移 + Robolectric 测试）；另补录音前台服务（`RecordingService` microphone 前台通知，Robolectric 测试）、录音列表系统分享（FileProvider + Sharesheet）与录音转写接入（用户自配 OpenAI 兼容 `/audio/transcriptions`、转写文本原子落盘、录音屏转写按钮与结果展示、MockWebServer 夹具测试）；本机 SDK 下 `:app:assembleDebug`、`:app:testDebugUnitTest` 与共享模块 JVM 测试 501 项通过；核心卡片存储 SQLite 迁移、学习/信息流完整交互界面仍未做 | 部分（第六阶段） |
| WP-11 性能/稳定性/安全硬化 | 基准门禁/故障注入/安全/可访问性 | 跟随仓库既有门禁；新增同步 v2/媒体分块断网故障注入与重试幂等测试、提示词防编造/令牌不泄漏/路径校验安全测试、媒体存储写入/重命名/元数据失败注入测试（元数据插入失败回收孤儿文件）；可访问性逐路由自动审计（`tools/a11y_audit.js` 并入 taste gate，覆盖 26 条路由）；全量基准入口 `KF_FULL_BENCH=1` 与向量 p95 断言；WAL 写入强杀/双开与回滚探针由 go 门禁覆盖；新增数据库层 SQLITE_FULL（max_page_count）与备份写入 ENOSPC 故障注入（写入失败回滚/不丢已有数据/错误传播）及 `tools/verify_fault_injection.sh` 一键回归；文本哈希嵌入分布校准已落（1 万×1536、召回 1.000、p95 2.75ms；非语义模型分布）；真实整机断电与文件系统损坏仍待 VM 级验收，本地 e5 权重语义分布校准可选 | 部分 |
| WP-12 发布/文档/验收 | 发布清单/文档同步/Beta 验收 | IMPLEMENTATION-STATUS/POC-RESULTS/GOAL-AUDIT/AUTOMATED-ACCEPTANCE 已建，新增 `RELEASE-CHECKLIST.md`（自动门禁/可选真实验收/回滚）；阶段性 PR #106–#136 已合入 main（线性历史，`eb3a406f`）；本地自动构建 macOS arm64 DMG（14 MB，ad-hoc 签名、hdiutil verify VALID）；0.9.0-rc4 候选版版本号/CHANGELOG/正式发布说明已就绪并通过发布守卫；**2026-12-19 已打 tag `workbench-v0.9.0-rc4` 并发布 prerelease**（release workflow run 50433182413 success，附件 DMG 14,406,653 字节 + SHA256SUMS，provenance 核对通过）；签名公证未执行，真实外部凭据/真机 Beta 未验 | 大部分 |

## 2. 已实际执行并通过的门禁

- `./tools/verify_workbench.sh go`：**通过**（Wails bindings 321 Methods；备份/恢复、WAL 崩溃、双开写入、回滚探针、包体预算与懒加载守卫通过；此前一次 `TestPreviewMaterialFlowOnSeededLibrary` 偶发 SQLITE_BUSY，单测复跑 3/3 与全量复跑均通过）
- `./tools/verify_workbench.sh web`：**通过**（前端单测 + 覆盖率基线 + tsc + ESLint error=0 + 全部静态守卫，含新增场景页面与 repository 数据入口边界）
- 浏览器冒烟：**19/19 通过**。前 3 套（taste_usability_gate / workspace_ui_smoke / brain_ui_smoke）随完整门禁运行通过；其余 16 套（import_ui_smoke … desktop_interaction_smoke）单独启动 Vite 分批运行全部通过（完整门禁 all 分片在本机 10 分钟执行上限处被截停，非用例失败）
- 无障碍审计：`taste_usability_gate.mjs` 新增 `tools/a11y_audit.js` 逐路由检查（26 条路由全部通过）；本地已修复 2 处缺口并复跑通过
- 媒体存储故障注入：`go test -race ./internal/blobstore` 通过；元数据写入失败时回收孤儿文件
- 文档守卫：`check_doc_paths.py`、`check_doc_ui_phrases.py`、`check_doc_consistency.py`、`check_doc_tool_paths.py`、`check_adr_status_claims.py` 均 exit=0
- 阶段性 PR 已全部合入 main：`#106`（四场景自动验收/基础闭环）、`#107`（Android 判分+练习界面/持久化）、`#108`（无障碍逐路由审计+两处标签修复）、`#109`（媒体存储故障注入+孤儿文件清理+全量基准入口/向量 p95 断言）、`#110`（Android 原生会议录音）、`#111`（Android 同步 v2 批量客户端）、`#112`（审计/基准文档刷新）、`#113`（Android 同步 E2EE 客户端）、`#114`（Android 录音系统分享）、`#115`（Android 录音转写接入）、`#116`（SQLite FULL/备份 ENOSPC 故障注入与一键回归脚本）、`#117`（关闭同步加密入口+发布验收清单与审计刷新）、`#118`（转写分段跨端同步策略与同步契约回归脚本）、`#119`（Android 拉取安全跳过非 note 扩展实体+文档刷新）、`#120`（导师引用依据校验与本地评测夹具）、`#121`（最终审计刷新）、`#122`（Android 同步扩展实体只读缓存与页面）、`#123`（文本哈希嵌入分布校准与 runner 并发测试去抖）、`#124`（只读页展开详情）、`#125`（同步扩展缓存 SQLite）、`#126`（题库练习 SQLite）、`#127`（同步状态 SQLite）、`#128`（冲突副本 SQLite）、`#129`（同步配置 SQLite）、`#130`（离线待回传队列 SQLite）、`#131`（最终审计刷新）、`#132`（聊天会话 SQLite + Android CI Robolectric 瞬态重试）、`#133`（同步内容按类型筛选）、`#134`（笔记权威副本 SQLite）、`#135`（卡库 SQLite，全部本地存储完成 SQLite 化）、`#136`（同步题目本地判分练习）、`#140`（SQLite 写入强杀崩溃恢复注入）、`#138`（同步内容安全打开链接）、`#139`（同步题目导入本地题库）、`#141`（Android 题目写回桌面与跨端题目 payload 向量）、`#142`（数据库文件损坏检出与备份恢复注入）、`#143`（作答事件跨端同步）、`#144`（Android 作答写回桌面与跨端作答 payload 向量）、`#145`（笔记语义索引重建进度/取消面板）、`#146`（Android 接收桌面作答并入本机作答记录 + Android CI Robolectric 瞬态重试判据修正）、`#147`（任务队列诊断与失败重试面板）、`#148`（Android 同步内容保存为本地笔记）、`#149`（无障碍媒体模拟验收：系统外观跟随与减动效）、`#150`（Android 会议录音前台服务）、`#151`（Workbench 0.9.0-rc4 候选版：版本号/CHANGELOG/发布说明与发布说明 CI 触发守卫）、`#152`（0.9.0-rc4 发布证据回填、CONTEXT 四场景词条、发布矩阵不再把 TAG 清单当待发布文案）、`#153`（任务队列按模块暂停/恢复）；各 PR 必需门禁（Android build / 文档 / Workbench / 浏览器冒烟）通过（个别 Android CI 的 Robolectric/Maven 制品拉取瞬态失败经重跑通过）。未跟踪的 `.qoder/repowiki/` 与 `spark-output/` 是工作区外工具产物，未纳入提交。
- Android 本机（JDK 17 `/opt/homebrew/opt/openjdk@17` + SDK `/Users/fangshoufanji/Library/Android/sdk`）：`:app:assembleDebug`、`:app:testDebugUnitTest` 与共享四模块 `jvmTest` **502 项**通过（新增 `QuestionGraderTest`、`PracticeStoreTest`、`PracticeScreenTest`、`SyncEngineV2Test`、`SyncE2eeTest`、`AiServiceTranscribeTest`）。
- 故障注入一键回归：`./tools/verify_fault_injection.sh` 通过（媒体存储写失败、SQLite SQLITE_FULL、SQLite 写入强杀恢复、数据库文件损坏检出与备份恢复、备份 ENOSPC、同步 v2 断网重试）。
- 全量基准入口：`KF_FULL_BENCH=1 ./tools/run_benchmarks.sh` 实测通过（FTS 1 万笔记/10 万切片 p95 37ms/20.6ms；向量 10 万×1536 建索引 46.76s、查询 p95 18.13ms、召回@10=1.000；文本哈希分布 1 万×1536 召回 1.000、p95 2.75ms；阈值断言生效），详见 `POC-RESULTS.md`。
- 同步契约回归：`./tools/verify_sync_contracts.sh` 通过（syncbatch 契约 + 同步 v2 批量/媒体 blob/加密/转写分段最新版本同步/回填/安卓推上来的题目/作答事件同步）。
- AI 引用依据评测夹具：`./tools/verify_ai_grounding.sh` 通过（编造来源被识别/阻断落产物）。

## 3. 仍缺的显式需求（按优先级）

1. **外部验收自动化（按所有者委托改造）**：已新增四场景本地夹具自动验收 `TestFourScenarioAutomatedAcceptance` 与 `AUTOMATED-ACCEPTANCE.md`；真实凭据/真机保留为可选项。
2. **WP-10 Android 分阶段恢复（D-01 已批准）**：契约 parity、练习界面/持久化、原生会议录音/分享/转写接入、同步 v2 批量客户端与同步 E2EE、扩展实体只读缓存/详情/SQLite 化已落；剩余 Android 核心本地存储 SQLite 迁移、学习/信息流完整交互界面。
3. **WP-11 专项硬化**：可访问性逐路由自动审计（26 条路由）与系统外观跟随/减动效媒体模拟验收、媒体存储/备份/数据库磁盘写失败故障注入、全量基准入口（`KF_FULL_BENCH=1`，含文本哈希嵌入分布校准）已落；进程级写入强杀与数据库文件损坏（截断/中间页清零/页头写垃圾）检出与备份恢复已自动验证，真实整机断电与本地 e5 语义嵌入权重校准仍待补。
4. **WP-12 发布验收**：0.9.0-rc4 已打 tag 并发布 prerelease（run 50433182413，DMG + SHA256SUMS + provenance 核对）；剩余签名公证、真实凭据/真机 Beta 可选验收，下一版 CHANGELOG/说明继续积累。
5. 次要增强：真实 AI 输出质量评测集（引用依据评测夹具已本地可复跑；真实模型端点可选验收）。

## 4. 建议的下一轮顺序

1. WP-10 后续阶段：Android 本地存储迁 SQLite、学习/信息流完整交互界面；
2. WP-11：真实整机断电与真实文件系统损坏（VM/可断电介质）与本地 e5 语义嵌入权重校准；
3. WP-12：真实凭据/真机可选验收、版本号/发布说明与最终安装包构建校验；
4. 完成后跑完整门禁（含 19 套浏览器冒烟）并核对 main CI 全绿后再评估目标完成。
