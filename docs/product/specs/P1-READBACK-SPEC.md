# P1「读回来」功能规格（2026-11-29）

本规格覆盖 [功能点层](../FEATURE_POINTS.md) P1 批次的 6 个 WP / 27 个功能点。
**按规格分层标准，这份规格是 P1-1 合并的前置条件**；文中每个 WP 都给出入口、主流程、
全部状态、数据契约（真实表与命令）、明确不做的边界、可执行的验收清单。

通用约束（六个 WP 共用，各节不重复）：

- **派生数据分两档**：附件索引（解析结果）可删可重建；但 **OCR 的人工纠错（`corrected_text`）与网页快照是用户数据**——纠错是用户亲手改的，快照在原页改版后无法再生。两者**不进「可清理」列表**，随备份迁移，删除只能由用户逐条确认；
- **错误全中文 + 下一步**：走 `internal/errtext` 的 `Wrap`，守卫 `check_go_error_messages.py` 会拦；
- **后台执行有进度、可取消**：统一走「后台任务模型」（见 [系统设计](../SYSTEM_DESIGN.md) §5），不各写一套轮询；
- **失败不阻塞主链路**：识别/解析/渲染失败时，导入与编辑照常完成，失败项单独列出。

## 1. P1-1 OCR 流水线（P1-1.1 ~ P1-1.6）

**用户故事**：我拍了一张白板照片 / 收到一份扫描合同，拖进来之后，里面的字能被搜到、能复制，
识别错了能改，而且这一刻网络是断的也能用。

### 交互规格

- **入口 1（自动）**：图片导入 / 粘贴 / 拖放时，入库成功后自动入队识别（`domain/ocrQueue.ts` 的
  `shouldAutoEnqueueOCR`：需在桌面壳、素材确实落了附件文件、且模块开着）。导入回执**不等**识别，
  入队失败只写日志，不阻塞导入。状态在素材详情的附件区显示：`排队中 → 识别中（页 n/总页）→ 已识别 / 失败`。
  **PDF 不自动入队**：导入一份 PDF 时只入队第 1 页；其余页由入口 3 的批量补识别逐页补上
  （权限与「一次入队多少页」的预算：见下）。
- **入口 2（手动）**：附件区每张图片/每份 PDF 有「重新识别」；识别完成后有「查看识别文本」抽屉——
  左原图右文本，逐页对应，文本可直接编辑（P1-1.3）。
- **入口 3（设置）**：在设置的「功能模块与官方插件」中切换「本地图片文字识别」（`official-image-ocr`），默认开启。
  识别固定使用本机引擎。同一区域下方有「对已有附件补识别」面板（`OCRBackfillPanel.tsx`）：
  给库里已有的**素材附件**（图片与 PDF）逐页补入队列并跑完，按批推进、可停止。
  **笔记内粘贴的图片不在这个面板里**（在笔记编辑器的附件识别里补）；关闭模块时面板说明去哪开，
  不给点了没反应的按钮。面板文案与范围一致，不写成「库里所有图片」。
- **关闭后的行为**：暂停识别队列，拒绝新增任务与执行请求，检索继续使用普通全文索引。
  队列、识别结果和人工纠错均保留，重新开启后可继续处理与检索。
  设置文件读取失败时，搜索仍可使用普通全文索引，识别执行会显示设置读取错误。
- **失败态**：失败原因中文化（如「识别服务未就绪：先在设置里完成模型下载」——模式对齐 ASR 面板
  `AsrModelPanel.tsx` 的既有文案风格）。失败**不影响导入与编辑**，条目上显示「未识别」徽标 + 重试按钮。
