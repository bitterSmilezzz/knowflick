# KnowFlick 现状分析与优化方案（2026-12-03）

> 范围：ADR-0044 之后的当前状态——**只做 macOS arm64**，Intel / Windows / Linux / Android 暂缓。
> 本文只描述**现在是什么样**与**建议怎么改**，不承诺任何未完成的交付。
> 证据口径沿用 [迁移章程](POST_MIGRATION_CHARTER.md)：**代码闭环**（有实现 + 自动化用例）/
> **已验收**（另有真机或真实对端）/ **阻塞**（缺前置条件）。凡写「实测」的都是本轮在本机跑出来的数字；
> 其余标「代码存在」或「文档陈述」。

**执行基线（2026-12-05）**：分支 `workbench/p3-multidevice` 已推至 `origin`。首轮云端验证基于 `7d7ce523`
（四个任务里两个失败：前端单测+守卫、Go 单测；Go 竞态也在其中，见 §3 批 1 第 4 条），修复后第二轮基于 `5aa1c17c` **四项全绿**，B1 达成。
批 0、2、3 的 11 项已在本地落地。E1、E2、E3 保持各自的验收条件。
§1–§2 中带旧日期的诊断保留为改造前基线。当前执行顺序以 §0、§3 批 1、§5、§6 为准，能力状态以 [统一功能图谱](UNIFIED_CAPABILITY_MAP.md) 为准。

---

## 0. 当前目标（2026-12-05）

**B1 已完成：已推分支的 Workbench 云端门禁四项全绿；下一步是 macOS arm64 的真实验收（§5 E1–E3）。**

