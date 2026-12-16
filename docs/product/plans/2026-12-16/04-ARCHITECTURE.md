# KnowFlick 系统架构与实现方案（Architecture & Design）

| 项 | 内容 |
| --- | --- |
| 文档版本 | v1.0（评审稿）· 2026-12-16 |
| 状态 | 目标架构设计；现有实现继续演进，不推翻既有数据与协议 |
| 关联 | [PRD](01-PRD-REQUIREMENTS.md) · [技术选型](03-TECH-SELECTION.md) · [实施计划](05-IMPLEMENTATION-PLAN.md) · [NFR](06-NFR-AND-ACCEPTANCE.md) |

## 1. 架构原则

1. **本地优先**：全部基础能力离线可用；网络仅供用户配置的 AI/外部来源/同步。
2. **唯一内容真相**：笔记/碎片是内容载体；转写、纪要、摘要、题目、嵌入、上下文包都是**派生层**（可重建、可取消、带版本与来源引用）。
3. **场景 = 连接器 + 模板 + 工作流**：不按场景建数据孤岛；四条场景复用同一内核与公共服务。
4. **可信可追溯**：原件与来源不丢；事实性输出有引用或标明推断；外部内容带来源/日期/许可。
5. **边做边守**：延续现有固定规则——迁移化 schema、原子写、备份轮换、升级快照、旧客户端只读容忍、凭据不进导出、零遥测。
6. **可降级**：无 AI/模型/网络/本地工具（whisper-cli、ffmpeg）时，基础编辑、检索、复习、阅读仍可用，界面如实说明。

## 2. 系统上下文与容器

```mermaid
flowchart LR
  subgraph PC["PC 桌面（macOS 现发布；Win/Linux 按 ADR 计划）"]
    UI["React + Vite 前端（workbench）"]
    BR["Wails 桥接 / 服务调用"]
    subgraph GO["Go 壳（workbench-go）"]
      LIB["Library & SQLite（notes / materials / chunks / FTS5 / embeddings）"]
      CORE["Core Services：Capture / Inbox / Templates / Learning / News / Export"]
      JOB["任务队列 & 调度器（持久化 jobs）"]
      MEDIA["媒体管线（内容寻址 / 分片 / 转码 / 配额）"]
      IDX["检索服务（FTS5 + 混合 + ANN）"]
      AI["AI 网关（用户端点 / 范围 / 引用 / 模板）"]
      CONN["连接器（剪藏 / RSS / X 官方 API / 金融源 / 邮箱）"]
      SYNC["同步 v2（分片打包 / 媒体 blob / E2EE）"]
    end
  end

  subgraph AND["Android（Kotlin/Compose + KMP；需 D-01 批准恢复）"]
    AUI["界面：笔记 / 信息流 / 练习"]
    ADATA["本地存储（SQLite 升级）"]
    ASYNC["同步客户端（Kotlin，协议 parity）"]
    AREC["原生能力：录音前台服务 / 分享 / 通知"]
  end

  subgraph EXT["外部（均需用户主动配置）"]
    AIS["用户 AI / ASR 端点"]
    FEEDS["RSS / X API / 金融公开源"]
    STORE["用户自选 WebDAV / S3 + 密文 blob"]
    MCP["外部 Agent / MCP 客户端"]
  end

  UI <--> BR <--> CORE
  CORE <--> LIB
  CORE <--> JOB
  JOB --> CONN & MEDIA & IDX & AI
  CORE <--> MEDIA & IDX & AI & SYNC
  CONN <--> FEEDS
  AI <--> AIS
  SYNC <--> STORE
  SYNC <--> ASYNC
  MCP <--> CORE
  AUI <--> ADATA <--> ASYNC
  AREC --> ADATA
```

**部署形态**：桌面单进程（Go 壳内 worker 池，不依赖外部服务）；Android 独立 App；两者通过用户自选存储的加密分片/对象同步。**不引入自有服务端。**

## 3. 逻辑模块职责