- **取消与重启**：用户可以取消排队/进行中的识别，状态转 `cancelled`；应用异常退出后，
  下次打开库时把残留的 `running` 行重置为 `queued`（**必须做**，否则那一页会永久停在「识别中」）。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS ocr_texts (
  owner_kind TEXT NOT NULL,         -- material|note：附件挂在素材上时是 material，笔记内粘贴的图归属所属笔记
  owner_id TEXT NOT NULL,           -- **非空且必可达**：普通新建笔记没有 source_material_id，所以不能用素材 id 当唯一归属——按「这条附件在界面里显示在哪篇内容下」取 owner
  relative_path TEXT NOT NULL,      -- 附件在 media/ 下的相对路径：库内没有附件表，路径就是附件的身份
  page INTEGER NOT NULL,            -- 单页图片固定 1
  text TEXT NOT NULL,               -- 引擎原始输出
  corrected_text TEXT,              -- 人工纠错；非空时以它为准（写时同步重建 FTS 行）
  provider TEXT NOT NULL,
  confidence REAL,
  status TEXT NOT NULL,             -- queued|running|done|failed|cancelled
  error TEXT,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (owner_kind, owner_id, relative_path, page)
);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_ocr_texts USING fts5(
  owner_kind UNINDEXED, owner_id UNINDEXED, relative_path UNINDEXED, page UNINDEXED, text,
  tokenize = 'unicode61 remove_diacritics 2'
);
```

- **检索融合**：在 Go 检索入口 `internal/library` 的既有函数（`Search`、`SearchMaterials`、
  `SearchNoteChunksVector`）之后并一次 `fts_ocr_texts` 查询（命中带 `relative_path` 与 `page`），
  **不改前端检索协议**，命中结构体加可选字段。**必须同时有 LIKE 兜底**——现有笔记与素材检索
  都靠它兜住「FTS5 把连续中文切成整段 token」的坑（`library.go` 的 `Search` 段、CHANGELOG 有记录），
  OCR 文本同样以中文为主，只走 FTS 会大概率搜不到。前端 `EntryInspector.tsx` / 搜索结果组件显示「附件 · 第 n 页」。
- **纠错与索引同步**：保存 `corrected_text` 时**在同一事务里重建该页的 FTS 行**（删旧行 + 插新值），
  否则会出现「搜新值不中、搜旧值仍中」。清空纠错时用 `text` 重建。
- **命令**（进 `commandTable.ts`，触发 `check_command_parity.py`）：`ocr_status`（查附件识别状态）、
  `ocr_recover_text`（保存人工纠错）、`ocr_backfill`（补识别，带 `limit` 页数与续扫 `cursor`）、
  `ocr_cancel_all`（全库停止：补识别的停止按钮用，取消落库而不是只停前端循环）。
  **单条重试没有独立命令**：走 `ocr_enqueue`——`EnqueueOCR` 的 `ON CONFLICT` 只在
  `failed`/`cancelled` 时重置为 `queued`，所以「对一条失败页再点一次入队」就是重试。
- **提供方**：内置本地引擎，以**外部进程**方式调用（模式对齐 `internal/asr` 对 `afconvert`/whisper 的用法），
  进程退出码与超时处理复用 `httpx` 的超时纪律。**不内置任何云端 OCR**。
- **macOS 引擎已实测（2026-11-30）**：`apps/workbench-go/internal/ocr/ocr_vision.swift` 随宿主内嵌，使用本机 Swift 调用系统 Vision 框架。
  macOS 需装有可用的 Swift 命令行工具，安装包运行时无需仓库路径。图片与 PDF 页输出
  `page<TAB>confidence<TAB>text` 行协议；本机支持 33 种识别语言且含中文，无需第三方依赖。
  **实测同时也暴露了限制**：一张 64px 中文测试图把「季度预算 1,240 万」识别成「李度预算1,240万」
  （「季」→「李」），英文「KnowFlick OCR」完全正确，置信度 0.3／0.5 也说明它自己并不确定。
  所以 P1-1.3 的人工纠错不是可选项：**不要把置信度当准确率展示，也不要在界面暗示识别可靠**。
- **Windows / Linux 尚无引擎**：本切片只落地 macOS 路径。其他平台必须按「引擎不可用」处理
  （状态 failed + 中文原因 + 可重试），不能静默跳过或假装识别成功。

### 边界（明确不做）

- 不做表格结构还原、手写体承诺、公式识别；不做云端 OCR；不把置信度当「准确率」展示；
- 不做实时取景识别（那是 A15 的后续增强）；识别文本**不回写**进正文（保持原件/派生分离）。

### 验收清单

> **状态（2026-11-30 更新）**：Go 库层切片已落地，用例在 `apps/workbench-go/internal/library/ocr_test.go`；
> 前端入口在素材详情「附件文字识别」面板。下面逐条标注实际覆盖情况——**不是整份清单都已完成**。
>
> **防假通过**：`go test -run <名字>` 在用例不存在时输出 `ok … [no tests to run]` 并以 0 退出，
> 看起来是 PASS。本仓已有同类事故（`EVIDENCE_HYGIENE.md` 记录的门禁假通过），所以本规格要求：
> 验收时用 `go test -run <名字> -v` 且在输出里**看到 `=== RUN`** 才算过；冒烟脚本文件不存在即判失败。

1. **已落地** `TestOcrPipelineOnSeededLibrary`：入队 → 识别 → 可检索 → 纠错 → 检索用纠错值。真机用例（`KF_OCR_TEST_IMAGE`）实测 Vision 返回「李度预算1,240万」并全部通过。
2. **已落地** `TestOcrFailureDoesNotBlockImport`：引擎不可用时状态为 `failed`、错误字段保留中文原因，素材仍可读。
3. **已落地** `TestOcrDisabledFallsBackToFullText`：关闭后检索回退全文（只剩附件文本命中，不报错），
   `TestOCRSwitchFallsBackToFullTextSearch` 验证保存开关后立即生效，排队项及人工纠错保留，重新开启后命中恢复。
   `TestOCRSwitchReadsPluginSettings` 覆盖旧设置与显式取值，`TestOCRSwitchBlocksEnqueueAndRun` 验证停用时拒绝入队和执行。
4. **已落地** `TestOcrCorrectionRebuildsFts`：纠错后旧值不再命中、新值命中；清空纠错恢复原文。
5. **已落地** `TestOcrChineseLikeFallback`：两字中文在 OCR 文本上能命中（LIKE 兜底）。
6. **已落地** `TestOcrStaleRunningResetOnOpen`：崩溃留下的 `running` 行在重开库时重置为 `queued`。
7. **已落地** `TestOcrCorrectionSurvivesBackupRestore` + 前端 `validateOCRCorrections`：纠错随 v13 包迁移（两条路径都覆盖：Go 的 `RestoreCoreBackup` 与共享工作台的 `backup_restore_ocr_corrections`）。
   冲突策略是**保留目标库已有的纠错、计入冲突并列出该页**——两个值都是用户亲手写的，包里没有能判断谁更新的权威信息，静默覆盖等于删掉用户当前的工作。同值恢复计为跳过但**仍重建 FTS**。
   清单声明 `ocrCorrections.count` 与实际不符、或声明了文件却缺失，都报中文错误；空库仍出 v11。
8. **有限可用**：`TestOCRServiceRecognizesWithBundledVision` 在 macOS 实测桌面服务入口能使用随宿主分发的脚本完成识别。
   桌面界面的真机冒烟**未跑**，步骤见 §6A ①。
9. **已落地** `TestOcrTablesAppearOnOldLibrary`：建表幂等，旧数据不变；只读旧库也能打开。
10. **已落地** `TestOcrRunCapsAtOnePageAndClaimsOldest`：单次只原子认领最早的一页，其余保持 `queued`——这是接口语义，前端必须循环调用。
11. **已落地** `TestOcrMaterialSoftDeleteRemovesSearchAndKeepsCorrection`：素材进回收站时 OCR 不再可检索，人工纠错保留。
12. **有限可用** `TestOcrNoteOwnedImageIsSearchableUnderNoteTitle`：库层能按笔记归属返回图片 OCR 命中与标题，笔记进回收站后隐藏命中。
    `TestOcrMixedOwnersBothSurface` 验证同词跨归属命中，`TestOcrNoteImageRemovedFromBodyIsNotSearchable` 验证正文引用变化。
    全局搜索按归属显示结果，点击笔记行打开对应正文。桌面真机导航待验收。
13. **已落地** `TestOcrCancelMarksQueuedAndRunningButKeepsDone`：取消只动排队中与识别中，
    已完成的页与纠错保留，重复取消计数为 0，取消后的页可重新入队。
    `TestOCRServiceCancelsRunningProcess` 用可控的外部进程验证运行中状态可读，取消能中断进程且保留 `cancelled`。
14. **有限可用** `TestOcrPdfPageUsesRealPageNumber`：两页中文 PDF 的第 2 页渲染后识别出「第二页复购率结论」，
    命中带第 2 页出处。真实扫描件与复杂排版 PDF 未验收（自制样例覆盖的是文字层 PDF 渲染）。
15. **有限可用** 补识别（入口 3）：`TestOcrBackfillEnqueuesOnlyMissingPages`（已识别的页不重排、结果不变）、
    `TestOcrBackfillCursorDoesNotRescanPrefix`（续扫不回头，否则「跳过」越滚越大）、
    `TestOcrBackfillRequeuesFailedPageOnlyOnce`（失败页只重排一次，不无限重试）、
    `TestOcrBackfillHonoursPageLimit`（`limit` 按**页**截断，如实测：`limit=1` 时名额被图片占掉、PDF 一页都排不上）、
    `TestOCRServiceCancelAllStopsQueue`（库级取消真正落库；关闭模块后仍可取消）、
    `TestOcrBackfillSeparatesEngineMissingFromUnreadable`（引擎缺失与文件坏分开计；
    测的是 `isEngineMissing` 分类本身，所以 macOS 上也会真的跑，不会 Skip 成空过）。
    前端：`domain/ocrBackfill` 11 项（含「到上限时把续扫位置交回调用方」与「把上次的位置接回来」）
    + `OCRBackfillPanel` 3 项。
    面板写明「停止」是**全库**语义（连单条内容里加入的任务一起取消），已完成的结果保留。
    **有限可用** 是因为：只扫**素材附件**（笔记内图片要靠笔记编辑器），且真机 UI 冒烟未建
    （`TestOcrBackfillHonoursPageLimit` 还依赖 `KF_OCR_TEST_PDF` 指向的多页 PDF，未设时跳过）。

### 本切片明确未做

- ~~进度~~：已做页级进度——面板每轮刷新后显示「已处理 n/总页：成功/失败/取消、排队/识别中」
  （`domain/ocrProgress.ts`）。当前图片各计一页，未入队的图片计入总数并单独列出，取消计入已处理。
  面板在执行期间读取库内状态，每页返回后刷新计数。
  **未做**统一的后台任务模型与全局任务面板（那是系统设计 §5 的事，不进 P1）。
- ~~取消~~：已做——`CancelOCR` 把该归属下排队中/识别中的页落成 `cancelled`，
  已完成的结果与人工纠错保留，取消过的页可重新入队。之前「停止」只停住前端循环，
  排队行仍是 `queued`，重开界面会继续跑（用户以为停了、实际没停）。
  取消请求会通知当前归属的识别进程退出，其迟到结果不会覆盖取消状态。
- ~~自动入队~~：已做（入口 1，见上）。PDF 导入时只自动入队第 1 页；其余页由入口 3 补识别逐页补上。
- ~~笔记内图片~~：已做——识别不再拒绝 `note` 归属，检索补了笔记支路（命中带笔记标题），
  笔记编辑器按正文里的 `media/image/` 引用挂识别面板；笔记进回收站后同样不再可检索。
  录音与手写仍不识别（本切片只做单张图片第 1 页）。
- ~~补识别入口~~：已做——设置页 `OCRBackfillPanel` 一次点「开始补识别」按批推进整库
  （每批 8 页、单次运行最多 200 批；到上限时回执带 `truncated` 且**带着续扫位置** `cursor`，
  文案说「请再点一次接着补」，**不静默截断**——静默停下会让用户以为补完了。
  续扫位置由面板存在组件里传给下一次：只在编排函数内部留着、下次从空串开始时，
  「请再点一次接着补」就是空话，实际会从库头重扫，回到游标要修的老毛病。
  面板另有「从头开始」按钮，显式放弃已保存的位置——那是用户的动作，不是默认行为）。
  两个必须成立的点：① `limit` 是**页数**，一份 200 页 PDF 不该一次灌满队列；
  ② 续扫用游标，每批从上一批停下的地方往后扫（理由见上）。
  停止按钮走 `ocr_cancel_all`（全库落成 `cancelled`），不是只停前端循环。
- ~~PDF 按页~~：已做——`pdf_page.swift` 用 PDFKit 渲染指定页为 PNG（2 倍放大），再交给 Vision。
  页码由 PDFKit 直接给出，不按「latin1 解压内容流」的解析器猜页号（那会给出错误出处）。
  逐页入队由 `EnqueueOCRBackfill` 承担：limit 是**页数**上限，回执带 `hasMore` + `cursor`
  （`createdAt:id:page`），下一批从游标往后扫而不是回到库头。**这一条不是可选优化**：
  每次都从库头开始时，已完成页每批都被重复计数、失败页每批都被重新排队，一份永远失败的 PDF
  会让补识别原地打转，界面一直停在「补识别中」。
  失败按**原因**分开计数：`unreadable`（PDF 损坏、读不出页数）、`engineMissing`（本机没有识别引擎，
  Windows/Linux 目前就是这一档）、`enqueueFailed`（入队事务失败）。混成一个「失败 N 页」
  用户不知道该修文件、换机器还是重开库。
- ~~纠错随备份迁移~~：已做（第 7 条）。
- **向量检索融合**：只并入 `SearchAttachmentTexts`，未进向量通道。

## 2. P1-2 网页快照（P1-2.1 ~ P1-2.4）

**用户故事**：我剪藏了一篇会改版 / 会消失的网页。三个月后点开，看到的必须是**当时**那份，
而不是 404 或者被改过的版本。

### 交互规格

- **自动**：剪藏成功（`ingest.ts` 既有链路）即存快照，回执文案追加一行「已保存网页快照」；
  抓取正文失败时走既有「手动粘贴」出口，但条目会标「来源不可复核」（P1-2.3）——**不冒充成功**。
- **查看**：素材详情新增「快照」标签页：正文快照（只读渲染）+ 抓取时间 + 与当前在线版本「对比」入口
  （后续增强，首批只做只读快照）。
- **清理**：设置 → 存储：快照占用量、按来源删除；删除前显示「将释放 X MB，不影响笔记正文」（P1-2.4）。
  **快照归用户数据**：这里的「按来源删除」是用户对**单条**快照的显式确认动作，不是「清理可重建缓存」；
  批量自动清理入口**不包含快照**。
- **恢复后的两档处理**（与本文开头「派生数据分两档」一致）：
  - **引擎识别结果**（OCR 原始文本、附件解析文本）是派生数据——随备份迁移其一，若目标库缺该行则重新入队；
  - **`corrected_text`（用户纠错）与网页快照是用户数据，必须随备份迁移**，不能靠重新识别恢复。
  **可判定性前提**：备份 manifest 必须写出 `ocrCorrections.count` 与 `snapshots.count`（及各自 id 列表），
  否则恢复器无法区分「从未创建」与「应带而漏带」。恢复时按清单逐项比对：清单声明存在但目标缺行 →
  回执报「用户纠错/快照缺失」；清单未声明 → 不报缺失。**绝不静默用引擎结果覆盖用户纠错**；
  - 恢复完成后对缺识别结果的附件重新入队，并提示「新恢复的内容待识别」。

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
- **只存正文 HTML 与提取文本，不存图片/CSS/脚本**——图文页离线打开时图片不显示，界面必须说清
  「快照只保留文字」；用户故事里「看到的必须是当时那份」限定为**正文文字**；
- 不做自动定时重抓（那是订阅的事，A13）；登录墙内容遵守 A02 的「不绕过访问控制」。

### 验收清单

1. **已落地** Go `snapshot_test.go` 9 条：保存后逐字节读回、删除释放字节且素材行完好、只读拒绝、未知/回收站素材拒绝、超限拒绝、旧库建表幂等、快照随 `.kfbackup` 往返、清单声明条数不符要报错、声明有行但包内缺正文文件要报错。
2. **已落地** 前端 `systemBackup.test.ts`：恢复器认得桌面 v13（原先 cap 在 v11，含快照的包会被整包拒绝）、`media/snapshot/` 属于合法备份条目、快照条数核对函数（`snapshotCountMismatch`）单独可测。
3. **已落地** 界面：素材详情在「抓取正文」成功后显示快照（时间、大小、正文，并写明只保留文字）；设置 → 存储 新增「网页快照占用」，按来源列出并**逐条**删除，删除前读确认、删除后报实释放字节。
4. **待建** 冒烟 `snapshot_smoke.mjs`：剪藏真实页面 → 断网 → 查看快照内容仍在。**本机未做**——它需要桌面壳真跑一次真实抓取，浏览器体验没有 `fetch_clip` 也没有快照存储。
   步骤见 §6A ②（含断网后再打开的一步）。
   **2026-12-10 补上了它的抓取那一段**：`TestClipThenSnapshotSurvivesPageEdit`（`internal/library`）——
   用 `httptest` 起本机回环服务（`httpx.ValidateURL` 只允许 https 或回环 HTTP，所以合规且不触外网），
   走**真实** `httpx.FetchClip` 抓正文 → `SaveSnapshot` 落盘 → 原页**改版**（正文换掉）→ 再抓一次存第二份 →
   按**第一次的时间点**读回必须仍是当时那份（1200 万），默认读取必须是最新（800 万）。
   退化验证：把按时间点读取改成取最新，立刻红并打印「实际是 800 万」。
   **这一条补的是「抓取→落盘的字节确实来自网络响应，且改版后不漂移」**；仍不覆盖桌面壳的抓取入口与详情页显示，所以 `snapshot_smoke.mjs` 仍记待建。
   **另有库层用例守着同一条不变量**：`TestSnapshotKeepsOriginalWhenMaterialBodyChanges`——
   素材正文被改版内容覆盖后，`ReadSnapshot` 仍返回**当时**那份；再抓一次后，不传时间取最新、
   按时间点仍取到旧的，两次抓取都留着。这条钉的是用户故事本身（「看到的必须是当时那份」），
   但它不替代端到端冒烟：抓取链路（`fetch_clip` → `saveSnapshot`）与详情页显示仍是真机待验。
5. **已落地** 快照「删除前显示将释放多少」：按钮两段文案由 `domain/snapshot.ts` 的
   `snapshotDeleteLabel` 给出——未确认态就写着单条大小（如「删除 2026/11/1 的快照（4.0 KB）」），
   确认态写「再点一次删除（不可撤销；将释放 4.0 KB，不影响笔记正文）」。
   只在删完的回执里报释放字节，用户是按下去才知道代价，那不叫确认。
   正文文件已不在的幽灵记录明确说「删除这条记录」而**不承诺释放**（没有字节可释放）。
   `formatSnapshotBytes` 在 1 MB 处换单位，不出「0.00 MB」。用例在 `domain/snapshot.test.ts`（6 项）。
   **仍待验收**：真实桌面壳里点一次确认删除的端到端冒烟（与第 4 条同一个缺口，步骤同 §6A ②）。

## 3. P1-3 附件全文索引（P1-3.1 ~ P1-3.4）

**用户故事**：我导入了几十份 PDF 和 Word，找「那笔 2024 年的预算数字」时，能直接找回原件及命中文字所在的位置。

> **本地原型口径，待产品确认**：桌面新导入 PDF、DOCX 或 PPTX 时保留原始字节，沿用素材的 `media_path` 和 `media_size_bytes`。原件计入附件容量，随 `.kfbackup` 迁移，详情支持另存。旧库已导入的提取文本继续可读，原件需重新导入。浏览器体验仍保存提取文本。
> 索引候选位置按格式区分：PPTX 按**放映关系表**的幻灯片序号（重排、空白页与缺关系表都有用例），Word 按标题章节或段落；
> **PDF 暂不发布页码**——现有解析器按 latin1 解压内容流，中文 PDF 只能抽到英文片段，靠自写逻辑猜页号会给出错误出处。
> 要落地「PDF 文本层按页」得先换解析器（P1-3 的后续工作），在此之前宁可少一条定位，也不报错页。
> **实测（2026-11-30）**：用本机的两页中文 PDF 直接喂 `parsePdfBuffer`，抽出来只有标点残片
> （`! " # $% & '` 之类），正文一个字都没有。原因是 CJK 字体把字存成 CID，要查 ToUnicode 表
> 才能还原，现有解析器按字节直读。该边界已由 `documentParser.test.ts` 的
> 「中文 PDF 的文本层抽不出中文」一条钉住——写这条是为了防止有人把它当缺陷去修一条本来就修不了的路径。
>
> **中文 PDF 现在就能按页搜到——走的是 OCR 通道，不是文本层**：`ocr_texts` 按 PDFKit 给出的真实页码存，
> 且 `SearchAttachmentTexts` 已把 OCR 命中并入同一次检索（`attachment_index.go` 的 `searchOCRAttachments`，
> 返回带 `page` 的来源）。两者的差别只在**路径与代价**：文本层是导入即得、零计算；
> OCR 要逐页渲染识别（每页最长 90 秒）、依赖 macOS Vision。所以「中文 PDF 搜不到」这个说法是错的，
> 准确说法是「文本层不产出中文，中文靠 OCR 补，首次要跑一遍补识别」。
> 旧版客户端可能无法读取含 `media/document/` 原件的新备份。