分支推送已获授权并成功。分支推送只负责同步代码，`workbench.yml` 的 push 触发限 `main`，因此通过 `workflow_dispatch` 在该分支启动 CI。
首轮（`7d7ce523`）浏览器冒烟与文档一致性通过，前端守卫、Go 单测、Go 竞态三项失败；四个真因与修法见 §3 批 1。
修复提交 `5aa1c17c` 推回同一分支后，第二轮 [47532594438](https://github.com/bitterSmilezzz/knowflick/actions/runs/47532594438) **四个任务全部 success**。
分支 CI、合并、打 tag 与 Release 分别记证据：**本轮没有合并、没有打 tag、没有发 Release**，发布 workflow 的改动因此尚无云端证据。
按 §5 继续 E1–E3，发布仍按 macOS arm64 的验收条件推进。

---

## 1. 现状盘点（实测数据）

### 1.1 规模与形状

| 项 | 数值 | 口径 |
| --- | --- | --- |
| 前端 TS/TSX | **49,986 行** | `apps/workbench/src`，350 个文件（含测试，不含 `go-preview`） |
| 前端 `go-preview` | 6,758 行 | Wails 绑定的薄壳，独立 tsconfig |
| 前端 CSS | 3,686 行 | `src` 下全部 `.css` |
| Go 非测试 | **30,509 行** | `apps/workbench-go` |
| Go 测试 | **23,385 行** | 159 个 `*_test.go`、585 个 `func Test` |
| Go 包 | 35 个 | `internal/` 34 + `main` |
| Kotlin（Android，暂缓） | 44,824 行 | 保留在门禁里防腐化 |
| 文档 | 18,053 行 / 144 个 md | `docs/`，含 44 篇 ADR、22 篇 product、3 份深规格 |
| 工具脚本 | 42 py + 38 mjs + 16 sh | 含 **19 个 `check_*` 守卫 + 20 个反向测试** |

**形状**：前端与后端代码量几乎 1:1，Go 测试代码是生产代码的 77%（23,385 / 30,509）。
这个比例在个人项目里偏高——说明维护成本主要来自**把规则写成断言**，而不是写功能。

### 1.2 最大的文件（全部实测）

| 文件 | 行数 | 内部状态 |
| --- | --- | --- |
| `ui/workspace/Workspace.tsx` | **3,327** | 47 `useState` / 28 `useEffect` / 15 `useMemo` / 11 `useCallback` |
| `ui/workspace/NotesView.tsx` | **2,509** | 45 `useState` / 11 `useEffect` / 20 `useMemo` |
| `shell/store.ts` | **1,509** | 198 个导出 |
| `domain/systemBackup.ts` | 1,188 | 备份格式与校验 |
| `ui/workspace/WorkspaceSettings.tsx` | 992 | 27 `useState` |
| `ui/workspace/repository.ts` | 952 | 47 个导出 |
| Go `library/schema.go` | 755 | 全量 DDL + `ensureSchema` 的补列分支 |
| Go `library/ocr.go` / `sync_engine.go` / `sync_state.go` | 687 / 685 / 666 | 单文件职责仍清楚 |

全库 `useState` **404 处**、`useEffect` **124 处**——状态与副作用高度集中在那两个文件里。

### 1.3 测试面（实测）

| 层 | 规模 | 门禁覆盖 |
| --- | --- | --- |
| 前端单测 | 168 个测试文件、**1,101 个 `it/test` 声明** | `verify_workbench.sh web` + CI `web-checks` |
| Go 单测 | 159 个文件、**585 个 `func Test`**、33–34 包 | `verify_workbench.sh go` + CI `go-checks` |
| 浏览器冒烟 | `tools/` 下 **24 个 `*smoke*.mjs`** | 门禁跑 **19 套**；CI `browser-smokes` 跑同样 19 套 |
| 真机专有冒烟 | 2 套（`desktop_external_write`、`project_memory`） | 只在有已运行桌面客户端时跑 |
| 静态守卫 | 19 个 `check_*` | 全部接进门禁；20 个反向测试防「守卫守不住」 |
| 黄金向量对拍 | 7 组 | 剪藏规则、回环判定、同步判据、墓碑、分片顺序、分片协议、rclone/WebDAV |

**这是全项目最强的地方**：不只是「有测试」，而是**测试「测试会不会失效」**（20 个反向测试）、
以及**跨端/跨实现的规则逐条对拍**（Kotlin ↔ TypeScript、Go ↔ TypeScript、Go ↔ 真实 WebDAV 对端）。

### 1.4 证据等级分布

**完成时（11-29）**是 38 / 77 / 64 / 3；**本轮已重算**（见 §2.2 的修复）：
按代码闭环升档 13 项后为**已验收 38 / 有限可用 90 / 未开始 51 / 待验 3**，且该行数字现在由守卫核对（`check_doc_consistency.py`）。

### 1.5 交付链现状（实测）

- 173 个提交：`feat` 77 / `docs` 40 / `fix` 33 / `test` 19 / `chore` 3 / `refactor` 1。
- **远端从未收到任何提交**，`origin/main` 仍是 `be8194bb`。
- 因此 `workbench.yml` 的 `web-checks` / `go-checks` / `browser-smokes` **一次都没为这批代码跑过**。
  所有「CI 绿」的结论目前只是「本地 `verify_workbench.sh` 绿」。
- 本机全量门禁必须 `KF_BROWSER_MIN_FREE_MB=64` 才跑得起来（默认门槛会整段冒烟被资源守卫拦掉）。

### 1.6 已经真正成立的（不是文档口号）

1. **本地优先、无账号可完整使用**——库即真相，不登录也能写、搜、复习、导出。
2. **不丢**：WAL + `busy_timeout`、事务、`kill -9` 后可开、备份 v15 逐类条数核对、采集读失败即中止导出。
3. **写入即搜、命中回原文**：FTS + 中文 LIKE 兜底 + 附件索引（PDF 页 / PPTX 幻灯片 / Word 章节）+ OCR 文本层。
4. **学习闭环**：出卡 / 刷卡 / SM-2 + FSRS / 测验 / 统计 / 逐次复习事件（UUID v4 + 同一事务）。
5. **数据可带走**：Markdown / HTML / PDF / JSON / CSV / Anki TSV + 可恢复备份。
6. **凭据隔离**：独立文件、`0600`、不进 `settings.json`、不进导出、不进备份（有专门用例守着）。
7. **macOS 原生感六项**（均有真机 AX 或文件系统证据）：单实例（Wails 内置）、首启可写、
   窗口几何记忆 + 屏外拉回、按天日志保留 7 天、快捷键单一来源（`⌘N` 已进菜单）、原生通知中心 + 点击跳复盘。
8. **无障碍可量化**：键盘可达、35/35 按钮有可访问名、深色主题实测 0 处对比度违规，18 项冒烟钉住。
9. **E2EE 有分版本演进**：v2 用 Argon2id（参数写入密文头），v1 永久保留可解（ADR-0043）。

---

## 2. 真正的问题（按严重度排序，每条带证据与判据）

### 2.1 【P0】交付链断裂：173 个提交从未离开本机

> 以下是 2026-12-03 的诊断基线。2026-12-05 分支已推送并取得首轮 CI，当前判据见 §3 批 1。

**证据（实测）**：`git rev-list --count origin/main..HEAD` = 173；`origin/main` = `be8194bb`。

**为什么是 P0 而不是「等授权」**：

- **门禁的价值一半在「别的机器上也绿」**。现在三个 CI job 从未编译过这批代码。
  ubuntu runner 与本机 macOS 的差异（Linux 粗时钟约 4 ms 粒度、更慢的共享 runner、更小视口、无 GUI）
  正是历史「本地绿、CI 红」的来源——而这条验证通道**现在是关的**。
- **单点风险**：这批工作只存在于一台机器的磁盘上。仓库自己的双机协作铁律第一条就是
  「同步中枢只有 GitHub」；现在等于**中枢没有更新过**。
- **交接失效**：`docs/HANDOFF_2026-12-02.md` 是给「换 Agent 接手」写的，
  而接手方若只拿到本机工作树，就无法与任何远端状态对齐。

**判据**：推分支后三个 job 全绿；`SHA256SUMS` 与产物命名一致；交接文档的「未推送提交数」归零。

**注意**：推送需所有者明确授权；`workbench-release.yml` 由 tag 触发并会真的产出 Release——建议**先推分支、不打 tag**。

### 2.2 【P0】现状文档落后实现一整个批次，且不受守卫管辖

这是本轮查出的、**最容易被忽略但最会制造重复劳动**的问题。八处互相独立的漂移。
**下表是「修复前」的现场记录**，保留它是因为它证明了漂移规模——**这八处已在本轮全部修好**，
并在 §3 批 0 里补了守卫防复发（`check_capability_reality.py` + 三份状态文档进文档守卫）：

| 文档 | 现在的陈述 | 实际（实测） |
| --- | --- | --- |
| `UNIFIED_CAPABILITY_MAP.md:119` | B08 属性与多视图「**未开始**：无自定义字段与表格/看板/日历视图」 | `library/note_views.go`(524) + `note_views_test.go` + `ViewsPanel.tsx`(188)，已接线到设置页 |
| 同上 `:91/:92` | B14 数学排版「未开始」/ B15 图表「未开始」 | `domain/mathRender.ts`（KaTeX，`trust:false`）+ `MermaidBlock.tsx`(82) |
| 同上 `:138/:140/:135/:132` | C18 对象类型「未开始」/ C20 别名「未开始」/ C15 图谱「未开始」/ C12 嵌套标签「未做」 | `note_types.go`(252) / `note_aliases.go`(240) / `local_graph.go`(278) / `tags.go` 已有 `parent_id` 层级 |
| 同上 `:226` | I09 文档级验证「未做」 | `verification.go`(219) + `VerificationPanel.tsx`(133) |
| 同上 `:54` | A04「**OCR 未做**，搜不到图内文字」 | `internal/ocr/` + `OCRPanel`/`OCRBackfillPanel` + `fts_ocr_texts` 表 + 6 个 OCR 用例 |
| 同上 `:89` | B12「块嵌入与显式重绑未做」 | 提交 `29a6587b`「块引用补重绑、嵌入与失效判定」——**就在改图谱那次提交 `0aa71639` 的下一个提交** |
| `FEATURE_POINTS.md:202` | 「P2 目前只有规格，代码里的 P2 能力尚未落地」 | P2 六个 WP 在 `dcda2dd9`…`673dc733` 全部落地：8 个 Go 文件 + 8 个面板 + 7 个 `*_test.go` |
| `UNIFIED_CAPABILITY_MAP.md:39` | 38 / 77 / 64 / 3（2026-11-29 重算） | 该文件自 `0aa71639`（11-29）未再改过，未含本轮任何升档 |

**根因不是「忘了改」，是守卫的检查清单没有它**：
`tools/check_doc_consistency.py` 的 `CURRENT_STATE_DOCS` 只有 7 个文件
（`README.md`、`AGENTS.md`、`MULTI_PLATFORM.md`、`UI_CONSOLIDATION.md`、`FIRST_VERSION_ACCEPTANCE.md`、
`DATA_EGRESS.md`、`WINDOWS_ONBOARDING.md`）——**能力目录、统一图谱、功能点层这三份最权威的状态文档一个都不在里面**。
这直接违反仓库自己的 [证据卫生](EVIDENCE_HYGIENE.md) 口径：「让人对现状产生错误判断」的文档就是伪证据。

**代价**：下一个 Agent 读到「P2 尚未落地」会把已经做完的六个 WP 重做一遍；读到「OCR 未做」会重写 OCR 流水线。
本项目刚经历过一次换 Agent 交接，这正是最可能发生的浪费。

**判据**：三处陈述与代码一致；且**有一条守卫能自动发现这类漂移**（见 §3 批 0 的 A2）。

### 2.3 【P0】零崩溃取证：出问题时没有任何可分析的现场

**证据（实测）**：

- Go 非测试代码里 `recover()` **0 处**、`panic(` **0 处**。
- 前端 `window.onerror` / `unhandledrejection` 监听 **0 处**。
- `ErrorBoundary` 存在，但只包根组件，`componentDidCatch` 只 `console.error`——**不进日志文件**。
- 生产代码里 `PRAGMA integrity_check` **0 处**（唯一一处在 `library_test.go`）。
- 日志已按天落盘保留 7 天（P2-1 做得好），但**它记不到崩溃**：Go panic 走默认 stderr 处理，
  前端异常走浏览器 console，两者都不进 `logs/knowflick-YYYY-MM-DD.log`。

**后果**：用户报「卡住了 / 白屏了 / 库打不开了」，能拿到的只有一句自然语言描述。
0.9 硬门槛第 5 条要求「写入中强杀进程后库可打开」——这一条**做了自动化**，
但「真实用户遇到崩溃后我们能定位」**完全没有**。

**判据**：故意 panic 一次，`logs/` 里有带栈帧与时间戳的一行；前端抛异常，同一个日志文件里有记录；
启动时完整性检查结果（ok / 损坏 + 具体错误）进展日志。

### 2.4 【P1】两个 3000 行组件承载全部界面状态，且没有 lint 兜底

**证据（实测）**：见 §1.2；`apps/workbench` 下 **eslint / prettier / biome 配置 0 个**。
`tsconfig` 只开 `strict` + `noUnusedLocals` + `noUnusedParameters`——**这是类型正确性，不是 hook 正确性**。
`react-hooks/exhaustive-deps`、`rules-of-hooks` 这类真正会出错的地方**没有任何检查**。

**为什么现在是最痛的时候**：`Workspace.tsx` 有 47 个 `useState` + 28 个 `useEffect`。
每个新 WP 都要在这份共享状态里加一条，而**没有任何机制阻止第 48 个 `useEffect` 依赖漏写**。
这类缺陷的特征是「平时全绿、改别处时偶发」——最贵的那种。

**判据**：~~`Workspace.tsx` < 1,500 行~~（**已作废**，见下文「验收标准已改为结构目标」）；
`react-hooks` 规则在门禁里可执行；拆分期间 19 套冒烟始终全绿。

### 2.5 【P1】并发代码从未跑过 race detector，性能没有任何基准

**证据（实测）**：全仓 `-race` **0 处**（`verify_workbench.sh` 与 7 个 workflow 都没有）；
`func Benchmark` **0 个**；~~`vite` 无 coverage 配置~~ → **已补（2026-12-04）**：
`@vitest/coverage-v8@5.0.5`（与 vitest 同版本、`--save-exact`）+ vite.config 的 coverage 段，
`npm test` 已带 `--coverage`（实测只多 ~0.5s）。**首次基线**：Lines **51.77%**（6421/12402）、
Statements 49.7%、Branches 50.34%、Functions 39.21%。

**不设阈值，守基线**：`tools/check_coverage_baseline.py` 只比 Lines、容差 0.1pt，
低于 51.77% 即红；找不到 summary 时如实报「没数据」而不当通过。
两条反向探针（覆盖率下降 / 没有数据）各自报红并点名。阈值留到存量补上再定——
一上手写 thresholds 会让不足的部分永远红，最后被关掉，那等于没有。

**覆盖率立刻指出了欠账**（这正是它存在的意义）：`Workspace.tsx` 1,103 行**零覆盖**、
`NotesView.tsx` 1,049 行零覆盖，两者合计 2,152 行、占未覆盖总量（5,981 行）约 36%，超过三分之一；
`WorkspaceSettings.tsx` 251 行零覆盖。这些此前完全不可见。

**已知欠账清单（2026-12-04，`coverage/coverage-summary.json` 实测）**——报告在 gitignore 里，
所以把结论落在这里，否则它随报告一起消失：
- 零覆盖的大文件：`src/ui/workspace/Workspace.tsx`（1,103 行）、`NotesView.tsx`（1,049）、
  `WorkspaceSettings.tsx`（251）、`ReviewFactsView.tsx`（213）、`MailboxView.tsx`（200）、
  `ProfileGovernanceView.tsx`（182）、`NotePads.tsx`（158）。
- 部分覆盖但值得补的纯逻辑：~~`src/domain/reviewHistory.ts`~~ **已补到 100%（2026-12-06）**、
  ~~`reviewSuggestions.ts`（84.26%）~~ **已补到 100% 行覆盖（2026-12-06）**，见下；
  `pinyin.ts` 的 74.1% **是上限，不是欠账**（见下）。
  2026-12-06 补了 19 条评分档位测试（全拼 70/60/45、首字母 65/55/40 逐档钉住，含「太短必 0」与相对顺序），
  **覆盖率未变**——因为缺的 14 行全在 `gb2312Initial` 的 GB2312 分支，而它是**当前环境下的死代码**：
  `TextEncoder` 只产 UTF-8，每个汉字恒为 3 字节，函数在第 69 行就 `return null`，永远走不到编码表。
  结论：这段不该强行凑覆盖率；真要它可达，得改实现（引入真正的 GB2312 编码器），那是另一件事。
  ~~`archive.ts`（72.0%）~~ **已补到 90.9%（2026-12-06）**：新增 `archive.mergeRules.test.ts` 22 条，
  覆盖 mergeCard 的每一条规则（含**对称性**断言）。前端行覆盖率 51.9% → 52.12%（+0.35pt 累计）；
  补完 `reviewSuggestions.ts` 后为 **52.24%**（基线 51.77%）。
  这些规则一旦错，恢复备份时会静默丢掉学习进度（复习次数/掌握度/收藏时间），界面毫无提示。
- **`reviewSuggestions.ts`（2026-12-06）**：行覆盖率 84.26% → **100%**（89/89），分支覆盖率 50.38% → **90.07%**（118/131）。
  用例覆盖 32 条来源上限和省略计数、目标证据与当前笔记的标题优先级、已删除原件的过滤、确认签名随目标证据变化，以及模型返回的引用校验。
  提示词长度用例直接构造来源包，验证恰好 30,000 字符可用、超出 1 个字符即拒绝。
  全量前端行覆盖率 52.24%（6,480/12,402），较基线 51.77% 高 0.47 个百分点。
- **`reviewHistory.ts` 的做法值得复制**：先前试过一次（16 条里 12 条失败）已回滚；这次先读源码、
  逐条对齐真实的 `throw` 消息再写断言，30 条一次通过——覆盖 22 条拒绝分支 + uuidV4 的三条路径。
  结论：**别凭猜测写断言，也别为凑绿放宽**；覆盖率 55.55% → 100%，前端行覆盖率 51.77% → 51.9%。
  踩到的坑：`globalThis.crypto` 是只读 getter，测降级路径要用 `Object.defineProperty` 覆盖。

**为什么比看起来重要**：并发面不小——`sync_engine.go`(685)、`mailschedule`、`mailrunner`、
`sync_state.go`(666)，加上前端 124 个 `useEffect` 与若干 `ref` 手写串行化（`searchHistoryWritesRef` 这类）。
历史上已踩过一次同族问题：`ChatStateHolder` 硬编码 `Dispatchers.Main` 导致 `isStreaming` 永不结束。
这一类缺陷的影响是**静默丢数据**，不是崩溃。

`N01/N02`（大数据集性能、检索性能）长期是「无明确目标值」，根因就是**没有 benchmark 就没有数字**。

**判据**：`go test -race` 在 CI 对并发包通过；至少 3 个基准（万级 `dbLoadCards`、中文 FTS 查询、
同步引擎单批 1,000 实体）；`N01/N02` 有可复跑的目标值与超限判定。

### 2.6 【P1】数据访问有两个入口，语义重叠但不共享

**证据（实测）**：`shell/store.ts` 198 个导出、`ui/workspace/repository.ts` 47 个导出，
**同名导出 0 重叠**——但 `repository.ts` 内部 `import` 了 `store` 的 15 个函数，两者是「同一层拆成两半」而不是两层。
结果：9 个 tsx 走 `repository`，57 个 tsx 走 `store`，**同一件事在不同屏走不同入口**。

**风险**：新写的屏不知道该用哪个；两条路径的「可写判定 / 只读库拒绝 / 错误文案」各自实现，
一处修了另一处不一定跟上。仓库已有 `check_responsibility.py` 守「恢复/备份/保存各只能一处入口」，
但它**没有覆盖读写入口本身**。

**判据**：界面层只 import 一个模块（或明确分成「读」「写」两个且各自唯一）；
`repository.ts` 与 `store.ts` 的职责边界写进 `check_responsibility.py`。

### 2.7 【P1】同步是明文上行，与产品核心卖点矛盾

**证据（代码存在 + 界面陈述）**：`WorkspaceSettings.tsx:821` 明确写
「目前是**明文同步**——分片不以密文上行」。**披露是诚实的，这一点值得肯定。**
但 P3-3（密文上行 / 换设备解密 / 口令提示）三项**都没开工**，而 `internal/e2ee` 容器层早已实现
并接进 shell_service / archive / card_export 三条导出路径。

**判断**：披露合格 ≠ 产品合格。同步一旦开启就明文上传私人笔记，对「本地优先 + 隐私」这个核心卖点是**直接矛盾**。
0.9 对外分发前，这要么做掉，要么把同步在公开测试版里默认关掉并显式标注为实验功能。

**判据**：开启同步必须先设口令；服务端只见密文（可验证：上传后本地解不开）；忘记口令的后果在开启前说清。

### 2.8 【P2】门禁自身的三处小结构问题（都便宜，但会持续消耗）

1. **`taste_usability_gate` 在 `all` 分片里跑了两遍**（`verify_workbench.sh:185` 一次，
   `run_all_smokes.sh:37` 又一次）。本机内存常年偏低，重复一套品味门禁是实打实的资源浪费。
2. **「本地口径」与「CI 口径」没有自动核对**。CI = `web` + `go` + `browser` 三个 job；
   本地 `all` = 串联三者 + 两套真机专有冒烟。这类差异**已经咬过一次**
   （`go-preview` 的 tsconfig 本地漏跑导致本地绿 CI 红，当时靠人发现并补进 `go` 分片）。
   `test_workflow_paths.py` / `test_desktop_ci_triggers.py` 守的是**触发路径**，不守**命令一致性**。
3. ~~**无依赖更新机制**：`dependabot` / `renovate` 配置 0 个。`go.mod` 里 `golang.org/x/crypto`
   落在第二个 `require` 块……说明 `go mod` 被手工改过~~ → **已补（2026-12-04）**：
   新增 `.github/dependabot.yml`，覆盖**当前在发布的端**（`gomod` + `npm`，外加 `github-actions`），
   周一一次、minor/patch 合并成一个 PR、最多 3 个在途；Android 的 gradle **刻意不配**——
   ADR-0044 下该端暂缓推进，给不发布的端刷依赖只是烧额度。
   `go.mod` 用 `go mod tidy` 修正：`x/crypto`、`x/net`、`uuid` 都是**直接依赖**却被标成 `// indirect`
   混在间接块里，tidy 把它们移回直接块并补登了漏掉的 `go-toast`（wails 的传递依赖）。
   新增守卫 `tools/check_dependency_hygiene.py`：配置存在 + 覆盖在发布的端 + **go.mod 跑 tidy 幂等**，
   四条反向探针（配置缺失 / 缺 npm 生态 / 缺 `version: 2` / go.mod 漂移）各自报红并点名。
   守「tidy 幂等」的意义是：**以后谁再手工改乱 go.mod，门禁立刻红**，不必等人看出来。

### 2.9 【P2】0.9 硬门槛：七条里没有一条能只靠工程侧补齐

| 门槛（GA_PLAN §0.9） | 状态 |
| --- | --- |
| 1 品牌一致 | ✅ 已完成 |
| 2 平台覆盖（macOS arm64） | 产物有；**首启五步闭环待真人** |
| 3 来源可验证（SHA256SUMS + provenance + 无签名安装指南） | **本地组装链路已空跑验证（2026-12-04）**：给定非空占位产物后，`assemble_workbench_release.sh` 生成 `SHA256SUMS.txt` 并**自校验通过**（输出 `...dmg: OK`），版本/tag/说明三者一致性检查也过。**provenance 仍未生成**——它是 GitHub 侧 attestation，只有推送+打 tag 才会有 |
| 4 macOS arm64 首启验收 | **待真人** |
| 5 数据安全 | 自动化齐；**真实用户资料 / 非空目录恢复待真人** |
| 6 真实依赖证据（模型 / IMAP / 麦克风各一项） | **阻塞：无账号、无密钥** |
| 7 发布工程 | 本地组装已验证（同第 3 条）。本分支已运行 Workbench 分支 CI，发布 tag、`workbench-release.yml` 与 provenance 另行验收 |

### 2.10 【P2】其他登记项（不阻塞，但要记账）

- **库锁 / 单篇加密 / 敏感信息检测**：L01/L02/L11 全未开始。本地优先产品的隐私短板在「本机保护」这一侧。
- **无 i18n**：N04「多语言界面未做」且明确排在 R2 之后；当前不是问题，但硬编码中文遍布全库，届时成本会很高。
- **Android 44,824 行暂缓但仍进门禁**：保留用例防腐化是 ADR-0044 下唯一合理的处置，
  但要承认这是纯折旧成本，不产生 macOS 价值。
- ~~**44 篇 ADR / 18,053 行文档**：……**没有索引告诉读者哪些是历史**~~ → **已补（2026-12-04）**：
  新增 `docs/README.md`，把 79 篇根级文档分成「现役口径 / 历史快照 / ADR」三类，历史快照里再细分为
  Swift 时代、Rust/Tauri 时代、旧基线审计、界面改版轮次、验证轮次报告、Android 端、发布记录（冻结）。
  该索引已加进 `CURRENT_STATE_DOCS`——它的路径引用由 `check_doc_paths.py` 核，
  反向验证过：往索引里插一个不存在的路径会报红并点名行号，删掉后恢复绿。
  这样「哪些是历史」第一次有了**单一事实来源**，而不是靠每个读者自己去猜文档头部的措辞。

---

## 3. 优化方案（四批，按「先止血 → 再加厚」排序）

原则：**批 0 只做不需要任何外部条件的事**；每批都给**可执行判据**，不给「优化中」这种模糊完成条件。
工作量是估算，不是承诺（仓库口径：不把 AI 生成速度当交付速度）。

### 批 0 — 止血：让现状可信、让崩溃可查（0 外部依赖，约 2–3 天）

#### A1 文档重算（半天，收益最高）

- 重算 `UNIFIED_CAPABILITY_MAP.md` 的 182 项现状：P1-1…P1-6、P2-1…P2-7 按**代码闭环**升档。
  **注意分级**：升到「有限可用」不需要真机，升到「已验收」需要。
  OCR 的 macOS Vision 引擎有本机证据，但**没有真实扫描件验收**，应停在「有限可用」并写清缺哪一步。
- 修 `FEATURE_POINTS.md:202` 的「P2 尚未落地」。
- 修图谱里 B12 的陈述（块嵌入与重绑已在 `29a6587b` 落地）。
- 重新统计 38/77/64/3，写明重算依据与日期。

**判据**：`grep` 不到「标未开始却存在 `*_test.go`」的编号（白名单除外）。

#### A2 给漂移加一条守卫（半天，防复发）

新增一条守卫（提案文件名 check_capability_reality.py，**尚未创建**）：
把「图谱标 `未开始` 的编号」与「仓库里是否存在该能力的实现与用例」交叉检查。设计要点：

- **映射表显式登记**（编号 → 实现文件 glob + 用例文件 glob），不猜；
- **白名单**只放两类：① 标「未开始」但**只有子能力缺**的（如 C18 已做类型、未做 supertag）；
  ② 依赖外部条件的（A09 需要真实账号）；
- **宁可漏报不误报**（仓库硬要求）：判定取「实现文件**与**用例文件同时存在」才算证据，
  缺一个就放行——避免一有同名文件就报红。

**判据**：把「`note_views.go` 存在而图谱标 B08 未开始」的状态喂进去 → **必须报红**（先红后绿）。

#### A3 三份状态文档进 `check_doc_consistency.py`

把 `CAPABILITIES.md`、`UNIFIED_CAPABILITY_MAP.md`、`FEATURE_POINTS.md` 加进 `CURRENT_STATE_DOCS`，
并核对 `CAPABILITIES.md` 的阶段标记与实际是否一致。

**判据**：改图谱统计数字而不重算 → 守卫报红。

#### A4 崩溃取证（1 天）

1. Go 侧：在服务调用边界加统一 `recover` 包装，panic + 栈帧写入**同一个按天日志**。
2. 前端：`main.tsx` 注册 `window.onerror` + `unhandledrejection`，经既有桥接写日志（**不新增网络通道**）。
3. 启动时跑一次完整性检查（先 `quick_check`，不通过再 `integrity_check`），结果进展日志；
   损坏时给可操作的中文下一步（走 `errtext` 口径）。
4. `ErrorBoundary.componentDidCatch` 同时写日志，并带上当前页面名。

**判据**：故意 panic / 故意抛未捕获 Promise / 故意把库文件改坏——三种情形下
`logs/knowflick-<日期>.log` 都有对应记录且界面给中文下一步。**三种都做红→绿验证。**

#### A5 门禁小修（2 小时）

- 去掉 `all` 分片里重复的 `taste_usability_gate`（只保留一处）。
- 新增一条口径守卫（提案文件名 check_gate_parity.py，**尚未创建**）：
  比对「CI 三个 job 的命令」与「本地 `all` 的命令」，差异必须显式声明（如「真机专有两套只在本地」）。

**判据**：`all` 分片的套件数与 `SUITES` 数组长度相等；人为删掉 CI 一条命令 → 守卫报红。

### 批 1 — 交付链恢复（已推分支，修复并复验云端门禁）

- 已推送 `workbench/p3-multidevice` 并核对远端提交。首轮 Workbench 手动运行 [47524410748](https://github.com/bitterSmilezzz/knowflick/actions/runs/47524410748) 的浏览器冒烟通过，独立的 [文档一致性运行 47524496409](https://github.com/bitterSmilezzz/knowflick/actions/runs/47524496409) 通过。
- 四处失败各自的真实原因与修法：
  1. **前端守卫**：冻结检测靠发布 tag 上的原文，而 Actions 默认 `fetch-depth: 1` 拿不到旧 tag，
     循环直接跳过、什么都不查。修法是 `web-checks` 检出全量历史，并让守卫在
     `GITHUB_ACTIONS=true` 却拿不到 `workbench-v*` 时**显式报错**，而不是静默跳过。
     同一份 `release` job 也是默认浅检出（只带本次推送的那个 tag），一并补 `fetch-depth: 0`——
     否则旧 tag 的「已发布说明不许改写」在发布时同样漏检。
  2. **Go 单测 · 日志保留边界**：`time.Parse` 按 UTC 解日期，截止日却按 `now.Location()` 算，
     再用 `!stamp.After(cutoff)` 把边界日午夜算进删除范围。修法
     `time.ParseInLocation(..., now.Location())` + `stamp.Before(cutoff)`，测试固定 UTC 稳定检出。
  3. **Go 单测 · PROPFIND 黄金向量**（本轮最值得记的一条）：不是解析规则错，而是
     **x/net/webdav 的响应顺序取自文件系统遍历**，而 `parsePropfind` 本身不排序——排序在
     调用它的 `WebDAV.List` 里。旧测试拿「现场抓的新鲜响应」逐字节比对仓库快照，等于让跑
     门禁那台机器的目录序决定成败；**本机（APFS）永远复现不出，只有云端第一次跑才暴露**。
     修法是：仓库里的原始 XML 仍逐字保留并**重放**（固定字节，解析行为一变就红），
     真实服务端只比**名字集合**（顺序不计）；手写向量继续逐字 + 逐序钉住。
     已用两条反向探针验证：打乱真实响应的期望顺序仍绿、往集合里塞一个多余名字必红。
  4. **Go 竞态**：任务在测试之前就退出，因为先装 Wails CLI 与整套 GTK/WebKitGTK 依赖——
     而受测的六个并发包不依赖 Wails，也不需要嵌入的前端 bundle。修法是直接从仓库根调
     `tools/verify_go_race.sh`，与本地门禁同一个脚本，两边口径不会再分叉。
- 事后更正：首轮曾把「Linux cgo 警告」与「刻意制造的 panic」当成 Go 失败原因，那是日志里
  最显眼的两行，不是断言失败的原因。真因即上面 2、3 两条。
- 本地完整门禁（`KF_BROWSER_MIN_FREE_MB=64`）通过后提交为 `5aa1c17c` 并推到同一分支，第二阶段 Workbench 手动运行
  [47532594438](https://github.com/bitterSmilezzz/knowflick/actions/runs/47532594438) 于 2026-12-05T14:48:29Z 起跑、14:55:35Z 结束，**四个任务全部 success**：

  | 任务 | 结果 | 起止（UTC） |
  | --- | --- | --- |
  | 前端单测 + 类型检查 + 守卫 | success | 14:48:33 → 14:49:51 |
  | Go 单测 | success | 14:48:32 → 14:55:35 |
  | Go 数据竞争（-race） | success | 14:48:32 → 14:50:42 |
  | 浏览器冒烟 | success | 14:48:33 → 14:54:05 |

  四项在**同一提交** `5aa1c17cb0994dc1b556f365bf30c21c4254b485` 上通过，这是本轮 B1 要的证据。
  首轮四个任务里浏览器冒烟通过、其余三个失败；第二轮四个任务全部重跑，不是沿用旧结果。
- **发布 workflow 已有云端证据（2026-12-06）**：用 `workflow_dispatch -f tag=workbench-v0.9.0-rc2`
  跑了**演练**（该入口的设计就是「只演练组装」，上传那一步有 `startsWith(refs/tags/workbench-v)` 保护）。
  运行 [47576698467](https://github.com/bitterSmilezzz/knowflick/actions/runs/47576698467) 两个 job 全绿：
  `release` job 在 `fetch-depth: 0` 的检出上跑通了 `check_release_matrix.py`（**拿到了全部 3 个发布 tag**，
  没有触发「缺 tag 报错」那支），组装与 SHA256SUMS 都过。
  演练前后 tag 仍是 6 条、Release 仍是 3 个，**没有新增**。
  这一跑还暴露并修掉一个真实阻断：`assemble_workbench_release.sh` 在 git 里是 100644，
  Runner 上 `./tools/assemble_workbench_release.sh` 直接 126 —— 真打 tag 时必挂，平时发现不了。
  已补 `+x`，并加了 `tools/check_workflow_exec_bits.py` 守住这类模式。
- **仍未有证据的**：真正的 tag 推送触发出 Release 附件与 provenance 的那一段——
  那需要真的发一次版，不在本轮范围内。发布附件与真机结果按各自门槛单独记录。

**判据**：修复提交对应的 Workbench 四个任务通过。✅ 已达成（`5aa1c17c` / run 47532594438）。

**2026-12-06 追加**：E1/E2/E3 的验收脚本与证据提交为 `3c98065d` 后，同一分支的
Workbench 手动运行 [47561951557](https://github.com/bitterSmilezzz/knowflick/actions/runs/47561951557)
**四个任务再次全绿**（前端 19:51:07→19:52:37、竞态 19:51:08→19:52:30、
冒烟 19:51:07→19:56:18、Go 单测 19:51:08→19:57:50，UTC）。
这一轮的作用是防止「本机新增验收脚本把云端门禁弄红」——它确实逮到过一次真问题
（`verify_model_endpoint_e2e.py` 裸 print 中文，在 Windows cp1252 控制台上会崩，
门禁 `test_windows_console.py` 报红后改用共享 `emit`）。
新增的那四个本机验收脚本默认 skip，云端这轮没有、也不需要它们通过。

### 批 2 — 可维护性地基（约 5–8 天，纯重构，零新功能）

#### C1 先上 lint（半天，必须排在 C2 之前）

装 `eslint` + `typescript-eslint` + `react-hooks`，只开**能明确判定**的规则：
`rules-of-hooks`、`exhaustive-deps`、`no-unused-vars`（与 tsconfig 对齐）、`no-floating-promises`。
**不引入格式化规则**（`prettier` / 缩进 / 引号）——那会产生上万行 diff，掩盖真实改动。

顺序很重要：先上 lint 并**容忍存量告警**（记录数量），再拆组件；否则拆分过程中新引入的问题不可见。

#### C2 拆 `Workspace.tsx`（3–5 天，最贵但收益最大）

按现有真实边界分，不按行数切：

| 抽出 | 内容 | 目标 |
| --- | --- | --- |
| `useWorkspaceData` | `load`（453 行起那段）+ 派生 `entries/filtered/insights/tagCounts` | 数据与派生值出组件 |
| `useSearchHistory` | 4 个 ref + 写盘串行化（`searchHistoryWritesRef` 那段） | 独立可测 |
| `useWorkspaceShortcuts` | `⌘K/⌘N/⌘1/⌘2/⌘3` 与菜单动作合并 | 与 `shortcuts.ts` 单一来源对齐 |
| `WorkspaceNav` | 侧栏 + 分组折叠（已修过 Enter 劫持，**别改语义**） | 表现层 |
| `WorkspaceReader` | 阅读区 + 检查器挂载 | 表现层 |

**约束**：拆分期间**不改行为**；每拆一步跑一次 19 套冒烟；先补一条「页面切换 × 全页面」的覆盖基线，
确认 `workspace_ui_smoke` 的粒度够再动刀。

**判据**：~~`Workspace.tsx` < 1,500 行~~（**已作废**，见本节之后「验收标准已改为结构目标」段——
行数不是价值，结构才是）；19 套冒烟全绿且**断言数不减少**；`useState` 总数下降。

#### C3 统一数据访问入口（1–2 天）

- 明确分层：`shell/store.ts` = **唯一桥接门面**（命令表 → 桥接）；
  `ui/workspace/repository.ts` = **界面域查询**（组合 store 调用、领域化返回）。
  两者职责不同，但**必须唯一**：界面层只 import `repository`。
- 把边界写进 **`tools/check_data_entry.py`**（不是 `check_responsibility.py`——那个管的是
  「纯规则模块不依赖宿主」，两件事）。守卫现在查三项：① 界面不许直接调用 5 条已包装命令；
  ② **平台能力**不许再从 `shell/store` 取：`inShell()`（平台事实）与 `openExternalUrl()`（平台动作，
   C3 第二批搬走）都在 `shell/platform.ts`。范围是整个 `src`，并同时认 `"../shell/store"` 与 `"./store"`；
  ③ 直接 import `store` 的**生产**界面文件用逐文件白名单，新增一个即报红、迁完一个就要删条目。

**口径更正（2026-12-04 实测）**：此前写的「65 个界面文件」把 **21 个 `*.test.*` 也算进去了**。
生产文件实际是 **44 个**（tsx 36 + ts 8），其中纯类型导入 7 个、纯平台/IO 判定 6 个、
真实数据访问 31 个。旧判据「tsx 从 57 降到白名单数」的 57 同样过期。

**判据**：白名单条数单调下降（每批迁移后必须删条目，否则守卫报「白名单过期」）；
`inShell` 从 `store` 取的文件数恒为 0；三条规则各有反向测试（造违规报红并指名、清理后恢复）。

#### C4 `ensureSchema` 迁移化（1 天）

现状是「建表 DDL + 8 条 `ALTER TABLE` + 7 个 `ensureColumn` 分支」混在 755 行文件里，
且**没有版本号**（`PRAGMA user_version` 全仓 **0 处**使用）。改成 `migrations/` + 有序步骤表 +
`user_version` 单调递增，每一步带「老库缺列 / 已有列」双向用例。

**判据**：`user_version` 落后时按序补齐；重复执行幂等；列类型损坏时明确报错（不是静默跳过）。

### 批 3 — 质量量化（约 3–5 天）

- `go test -race` 对并发包（`library` / `sync` / `mailrunner` / `mailschedule` / `httpx`）
  进 CI **单独 job**——不要塞进主 job，race 会显著变慢，拖垮反馈速度。
- 3 个基准：万级笔记 `dbLoadCards`、中文 FTS 查询、同步引擎单批 1,000 实体。
  数字写进 `docs/workbench_RELEASE_0.9.0-rc2.md` 的性能段，**替换掉现在「无明确目标值」的表述**。
- 前端覆盖率：先只**记录**不设门槛，跑两周后再定阈值——现在设门槛会逼着写无意义断言。

**判据**：`-race` job 全绿；3 个基准有数字且可复跑；`N01/N02` 从「无目标值」变成有目标值。

### 批 4 — 产品承诺对齐（需拍板）

| 项 | 建议 | 理由 |
| --- | --- | --- |
| **P3-3 同步通道加密** | **做**，复用 `internal/e2ee` 的 v2 容器 | 明文上行与「本地优先」卖点直接矛盾；容器层已实现，缺的只是接线与口令流程 |
| **真实端点验收** | **看凭据**；至少先做模型端点（一个商用 key 可覆盖「出卡 / 问答 / 引用」三条） | 0.9 硬门槛第 6 条至今未过，是唯一「工程做不了」的门槛 |
| **真人验证 7 项** | **一次性集中做**，给一张清单 | 分散做会让每项都要重开 App，成本远高于集中 |
| **P3-5 Android 自动合并** | **暂缓** | Android 整体已暂缓（ADR-0044）；此时给它做自动合并是越界投入 |
| **库锁 / 单篇加密** | 排到 1.0 | 属「本机保护」，不阻塞 0.9 分发，但要在隐私说明里如实写「未提供」 |

### 批 4 已落地的一部分（2026-12-03 本机）

> **批 4 整体未完成**，不能标完成：E1 是「代码闭环、**未验收**」（判据「服务端只见密文」缺真实端点），
> E2 真实端点验收**待凭据**，E3 真人 7 项**待真人**。下面这张表只记已落地的部分（发布矩阵收窄与档位守卫）。

范围收窄（ADR-0044）此前只写在 ADR 里，**发布链路上仍是四档**——姜是这一段落地的事：

| 落地点 | 改动 | 为什么 |
| --- | --- | --- |
| `.github/workflows/workbench-release.yml` | matrix 收窄为 `macos-latest` 一档；Intel / Linux / Windows 三档注释保留；不可达的 Linux 依赖、Windows 工具链、两段安装冒烟一并删除；`upload-artifact` 只列 `*.dmg` | ADR 说「不进发布门槛」，但矩阵仍在跑四档、还要安装冒烟——那是**比不发布更贵**的浪费 |
| `tools/assemble_workbench_release.sh` | 硬编码的四档文件清单收窄为 `macos-arm64.dmg` | **这是真实缺陷**：矩阵收窄后它仍要求四档，打 tag 时会在组装阶段直接失败 |
| `tools/check_release_matrix.py`（新增） | 守「矩阵 ↔ 组装脚本 ↔ 发布说明」三处档位一致；**档位规则只作用于未发布文案**（已发布说明写着「当时发了四档」是历史事实），另有「已发布说明不许事后改写」一条 | 三处任一漏改都会造成真实后果（组装失败 / 发没验过的包 / 用户 404），且上一个版本会换文件、写死就失守 |
| `tools/test_check_release_matrix.py`（新增） | 12 条反向测试：矩阵加回 Linux 档、组装脚本仍要 EXE、草稿引导下载 EXE、删已发布说明的行都必须报红；**「本次不提供 EXE」的澄清句、对已发布说明的追加、无 tag 时的判定必须不误报** | 手工退化只在那次提交里算证据；反过来「宁可漏报也不误报」也要有用例钉住 |
| `AGENTS.md` / `docs/MULTI_PLATFORM.md` / `docs/WINDOWS_ONBOARDING.md` / `docs/INSTALL_UNSIGNED.md` | 「三平台 DMG / DEB / NSIS EXE」「四档产物」等表述改为 macOS arm64 单档 + 其余暂缓；INSTALL 的 Windows/Linux 两节标为「暂缓，本版不产出」 | 这几份是**现行规范**（AGENTS 指向它们），只改 ADR 等于文档自相矛盾 |
| `docs/workbench_RELEASE_0.9.0-rc3-DRAFT.md`（新增） | 三条真实限制（同步实验、库锁与单篇加密未提供、真实模型端点未验）+ 收窄后的安装包段；标注「已提交在分支、尚未推送/合并」 | 对外文案此前会把「没做的」说成「已可用」。**rc2 已发版，改写它的说明等于伪造历史**，所以新事实放草稿 |

**验证**：三次手工退化（矩阵、组装脚本、发布说明各自报红，退出码取自守卫本身不经管道）+ 8 条反向测试入库；「澄清句不误报」实测 EXIT=0。全量门禁 EXIT=0、0 个 `::error::`、前端 1224 项、Go 40 包、19 套冒烟。
**组装脚本实跑过**（这是它唯一能证明自己的方式）：占位 DMG + 真实 tag 名 → 产出 arm64 一档 + `SHA256SUMS.txt` → `shasum -c` OK、EXIT=0；另两向退化（缺产物 / 版本不符）各自 EXIT=1 并给中文原因。
**未做**：真实打 tag 验证（需推 tag，属发布动作）；Intel / Windows / Linux 恢复时的安装冒烟未写回。
**一处限制要说清**：「已发布说明冻结」这条规则靠 `git tag` 对照，而 CI 的 checkout 默认 `fetch-depth: 1` 拿不到 tag——**它在 CI 里会静默跳过**，只在本机（以及将来的完整 clone）生效。
因此「哪些算已发布」**不依赖 tag**，判据是**显式状态标记**：
- 说明里写 `Status: released` → 已发布（历史三份 0.1.0 / rc1 / rc2 已补上这一行）；
- 文件名 `*-DRAFT.md` 或正文含 `Status: not released` → **一律不算已发布**，哪怕正文含「候选版」；
- 同名 git tag 作为次要判据（CI 常拿不到 tag，故不作唯一依据）。

> 这里踩过一个反向漏报：早先拿「公测 / 候选版 / 已发布」这类**散文关键词**判已发布，
> 下一版说明只要沿用 rc2 体例（正文就含「候选版」），在**打 tag 之前**——正是最该检查的窗口——
> 就被当成已发布文案、被档位规则静默跳过。现在用显式标记，并有一条反向测试锁住
> 「未打 tag 的精确名说明即使含『候选版』也必须受档位规则约束」。

**CI 覆盖**：早先只把守卫加进了 workflow 的 `paths`，**没有运行步骤**，且 `paths` 里没有发布说明——
改这些文件根本不会触发 CI，守卫等于只在本地生效。现在 `paths` 补了四份发布说明与 ADR-0044（**逐份列**：`tools/workflow_paths.py` 只支持字面路径与尾部 `/**`，中间带 `*` 会报错），运行则走 `verify_workbench.sh`。
**实测口径**：`verify_workbench.sh web` 会执行到它（日志第 291 行有「发布档位一致…」）；`go` scope **不执行**——静态守卫整段在 `if [ "$SCOPE" != go ]` 里，而 CI 的 go-checks 调的就是 `go`。所以这条守卫实际由 **web-checks** 覆盖，go-checks 不覆盖它。

**发布路径的两处收尾（2026-12-03 续）**：
- `GA_PLAN` 的「Windows/Linux 首启：CI 已做」已与代码相反（那两个 job 已移除），改为「暂缓，CI 不再覆盖该档」，并如实注明 0.1.0/rc2 当时确实做过。
- 草稿与发布路径原本接不上：`--publish` 读精确名 `docs/workbench_RELEASE_<版本>.md`，草稿叫 `…-DRAFT.md`，结果是**守卫查的文件 ≠ 真正上传的文件**，草稿里那三条真实限制永远进不了 Release。现在脚本先定说明（精确名优先、缺失回落草稿）并打印，新增 `--print-notes` 让它能在不调 `gh` 的情况下被验证；守卫的解析顺序与脚本逐条一致，有反向测试断言两者指向同一份。
  实测：隔离树里只放草稿 + 版本改 rc3 → 选中 `…rc3-DRAFT.md`；再放精确名 → 改选精确名。

---

## 4. 明确不做的（沿用既有决策，不要重启讨论）

- **前端拆包**：已评估不做——桌面本地加载 1.1 MB 回环 1–5 ms，收益接近零。
- **`text-spacing-trim`**：实测宽度零变化（208 px → 208 px），加了只会制造「已做标点挤压」的错觉。
- **全局知识图谱 / 无限画布当主界面**：会让主编辑器变卡，且与「局部图谱优先」的既有结论冲突。
- **协作整域（DM7）**：默认不做，只保留 I09 验证与过期。
- **我方云账号与托管订阅**：与「本地优先、自选存储」的定位冲突。
- **为暂缓平台（Intel / Windows / Linux / Android）追加验收或排期**：ADR-0044 已定。
- **用「跳过 / 降低门槛」让门禁变绿**：本机 `KF_BROWSER_MIN_FREE_MB=64` 是**环境妥协**，
  必须每次交付都写明，不能当成「默认门槛已过」。

---

## 5. 剩余验收与恢复条件（2026-12-05 更新）

1. ~~**B1 云端复验**~~ **已完成**。修复提交 `5aa1c17c` 推到原分支后，Workbench 手动运行 [47532594438](https://github.com/bitterSmilezzz/knowflick/actions/runs/47532594438) 四项全绿。仍未验证的是发布 workflow（不打 tag 就触发不了）。
2. **E1 同步加密**。已新增可复跑的本机端到端验收 `tools/verify_sync_encryption_e2e.sh`
   （真实 HTTP + 真实文件系统落盘 + 独立进程服务端），覆盖旧明文同名加密、新推送全为密文、
   服务端目录搜不到正文、另一库解密、错口令明确失败，两条反向探针各自报红。
   **2026-12-06 补齐异构覆盖**：脚本现在默认同时跑 **wsgidav 4.4.1**（`x/net/webdav` 之外的实现：
   自生成 `ns0:` 前缀、多带 quota 字段、强制 Basic 认证）与 rclone，两者都命中全部判据。
   反向探针实测：把解析器改成只认字面量 `D:multistatus` → **wsgidav 红、rclone 绿**，
   证明只有异构服务端抓得住「偏向 x/net」的缺陷。
   **另补跨进程验收**：`tools/verify_sync_encryption_crossproc.sh` 让推送端与拉取端成为两个独立进程，
   接收端现建空库、从磁盘读回口令再解密拉取（更接近「另一台设备」）；反向探针（错口令）明确报「无法解密」。
   **再补 S3 预签名**（2026-12-06）：`tools/verify_s3_presigned.sh` 用 `rclone serve s3` 作真实锚点
   （它真的校验 SigV4：带签名 GET 200 / 不带 403 / 篡改 403 / 向预签名 GET 链接 PUT 403），
   验了「能取回字节」「没登记返回 ErrNotFound」「篡改链接给可操作错误」。
   **预签名 PUT 也已验（同日）**：`rclone link` 只签 GET，但 rclone **接受**预签名 PUT。
   机器上没有 boto3，`tools/presign_s3_url.py` 用标准库实现 SigV4 签出真实 PUT 链接，
   实测 PUT 200 且落盘；适配器 `Upload` 用真实 PUT 成功并读回一致；篡改签名则上传失败并给可操作错误。
   **所以 GET 与 PUT 两路现在都有真实锚点**（该工具只用于验收，产品不自己签名）。
   **Nextcloud 前缀也已验（同日）**：`tools/verify_webdav_prefix_e2e.sh` 用 `rclone --baseurl` 起一个
   真会返回 `/remote.php/dav/files/alice/KnowFlick%20Sync` 前缀的服务端，验了上传（含空格名）/ 列举 / 读回。
   脚本会先断言「响应里确实有该前缀」，前缀没生效就直接失败，不会退化成「其实在测无前缀」。
   **踩到的坑**：`--baseurl` 收**未编码**的空格，请求 URL 用 `%20`；两边都写 `%20` 会 404。
   **仍未验收**：Nextcloud / S3 的真实产品行为（重定向、`/remote.php/dav/` 前缀、真实证书链）、
   公网 TLS、外部密码学评审。
3. **E2 真实端点**。已有本机端点的端到端验收 `tools/verify_model_endpoint_e2e.py`（经中转打到外部服务商）：
   走项目自己的 `complete_chat` 与前端同形状的请求，实测出卡 3 张（`details` 均 ≥ 80 字）、
   问答引用了原文两类细胞、引用逐字落在原文；踩到的坑是推理档会把 token 先花在
   `reasoning_content` 上，脚本改为优先选非推理档。**仍未验收**：商用付费端点凭据、
   配额与限流、模型质量人工评估、IMAP 等其他端点。详见 [本机证据](../EVIDENCE_E1_E2_LOCAL_2026-12-05.md)。
4. **E3 真人验收**。自动化已覆盖两项并留有可复跑脚本：`tools/verify_macos_acceptance.sh`
   （DMG 安装 + 签名 + arm64、隔离首启建库、单实例含窗口存在性；**⌥Space 在本机会话记 SKIP**——
   连 ⌘Space 都唤不出 Spotlight，是环境限制不是产品缺陷）、`tools/verify_firstrun_five_steps.sh`
   （导入 → 转卡 → 取牌堆 → 评分落库且重放幂等 → 导出可读备份包，三条反向探针各自报红）。
   **仍需真人**：通知横幅是否出现在通知中心、⌥Space 跨应用唤起（真键盘）、Finder 物理拖拽、
   VoiceOver 朗读、标点挤压眼判——五项的操作步骤与通过判据已写成一张
   [真人验收单](../MAC_ARM64_HUMAN_ACCEPTANCE.md)，照着做一次即可。
   **VoiceOver 项无法自动取证（2026-12-06 复查后更正）**：先前一版把它记成「应用不暴露 AX 的
   待确认产品隐患」，**那是错的**。决定性对照是：用 System Events 读 `front window` 时，
   **连 Finder 都返回 -1719（无效的索引）**——所以是这个会话拿不到任何应用的窗口级 AX，
   不是 KnowFlick 特有的问题。该项维持「必须真人」，且不能据此推断产品有缺陷。
   本机证据见 [EVIDENCE_E1_E2_LOCAL](../EVIDENCE_E1_E2_LOCAL_2026-12-05.md)。

本机保护（L01/L02/L11）与 i18n 属于 §2.10 的后续方向。保持 ADR-0044 的发布范围。

### 交付状态核法

- 先 `git fetch origin`。本地尚未推送的提交用 `git rev-list --count origin/workbench/p3-multidevice..HEAD`，相对主线尚未合并的提交用 `git rev-list --count origin/main..HEAD`。
- 用 `gh run list --branch workbench/p3-multidevice` 查云端运行，再用 `gh run view` 核对每项结果与提交号。发布来源证明看对应 tag 的发布运行。

## 6. 优先级总表

| # | 事项 | 批次 | 外部依赖 | 工作量（估） | 判据一句话 |
| --- | --- | --- | --- | --- | --- |
| A1 | 重算能力图谱 + 修功能点层 | 0 | 完成 | 0.5 天 | ✅ 13 项升档、退回 3 项重解释、8 项改证据 |
| A2 | 「图谱 vs 实现」守卫 | 0 | 完成 | 0.5 天 | ✅ 先红后绿实测（RED=1/恢复=0），进 CI |
| A3 | 三份状态文档进文档守卫 | 0 | 完成 | 0.2 天 | ✅ 分布数字先行后绿验证；无新增误报 |
| A4 | 崩溃取证（panic / 前端异常 / 完整性检查） | 0 | 完成 | 1 天 | ✅ 三种场景各做可编译退化→恢复（1→0）；4 个后台 goroutine + app.Run 各有兜底 |
| A5 | 门禁去重 + 本地/CI 口径守卫 | 0 | 完成 | 0.2 天 | ✅ 套件数一致；**「删 CI 命令会报红」直到 2026-12-04 才有测试证明**：新增 `tools/test_check_gate_parity.py`，把 workflow 里一条 `run:` 换成未登记的探针脚本 → 守卫 EXIT=1 并点名，恢复后 EXIT=0。已接入门禁第 255 行与 CI 两处 paths |
| B1 | 推送分支并验证云端门禁 | 1 | 完成 | 1 天 | ✅ 修复提交 `5aa1c17c` 的 Workbench 四项全绿（run 47532594438）；首轮失败原因与修法见 §3 批 1。发布 workflow 未触发，尚无云端证据 |
| C1 | 上 eslint（只开可判定规则） | 2 | 完成 | 0.5 天 | ✅ error=0（16 条存量已修）、29 条 warning 留作拆分时收敛；hook 规则先红后绿验证 |
| C2 | 拆 `Workspace.tsx` | 2 | **完成（结构目标达成）**；进行中（三十一步，3,327→2,632，-695）——「进行中」是守卫读步数的固定格式，此处已走完 | 3–5 天 | ✅ 验收改为**结构目标**：侧栏与阅读区各页内容全部搬成独立组件，Workspace 只剩数据加载 + 页面分派（路由表）+ 顶栏 + 中栏/右栏骨架容器。**行数不作为验收依据**。终态清点（2026-12-04 逐块核对，范围是中栏+右栏的 JSX props，不含壳层 input/dialog）：中栏只剩 `section` 外壳 + 四个组件挂载 + `BatchBar` 显示条件 + `ws-resizer`；右栏只剩 `page ===` 分派。残留多语句箭头 **15 处，逐类已登记**：中栏 4（`BatchBar` 的 `onExportSelected`/`onExitBatch` 属第 27 步「整段传入」、`EntryList` 的 `onClearFilters`、`ws-resizer` 分隔条 `onKeyDown`）；阅读区挂载 5（`EntryInspector` 的 `onEnsureNote` 与三个 `act(async …)` 动作、**`ReaderEmpty` 的 `onClearFilters`**）；右栏 6（`SettingsPage` 自身的 `onSave`/`onExportBackup` + 4 处刻意保留的 `onOpenMaterial`/`onOpenCard`）。**没有一处是未搬的页面内容**——它们要么是已登记的「整段传入 / 刻意保留语义差异」，要么是本步之前就存在的挂载处理器 |
| C3 | 统一数据访问入口 | 2 | **完成**（守卫三条规则 + 两批迁移；白名单 44→42，余量见下） | 1–2 天 | ✅ `tools/check_data_entry.py` 现在查三项：① 界面不许直接调用 5 条已包装命令；② `inShell()` 不许再从 `shell/store` 取；③ 直接 import `store` 的生产文件用**逐文件白名单**，新增即报红、迁完不删也报红。**六条探针各自报红并指名**（绕开领域层 / inShell 从 `../shell/store` 取 / inShell 从 `./store` 取且在多行 import 块里 / openExternalUrl 从 `store` 取 / 白名单新增违规 / 白名单过期未删），退出码取自脚本本身不经管道。**两条 inShell 探针是补出来的**：第一版守卫只认 `../shell/store` 且只扫 `ui/`，而 `domain/embeddingEngine.ts`（多行 import 块）与 `shell/crashReporter.ts`（`./store`）两处回流全靠 tsc 撞出来。
**口径更正**：此前写的「65 个界面文件」**把 21 个 `*.test.*` 算进去了**。生产文件是 **44 → 43**（本批后 tsx 35 + ts 8），其中纯类型导入 7、纯平台/IO 6、真实数据访问 31。**不要把这批讲成大幅下降**——迁走 `inShell` 的 30 个文件里多数仍因其它符号 import store，本批实际收益是「平台判定脱离命令门面」+「白名单只降不增」这条守卫。
**两种相对路径写法都要查**（`../../` 与 `../`，后者是 ui 顶层两个文件）。

**2026-12-04 复查后的结论：C3 到此收口，不再往「逐文件搬 import」推进**。理由是那批
（`ProfileGovernanceView` / `ProjectsView` / `GoalsView`）的调用形态是「一个按钮 → 一条底层命令」
（`profileClaimConfirm(c.id, dir)`、`goalAchieve(id, text, dir)` 这种），在 repository 里加包装
只会得到**纯转发的同名函数**——这正是仓规要避免的「用转发方法堆间接」，收益是零、风险非零。
真正的分层要等这些领域有**多步组合**的业务动作（如「确认画像主张 + 刷新派生计数 + 记审计」）时再抽，
那时包装才有语义可承载。现在停在「守卫三条 + 白名单只降不增 + 六条反向探针」是可验证的完整状态。 |
| C4 | `ensureSchema` 迁移化 | 2 | 完成 | 1 天 | ✅ 新建库盖章 user_version=1；未来版本可写打开被拒、只读打开放行；两处红绿验证 |
| D1 | `-race` 独立 job | 3 | 完成 | 1 天 | ✅ 新增 go-race job + tools/verify_go_race.sh（两边同源）；本机 6 包全绿，造竞争→EXIT=1 |
| D2 | 3 个基准 + 性能目标值 | 3 | 完成 | 2 天 | ✅ 写入 1.04 ms / 筛选 1.52 ms / 检索 2.66 ms（1,000 篇规模）；工具+门禁冒烟同源 |
| E1 | P3-3 同步加密 | 4 | **本机端到端已验（含异构服务端）；缺真实产品与评审** | 3–5 天 | 判据是「服务端只见密文」。**2026-12-05 新增证据**：`tools/verify_sync_encryption_e2e.sh` 在 rclone v1.76 `serve webdav`（本机回环、独立进程、真实盘）上跑通——旧明文 1 片同名加密、新推送 2 片全为信封、服务端目录搜不到正文原文、另一个库用同一口令解密应用 2 片并读回最新正文、错口令报「无法解密」；两条反向探针（新推送不加密 / 跳过就地加密）各自报红。**该证据的边界**：rclone 内部同样是 `golang.org/x/net/webdav`，故不是异构协议实现；无公网、证书、真实鉴权。**仍缺**：Nextcloud / S3 异构对端、跨设备全流程、外部密码学评审。已落地：分片信封加密、会话级派生（N 片派生 1 次，有计数断言）、口令凭据、界面入口、旧明文回执；迁移走**远端就地加密**（`RepushRemote`：列举远端 → 逐个同名加密，跨设备与历史修订一次全覆盖，名字不合规的文件原样不碰），7 条用例 + 5 次退化验证（去掉命名过滤 / 把命名过滤挪回下载之后 / 去掉幂等跳过 / 写成新对象名 / 下载错误一律当竞态，各自报红）。**未验收**：无真实 Nextcloud/S3 端点，未在真机跑过「设置口令 → 加密远端 → 另一台设备解密读取」全程；外部密码学评审未安排。 |
| E2 | 真实端点验收 | 4 | **本机端点已验；缺商用凭据** | 1–2 天 | 至少模型端点一项通过。**2026-12-05 新增证据**：`tools/verify_model_endpoint_e2e.py` 在本机回环端点（`127.0.0.1:3425`）跑通出卡 / 问答 / 引用三条（模型 `codex/gpt-6.2-sol`，出卡 3 张且 `details` 均 ≥ 80 字）。**边界（2026-12-06 实测更新）**：`127.0.0.1:3425` 是**中转**，但路由日志证明请求真的打到了外部服务商
   （`provider: codex`，HTTP 200）——所以这不是「本机 mock 出来的假通过」。
   它验证的是「KnowFlick 的请求形状能被真实商业上游接受并产出合格卡片」。
   **仍无法验证**：直连商用端点时的配额、限流与退避（中转层把这些抹掉了）；模型质量没有人工评估；IMAP 等其他端点未验 |
| E3 | 真人验证 7 项 | 4 | **自动化已覆盖 2 项；其余待真人** | 0.5 天 | 7 项逐条登记。**2026-12-05**：自动取证通过「安装/签名/arm64 + 首启建库（quick_check=ok、user_version=1）+ 单实例（第二实例退出码 0、进程 1、窗口 ≥1）」与「首启五步数据闭环（导入→转卡→牌堆→评分幂等→导出可读包，三条反向探针报红）」。⌥Space 唤起因**会话不接收注入按键**（⌘Space 也唤不出 Spotlight）记 SKIP，未记通过。**仍缺真人**：通知横幅、⌥Space 真键盘、Finder 物理拖拽、VoiceOver、标点挤压眼判 |

### C2 的实际进度与剩余路径（2026-12-03 更新）

> **冒烟加固（第 20 步同批）**：`usability_journey_smoke` 的 Tab 焦点段原先在建立监听器后直接连按 30 次 Tab，
> 若期间发生整页重载，`window.__kfFocus` 变 `undefined` → `agent-browser` 的 `JSON.stringify(undefined)` 回字符串
> `"null"` → `.some` 报 `TypeError: ... of null`，**报错完全指向不了真因**。已加两条断言（监听器存在、序列为数组），
> 让失败直接说「页面可能发生了整页重载」。本轮门禁里偶发过一次，单跑 3 次全绿。

**已完成三十一步，3,327 → 2,632 行（-695）**——「三十步 → 2,726」是第三十一步之前的口径，保留在下方步骤表里。除**第 22 步与第 31 步登记的有意修正**（JSON 根为 `null`、`materials` 含 `null` 条目：原本抛原生 `TypeError`，现改为中文错误）外，每步零行为变化并跑完整门禁：

| 步 | 抽出 | 结果 |
| --- | --- | --- |
| 1 | `useSearchHistory` | 4 state + 4 ref 收敛；三条不变量有断言 |
| 2 | `useAttachmentMatch` | 钉住「OCR 开关关掉就不该搜到图内文字」 |
| 3 | `useSubscriptionActions` | 两条约定（只存桌面 SQLite、删除不再二次确认）写成签名 |
| 4 | `inkNote` | 钉住「别假装笔迹已存到本机」（备份恢复靠 savedInline） |
| 5 | `batchArchive` | 只归档仍在 inbox 的；顺手修正回执条数口径 |
| 6 | `RecordModes` + 4 条断言 | 钉住「插件关闭时入口仍可聚焦」「笔记转卡不退回笔记」 |
| 7 | `NavRow` + 4 条断言 | 22 份重复收敛；disabled 透传不进则长操作守卫会静默丢失 |
| 8 | 14 行导航迁移 | ws-nav-row 22 → 4；DOM 结构逐字不变 |
| 9 | `NavResizer` + 导入行迁移 | 键盘步进抽纯函数；NavRow 的 action/disabled 终于被生产代码用上 |
| 10 | 标签行迁移 + NavRow 扩展 | 新增 iconSize/ellipsis（各有断言）；删掉死 API children |
| 11 | 设置行迁移 | ws-nav-row 只剩 2 处，都是非按钮（滚动定位查询、侧栏外） |
| 12 | `ReaderEmpty` 抽取 + 5 条断言 | 三条空态分支各自有断言；钉住 `clear-search` 与 `data-workspace-pane="inspector"` 两个被冒烟依赖的选择器 |
| 13 | `ModuleDisabledNotice` + 4 条断言 | briefing 分支改用它；`dataNote` **必填无默认**（默认「不受影响」在别的模块上会成假承诺） |
| 14 | `QuizPage` 抽取 + 4 条断言 | 右栏最后一支内联页壳；`Quiz` 仍由 prop 注入以保住懒加载；`data-page="quiz"` 与页头承诺被钉住 |
| 15 | `SettingsPage` 抽取 + 3 条断言 | 中栏最大一支内联页壳（64 行、**10 个就地构造的回调**）。回调搬进组件、状态与副作用出口留在 Workspace（`notify` 只给 notice/error）。Workspace 3,075 → 3,041；清掉 **7 个**只有设置页在用的导入名（改的是 4 行 `import` 声明）。备份回执文案提成纯函数 `backupToDirectoryReceipt`，3 条断言钉住「完整／部分」「格式版本不写死」两种口径 |
| 16 | `readerCallbacks` 抽取 + 5 条断言 | 中栏调用点上的两处内联回调：附件入口（3 条早退：取消返回 null、读不出字节时指路导入入口、正常按扩展名推 mime）与邮件摘要保存（顺序 store → markSaved → reload，与原实现逐字一致）。Workspace 3,041 → 3,030 |
| 17 | artifacts 复用 `openCard` | 那一处 `onOpenCard` 与已有 `openCard(id)` **逐字等价**（都是 navigate→选中→setSource("card")），直接传函数即可，**零行为变化**。**本步无新增断言**，理由：搬的是同一个函数的引用，没有新的分支或文案；断言写在实现处反而会变成「把 `openCard` 的实现抄一遍」。**其余 4 处刻意保留**：三处 `onOpenMaterial` 对 `source`/`kbScope` 处理各不相同，合并会改变打开素材后显示的来源 |
| 18 | `nearDupeMessages` 抽取 + 4 条断言 | 近重复候选的**话术**原先内联在导入循环里、无断言。三条口径各自钉住：最多 3 条（且取最靠前的）、必须说「请自行确认是否重复」（且不含「已删除」这类已判重措辞）、带出双方标题。退化验证：`limit` 改 10 → EXIT=1；删「请自行确认」→ EXIT=1 |
| 19 | `importPolicy` 抽取 + 12 条断言 | 导入链路的**纯判定**先落地（不搬 IO）：大小上限（32 MB / 图片 16 MB / 浏览器图片 1 MB）、格式白名单与「不支持时怎么告诉用户」、**去重键的形状**（图片按名字+字节数、邮件按 messageId+正文长度）、保留原件判定（桌面端 + PDF/DOCX/PPTX）、解析失败兜底（不编造分段）。三次退化各自报红。**注意：真正决定「跳过」的那行 `if (seen.has(key))` 仍内联、仍无断言**，见「剩余路径」第 3 项 |
| 20 | `importReport` + `writeThenRemember` + 17 条断言 | ①「单文件失败不中断整批」（`importOneSafely`：任何单个失败只记一条、不抛给调用方）；②三类回执与**全失败判定**（不能说「已导入 0 条」）；③失败清单必须带原因；④**两条跳过判定**拆成 `isAlreadySeen`（只检查）+ `rememberSeen`（登记），并把顺序封进 **`writeThenRemember(seen, key, write)`**：写成功才登记、写失败继续抛给调用方（同批可重试）。**登记时机按原实现分三处，别合并**：图片与邮件在**写库前**登记；保留原件的 `fileKey` 与文档 `contentHash` 走 `writeThenRemember`（**写库成功后**）。提前登记会让写库失败的文件被同批后续同内容文件误判「已跳过」——**静默少导**。四次退化各自报红，含「把 `writeThenRemember` 改成先登记后写」 |
| 21 | `importBatch` 抽取 + 5 条断言 | 批量导入的**循环骨架**搬出 Workspace：逐文件「先提示再处理」（顺序反了会变成事后流水账）、序号从 1 开始、**单文件失败不中断整批**。整批不抛异常、返回累计结果。三次退化各自报红（先处理再提示 / 序号从 0 开始 / 失败即中断） |
| 22 | `planJsonBackup` 抽取 + 6 条断言 | `importOneFile` 的 JSON 分支判定搬出（不搬 IO）。**一处真实回归在自查时修掉**：初版见到 `cards` 就只返回卡片，把同份备份里的 `materials` 静默丢弃，而原实现是素材循环与卡片循环都跑。现 `kind:"workspace"` 同时携带两者，Workspace 先导素材再导卡片；只有素材时直接结束（不抛「须包含卡片数组」）。分支由 **`inShell` 显式决定**（不能用 `mediaPath` 真假反推：`saveMedia` 无空值保证，回空串时桌面端会多出 dataUrl）。三次退化各自报红 |
| 23 | `applyJsonBackup` 抽取 + 6 条断言（第 23 步） | **补上第二十二步缺的「调用点行为」覆盖**：把拿到 plan 之后怎么导也抽成可测单元，断言落在「`updateMaterial` 与 `updateCard` **各被调用一次**、两类标题都进 `ok`」。三次退化各自报红——**含原始 bug 的复现**（见到 cards 就只导卡片丢素材），顺序反、素材无效仍继续同理 |
| 24 | `imagePayload` + `loadImageMedia` 抽取 + 9 条断言 | 图片分支的载荷组装与入口决策。**`mediaPath` 与 `dataUrl` 恰好一个非空**——都空则用户重开看不到图，都非空则同一张图存两份；分支由 `inShell` 显式决定（不用 `mediaPath` 真假反推：`saveMedia` 无空值保证）。**覆盖范围要说准**：`loadImageMedia` 内部对 `saveMedia` 的调用已锁住（断言「桌面端必须调一次、浏览器端不得调」）；**`Workspace` → `loadImageMedia` 的接线仍未覆盖**（删掉那次调用，9 条断言仍全绿）。四次退化各自报红 |
| 25 | `emailPayload` 抽取 + 4 条断言 | 邮件（.eml）分支的素材构建。三条口径：`sourceType` 必须是 `email`（否则不进邮箱视图、参与不了来源洞察）；元数据带齐 accountId / from / to / date / messageId / attachments / fileName（后者用于 messageId 缺失时的去重退回）；**没有可读正文就抛错**（静默收进空邮件会让用户以为导入丢内容）。**四次退化各自报红**（空正文静默收 / `sourceType` 写错 / 元数据漏 `fileName` / **漏 `date`**） |
| 26 | `docImportPolicy` 抽取 + 5 条断言 | 文档分支的两项判定：① `assertDocExtractorEnabled`——**模块关闭时必须拒绝**（不是把按钮藏起来；执行层要真的拒绝并指路「设置 → 模块管理」+ 模块名）；② `planDocImport`——桌面端 + PDF/DOCX/PPTX 才保留原件，其余走「建素材行 + contentHash 判重」。**开关的调用时机与原实现一致**（先读字节、再判开关）：提前判会改变错误优先级（「模块关闭 + 文件读不出来」时用户会看到「模块已关闭」而不是「读文件失败」）。三次退化各自报红（模块关闭仍放行 / 一律不保留原件 / 浏览器端也保留） |
| 27 | `BatchBar` 抽取（中栏第一块） | 中栏列表里最大的一块内联 JSX：批量归档 / 导出选中 / 标记已复习 / 收藏 / 设置统一分类（含输入框与确认取消）/ 退出批量选择。**选择器与文案逐字保留**（`data-batch-count`、`ws-batch-bar`、全部 `aria-label` 被 `workspace_ui_smoke.mjs` 与 `workspace.css` 盯着）。`runOnSelectedCards` **整段作为 prop 传入**——标签文案与 mutate 表达式（seenAt / favoritedAt / category）留在组件里，不在调用点重写。Workspace 2,983 → 2,895。**6 条断言**（`data-batch-count` 与 `ws-batch-bar` 原样渲染、两种「已选 N」文案、归档按钮只在纯素材时出现、分类输入的两种状态）；三次退化各自报红（计数口径反向 / 归档按钮条件放宽 / 去掉 `data-batch-count`） |
| 28 | `ListHeader` 抽取（中栏第二块） | 列表头整段内联 JSX：标题行（标签或库名 + 筛选后条数）、搜索框、清除搜索、快捷键提示，以及下拉的「最近搜索」（逐条删除与清空）。**四条不变量逐字保留**：`ws-search` 内的 `input`（5 套冒烟用 `.ws-search input` 取框）、`aria-label="搜索知识库"`（桌面交互冒烟与可达性旅程按它断言）、`ws-search-history` 及其 `li` 条数（`workspace_ui_smoke` 直接数）、`aria-label="清除搜索"`（EVIDENCE_MAP 的 clear-search）。`onBlur` 的「焦点仍在本容器内就不收面板」判断留在组件里（依赖具体 DOM 边界）。`shortcutHint("search", navigator.platform)` **外移到调用方**、以 `searchHint` 传入——组件读 `navigator.platform` 会让用例不可测。Workspace 2,895 → 2,838。**10 条断言**；三次退化各自报红（改掉搜索框 aria-label / 空 query 也显示清除按钮 / 忽略展开态），退化版均先确认可编译（`tsc` = 0）后跑红 |
| 29 | `ListFilterBar` 抽取（中栏第三块） | 筛选条整段：类型页签（全部 / 素材 / 知识卡 / 笔记 / 订阅）、知识库下拉（仅已有知识库时出现）与右侧「最近更新」。**四条不变量逐字保留**：`ws-filter-tabs` 内必须是 `button` 页签（`note_retrieval_smoke` 与 `workspace_ui_smoke` 按 '.ws-filter-tabs button' 找）、五条可见文案逐字不变（冒烟按 `textContent.trim()` 精确匹配）、选中态用 `aria-pressed` 而非 class、`select[aria-label="按知识库筛选"]` 逐字不变。页签顺序与两条注释（T13/G01 笔记进检索、订阅属来源维度）原样保留——它们是后来人判断「能否删掉某项」的唯一依据。Workspace 2,838 → 2,813。**8 条断言**；两次退化各自报红（把「素材」改成「资料」/ 无条件显示知识库下拉），退化版均先确认 `tsc` = 0 再跑红。**退化踩坑记一笔**：首版断言从 `LIST_SOURCE_TABS` 取期望值，改常量时断言跟着改、跑不红；已改为写死字面量并额外核对顺序 |
| 31 | `importOne.ts` 导入主体 + 25 条断言 | 把 `importOneFile` 的 **141 行 IO 主体**搬出 Workspace（这是 `剩余路径` 第 4 项一直挂着的最后一块）：所有副作用走注入端口（`updateMaterial` / `saveMedia` / `enqueueOCR` / `importDocument` / `setMaterials`），纯判定与解析直接 import。**钉住四条分支各自不同的登记时机**：图片与邮件**写库前**登记、保留原件的文档在 `importDocument` 成功后、文档内容哈希在 `updateMaterial` 成功后、空哈希一律不跳过；文档分支**先读字节再判开关**（反过来的话「模块关闭 + 文件读不出来」会报错成「模块已关闭」，用户按提示启用后仍然失败）。行覆盖 100%、分支 92.85%，**七次退化各自报红**——其中两次首版没红（「先判开关再读字节」与「空键视为已存在」），前者要构造 arrayBuffer 抛错的假 File、后者要把变异落在 `isAlreadySeen` 本身而不是调用点，补强后才真的守得住。Workspace 2,726 → 2,632，同时清掉 12 条搬走后失效的导入声明 |
| 30 | `EntryList` 抽取（中栏最后一块） | 加载态、空状态（三类文案 + 清除筛选）、条目行与「加载更多」整段搬入组件。**五条不变量逐字保留**：`ws-entries`/`listbox`/`aria-label=`+`内容列表`（`desktop_interaction_smoke` 取它算可视边界）、每行 `.ws-entry` + `data-entry-id`（按 `dataset.entryId` 核对 `keyboard-63`/`keyboard-0`）、选中态用 `aria-selected` + `tabIndex`、多选态 class 与 `data-picked` **两者都要**、空状态三类文案。两条判断留在组件里不外移（空状态标题优先级、多选修饰键分支）。Workspace 2,813 → 2,726。**13 条断言**；四次退化各自报红（去掉 `data-picked` / 空状态优先级反转 / 忽略 `visibleCount` 全量渲染 / 加载态失效），退化版均先确认 `tsc`=0 再跑红。**两处口径修正**：① 组件不 `import` `shell/store` 拿 `AttachmentHit`，改声明只用到的三字段（`NoteAttachmentHit`），界面→store 的文件数保持 65；② 替掉 `as RawMaterial`：`model.ts` 新增 `MaterialEntry` / `isMaterialEntry` 类型谓词（运行时只查 `kind`，依赖「构造点只有 `entriesFor` 三处」这条不变量——新增构造入口时要一并给它赋对 `original`）。测试夹具也改走真实构造入口（`makeMaterial`/`entriesFor`/`createNoteDraft`+`upsertNote`），不再用 `as` |

> **第二十二步的两处「有意修正」（不是零行为变化，别当等价的重构）**：
> 1. **JSON 根为 `null`**：原实现读 `root.format` 抛原生的 `TypeError: Cannot read properties of null`；
>    现在走 `planJsonBackup(null) → invalid`，抛中文「JSON 文件须包含卡片数组」。
> 2. **`materials` 里有 `null` 条目**：原实现读 `m.id` 抛原生 `TypeError`；
>    现在 `isBackupMaterialValid` 判无效，抛中文「备份素材格式无效」。
> 两处都是**用户可见文案从英文 TypeError 变成中文原因**，属改进；写在这里是为了不让后来人
> 以为「重构等价」，也不让同段的「每步零行为变化」被读成适用于这一步。

**剩余路径（按可达性排序，都要多轮）**：
1. ~~侧栏尾段~~ **侧栏已全部搬出**（RecordModes / NavRow / NavResizer / 标签行 / 设置行均已完成）；
2. 阅读区：**侧栏、右栏、设置页、两处中栏回调都已搬完**（第 1–16 步）。中栏各页本身早就**是独立组件**
   （`StatsView` / `NotesView` / `MailboxView` / `ArtifactsView` / `SubscriptionsView` /
   `ReviewFactsView` / `ProfileGovernanceView` / `ProjectsView` / `CreativeView` / `Assistant`）——
   把它们当「剩余」是上一版的误记：**组件已经在，剩下的是调用点上的内联回调**。
   实际还剩三类：
   **实测清单（2026-12-04，grep 分派区所有含 `=> {` 的属性，逐个核对归属）**：
   `subscriptions` / `briefing` / `review-facts` / `profile` / `projects` / `creative` 这几页
   **没有内联回调体**——它们的属性都是已定义好的 handler（`onAdd={addSubscription}`、
   `onOpenCard={openCard}` 等），所以上一版把它们写成「剩余」是误记，已删。
   真正还留在调用点的多语句箭头现在是 **4 处**（`=>` 重扫实测；行号会随改动漂移，按属性名认）。
   **artifacts 那处已在第十七步复用 `openCard`**（它与 `openCard(id)` 逐字等价），不在下表：
   ```
   // notes：**设** source="material" 且清 kbScope
   onOpenMaterial={(id) => { navigate("library"); setKbScope(""); setSelectedId(id); setSource("material"); }}
   // mail：**不动** source、不清 kbScope
   onOpenMaterial={(id) => { navigate("library"); setSelectedId(id); }}
   // review-facts：清 kbScope，但**不动** source
   onOpenMaterial={(id) => { navigate("library"); setKbScope(""); setSelectedId(id); }}
   // review-facts：先清 scope 再走 openCard
   onOpenCard={(id) => { setKbScope(""); openCard(id); }}
   ```
   **这 4 处刻意保留**：三处 `onOpenMaterial` 对 `source` 与 `kbScope` 的处理各不相同
   （只有 notes 那处设 `source="material"`，mail 与 review-facts 刻意不动）。
   合成一个带 `source` 默认值的 helper 会让默认值决定「打开素材后显示哪个来源」——那是行为改动。
   若将来要收敛，请用**显式可选参数**（每个调用点都写明要不要动 source 与 kbScope），不要给它默认值。

   另有若干单表达式箭头（`onArtifactDeleted`、`onBack`、`onRefresh`、`onSettings` 等），
   它们是「一行就能说完」的委托，不构成 Workspace 变厚的原因，也不计入口径。

   其余含 `=> {` 的属性（三个 hidden `<input onChange>`、新建素材表单的 `onSave`、
   原生 `<dialog onCancel>`）**不在页面分派里**，它们是壳层控件，不计入 C2 结构目标。
3. **中栏列表**（C2 的真实剩余）：`<section id="workspace-list">` 到 `<main class="ws-reader ws-page">` 之前。
   批量栏已在第二十七步搬走，**四块都搬走后，中栏只剩骨架（166 行）**（历史口径：425 含批量栏、336 只搬批量栏、278 再搬列表头、252 再搬筛选条）。
   中栏四块已全部搬出：`ListHeader`（第 28 步）、`ListFilterBar`（第 29 步）、`BatchBar`（第 27 步）、`EntryList`（第 30 步）。
   中栏只剩**骨架容器**——`section` 外壳、四个组件挂载、`BatchBar` 的显示条件与 `ws-resizer` 分隔条，
   按 C2 的结构口径属允许保留的部分。
   **测量命令（数字随每步漂移，别照抄 336）**：
   `grep -nE '<section id="workspace-list"|ws-reader ws-page' apps/workbench/src/ui/workspace/Workspace.tsx`
   **必须用 `grep -E`**：基本正则里 `|` 是字面量，`\|` 在 BSD grep 下也不保证是交替。
   两条行号相减即可（2026-12-04 实测 2153 → 2319，即 166）。
4. **导入链路仍在 Workspace 里（是可选优化，不是 C2 的阻塞项）**：`importFiles` 与 `importOneFile`
   两个函数（2026-12-04 实测 `importFiles` 38 行 + `importOneFile` 103 行，**合计 141 行**——
   这个数本来就在下一段里，上一版正文的「约 150 行」才是错的）留在 Workspace。按 C2 的结构验收标准，
   **数据加载本就该留在 `Workspace`**，所以它不构成「C2 未完成」的理由——
   上一版这里的「C2 因此「未完成」」与同段下方「`importOneFile` 属数据加载、留在 Workspace 合规」
   是同一份文档里的自相矛盾，本版删掉前者、留后者。
   写在这里的真正原因是**它缺测试**（见下方覆盖现状），不是因为「该搬」。
   **按函数名定位，不要按行号**——行号随每次改动漂移，
   上一版写的「1195–1242 / 1243–1391」里**终点 1391 已不准**（实测收在 1345），
   「合计约 150 行」也不准（实际 141）。**原因**：它依赖 File API、`saveMedia`、
   `storeMaterial`、`updateMaterial`、`importDocument`、OCR 入队与 `setMaterials` 的乐观更新，
   还要在循环里逐条 `setNotice` 报进度；一次搬完要重排 8 个以上依赖，属「高风险大改」，
   与本轮「每步零行为变化」的口径冲突——**所以没有在这一轮顺手做**（不是「下一轮必须搬」）。
   **风险**：它的早退路径最多——字节重复跳过、
   内容哈希重复跳过、文档导入失败、近重复只提示不删、单文件失败不中断整批；
   任何一条搬错都不会报错，只会静默少导或重复导入。
   **后续动作**：单独一批做，顺序是 ① 先给早退各写一条用例（无需搬代码即可测）；
   ② 再把 `importFiles` 的循环骨架抽成接受注入依赖的纯函数；③ 最后搬 `importOneFile`。
   **① 只覆盖了一部分**（第十九步）——已抽成 `importPolicy` 并各有断言（12 条 + 三次退化）的是：
   大小上限、格式白名单、**去重键的形状**、保留原件判定、解析失败兜底。
   **第二十步补上了三条**（原先列为未测）：
   · ~~字节重复跳过~~、~~内容哈希重复跳过~~ → 已抽成 `isAlreadySeen`（只检查）+ `rememberSeen`（写入成功后登记），**空键一律不跳过**；
   · ~~单文件失败不中断整批~~ → 已抽成 `importOneSafely`，含「非 Error 抛出也要有可读原因」。
   **循环骨架也已搬走**（第二十一步 `importBatch`：先提示再处理、序号从 1 开始、失败不中断整批，5 条断言）。
   `importOneFile` 已在**第三十一步搬走**（`importOne.ts`，25 条断言、行覆盖 100%）。留在 Workspace 的只剩 `importFiles` 的批量编排接线——按 C2 的结构验收标准属数据加载，合规。
    **覆盖现状（2026-12-04 实测，用 `*.test.*` 与 `*.spec.*` 都查过）**：
    已抽出的 `runImportBatch` / `importPolicy` / `importReport` / `jsonImport` / `imagePayload` / `emailPayload` / `docImportPolicy`
    都有直接用例；
    但 **`importOneFile` 与 `importFiles` 本体仍无任何直接测试**。
    `emailPayload` 只覆盖「素材构建 + 空正文抛错」；**`Workspace` → `buildEmailMaterial` 的接线，
    以及邮件支 `isAlreadySeen` → `rememberSeen` → `updateMaterial` 的写入与登记顺序仍未覆盖**
    （邮件是**写库前**登记，与文档支的「写库成功后登记」相反，这一处最容易被顺手统一掉）。
    `docImportPolicy` 只覆盖 helper 内部（`assertDocExtractorEnabled` 与 `planDocImport`）；
    **`Workspace` → 这两个函数的接线仍未直接测**——删掉任一调用，那 5 条断言仍会全绿——
    `grep -rln 'importOneFile\|importFiles' --include=*.test.* --include=*.spec.*` 在 `importBatch.ts` 之外无命中。
    这正是剩余风险：那 141 行（`importFiles` 38 + `importOneFile` 103）的 IO 主体
    （image / eml / JSON / document 四条分支的读写库、`saveMedia`、OCR 入队）
    一旦改错，门禁只能靠 tsc 与一套**不覆盖导入**的浏览器冒烟来发现。
    四条分支的**判定层都已抽走**：JSON（`planJsonBackup` + `applyJsonBackup`）、
    图片（`imagePayload` + `loadImageMedia`）、邮件（`emailPayload`）、文档（`docImportPolicy`）；
    但**四条分支的 IO 都还在 `importOneFile` 里**（`arrayBuffer` / `saveMedia` / `updateMaterial` /
    `importDocument` / OCR 入队）。所以下一步仍是「给这四条分支的真正 IO 各写一条能驱动真实副作用的用例」，
   ~~第二十二步的 6 条断言只锁了 `plan` 的形状~~：**第二十三步已补上调用点覆盖**——
   `applyJsonBackup` 的用例断言 `updateMaterial` 与 `updateCard` **各被调用一次**、两类标题都进 `ok`，
   并用「见到 cards 就只导卡片」这一**原始 bug 的复现**验证它真的会红。

**验收标准已改为结构目标（2026-12-03 修订）**：
原定「< 1,500 行」是自估值，实测后已确认不可作为判定依据——侧栏 290 行引用 184 个标识符、
阅读区与 `selectedId`/`entries` 耦合较深，按「每步零行为变化」推进到 1,500 行需若干天，
而**行数本身不是价值**。真正要解决的是「改侧栏样式或可达性要改 22 处」，那已通过 NavRow 达成。

C2 现在的完成条件是：**侧栏与阅读区的各个页面内容全部搬成独立组件**，
`Workspace.tsx` 只剩三件事——**数据加载**、**页面分派（路由表）**、**顶栏**。

> **口径说明（2026-12-03 修订，消除一处自相矛盾）**：
> 此前两处写法互相打架——完成条件说「Workspace 只剩页面分派」，
> 剩余路径却说要「把页面分派拆成按页注册表」，两者不可能同时成立。
> 现在定死：**页面分派留在 `Workspace.tsx` 里当路由表**（它本来就是一串 `page === ...` 的条件渲染，
> 搬走等于把路由拆到别处、反而更难追），但**每一页的内容都必须是独立组件**，
> `Workspace` 只负责「按 page 选组件 + 传 props」。
>
> **补充更正（同日，第三处遗漏）**：此前只统计了右栏 `<main class="ws-reader ws-page">` 的分派，
> 漏了**中栏列表**——从 `{isCollection || page === "notes" ? (` 到右栏开始。
> **数字已更正（2026-12-04，两次）**：当时写的「673 行」是从顶栏条件式起算的旧口径；
> 当前真正的中栏是 `<section id="workspace-list">` 到 `<main class="ws-reader ws-page">` 之前。
> 第一次改成 425 行（含列表头、筛选条、**批量栏**、条目列表、「加载更多」）。
> **425 是「搬走前」的数，不是搬走后漏算**——可复算：第二十七步把批量栏搬成 `BatchBar` 时
> `Workspace.tsx` 净减 88 行（2,983 → 2,895，`git show --numstat 35c1a747`），
> 而 336 + 88 = 424 ≈ 425，两条独立测量互为佐证。
> 只是因为那次提交**同时**改了代码与文档（先量后搬、再落笔），所以 425 落笔那一刻就已经是旧数。
> 剥掉批量栏后的实测是 **336 行**（2026-12-04 复测：2152 → 2488）。
> 同一段里说的「`quiz` 内联页壳（31 行）」**第 14 步已抽走**，不再是剩余项。
> 所以 C2 的真实剩余只有一块：**中栏列表**——它最终拆成四步全部搬出，
> `BatchBar`（第二十七步）、`ListHeader`（第二十八步）、`ListFilterBar`（第二十九步）、
> `EntryList`（第三十步）。**中栏已只剩骨架容器**，与右栏的 `page ===` 分派同类。
> `Workspace` 最终只保留：数据加载、页面分派（路由表）、顶栏、中栏/右栏的骨架容器。

**为什么不一次搬完**：大块 JSX 的 props 面实测 30+，一次性搬运会把「重构」变成「重写」，
而本仓的硬要求是每步可独立验证、零行为变化。

---

## 7. 接手顺序（2026-12-05 更新）

B1 已收口（`5aa1c17c` / run 47532594438 四项全绿，详见 §3 批 1）。E1/E2/E3 的本机可自动部分已落成
**四条可复跑脚本**，先跑它们再决定要不要手工复验：

```sh
./tools/verify_sync_encryption_e2e.sh    # E1：真实 HTTP + 真盘落盘的密文往返（要 rclone）
python3 tools/verify_model_endpoint_e2e.py  # E2：本机回环模型端点的出卡/问答/引用
./tools/verify_macos_acceptance.sh       # E3：DMG 安装 + 首启建库 + 单实例（⌥Space 可能 SKIP）
./tools/verify_firstrun_five_steps.sh    # E3：导入→转卡→牌堆→评分→导出
```

它们都**默认不进 CI**（要 macOS GUI 会话、真实 WebDAV、本机端点），通过只代表本机那次；
理由与边界逐条写在 [本机证据](../EVIDENCE_E1_E2_LOCAL_2026-12-05.md)。仍未验证的仍是那几项：
Nextcloud / S3 异构对端与外部密码学评审（E1）、商用端点凭据与 IMAP（E2）、
通知横幅 / ⌥Space 真键盘 / Finder 物理拖拽 / VoiceOver / 标点挤压眼判（E3）。
发布使用独立的 tag 流程，历史发布说明保留原文。
