# 系统架构设计（2026-11-29）

## 0. 这份文档拥有什么、不拥有什么

仓库里已有五份设计向文档，各管一段。**本文不做第四个权威**，只做它们之间缺的那块：
**把 182 项能力、14 个域和真实代码装进同一个分层模型，并指名每个新功能从哪里接入。**

| 文档 | 拥有 | 本文不重复的部分 |
| --- | --- | --- |
| [能力目录](CAPABILITIES.md) | 182 项编号、阶段、边界 | 能力定义 |
| [统一功能图谱](UNIFIED_CAPABILITY_MAP.md) | 14 域划分、现状等级 | 域的划分与证据 |
| [工程架构与编码设计](future-plan/04-ENGINEERING-DESIGN.md) | 代码地图、依赖方向、**编码约定**、工作流不变量 | 逐条编码规则 |
| [界面与交互方案](UI_SPEC.md) | 导航、布局、交互预算 | 交互细节 |
| [本地数据与 AI 方案](LOCAL_DATA_AND_AI.md) | 数据实体建议（Source/Note/Blob/…）、RAG 位置 | 实体建模建议 |
| **本文** | **分层模型、域→层归属、六条接缝、横切关注点、后台任务模型、UI 组装规则、成熟度属性** | — |

与 04 的关系最容易被误解，说清楚：04 的代码地图是「**现在每层入口在哪、编码守什么规矩**」；
本文是「**新东西从哪里进来、为什么 182 项不会变成 182 套代码**」。两份都有效，
编码约定以 04 为准，本文只在分层与接缝层面约束。

## 1. 「成熟」的定义：八条可验证属性

「比较成功的设计」不是形容词，是下面八条。**每条都绑定一个已存在的守卫或测试**，
破了会有人看到：