### 交互与数据

- 解析**沿用前端既有 `documentParser.ts`**（DOCX/PPTX 解析已是纯 TS、有测试）：解析出的纯文本按
  `index_attachment` 命令入库；PDF 文本层用同一命令（PDF 解析新加 TS 侧轻量实现，或走 OCR 通道的「文本层直读」分支）。

```sql
CREATE TABLE IF NOT EXISTS attachment_texts (
  material_id TEXT NOT NULL,
  relative_path    TEXT NOT NULL,  -- media 内相对路径，与附件引用一致
  position_kind    TEXT NOT NULL DEFAULT 'page'
                   CHECK (position_kind IN ('page','slide','section','paragraph','sheet')),
  position_index   INTEGER NOT NULL CHECK (position_index >= 0),
  label            TEXT NOT NULL DEFAULT '',
  text             TEXT NOT NULL,
  parser           TEXT NOT NULL,   -- pdf-textlayer|docx|pptx
  content_revision INTEGER NOT NULL,-- 与素材修订比对，不一致即重建
  updated_at       INTEGER NOT NULL,
  PRIMARY KEY (material_id, relative_path, position_index)
);
CREATE INDEX IF NOT EXISTS idx_attachment_texts_path ON attachment_texts(relative_path);
CREATE VIRTUAL TABLE IF NOT EXISTS fts_attachment_texts USING fts5(
  material_id UNINDEXED, relative_path UNINDEXED, position_index UNINDEXED, text,
  tokenize = 'unicode61 remove_diacritics 2'
);
```