| 模块 | 职责 | 复用/新增 |
| --- | --- | --- |
| 内容内核（Content Core） | 笔记/碎片/属性/修订/标签/知识库/附件引用/回收站/历史 | 复用 `notes`、`note_revisions`、`note_properties`、`note_tags`、`kb_membership` 等，新增碎片来源属性与派生记录 |
| 捕获与收件箱（Capture & Inbox） | 多入口捕获（URL/一句话/选段/截图/分享/离线队列）、来源元数据、快照、去重、保存意图 | 复用 `materials`/剪藏引擎/剪藏规则表；新增捕获管线 |
| 连接器框架（Connectors） | 统一 `SourceConnector` 适配器：凭据引用、游标、拉取、规范化、去重、限速状态 | 复用订阅表/邮件/GitHub/Bilibili 嗅探思路；新增 RSS/X/金融适配器 |
| 任务队列（Jobs） | 持久化任务、优先级、并发上限、退避、取消/重试/恢复、进度事件、按模块暂停 | 新增（拟 `internal/taskqueue` 及 jobs 表） |
| 媒体管线（Media） | 内容寻址 blob、分片/流式、转码、缩略图、配额/GC、完整性校验 | 扩展 `internal/media`（保持 `media/<kind>/` 路径契约与上限校验） |
| 索引与检索（Search） | 增量 FTS、切片、嵌入任务、混合召回、ANN、按范围先过滤、重建/取消 | 扩展 `internal/library` 向量/分块实现；新增 ANN 适配层 |
| AI 网关（AI Gateway） | 端点调用、范围校验、发送前摘要、模板提示、分段摘要/合并、引用校验、脱敏、降级 | 扩展 `chat_service.go`/`aiChat.ts`；新增编排与引用解析 |
| 学习域（Learning） | 学习目标、大纲树、覆盖映射、题库、作答、模考、计划、掌握度/就绪度、AI 导师 | 新增领域与表；复用卡片/FSRS/测验与 `learningPlan` 概念 |
| 信息流域（Feed） | 源状态、轻量条目、已读/收藏/稍后读、规则、摘要、提升为碎片 | 扩展订阅；新增 `feed_items`/`feed_state` |
| 会议域（Meeting） | 会议笔记录、转写分段、纪要模板/产物、附件聚合、选区 AI | 复用笔记/附件/转写服务；新增结构化分段与模板 |
| 同步 v2 | 分片批量打包、媒体 blob 通道、E2EE 两端一致、冲突/墓碑、设备管理 | 扩展现有 `sync_engine.go` 与 `SyncEngine.kt` |
| 导出与 Agent | Markdown/zip 笔记包、完整备份、上下文包/技能包、MCP 只读授权 | 扩展 `export_service.go`/`markdownExport.ts`/MCP |
| 模块与设置 | 模块启停与数据保留、设置分组、连接器真实状态、容量面板 | 扩展现有模块配置与设置页 |

## 4. 数据模型（逻辑实体与关系）

> 既有表（`notes`、`note_revisions`、`note_chunks`、`note_chunk_embeddings`、`card_embeddings`、`materials`、`subscriptions`、`artifacts` 等）保持兼容；以下为**逻辑实体**，表名在详细设计中确定，全部走迁移化 schema 与升级快照。