| # | 属性 | 怎么验证（已存在） |
| --- | --- | --- |
| 1 | **单一真相源**：本地 SQLite 是唯一权威；FTS/向量/**引擎**识别结果可丢弃重建，但 **OCR 人工纠错与网页快照是用户数据**，随备份迁移 | `restore_core_test.go`（空库恢复）、`PRAGMA integrity_check` 既有用例 |
| 2 | **单一命令路径**：前端业务命令只经命令表调后端，137 条全部指向真实方法。**已知例外**：系统通知走 `shell/bridge/wails.ts` 直呼 `SendSystemNotification`，不在命令表内（待登记为独立通道或纳入命令表） | `check_command_parity.py` |
| 3 | **每个新域落到指名接缝**（§4）：不存在「自带一套存储+一套网络+一套状态」的功能 | `check_capability_partition.py`（划分）+ 本文 §4 清单（评审项） |
| 4 | **数据先于功能**：schema 改动必须带幂等建表 + 老库测试 | 现有 `TestCreateMigratesLegacyLibrary`（`schema_test.go`）；**新增 schema 测试沿用 `Test*OnOldLibrary` 命名约定（该约定待首批实现落地，暂无实例）** |
| 5 | **面向用户的错误全中文**：Go 侧走 `errtext`，前端有中文兜底 | `check_go_error_messages.py`、`check_frontend_error_text.py` |
| 6 | **权限判定在后端**：前端隐藏按钮不是授权；检索先过滤后排序 | `mcp_scoped_server_test.mjs` |
| 7 | **界面状态齐全**：加载 / 空 / 成功 / 部分失败 / 失败 / 权限拒绝，六态可演示 | `taste_usability_gate.mjs` + 各冒烟 |
| 8 | **文档引用不撒谎**：路径、编号、门禁内容与仓库一致 | `check_doc_paths.py`、`check_capability_ids.py`、`check_doc_consistency.py` |

## 2. 六层架构（每一层都引用真实存在的代码）

```text
┌──────────────────────────────────────────────────────────┐
│ L6 扩展生态：MCP 服务（tools/mcp-server.mjs、            │
│    knowflick-mcp）· 未来：CLI、REST、插件沙箱            │
├──────────────────────────────────────────────────────────┤
│ L5 平台宿主（Go/Wails）：窗口·托盘·快捷键·通知·          │
│    文件·网络·外部进程（ASR/OCR）                          │
│    apps/workbench-go/main.go + internal/*（31 包）        │
├──────────────────────────────────────────────────────────┤
│ L4 数据与领域服务：SQLite（25 表 + 4 FTS 影子）· 检索融合 │
│    备份恢复 · 加密 · 凭据 · 同步（P3）                    │
│    internal/library · mail* · archive · e2ee · creds      │
├──────────────────────────────────────────────────────────┤
│ L3 契约与桥：bindings（生成）· commandTable（137）·       │
│    store.ts · mail.ts · repository.ts（桌面/浏览器选路）  │
│    apps/workbench/src/shell/**                            │
├──────────────────────────────────────────────────────────┤
│ L2 领域规则（纯 TS，无 I/O）：80 个源模块 / 96 个测试 ·  │
│    可独立单测（crossend 用例与 Kotlin 对拍）              │
│    apps/workbench/src/domain/**                           │
├──────────────────────────────────────────────────────────┤
│ L1 界面：Workspace（装配）+ 约 50 个视图组件 + 胶囊窗口   │
│    apps/workbench/src/ui/**                               │
└──────────────────────────────────────────────────────────┘
        依赖方向：只能向下引用；L2 不依赖 L1/L3；跨层传 DTO 不传组件
```

**分层纪律**（评审新功能时逐条问）：

1. 一条业务规则只能活在 L2（纯函数）或 L4（Go 服务）**之一**；两处各写一份等于两个真相；
2. L1 组件不做数据变换——要变换就下沉 L2；不做请求拼装——下沉 L3；
3. L3 不做业务判断——它只做选路（桌面/浏览器）、DTO 映射与凭据处理；
4. L4 的 HTTP/文件/进程访问只经 `internal/httpx`、`internal/media`、`internal/creds` 的既有边界；
5. 平台特有能力（托盘/通知/选目录）**必须**走宿主能力接口，浏览器模式有明确降级
   （04 已立此约，本文把它升格为接缝 S5）。

## 3. 十四域 → 层归属（每个域都有真实落点）

| 域 | 主层 | 落点（现有或规划位置） |
| --- | --- | --- |
| DM1 采集与阅读 | L4 适配器 + L1 捕捉入口 | 剪藏 `domain/clipEngine.ts` → `ingest.ts`；邮箱 `internal/mail*`；订阅；OCR/快照（P1）`internal/library` 新表 |
| DM2 写作与编辑 | L1 编辑器 + L2 规则 | `NotesView.tsx`/`NotePads.tsx` + `domain/note*.ts`（20+ 模块）；块引用（P1-4）扩 `markdownBlocks.ts`/`noteReference.ts` |
| DM3 组织与结构 | L4 + L1 | `internal/library`（notes/kb/projects 表）+ 导航与筛选（`Workspace.tsx` 装配）；属性/视图（P2）新表 |
| DM4 检索与发现 | L4 检索 + L2 规则 + L1 呈现 | `card_hybrid.go`/`note_chunk_vectors.go` + `domain/hybridSearch.ts`/`search.ts` + 搜索框与命中组件 |
| DM5 学习与记忆 | L4 事务 + L2 调度 + L1 刷卡 | 复习服务 + `review_events` 表 + `domain/review*.ts`（FSRS 跨端对拍）+ `StudyViews.tsx` |
| DM6 应用与创造 | L4 + L2 + L1 | 问答 `BrainViews.tsx` + `knowledgeChat.ts`；复盘 `reviewFacts.ts`；画像 `internal/profile`；创作 `CreativeView.tsx` |
| DM7 协作与治理 | （未来服务端） | 未开始；唯一提前的是 I09 验证过期（P2-7，落 L2/L4，无服务端） |
| DM8 发布与交付 | L4 导出（已有）+ L4/L5 发布（P2 后） | 导出 `export_service` + `markdownExport.ts`；站点表见实现方案 §2.3 |
| DM9 同步备份迁移 | L4 | 备份 `archive`/`backup*.go`/`restore_*.go`；WebDAV `internal/webdavbackup`；同步引擎（P3）新表 |
| DM10 安全隐私合规 | L4 + L1 设置 | `internal/creds`/`e2ee` + `WorkspaceSettings.tsx`「版本与隐私」 |
| DM11 开放扩展 | L6 + L4 授权 | `tools/mcp-*` + `internal/mcpgrants`（范围/审计/撤销）+ `McpGrantPanel.tsx` |
| DM12 平台宿主 | L5 + Android 第二套 | `main.go` 能力注册；`apps/android` 接新契约是 P3-5 |
| DM13 质量性能可达性 | 横切 | 门禁矩阵（19 套冒烟 + 品味门禁 + 静态守卫）+ N01/N02 性能预算 |
| DM14 本地基础 | L4/L5 底座 | `dataroot`/设置/模型配置 `embedding_service`/ASR `internal/asr` |

**读法**：一个域通常「主层 + 两侧」。判断新功能放哪，先看它改变的是**数据**（L4）、
**规则**（L2）、**呈现**（L1）还是**平台能力**（L5）——只允许一个主改动面，其余层只加薄适配。

## 4. 六条接缝：新功能只能从这里进来

「有机整合」的机制保证：**182 项能力都从这六个口进入，没有一个功能自带私有栈。**
每条接缝绑定一个已存在的守卫，接错会红：

| 接缝 | 接什么 | 怎么接 | 守卫 |
| --- | --- | --- | --- |
| **S1 存储接缝** | 新实体/新派生数据 | `internal/library/schema.go` 的 `Create` 建表 + `ensureColumn` 加列；派生数据必须标「可重建」 | `TestCreateMigratesLegacyLibrary` + 约定 `Test*OnOldLibrary`（待落地） |
| **S2 服务接缝** | 新命令/新查询 | Go 服务方法 → 重新生成 bindings → `commandTable.ts` 登记 | `check_command_parity.py`（137 条全部指向真实方法） |
| **S3 领域接缝** | 新业务规则 | `src/domain/` 新纯函数模块 + `.test.ts`；无 React、无 I/O；跨端规则加 `.crossend.test.ts` | `npm test`（936+ 用例）+ `check_clip_parity.py`（跨端样本法） |
| **S4 界面接缝** | 新视图/新状态 | 新组件文件（50 个既有组件为范本）；六态齐全；入口在 Workspace 装配 | `taste_usability_gate.mjs`（对比度/焦点/空态/六态） |
| **S5 宿主能力接缝** | 平台特有能力 | 宿主接口 + 浏览器降级（对话框返回 null、事件空退订的既有模式） | `desktop_interaction_smoke.mjs` + 浏览器冒烟 |
| **S6 适配器接缝** | 新来源/新后端/新模型 | 实现既有适配器契约：来源进 `ingest.ts`，同步后端进 P3-2 接口，模型进 `embeddingEngine.ts`/`aiChat.ts` 的提供方列表 | 各自冒烟（`import_ui_smoke` 33 项、`source_matrix_smoke` 6 种来源） |

**反例（会被否掉的接法）**：功能自己开一个 SQLite 文件；自己起一个 HTTP 端口；
在前端写权限判断；绕过命令表直接调 Wails；在组件里写业务规则副本。
这些接法过去都真实发生过代价（Rust 时代的三处对齐、中英混杂错误），守卫就是为它们立的。

## 5. 后台任务模型（先说现状，再说规则）

**现状（已核实，含反例）**：后台工作现有三类——① **渲染层 60 秒计时器**：邮件到期同步、订阅轮询、系统回顾通知（都在 `Workspace.tsx` 的 `setInterval`，需要窗口存活）；② **Go 手工同步编排**：邮件的「判定→执行→编排」三段（`mailschedule.RunDue` → `mailsync.Run` → `mailrunner.Run`）；③ **内存态长任务**：ASR 模型下载（进度只在 `asrDownloads` map，崩溃即丢）。**三段式范本只覆盖第②类**；第①类是新功能的现状负担，第③类是反面教材——
② 的分层是 `internal/mailschedule.RunDue`（到期判定，纯函数）→ `internal/mailsync.Run`（单次执行）→
`internal/mailrunner.Run`（编排：重试/间隔/停止）。**它不是通用框架，但它是范本。**

**规则：新后台负载（P1 的 OCR/索引重建、P3 的同步）复用这三段式形态，不新造框架：**

1. **判定**（纯函数，可单测）：什么该跑？输入状态表 + now，输出待办列表（对标 `RunDue`）；
2. **执行**（单次、可取消、有超时）：一次跑一个单元，返回结果与错误（对标 `Run` + `httpx` 超时纪律）；
3. **编排**（有状态）：队列、并发上限、间隔、退避、停止条件（对标 `mailrunner.Run` 的 `Config`）。

**现有反例（不要照抄）**：ASR 模型下载的进度只存在内存里的 `asrDownloads map`（`preview.go`），
进程一崩进度就没了、重开后界面只能从头再来。这正是本规则要避免的形态——新负载（OCR/索引/同步）
**必须把状态落到表里**，重启后可续跑或明确失败。

任务状态落在各自域表里（如 `ocr_texts.status`），**不建全局任务表**——
[LOCAL_DATA_AND_AI](LOCAL_DATA_AND_AI.md) 建议的 Job/Change/Tombstone 里，
Job 由各域状态行承担，Change/Tombstone 是 P3 同步的实体（实现方案 §2.2），到 P3 再建。
换来的是**每个域的任务可独立理解、独立测试**；代价是「统一任务面板」要等域多了再做
（记入后续项，不进 P1–P3）。

## 6. UI 组装与 Workspace 分解规则

**现状必须直面**：`Workspace.tsx` 已有 **3218 行**，承担路由、装配、跨页状态与大量页内逻辑；
旁边已有 50 个视图组件。它没有失控（导航与装配职责清晰），但**继续往里长会让「三入口」
变成单文件**。

**规则（从本文起生效，评审按此问）：**

1. **新页面 = 新文件**。新目的地不允许把实现写进 `Workspace.tsx`；参照 `GoalsView.tsx`/`ProjectsView.tsx`
   的接法：Workspace 只保留「路由项 + 数据获取 + 传参」，实现整体在新组件里；
2. **Workspace 的合法内容只有四类**：路由与导航状态、跨页共享状态（当前库/设置/搜索词）、
   页面装配与传参、全局快捷键与通知接线。其余一律下沉；
3. **搬迁不做大爆炸**：不一次性重写 Workspace；每次动它，只把「当前正在改的那一块」按规则 1 抽出，
   随功能 PR 走（既有 139 个测试文件是安全网）；
4. **组件间通信走 props 与既有会话层**（`noteSession.ts` 等），不引全局状态库——
   等真正出现第 4 个跨页共享状态时再评估（目前 3 个）。

## 7. 端到端走查：P1-1 OCR 的一条完整路径

用一条真实功能验证这个模型不是空转。**OCR 从用户拖入一张图到搜到图里的字**：

```text
L1  拖入图片 → 既有导入/粘贴入口
      └ 导入成功回执不等识别；附件区显示「排队中/识别中/已识别/失败」
L3  repository.ts → 命令 material_import（现有）→ 之后 ocr_status（新，S2）
L4  internal/library：素材入库（现有事务）→ ocr 入队（ocr_texts.status=queued，S1 新表）
L5  外部进程：OCR 引擎按 internal/asr 模式调用（超时/退出码纪律复用）
L4  识别完成：status=done → 写 fts_ocr_texts（影子索引，可丢弃）
L4  检索：既有检索函数并一次影子表查询，命中带 page（先过滤后排序不变）
L3  命中 DTO 加可选字段（向后兼容，旧前端忽略）
L1  搜索结果显示「附件 · 第 n 页」→ 点击 → 附件区滚动到该图
L2  纠错规则：corrected_text 非空则检索用纠错值（纯函数，单测）
L2  开关规则：OCR 关闭 → 融合跳过影子表（纯函数分支，单测）
守卫 命令表 parity（S2）· 错误中文化（errtext）· 老库建表（S1）· 新增 ocr_smoke.mjs（S4）
```

注意这条路径**没有**任何一步「新建一套状态管理 / 新建一套网络层 / 新建一套存储」——
它全部落在既有层与接缝上。这就是本文说的「有机」：**新功能是往既有骨架上长，不是接旁支。**

## 8. 五类扩展场景（改动面清单）

扩展性用「加一个 X 要动几处」来度量。本文立约如下，超出清单即为设计缺陷：

| 加一个… | 必须动 | 不该动 |
| --- | --- | --- |
| **新来源**（如 Notion 导入、公众号） | S6 适配器（ingest 契约）+ 导入向导一项 + 来源标签登记（`check_source_labels.py`） | 检索、编辑器、备份结构 |
| **新视图类型**（如时间线视图） | P2-2 视图注册表一项 + L1 渲染组件 + L2 排序/分组规则 | 属性存储、其他视图 |
| **新模型后端** | S6 提供方接入 `embeddingEngine.ts`/`aiChat.ts` + 设置预设 + 身份三元组自动携带 | 向量表结构、检索语义 |
| **新平台**（iOS/自托管/Web 强化） | S5 宿主能力实现（降级矩阵）+ 打包矩阵；**界面与领域层零改动** | L1/L2/L4 |
| **新导出格式** | J04 导出管线一项 + `check_user_facing_content.py` 文案 + 格式测试 | 库结构、编辑器 |

「界面与领域层零改动」是对「一套开发多处发布」（ADR-0002）的工程化表述：
平台差异被压在 S5 一条接缝上，其余层保持平台无关——Android 第二套也遵守同一契约
（P3-5 只做宿主与呈现）。

## 9. 边界：本文不决定的事

- 不决定 P2/P3 的表结构终稿（实现方案 §2 已给方向，规格随批触发）；
- 不引入全局状态库、依赖注入框架、微服务拆分——现有规模（31 个 Go 包 / 80 个 domain 源模块 /
  3218 行装配层）没到需要它们的阈值；触发条件：**跨页共享状态超过 5 个**，或**装配层再增长 50%**；
- 不承诺协作服务端、插件沙箱、托管站点的架构（待拍板项，见实现方案 §8）。

## 10. 复核方式

```sh
python3 tools/check_capability_partition.py   # 划分不重不漏（含本文域映射覆盖检查）
python3 tools/check_capability_ids.py         # 引用的能力编号真实存在
python3 tools/check_command_parity.py         # 命令表与 Go 方法一致
python3 tools/check_doc_paths.py              # 引用的仓库路径真实存在
```

代码侧不变：`./tools/verify_workbench.sh`。架构对不对，最终由三样东西说话：
**守卫红不红、老库测试过不过、冒烟绿不绿。**