**FTS 必须带 `relative_path` 维度**：同一素材两份附件的第一页可能文本相同，缺了路径就分不清命中来自哪个文件，无法按契约「定位到文件与页」。

**主键不含 `position_kind`（已知限制）**：主键是 `(material_id, relative_path, position_index)`，所以同一素材同一序号下不同 kind 的段会冲突。当前每种格式只用一种 kind（DOCX 用 section/paragraph、PPTX 用 slide、PDF 不产出），所以**暂时不会碰到**；但任何在未来混用 kind 的解析器都会撞上 SQLite 的主键冲突并让整次导入失败。要支持混用必须改主键并迁移。

- **过期与重建（P1-3.4）：`content_revision` 与素材修订比对，不一致即重建——复用块向量的既有过期纪律
  （`note_chunk_vectors.go` 同模式）；「重建全部」入口带进度、可取消。
- **解析器切换（与实现对齐后的口径）**：`parser` 是索引行的身份之一。换解析器后该文档在「文档索引」面板
  计为**需要重建**（`parser != 当前解析器`，与「缺行」「修订过期」并列三种来源），用户一键重建即按新解析器重写。
  **检索本身只按 `content_revision = 素材 version` 判定**，不比对 `parser`——那需要在 SQL 里复制一份
  mime→parser 映射，成为第二个真相源。所以换解析器后若一直不重建，旧命中仍可能出现。
  验收：`TestParserSwitchInvalidatesOldIndex` 断言两半——换解析器后 `needsRebuild` 为真；重建后旧命中消失、
  只剩一种解析器身份、新命中可用。**这是本规格里唯一一处「文字比实现强」的地方，按实现写在这里，不假装已强制失效。**