| 实体 | 关键字段 | 说明 |
| --- | --- | --- |
| Note | id、title、body_md、notebook、tags、pinned/favorite/archived、source_material_id、revision、edited_at | 已有 `notes`；作为笔记/碎片统一载体 |
| FragmentMeta（属性） | note_id、source_url、site、author、captured_at、kind（link/excerpt/screenshot/idea/av_timestamp）、intent、status、snapshot_ref | 可落为结构化属性（复用 note_properties 或专用表）；来源与保存意图 |
| Attachment | id、note_id、kind（audio/image/document/ink）、media_path、sha256、mime、bytes、duration_ms | 内容寻址；引用一处存储多处引用 |
| MediaBlob | sha256、kind、bytes、mime、ref_count、created_at | 去重与配额计量的真相 |
| TranscriptSegment | id、source_attachment、start_ms、end_ms、text、lang、speaker?、model、rev | 会议/音视频转写派生 |
| Artifact（派生产物） | id、note_id/source_ref、type（minutes/summary/context_pack/outline…）、template、content_md、model、generated_at、based_on、status | 复用现有产物概念；带来源快照版本 |
| 会议扩展 | meeting_note（note_id、template_set、minutes_refs） | 会议模板关联的转写/纪要/附件 |
| LearningGoal | id、exam_name、subjects[]、exam_date、target、syllabus_version、syllabus_source | 学习目标 |
| SyllabusNode | id、goal_id、parent_id、subject、title、weight、required、source_ref、version、status | 大纲/知识点树 |
| Coverage | id、node_id、note_id/card_id/material_id、state（missing/saved/extracted/learned/practiced/mastered/due） | 覆盖映射 |
| Question | id、type（single/multi/judge/case…）、stem、options、answer、explanation、difficulty、node_ids、source（past_exam/licensed/user/ai_generated）、verified、stats | 题库 |
| Attempt | id、question_id、started_at、duration_ms、response、correct、mode（drill/mock/review） | 不可变作答事件 |
| MockExam | id、blueprint、question_ids、limit_ms、score、submitted_at | 模考 |
| StudyPlan | id、goal_id、phases、daily_quota、adjust_log | 计划；调整有记录、不改历史 |
| DailyTask | id、plan_id、day、type（learn/practice/review）、refs、status | 每日任务 |
| FeedSource | id、type（rss/x/finance）、credential_ref、interval、filters、retention、enabled、last_status、last_success_at | 订阅源扩展 |
| FeedItem | id、source_id、guid/url_normalized、title、summary、author、published_at、fetched_at、content_hash、state（unread/read/saved/archived） | 轻量条目；不默认全量入库 |
| Job | id、kind、priority、payload、state、attempts、next_run_at、lease_until、error、idempotency_key、progress | 持久化任务 |
| SyncState / Conflict / Snapshot | 沿用现有同步状态/冲突/快照；新增 blob 清单与校验 | 同步 v2 |

**迁移与兼容**：新增表/列只追加、提供回填；不破坏旧 `cards.json`/`settings.json`/`.kfbackup`/旧分片读取；旧客户端看到未知实体/字段保持只读容忍。

## 5. 关键流程设计

### 5.1 碎片捕获（FR-CAP / FR-FRG）

1. 入口收到用户输入（URL/选段/截图/一句话/分享）→ **先本地落库**为碎片（含捕获时间、来源、保存意图，状态 pending）。
2. 同事务写入任务队列 `fetch_metadata`（按规范化 URL/内容哈希判重，已有则合并批注）。
3. Worker：安全校验（仅 http/https、拒绝 `user:pass@`、不绕过访问控制）→ 抓取/抽取/快照/缩略图 → 内容写入媒体与文本 → 建增量索引 → 状态 ready。
4. 失败：保留用户输入，标记失败原因与重试入口；可在收件箱手动补正文。
5. 用户或 AI 后续：加标签/归类（AI 只建议）、加入知识库、生成卡/题/上下文包。

### 5.2 新闻信息流（FR-NWS）

1. 调度器按源 `interval`、退避与限速生成 `poll_feed` 任务。
2. Connector 用游标（since id/ETag/Last-Modified）+ 凭据引用拉取 → 规范化 → 按 GUID/链接/内容哈希去重 → 只存轻量条目（全文/快照按需）。
3. 规则（关键词/来源白名单）只产生建议/候选；用户收藏/稍后读提升为碎片并触发 5.1 的补全（不重复抓取）。
4. 每日/每周摘要任务分批生成带引用的摘要产物，可转笔记。
5. 源状态（未连接/授权过期/部分失败/上次成功）显示在设置与信息流；凭据只存在独立凭据库。

### 5.3 会议录音 → 转写 → 纪要（FR-MTG）

