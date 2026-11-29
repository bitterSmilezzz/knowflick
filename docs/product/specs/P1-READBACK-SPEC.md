# P1「读回来」功能规格（2026-11-29）

本规格覆盖 [功能点层](../FEATURE_POINTS.md) P1 批次的 6 个 WP / 24 个功能点。
**按规格分层标准，这份规格是 P1-1 合并的前置条件**；文中每个 WP 都给出入口、主流程、
全部状态、数据契约（真实表与命令）、明确不做的边界、可执行的验收清单。

通用约束（六个 WP 共用，各节不重复）：

- **派生数据可丢弃**：OCR 文本、快照、附件索引都是派生层——删除后可重建，**原件永远不动**（C07）；
- **错误全中文 + 下一步**：走 `internal/errtext` 的 `Wrap`，守卫 `check_go_error_messages.py` 会拦；
- **后台执行有进度、可取消**：统一走「后台任务模型」（见 [系统设计](../SYSTEM_DESIGN.md) §6），不各写一套轮询；
- **失败不阻塞主链路**：识别/解析/渲染失败时，导入与编辑照常完成，失败项单独列出。

## 1. P1-1 OCR 流水线（P1-1.1 ~ P1-1.6）

**用户故事**：我拍了一张白板照片 / 收到一份扫描合同，拖进来之后，里面的字能被搜到、能复制，
识别错了能改，而且这一刻网络是断的也能用。

### 交互规格

- **入口 1（自动）**：图片或 PDF 导入 / 粘贴 / 拖放时，入库成功后自动入队识别。导入回执**不等**识别，
  状态在素材详情的附件区显示：`排队中 → 识别中（页 n/总页）→ 已识别 / 失败`。
- **入口 2（手动）**：附件区每张图片/每份 PDF 有「重新识别」；识别完成后有「查看识别文本」抽屉——
  左原图右文本，逐页对应，文本可直接编辑（P1-1.3）。
- **入口 3（设置）**：设置 → AI 与识别：总开关（默认开）、提供方（默认「本机内置」，不出现云端选项）、
  「对已有附件补识别」按钮（带进度与取消）。