- **检索**：与 OCR 同一条融合通道，命中带页码；打开素材时附件区**滚动到对应页**（P1-3.3）。

### 边界

- 不解析公式/宏/批注；XLSX 只索引单元格文本，不索引公式计算结果；加密 PDF 走失败清单并提示密码；
- 大文件限制沿用导入上限，超限明确报错而不是静默跳过。

### 验收清单

1. **已落地** `attachment_index_test.go`：带分段导入后附件索引可命中并带回位置；空分段仍导入素材；软删除同一事务清索引（幂等）；旧库两次打开迁移幂等且迁移后马上可命中；过期修订行不参与命中。
2. **已落地** 同文件：两字中文（「预算」）走 LIKE 兜底命中；结果条数与片段长度双封顶；emoji 代理对不被截断。
3. **待建** 冒烟 `attachment_search_smoke.mjs`：桌面导入带已知句子的 PPTX → 全局搜索 → 命中显示「第 n 张幻灯片」→ 打开定位。
   浏览器体验没有附件索引层，端到端按钮只能在桌面真机上验（步骤见 §6A ③）；`SearchAttachmentTexts` 服务与 `attachment_search` 命令已由 `check_command_parity.py` 守着。
4. **已落地** 重建入口：`ListAttachmentIndexTargets`（只读，列出文档原件并标出 `needsRebuild`）与 `ReplaceAttachmentSegments`（按素材重写分段，事务内先清后插，空分段合法）；界面在设置页「文档索引」区，带进度与取消。编排规则（逐份、失败隔离、取消语义）在 `domain/attachmentReindex.ts`，6 条单测覆盖。
5. **已落地** `TestParserSwitchInvalidatesOldIndex`：换解析器 → `needsRebuild` 为真 → 重建后旧命中消失、解析器身份唯一、新命中可用。检索侧不比对 `parser` 的原因见上。
6. **待建** 桌面端到端冒烟：见第 3 条与 §6A ③。