1. 录音按分片（如 1–5 分钟/片）流式写入媒体库（先落盘、可续录/恢复，UI 显示保存状态）。
2. 每片入 `transcribe` 任务（优先级高于后台嵌入）→ 分段转写（带 start_ms/end_ms/lang）→ 写 TranscriptSegment（派生，可重转写）；内存只保留当前片。
3. 纪要任务：读取转写 + 用户选择的时间段/附件（OCR/文档解析文本）→ 分批摘要/合并 → 按模板生成产物（带模型/模板/时间段/附件引用），用户可编辑/重生成。
4. 同一篇笔记展示 音频（分片播放）、转写（可跳时间点）、纪要（可编辑）、附件。
5. 选区 AI：在正文选中段落/转写时间段 → 生成分析/补充 → 作为引用块/旁注插入，记录来源锚点，可撤销。
6. 导出：笔记包 zip（Markdown + 媒体）；分享走系统分享/后续可选链接模块。

### 5.4 检索与 AI 协助（FR-FRG / FR-AI）

1. 查询理解：关键词/自然语言 → 先确定**范围**（知识库/来源/时间/类型）→ FTS + 过滤 +（可选）向量 ANN → RRF/重排 → 候选片段。
2. 对话式找知识：AI 澄清约束 → 生成检索词 → 检索候选 → 生成 3–5 推荐（理由 + 可复用要点 + 引用回片段）→ 用户挑/否定/细化 → 反馈记录。
3. 上下文包：选中碎片 → 组装 Markdown/结构化包（摘录、来源、日期、版本、许可、用法）→ 导出或保存产物；MCP 只读授权按项目范围提供实时查询。
4. 引用校验：每条事实性断言必须绑定 `sourceId + 片段/时间段/附件定位`；无依据标为推断；资料不足直接说明缺口。
5. 成本与失败：分段/批处理、可取消、失败重试与部分结果保留；无模型时退化为全文检索界面。

### 5.5 学习备考（FR-LRN）

1. 目标与大纲：导入/选择大纲（官方来源优先，标注版本/日期）→ 生成知识点树（草案可改）。
2. 覆盖诊断：把已存笔记/卡片/材料映射到节点（AI 建议 + 用户确认）→ 覆盖/缺口报告（引用来源）。
3. 权威扩展：对缺口节点生成检索意图（带来源白名单/用户配置）→ 候选列表（机构/日期/权威等级/许可）→ 用户批量确认 → 导入为笔记/素材（快照 + 出处）。
4. 计划：考试日期倒排 → 阶段与每日任务（学/练/复习），结合 FSRS 到期与掌握度手动或按规则调整（日志保留）。
5. 练习：按节点/弱项组卷 → Attempt 记录 → 错题本；模考按蓝图与限时；主观题采分点/自评。
6. 就绪度：覆盖率 × 掌握度 × 权重 × 模考趋势（明确估计值，不保证通过）。
7. AI 导师：限定范围问答/解析错题，引用来源或标注推断；资料不足建议扩展而非编造。

### 5.6 同步 v2（FR-SYN）

- **记录分片**：沿用以实体为单位的分片命名与冲突/墓碑语义；新增打包提交（多个小碎片合并为一个上传对象 + 清单）与压缩，减少 WebDAV 请求数。
- **媒体 blob 通道**：按 SHA-256 内容寻址；分块上传/下载，可断点续传；每块校验和；先传 blob 清单再提交引用；服务端已有同哈希对象则跳过。
- **E2EE**：沿用口令加密（当前 Go 侧 `SealAdapterWithCounter` 与 `sync_service.go` 的 passphrase 分支，ADR-0043）；Android 侧实现同一格式与 KDF，跨端互通测试；忘记口令明确不可恢复。
- **冲突**：笔记/学习数据冲突保留双版本与冲突副本；录音追加分片避免整文件冲突；删除走墓碑并明确保留期。
- **旧客户端**：未知类型/字段忽略但保留，不破坏回写；同步协议版本协商。

## 6. 接口与契约要点