- **失败态**：失败原因中文化（如「识别服务未就绪：先在设置里完成模型下载」——模式对齐 ASR 面板
  `AsrModelPanel.tsx` 的既有文案风格）。失败**不影响导入与编辑**，条目上显示「未识别」徽标 + 重试按钮。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS ocr_texts (
  entity_kind TEXT NOT NULL,        -- material|attachment（先只做 material 附件）
  entity_id TEXT NOT NULL,
  page INTEGER NOT NULL,            -- 单页图片固定 1
  text TEXT NOT NULL,               -- 人工纠错后存 corrected_text，见下
  corrected_text TEXT,              -- 非空时检索用 corrected_text，否则用 text
  provider TEXT NOT NULL,
  confidence REAL,
  status TEXT NOT NULL,             -- queued|running|done|failed
  error TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (entity_kind, entity_id, page)
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_ocr_texts USING fts5(
  entity_id UNINDEXED, page UNINDEXED, text, tokenize = 'unicode61 remove_diacritics 2'
);
```

- **检索融合**：`note_search_chunks` 与素材检索的结果并集里加入 OCR 命中——实现上在 Go 检索入口
  `internal/library` 的检索函数后并一次 `fts_ocr_texts` 查询（命中带 `page`），**不改前端检索协议**，
  命中结构体加可选字段。前端 `EntryInspector.tsx` / 搜索结果组件显示「附件 · 第 n 页」。
- **命令**（进 `commandTable.ts`，触发 `check_command_parity.py`）：`ocr_status`（查附件识别状态）、
  `ocr_retry`（单条重试）、`ocr_recover_text`（保存人工纠错）、`ocr_backfill`（补识别，带 limit）。
- **提供方**：内置本地引擎，以**外部进程**方式调用（模式对齐 `internal/asr` 对 `afconvert`/whisper 的用法），
  进程退出码与超时处理复用 `httpx` 的超时纪律。**不内置任何云端 OCR**。

### 边界（明确不做）

- 不做表格结构还原、手写体承诺、公式识别；不做云端 OCR；不把置信度当「准确率」展示；
- 不做实时取景识别（那是 A15 的后续增强）；识别文本**不回写**进正文（保持原件/派生分离）。

### 验收清单（全部可执行）

1. `TestOcrPipelineOnSeededLibrary`：夹具库上跑「入队→完成→可检索→纠错→检索用纠错值」全链路；
2. `TestOcrFailureDoesNotBlockImport`：引擎不可用时导入仍成功，状态为 failed 且错误中文化；
3. `TestOcrDisabledFallsBackToFullText`：开关关闭后检索不出现 OCR 命中也不报错；
4. 冒烟：`ocr_smoke.mjs`（新增）——导入含文字图片 → 等待识别完成 → 搜图内文字 → 命中并打开 → 纠错 → 再搜命中新值；
5. 老库：`TestOcrTablesAppearOnOldLibrary`——`ensureColumn`/建表幂等，旧数据不变（守卫口径同 §2.1）。

## 2. P1-2 网页快照（P1-2.1 ~ P1-2.4）

**用户故事**：我剪藏了一篇会改版 / 会消失的网页。三个月后点开，看到的必须是**当时**那份，
而不是 404 或者被改过的版本。

### 交互规格

- **自动**：剪藏成功（`ingest.ts` 既有链路）即存快照，回执文案追加一行「已保存网页快照」；
  抓取正文失败时走既有「手动粘贴」出口，但条目会标「来源不可复核」（P1-2.3）——**不冒充成功**。
- **查看**：素材详情新增「快照」标签页：正文快照（只读渲染）+ 抓取时间 + 与当前在线版本「对比」入口
  （后续增强，首批只做只读快照）。
- **清理**：设置 → 存储：快照占用量、按来源删除；删除前显示「将释放 X MB，不影响笔记正文」（P1-2.4）。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS source_snapshots (
  source_id TEXT NOT NULL,          -- materials.id
  captured_at INTEGER NOT NULL,
  content_hash TEXT NOT NULL,       -- 与去重口径一致
  html_path TEXT NOT NULL,          -- 落盘文件，不进库（大正文走文件，库里只存路径）
  text_path TEXT,                   -- 提取文本（供检索）
  PRIMARY KEY (source_id, captured_at)
);
```

- 落盘位置沿用媒体目录纪律（`internal/media` 的路径边界）；检索复用 P1-3 的附件文本索引通道
  （快照文本按「附件」注册，不另起一套 fts）。
- 命令：`snapshot_save`（剪藏后内部调用）、`snapshot_open`（读回）、`snapshot_delete`。

### 边界

- 不做整站归档、不做 JS 执行后的渲染快照（SPA 页面如实记录「快照可能不完整」）；
- 不做自动定时重抓（那是订阅的事，A13）；登录墙内容遵守 A02 的「不绕过访问控制」。

### 验收清单

1. `TestSnapshotRoundTripOnSeededLibrary`：剪藏 → 快照落盘 → 删除在线不可达 → 仍能读回文本；
2. `TestSnapshotDeleteKeepsNote`：删快照后笔记正文与引用完好，容量统计下降；
3. 冒烟：`snapshot_smoke.mjs`——剪藏真实页面 → 断网（服务拦截）→ 查看快照内容仍在。

## 3. P1-3 附件全文索引（P1-3.1 ~ P1-3.4）

**用户故事**：我导入了几十份 PDF 和 Word，找「那笔 2024 年的预算数字」时，能直接搜到**在哪个文件的哪一页**。

### 交互与数据

- 解析**沿用前端既有 `documentParser.ts`**（DOCX/PPTX 解析已是纯 TS、有测试）：解析出的纯文本按
  `index_attachment` 命令入库；PDF 文本层用同一命令（PDF 解析新加 TS 侧轻量实现，或走 OCR 通道的「文本层直读」分支）。

```sql
CREATE TABLE IF NOT EXISTS attachment_texts (
  material_id TEXT NOT NULL,
  relative_path TEXT NOT NULL,      -- media 内相对路径，与附件引用一致
  page INTEGER NOT NULL,            -- 非分页文档固定 1
  text TEXT NOT NULL,
  parser TEXT NOT NULL,             -- pdf-textlayer|docx|pptx|xlsx|snapshot
  content_revision INTEGER NOT NULL,-- 随素材修订，过期即重建
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (material_id, relative_path, page)
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_attachment_texts USING fts5(
  material_id UNINDEXED, page UNINDEXED, text, tokenize = 'unicode61 remove_diacritics 2'
);
```

- **过期与重建**（P1-3.4）：`content_revision` 与素材修订比对，不一致即重建——复用块向量的既有过期纪律
  （`note_chunk_vectors.go` 同模式）；「重建全部」入口带进度、可取消。
- **检索**：与 OCR 同一条融合通道，命中带页码；打开素材时附件区**滚动到对应页**（P1-3.3）。

### 边界

- 不解析公式/宏/批注；XLSX 只索引单元格文本，不索引公式计算结果；加密 PDF 走失败清单并提示密码；
- 大文件限制沿用导入上限，超限明确报错而不是静默跳过。

### 验收清单

1. `TestAttachmentIndexOnSeededLibrary`：DOCX/PDF 导入 → 可搜 → 命中带页码 → 修订后过期重建；
2. `TestAttachmentIndexRebuildIsIdempotent`：重建两遍结果一致，删除素材后索引行消失；
3. 冒烟：`attachment_search_smoke.mjs`——导入带已知句子的 PDF → 全局搜索 → 命中显示「第 n 页」→ 打开定位。

## 4. P1-4 块引用与嵌入（P1-4.1 ~ P1-4.5）

**用户故事**：我在 A 笔记里写了结论，B 笔记里想引用**那一段**（不是整篇）；以后我改了 A 的那段，
B 里的引用要么跟着对，要么明确告诉我它变了——**绝不能悄悄指到别处**。

### 设计决定（承实现方案 §2.5）

- 块身份 = `hash(归一化块文本)` 短前缀；引用形态沿用 **`noteReference.ts` 的 URL 体系**
  （`knowflick://note/<id>?fp=<blockhash>`），**不新建表**——引用就存在正文里，与既有引用/指纹机制同构；
- 「回落匹配」：按 hash 找不到时，用保存的原文快照在**相邻两块**内做相似匹配；命中 → 自动重绑 + 提示；
  不命中 → 标「已失效」并展示保存的原文快照。两条路都必须说话，禁止静默。

### 交互规格

- **复制引用**：编辑器选中一段 → 浮动菜单「复制块引用」；粘贴进另一篇正文时由粘贴管线转成引用块
  （复用附件引用插入的既有管线 `noteAttachmentInsert.ts` 同层）；
- **渲染**：引用块显示「来源笔记标题 + 块摘录 + 状态」；悬浮预览复用 `NoteSearchPreview.tsx` 的浮层；
- **嵌入**：引用块可切换「嵌入模式」——正文里直接渲染源块当前内容（只读）；源笔记删除后显示占位与快照；
- **审计面板**：复用 `ReferenceAuditPanel.tsx`，块引用进入同一审计清单（失效/已修改可批量查看）。

### 数据与契约

- 无新表。解析在 `domain/markdownBlocks.ts`（已有块切分）扩展「块 hash」；引用解析扩展 `noteReference.ts`；
- 命令：`resolve_block_reference`（返回当前内容 + 状态 ok/modified/missing + 建议重绑目标）。

### 边界

- 不做跨库引用（C09 之前）；不做引用的循环检测告警（嵌入链 A→B→A 渲染一层后截断并提示）；
- 不做块级权限（单用户）；嵌入不做双向编辑（源块只在源笔记里改）。

### 验收清单

1. `TestBlockHashStableAcrossRechunk`：同一文本不同分块参数 → 同一 hash；
2. `TestBlockReferenceSurvivesEditBeforeIt`：前面插入段落（序号全变）→ 引用仍指原段；
3. `TestBlockReferenceRewrittenReportsModified`：整段改写 → 状态 modified，重绑后指向新块；
4. `TestBlockReferenceMissingShowsSnapshot`：整段删除 → 状态 missing，显示保存的快照；
5. 冒烟：`block_reference_smoke.mjs`——建两篇 → 复制引用 → 悬浮预览 → 嵌入 → 改源块 → 面板出现「已修改」。

## 5. P1-5 表格公式（P1-5.1 ~ P1-5.4）

**用户故事**：我在笔记里维护一张小表（书单 / 开销 / 训练记录），想让「合计」「平均」自动算，
改一个数全列更新——但我不需要 Excel。

### 交互与实现

- **统计行**：表格底部开关；数值列可选聚合函数；日期列给「最早/最晚」；文本列只给计数；
- **单元格公式**：第一行输入 `=sum(价格)` / `=avg(评分) * 2`；列名支持中文；公式存原文字符串，
  **渲染时求值，不落计算结果**（改公式或数据即时反映，无重算迁移问题）；
- **求值器**：`domain/tableOps.ts`（已有行列操作）扩展纯函数 `evalFormula`——无 I/O、可独立测试；
  只支持算术 + 聚合 + 列引用；递归/循环引用直接判错；
- **错误显示**：错误写在单元格内（红字 + 具体原因，如「未知列：价格s」），导出 Markdown 时公式保留原文。

### 边界

- **不做**：跨表引用、单元格间依赖图、条件函数（IF/LOOKUP）、宏、合并单元格的公式语义；
- 求值不进沙箱进程（纯算术解析器，无 eval）；不引入第三方公式引擎。

### 验收清单

1. `testTableFormulaAggregates`：sum/avg/count/min/max 在中英文列名上正确；
2. `testTableFormulaErrorsAreSpecific`：循环引用、除零、未知列各自有中文错误；
3. `testTableFormulaSurvivesRoundTrip`：导出 Markdown 再导入，公式原文保留；
4. 冒烟：`table_formula_smoke.mjs`——建表 → 写公式 → 改数据 → 结果更新 → 导出再导入公式仍在。

## 6. P1-6 LaTeX 与 Mermaid（P1-6.1 ~ P1-6.4）

**用户故事**：我写学习笔记要贴公式，写设计笔记要贴流程图。渲染出来能看；渲染不了时我能看到源码和原因，
笔记照样保存。

### 交互与实现

- **KaTeX**（本地 npm 依赖，无网络请求）：`$...$` / `$$...$$` / `\[...\]` 三种定界；编号公式用 `\tag`；
- **Mermaid**（本地 npm 依赖，`securityLevel: strict`——禁点击回调与 JS）：` ```mermaid ` 代码块渲染；
- **降级**：解析失败 → 原样显示源码 + 块尾一行错误说明（哪种语法错了）；**保存永不因渲染失败受阻**；
- **性能预算**：单篇渲染节点数超上限（公式 200 / 图 20）→ 超出部分显示源码，首屏不卡（对应 N02）；
- 渲染在 `MarkdownRenderer.tsx`（已有渲染器）内扩展，新渲染分支必须有 `MarkdownRenderer.test.tsx` 用例。

### 边界

- 不做公式编辑器 UI（所见即所得拖符号）；不做 chemfig 等专业包；Mermaid 不做主题自定义（跟令牌走）；
- 不把渲染结果写回正文（正文永远是源码，导出 Markdown 完整保留）。

### 验收清单

1. `MarkdownRenderer.test.tsx`：三种定界渲染、编号、失败降级、节点上限降级，各有用例；
2. 断网用例：`npm run dev` 下断网渲染结果一致（本地依赖零请求）；
3. 冒烟：`formula_diagram_smoke.mjs`——写公式与流程图 → 渲染 → 改源码即更新 → 写坏语法 → 显示源码与原因 → 保存成功。

## 7. 交付顺序与依赖（批内）

```
P1-4 块身份 ──┐（最先：它定块 hash 的形态，P1-3 的「附件定位」也要用）
              ├──→ P1-3 附件索引 ──→ P1-1 OCR（复用同一条融合与页码通道）
P1-6 渲染 ────┤（独立，可并行）
P1-5 表格 ────┘（独立，可并行）
P1-2 快照 ──────→ 依赖 P1-3 的文本注册通道
```

建议实现顺序：**P1-4 → P1-3 → P1-6 → P1-5 → P1-1 → P1-2**。P1-4 最先是因为块 hash 的形态
会被后面两类「页码定位」复用；P1-2 最后是因为它依赖 P1-3 建好的文本注册方式。