## 4. P1-4 块引用与嵌入（P1-4.1 ~ P1-4.5）

**用户故事**：我在 A 笔记里写了结论，B 笔记里想引用**那一段**（不是整篇）；以后我改了 A 的那段，
B 里的引用要么跟着对，要么明确告诉我它变了——**绝不能悄悄指到别处**。

### 设计决定（承实现方案 §2.5）

- **块切分与块身份已实现（2026-11-29）**：`src/domain/blockIdentity.ts` 的 `sliceBlocks` 与 Go
  `internal/library/chunker.go` **逐字对拍**（夹具 `__fixtures__/chunk-fixture.json`，由
  `tools/export_chunk_fixture.sh` 从 Go 导出；改 Go 切分必须重跑该脚本）。对拍用例：
  `blockIdentity.crossend.test.ts`（含块数、内容、偏移对拍，以及含 emoji 的原文复原）。
  超长段落硬切前会先输出已缓冲的短块，确保顺序和偏移都能回到原文。
  归一化规则已定：去首尾空白、CRLF→LF、**内部空白序列压成单空格**——改字（含标点）必变 hash，
  纯排版空白变化不变。**偏移是码点口径**（对齐 Go `runeLen`），JS 侧取原文必须用 `sliceByCodepoints`，
  直接 `String.slice` 在含 emoji 时会截断（这是实现时踩到的真 bug，已修并有回归）。