- **前端 ↔ Go 壳**：继续通过 `PreviewService` 的服务方法（Wails bindings）暴露能力；新能力按领域拆服务（如 CaptureService、FeedService、StudyService、TaskQueueService、SearchService），保持 `generation` 守卫（库切换后拒绝旧调用）与中文可执行错误文案。
- **DTO/错误**：不返回凭据；错误不包含密钥或外部原文（沿用 `redactSecrets` / `RedactSecrets`）；后台任务状态用事件推送 + 可轮询快照，避免前端轮询数据库。
- **跨端契约**：`cards.json` / `settings.json` 结构兼容继续保留；同步分片/加密格式版本化；Kotlin 与 Go 的协议/判据 parity 测试新增扩展项（学习、题库、blob 清单）。
- **AI 输出契约**：结构化 JSON（模板/产物/推荐）需带引用字段；解析失败时降级为可读文本并标记「未结构化」，不丢原件。
- **连接器契约**：凭据引用（credential id）、游标、限速状态、错误分类（未授权/限流/网络/解析失败）统一，供设置与信息流展示真实状态。

## 7. 安全、隐私与威胁模型

| 威胁 | 场景 | 缓解 |
| --- | --- | --- |
| 凭据泄露 | AI Key、X API、邮箱、WebDAV 密码进入导出/日志/错误 | 独立凭据存储（现有 creds 机制）；导出/错误/日志脱敏；负向测试与数据出口清单 |
| 提示注入 | 网页/邮件/新闻/转写内容诱导模型越权或泄露 | 外部内容显式视为数据；系统提示隔离；不向模型提供超出范围的资料；工具/写入需显式授权 |
| 路径穿越/恶意附件 | 附件路径、文档解析 | 仅允许 `media/<kind>/<file>` 白名单；不信任文件名；大小与类型上限；子进程参数校验 |
| 越权抓取/版权 | 剪藏、订阅、内容扩展 | 仅用户授权来源与公开接口；不绕过登录/付费墙；保留来源与许可；候选人工确认 |
| E2EE 误承诺 | 用户误解云端加密状态 | 界面如实说明口令语义与不可恢复；无口令时明确状态；Android 对等实现验证后再宣称支持 |
| 数据损坏/丢失 | 崩溃、磁盘满、同步冲突 | 原子写、事务、升级快照、备份轮换、故障注入与恢复演练、冲突保留 |
| 遥测/隐私 | 行为分析 | 零第三方遥测；统计仅本地；用户主动导出；发送前范围可见 |

## 8. 性能、资源与稳定性设计要点

- **存储**：内容寻址去重；媒体分片/转码；派生可清理；配额/容量面板；SQLite 批量事务、读写连接分离、定期维护/增量 vacuum；避免长事务。
- **索引**：增量 FTS、分块；向量 ANN 或 FTS 预过滤；嵌入任务批量化、限流、可取消、可重建。
- **任务队列**：并发默认 1–2；用户操作优先；指数退避与超时；进度/取消；死信记录；单任务内存上限。
- **前端**：拆包/懒加载/虚拟列表；避免全局高频重渲染；事件驱动代替轮询；bundle 预算门禁。
- **降级路径**：无模型→FTS；无 whisper-cli/ffmpeg→保留音频并提示安装/引导；无网络→本地队列；外部源失败→保持上次成功内容并显示状态。
- **诊断**：本地崩溃报告（已有 `crash_report.go`）、任务/同步状态可导出诊断包（不含凭据与正文原文）。

## 9. 拟议的代码落点（方向，不代表最终路径）

- Go 壳新增领域服务/包：任务队列与调度、媒体分片与转码、连接器框架（RSS/X/金融）、学习域服务、信息流服务、AI 编排/引用、同步 v2 打包与 blob 通道（内部包名以详细设计为准）。
- 前端：把 `apps/workbench/src/ui/workspace/Workspace.tsx` 的导航/工作面/状态拆分为 feature 模块；新增页面沿用现有设计令牌与无障碍规范；不新增一级导航目的地。
- Android（若获批）：在现有 KMP 分层内扩展题库/学习同步数据、SQLite 存储迁移、前台录音服务与分享入口；保持与 Go 端协议 parity 测试。
- 文档：所有决策同步更新 `docs/adr/`、`CONTEXT.md`（新领域语言）、`docs/product/CAPABILITIES.md`（阶段标记）与数据出口清单。

## 10. 变更记录

| 版本 | 日期 | 变更 |
| --- | --- | --- |
| v1.0 | 2026-12-16 | 首次给出四场景统一架构、数据实体、关键流程、同步 v2 与安全设计 |