- 块身份 = `blockFingerprint(块文本)`。引用沿用 `noteReference.ts` 的两行 Markdown，链接为
  `knowflick://note/<id>?bfp=<blockhash>`。`bfp` 是块指纹，既有 `fp` 仍表示整篇正文指纹。
- 只有唯一同指纹块可定位。找不到唯一匹配时，用**引用时保存的摘录**做覆盖率匹配（bigram 覆盖率 ≥ 0.5）：
  过半文字还在某块里 → 「源块已修改，请复核」并给出重绑候选；否则 → 「块引用已失效」。
  源笔记被删除或没有正文时同样判失效。三种情况下都保留引用时的摘录。
- **为什么不用整篇指纹区分**：整篇指纹只能说明「正文变没变」——块被删和被改都会让它变，两者分不开，
  而用户要的处置不同（改写可重绑、删除只能看快照）。判据必须是摘录本身。

### 交互规格

- 在源笔记中选中同一块里的文字，从编辑器工具栏点「复制块引用」。粘贴到另一篇笔记正文时，
  复用 `noteAttachmentInsert.ts` 的选区插入逻辑，在光标处形成独立引用块，随正文自动保存。
- 正文预览显示引用时的标题、摘录和状态。唯一匹配时，「回原件」打开来源并选中原块。
  需要复核时可以打开来源笔记，引用体检同步列出问题。
- **显式重绑**：状态为「已修改」时，预览里按覆盖率列出候选块（最多 3 个），点「重绑到第 n 块」
  把引用指过去并同步摘录快照——**只在用户点击后发生**，不做自动重绑。
- **块嵌入**：有效引用可切「嵌入显示 / 只看摘录」，切换写回 URI（`embed=1`）随正文自动保存。
  嵌入只展开一层（内层再遇嵌入只显示摘录），源块不可用时显示占位说明 + 引用时的摘录。
- **悬浮预览（已实现）**：引用卡常驻一段预览，hover 或键盘聚焦到引用卡时展开，不必跳走就能看清
  源块**现在**的样子。有效时给当前块内容；被改时给覆盖率最高的一块并说明它是修改后的样子；
  失效或来源读不到时只回摘录并写清「只能看引用时的摘录」。文案由 `blockPreview` 决定（有单测），
  超长块截到 600 字。实现方式常驻 DOM + CSS `:hover` / `:focus-within` 控制显隐，
  所以键盘可达、服务端渲染也能断言内容真的在。

### 数据与契约

- 引用随 Markdown 正文保存。`blockIdentity.ts` 负责切分和指纹，`noteReference.ts` 解析引用，
  `blockReference.ts` 从当前正文返回 `ok`（含原块）、`modified`（需复核）或 `missing`（失效）。
  这条链路使用已经读取的正文，无需改表、迁移或新增宿主命令。

### 边界

- 块身份跟随切分后的内容。原块边界变动、同指纹出现多次时需要复核。后续嵌入限制为一层，并保持只读。
- 跨库引用留待 C09。当前以单用户笔记库为范围。

### 验收清单

1. 指纹稳定性见 `blockIdentity.test.ts` 与 Go/TS 分块对拍。不同分块参数改变块边界后的回落匹配待验收。
2. 源块前插入独立段落、原块不变时仍按指纹定位（`blockReference.test.ts`）。
3. 改写（覆盖率 ≥ 0.5）提示复核并给出候选，点候选后状态回到有效；多个同指纹块也判为需复核
   （`blockReference.test.ts`、`notes_editor_smoke.mjs`）。
4. 整段删除、源笔记缺失或清空时引用失效并保留摘录，且不给可点的回原件
   （`blockReference.test.ts`、`MarkdownRenderer.test.tsx`、`notes_editor_smoke.mjs`）。
5. 跨笔记复制、粘贴、回跳、改写和回收站回归由 `tools/notes_editor_smoke.mjs` 覆盖。
   复制走真实 `navigator.clipboard.writeText`；粘贴用带 `DataTransfer` 的真实 `ClipboardEvent` 覆盖 `onPaste`，
   因为 headless 里 CLI 的 `clipboard paste` 与页面剪贴板通道不互通。**桌面端手动 Ctrl+V 尚未真机验证。**
   嵌入与重绑的界面路径由同一套冒烟覆盖（切换嵌入 → 渲染源块 → 切回；重绑 → 状态回到有效）。
   悬浮预览由 `blockReference.test.ts`（5 条）与 `MarkdownRenderer.test.tsx`（1 条）覆盖文案与渲染；
   hover 展开本身是 CSS 行为，**视觉与键盘焦点在真机上的表现尚未人工验收**。

## 5. P1-5 表格公式（P1-5.1 ~ P1-5.4）

**用户故事**：我在笔记里维护一张小表（书单 / 开销 / 训练记录），想让「合计」「平均」自动算，
改一个数全列更新——但我不需要 Excel。

### 交互与实现

- **统计行**：表格底部开关，统计函数只存在预览的界面状态里、不写回正文；数值列可求和/平均/计数/最大最小，日期列给「最早/最晚」，文本列只给计数；
- **单元格公式**：第一行输入 `=sum(价格)` / `=avg(评分) * 2`；列名支持中文；公式存原文字符串，
  **渲染时求值，不落计算结果**（改公式或数据即时反映，无重算迁移问题）；
- **求值器**：`domain/tableFormula.ts` 的纯函数 `evalFormula` / `evaluateTableFormulas`——无 I/O、可独立测试，
  用 tokenizer + 递归下降解析，**不用 eval**；只支持算术 + 聚合 + 中文列名；循环引用按列依赖图检测并直接判错。
- **错误显示**：错误写在单元格内（红字 + 具体原因，如「未知列：价格s」），导出 Markdown 时公式保留原文。

### 边界

- **不做**：跨表引用、单元格间依赖图、条件函数（IF/LOOKUP）、宏、合并单元格的公式语义；
- 求值不进沙箱进程（纯算术解析器，无 eval）；不引入第三方公式引擎。

### 验收清单

1. `tableFormula.test.ts`：sum/avg/count/min/max 在中英文列名上正确，日期列按日期先后取最早/最晚、
2. `tableFormula.test.ts`：循环引用、除零、未知列各自有中文错误，公式原文不落计算结果、改数据后重新求值；
3. 公式原文始终留在正文（单元格 title 显示原公式），导出 Markdown 不改写为计算结果；
4. 冒烟：`tools/notes_editor_smoke.mjs` 新增一段——建表 → 写公式 → 改数据 → 预览结果更新 → 错误显示 → 统计行可展开。

## 6A. 真机验收清单（三条端到端冒烟共用的前置）

本节把三处「待建冒烟」写成**可执行的步骤**，而不是一句「未做」。它们至今没跑，
原因只有一个：需要**已构建并运行**的原生桌面壳，而本机自动化驱动原生窗口的可行性
尚未确认（历史上遇到过「`cliclick` 的鼠标事件只发给前台应用」与「视觉模型读截图会幻觉」，
截图不能当证据）。下面的步骤任何人在桌面机上都能照着走一遍。

**共同前置**：

1. `./tools/build_workbench_go.sh`（产出 `apps/workbench-go/bin/knowflick`，内嵌前端 bundle）；
2. 用**独立库**跑，不碰日常库：`apps/workbench-go/bin/knowflick -library /tmp/kf-accept/knowflick.db`；
3. 证据只认三种——界面上的可见文本、库里能查到的行（`sqlite3`）、文件系统上的字节；
   **截图只作辅助**，不得据截图下「成功」结论。

**① OCR 真机（对应 §1 验收第 8 条）**

- 准备一张含已知文字的图片（本机曾有 `KF_OCR_TEST_IMAGE` 用的样例），导入后打开素材详情；
- 期望：附件区出现「排队中 → 识别中（页 n/总页） → 已识别」；点「开始识别」后能看到识别文本；
- 再导入一份两页中文 PDF，用设置页「对已有附件补识别」跑一遍，期望两页都完成、
  搜索框输入第二页的句子能命中并显示「附件 · 第 2 页」；
- 反向一步：把设置里「本地图片文字识别」关掉，期望入队被拒、检索回退全文（不报错）。

**② 快照真机（对应 §2 验收第 4 条）**

- 在素材详情点「抓取正文」抓一个真实网址，期望回执出现「已保存网页快照」；
- **断网**（关 Wi-Fi 或拔网线）后再点开该素材的快照页，期望正文仍在；
- 设置 → 存储的「网页快照占用」里，期望看到该条并显示大小；点一次删除（未确认态写大小、
  确认态写「不可撤销；将释放 X」），删完报实释放字节，且笔记正文不受影响。

**③ 附件索引真机（对应 §3 验收第 3、6 条）**

- 导入一份**带已知句子**的 PPTX，期望设置页「文档索引」列出它且不需要重建；
- 全局搜索该句子，期望命中显示「第 n 张幻灯片」；点开后附件区滚到对应页；
- 把该 PPTX 的解析器身份改掉（或删掉索引行）后再打开，期望它计为「需要重建」，
  一键重建后旧命中消失、新命中可用。

**跑完请把结果写进本节**（哪条通过、哪条失败、失败现象），不要只勾一个「已验收」。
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

1. `mathRender.test.ts` + `MarkdownRenderer.test.tsx`：三种定界、编号 `\tag`、失败降级、公式/流程图节点上限，各有用例；
2. KaTeX 字体和 Mermaid 分块随本地构建产物分发，流程图内嵌配置或外部资源时显示源码。浏览器冒烟核对资源请求均来自本地服务，安装版断网首启待验收。
3. 冒烟 `tools/formula_diagram_smoke.mjs` 覆盖三种定界、源码更新、SVG 输出、外部资源回退及语法错误后的自动保存。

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
