# 跨产品功能调研：笔记、知识库与 LLM 知识库（2026-11-29）

本文件回答一个问题：**市面上的笔记软件、知识库软件与 LLM 知识库系统都提供了哪些功能，
其中跨平台的那部分具体是什么样子，我们应当把哪些纳入方案。**

能力编号的权威在 [能力目录](../CAPABILITIES.md)——本文件只记录调研过程、产品清单、
平台覆盖、去重口径与证据缺口，不另立一套编号，避免两份清单各说各话。

## 0. 结论摘要

- 调研了 **61 个产品/项目**（个人笔记 26、学习阅读与文献 6、团队知识库 8、LLM 知识库 8、
  数据库与协作及中文办公 8、编辑器插件与同步 5），另参考 1 篇第三方跨平台横评。
- 归并后得到 **182 项能力**（A–N 十四组），其中 **56 项本就在能力目录里**，
  本轮新增 **126 项**（A 组 8、B 组 17、C 组 12、F 组 4，新增 G–N 八组 85 项）。
- 关键词法粗筛得到 **3252 条「产品 × 能力」命中**，覆盖 155 项配了关键词的能力中的 152 项。
  命中数是粗筛下限，不代表功能强弱，也不代表我们该做。
- **跨平台的真相是「没有一家全平台都强」**：桌面强的常常移动端弱（Obsidian、Logseq），
  云端强的没有 Linux 桌面（Notion），中文产品普遍缺自托管与端到端加密，
  LLM 知识库普遍只有 Web。这正好是我们「一套代码多处发布 + 本地优先」的立足点。
- 需要说清的边界：**调研不等于承诺**。182 项全部进方案并分配了阶段，但阶段是排序，不是交付日期；
  企业协作（SSO、审批、合规认证）与发布/订阅明确排在后面，且部分属「有真实客户再做」。

## 1. 方法与口径

### 1.1 选样标准（为什么是这些产品）

不是随机抽样，按「对我们的产品决策有信息量」选：

1. **每种交互范式至少一个代表**：文档块（Notion/Craft）、大纲块（Logseq/Tana/RemNote）、
   双向链接（Obsidian/Reflect/Foam）、空间画布（Heptabase/Scrintal/Muse）、
   卡片盒（Supernotes/Trilium）、对象图谱（Anytype/Capacities）。
2. **每个平台组合至少一个代表**：全平台商业（Evernote/OneNote/Notion）、
   桌面优先（Obsidian/Joplin）、移动优先（Bear/GoodNotes）、
   自托管（Outline/BookStack/Wiki.js/Docmost/Trilium/思源）。
3. **中文市场必须单列**：语雀、飞书、wolai、FlowUs、有道云笔记、印象笔记、思源——
   它们的协作/权限/合规习惯与欧美产品差别很大，不能拿 Notion 一套当全部。
4. **知识库系统要覆盖 LLM 侧**：Dify/FastGPT/RAGFlow/AnythingLLM/Quivr/Khoj/Onyx/Open WebUI——
   这是「知识库」在 2026 年的第二种含义（RAG 平台），和团队 wiki 不是一类东西。
5. **相邻品类作为能力来源**：Anki（间隔重复）、Readwise（稍后读+高亮）、Zotero（文献）、
   XMind/Miro（图与白板）、Airtable/Coda（数据库视图）、Syncthing（同步协议）。

### 1.2 来源与证据分级

| 级别 | 含义 | 本文件如何使用 |
| --- | --- | --- |
| **A 官方** | 官方文档、官方功能页、官方博客、官方定价页 | 能力「存在」的判断以它为准 |
| **B 第三方评测** | 独立评测、对比文章、应用商店描述 | 只用于补位与交叉验证，不作为唯一依据 |
| **C 推断** | 由以上两者按产品范式推导（例如「有块引用 ⇒ 需要块 id」） | 标为推断，不写成官方事实 |

抓取方式是**搜索结果的正文摘要**（`web_search` 返回的 content 字段），不是逐页精读全文。
这意味着：**可能存在遗漏与滞后**（功能改名、新版本、区域差异）。每份素材的原始摘录保存在
`.scratch/feature-survey/`（未入库），来源 URL 见文末附录。

### 1.3 已知遗漏（先说清，不假装穷举）

- **没有逐一登录试用**任何产品；所有能力判断来自公开资料，不是实测。
- 未覆盖：Roam Research（官网信息少且多为营销文案）、Coda 之外的国内低代码（简道云/明道云）、
  企业网盘（坚果云/亿方云）、专业文献管理（EndNote/Mendeley）、代码文档站（GitBook/Docusaurus）、
  Apple Freeform、Figma/FigJam、Obsidian 社区插件生态的逐项清单。
- 版本时点：多数资料为 2026 年下半年，个别（如 Evernote v11 AI 功能）标注为「即将推出」，
  这类一律按「已宣布、未验证」处理。
- 定价只在必要时提及，本文件不把价格当能力。

## 2. 产品清单（61 个）

「形态」一列说明它是本地应用、云端服务、自托管还是编辑器插件——这决定它能不能被我们直接对标。

### 2.1 个人笔记（26）

| 产品 | 形态 | 关键差异点（对我们最有信息量的一条） |
| --- | --- | --- |
| Obsidian | 本地优先 + 可选付费同步 | 纯 Markdown 文件即数据库，2000+ 社区插件，1.9 起内置 Bases 数据库视图 |
| Logseq | 本地优先开源 | 大纲 + 块引用 + 白板 + 间隔重复卡片，Org-mode/Markdown 双格式 |
| Notion | 云端 SaaS | 块 + 关系型数据库 + 多视图 + AI Agent + MCP，离线能力 2026 才补齐 |
| Evernote | 云端 SaaS | 剪藏生态最厚（8 条入口）、任务+日历合流、v11 上 AI 会议纪要与语义搜索 |
| Microsoft OneNote | 云端 + 本地 | 自由画布式分区、手写/OCR/录音转写、与 M365 深度绑定 |
| Apple Notes | 系统内置 | 标签 + 智能文件夹 + 扫描 + 锁定笔记，零配置同步（iCloud） |
| Bear | 苹果生态 + 新 Web | Markdown 隐藏语法、嵌套标签、OCR 搜图内文字 |
| Craft | 苹果生态 + Web/Win | 块编辑器 + 空间 + AI 助手可直接改文档结构 |
| Joplin | 开源全平台 | 自带同步目标最多（WebDAV/S3/Nextcloud/Dropbox/OneDrive）+ E2EE + 终端版 |
| Anytype | 本地优先 P2P | 「万物皆对象 + 关系」，本地优先协作（离线也能共同编辑） |
| Capacities | 云端 + 本地缓存 | 对象类型（人/书/项目）+ 每日笔记 + 双向链接 + 移动端小组件 |
| Heptabase | 桌面 + 移动 | 白板是主界面，卡片在白板上建立空间关系，AI Agent 可读写卡片 |
| Scrintal | Web + 桌面 | 无限画布 + 嵌套看板，卡片/日记卡可在画布上复用 |
| RemNote | 全平台 | 大纲笔记与间隔重复是一体的，PDF 标注可直接变卡 |
| Tana | Web + 桌面 | supertag（给节点套类型）+ 自定义信息流 + 语音备忘转任务 |
| Mem | Web + 苹果 | 「不用整理」，AI 关联与对话式检索 |
| Reflect | 苹果 + Web | 每日笔记 + 双向链接 + 本地 Markdown + 自选同步（iCloud/Git） |
| Muse | iPad + Mac | 空间化文本编辑（段落可在画布上自由摆放）+ 手写 |
| Trilium | 自托管开源 | 笔记树 + 属性/关系 + 脚本，单机或自建服务器同步 |
| 思源笔记 SiYuan | 本地优先开源 | 块级双链 + 原生数据库视图 + 插件 + Docker 自部署 |
| wolai 我来 | 云端 SaaS | 国内版 Notion：多维表格、双向链接、模板中心、开放 API |
| FlowUs 息流 | 云端 SaaS | 多维表七种视图 + AI 阅读/写作 + 微信剪藏 + 离线编辑（PC） |
| 有道云笔记 | 云端 SaaS | 五种文稿类型（文档/表格/流程图/脑图/Markdown）+ 9 个效率工具 |
| 印象笔记 | 云端 SaaS | 超级笔记（模块化）+ 剪藏八入口 + 智能表格 + 清单日程 |
| Supernotes | 全平台 | 卡片盒模型 + 卡片间父子/引用 + 手写/表格/地图布局 |
| Amplenote | 全平台 | 笔记 + 任务 + 日历三合一，任务可从笔记里「长出来」 |

### 2.2 学习、阅读与文献（6）

| 产品 | 形态 | 关键差异点 |
| --- | --- | --- |
| Anki | 本地全平台 | 间隔重复的事实标准（SM-2 系），卡片模板与共享牌组生态 |
| Readwise Reader | 云端 | 稍后读 + 全平台高亮聚合 + 高亮回流到笔记工具 + RSS/Newsletter/YouTube |
| Zotero | 本地 + 同步 | 文献采集（一键抓元数据）+ 9000+ 引用格式 + 标注 + 群组库 |
| GoodNotes | 平板优先 | 手写 + PDF 批注 + 学习卡（study sets）+ AI 出题 |
| XMind | 全平台 | 思维导图结构（鱼骨/矩阵/时间轴）+ 大纲联动 + 演示模式 |
| Miro | Web 为主 | 无限白板 + 模板市场 + 大量第三方集成 |

### 2.3 团队知识库 / Wiki（8）

| 产品 | 形态 | 关键差异点 |
| --- | --- | --- |
| Confluence | 云端 + 数据中心版 | 空间/页面树 + 宏体系 + 全局权限模型（企业级范本） |
| Outline | 自托管 + 云 | Markdown + 实时协作 + 集合/无限嵌套 + SSO/OIDC + 完整 REST API |
| BookStack | 自托管 | 极简三层结构（书-章-页）+ WYSIWYG，刻意不做复杂权限 |
| Wiki.js | 自托管 | 每页可选编辑器（Markdown/WYSIWYG/HTML）+ Git 双向同步 + 认证方式最全 |
| Docmost | 自托管 | 实时协作 + 空间权限 + 可气隙部署，Notion/Confluence 的开源替代 |
| Slite | 云端 | 「别搜，直接问」：连接外部来源 + 校验过的文档 + Slack 内自动回答 |
| Guru | 云端 | 知识「自维护」：自动校验、过期治理、权限感知的回答 + MCP 输出 |
| MediaWiki | 自托管 | 分类 + 模板 + 扩展生态，维基百科同源 |

### 2.4 LLM 知识库 / RAG 平台（8）

| 产品 | 形态 | 关键差异点 |
| --- | --- | --- |
| Dify | 自托管 + 云 | 可视化 Agentic 工作流 + RAG 管线 + 模型/工具统一编排 |
| FastGPT | 自托管 + 云 | 知识库问答 + 可视化工作流 + Agent + 工具调用，国产私有化常见选型 |
| RAGFlow | 自托管 | 深度文档理解（表格/图像）+ 多路召回 + 重排 + **可溯源引用** + 知识编译 |
| AnythingLLM | 桌面 + Docker | 桌面级私有 RAG，工作区隔离 + Agent + 多用户 |
| Quivr | 自托管 + 云 | 「有主见的 RAG」：任意文件、可换解析器、可加工具 |
| Khoj | 桌面 + Web + 插件 | 个人 AI 第二大脑：文档/笔记检索 + Agent + 定时自动化 + 代码执行 |
| Onyx（原 Danswer） | 自托管 | 连接器最多（Slack/GitHub/Drive 等）+ 权限感知检索 + 引用回答 |
| Open WebUI | 自托管 | 统一模型入口 + 文档 RAG + 联网搜索 + 代码执行 + 工具调用 |

### 2.5 数据库、协作与中文办公（8）

| 产品 | 形态 | 关键差异点 |
| --- | --- | --- |
| Coda | 云端 | 文档 + 表格 + 按钮/自动化/Pack，把文档做成应用 |
| Airtable | 云端 | 关系型数据库 + 多视图 + Interfaces + 自动化 + 治理（百万行级） |
| Microsoft Loop | 云端 + 桌面 | 可移植组件（同一段内容在 Teams/Outlook/文档里保持同步） |
| Google Keep | 云端 + 移动 | 极简捕捉（文字/清单/图片/手写/录音）+ 提醒 + 颜色/标签 |
| 语雀 | 云端 | 小记→知识库的两段式；文档/画板/工作表/数据表四种文稿 + 目录式知识库 |
| 飞书云文档 | 云端 + 全平台 | 文档/表格/多维表格/幻灯片/思维笔记 + 知识库 + 云盘，权限与版本体系完整 |
| Typora | 本地桌面 | 极简 Markdown 即时渲染 + 多格式导出，单机写作的参照 |
| Standard Notes | 全平台 + 自建 | 端到端加密（XChaCha20-Poly1305 + Argon2id）+ 零知识架构 |

### 2.6 编辑器插件、同步与其他（5）

| 产品 | 形态 | 关键差异点 |
| --- | --- | --- |
| Dendron | VS Code 插件 | 层级命名（点分）+ schema 校验 + 发布，面向技术文档 |
| Foam | VS Code 插件 | 纯 Markdown + 图谱 + 可发布站点，AI 可遍历的图 |
| Syncthing | 自托管工具 | 点对点文件同步（无中心服务器）+ 版本控制，跨设备同步的参照 |
| Zoho Notebook | 云端 | notecard 模型（每张卡有类型）+ 锁定 + 扫描 |
| Nimbus Note | 云端 | 超级文档 + 客户门户（client portal），面向代理商场景 |

## 3. 跨平台覆盖矩阵

矩阵只回答一件事：**这类产品在哪些平台有官方客户端**。

图例：`●` 官方渠道可得；`○` 仅第三方/社区或功能受限；`—` 无官方支持；`?` 未核实。

> 说明：矩阵依据公开资料整理，**未逐格登录核验**。它的用途是选型与差距判断，不是采购依据。
> 特别地，「Linux 桌面」是欧美 SaaS 最常缺的一格，「平板手写」是国产笔记最常缺的一格。

| 产品 | Win | macOS | Linux | Web | iOS | Android | 自托管 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Obsidian | ● | ● | ● | — | ● | ● | — |
| Logseq | ● | ● | ● | ● | ● | ● | — |
| Notion | ● | ● | — | ● | ● | ● | — |
| Evernote | ● | ● | — | ● | ● | ● | — |
| OneNote | ● | ● | — | ● | ● | ● | — |
| Apple Notes | — | ● | — | ○ | ● | — | — |
| Bear | — | ● | — | ● | ● | — | — |
| Craft | ● | ● | — | ● | ● | — | — |
| Joplin | ● | ● | ● | — | ● | ● | ○ |
| Anytype | ● | ● | ● | — | ● | ● | — |
| Capacities | ● | ● | — | ● | ● | ● | — |
| Heptabase | ● | ● | — | ● | ● | ● | — |
| Scrintal | ● | ● | — | ● | — | — | — |
| RemNote | ● | ● | ● | ● | ● | ● | — |
| Tana | ● | ● | — | ● | — | — | — |
| Mem | — | ● | — | ● | ● | — | — |
| Reflect | — | ● | — | ● | ● | — | — |
| Muse | — | ● | — | — | ● | — | — |
| Trilium | ● | ● | ● | ● | ○ | ○ | ● |
| 思源 SiYuan | ● | ● | ● | ● | ● | ● | ● |
| wolai | ● | ● | — | ● | ● | ● | — |
| FlowUs | ● | ● | — | ● | ● | ● | — |
| 有道云笔记 | ● | ● | — | ● | ● | ● | — |
| 印象笔记 | ● | ● | — | ● | ● | ● | — |
| 语雀 | ● | ● | — | ● | ● | ● | — |
| 飞书 | ● | ● | ● | ● | ● | ● | — |
| Confluence | — | — | — | ● | ● | ● | ● |
| Outline | — | — | — | ● | — | — | ● |
| BookStack | — | — | — | ● | — | — | ● |
| Wiki.js | — | — | — | ● | — | — | ● |
| Docmost | — | — | — | ● | — | — | ● |
| Slite | ● | ● | — | ● | ● | ● | — |
| Guru | — | — | — | ● | ○ | ○ | — |
| MediaWiki | — | — | — | ● | — | — | ● |
| Dify | — | — | — | ● | — | — | ● |
| FastGPT | — | — | — | ● | — | — | ● |
| RAGFlow | — | — | — | ● | — | — | ● |
| AnythingLLM | ● | ● | ● | ○ | — | — | ● |
| Khoj | ● | ● | ● | ● | ○ | ○ | ● |
| Quivr | — | — | — | ● | — | — | ● |
| Onyx | — | — | — | ● | — | — | ● |
| Open WebUI | — | — | — | ● | ○ | ○ | ● |
| Coda | — | ● | — | ● | ● | ● | — |
| Airtable | — | — | — | ● | ● | ● | — |
| Loop | ● | ● | — | ● | ● | ● | — |
| Google Keep | — | — | — | ● | ● | ● | — |
| Typora | ● | ● | ● | — | — | — | — |
| Standard Notes | ● | ● | ● | ● | ● | ● | ● |
| XMind | ● | ● | ● | ● | ● | ● | — |
| Miro | ● | ● | — | ● | ● | ● | — |
| Anki | ● | ● | ● | ● | ● | ● | — |
| GoodNotes | ● | ● | — | — | ● | ● | — |
| Readwise Reader | — | — | — | ● | ● | ● | — |
| Zotero | ● | ● | ● | ○ | ● | ● | ○ |
| Supernotes | ● | ● | ● | ● | ● | ● | — |
| Amplenote | ● | ● | ● | ● | ● | ● | — |
| Zoho Notebook | — | ● | — | ● | ● | ● | — |
| Nimbus Note | ● | ● | — | ● | ● | ● | — |
| Dendron | ● | ● | ● | — | — | — | — |
| Foam | ● | ● | ● | — | — | — | — |

### 3.1 从矩阵里读出来的三件事

1. **Linux 桌面是分水岭**：矩阵 60 个产品里，Linux 有官方客户端的只有 **19 个**——
   Obsidian、Logseq、Joplin、Anytype、RemNote、Trilium、思源、飞书、AnythingLLM、Khoj、
   Typora、Standard Notes、XMind、Anki、Zotero、Supernotes、Amplenote、Dendron、Foam。
   Notion、Evernote、OneNote、语雀、Craft、Capacities 这些主流产品都**没有**。
   我们是三平台原生桌面（Go + Wails），这一点直接对标 Joplin/Obsidian 那一档。
2. **平板手写只有极少数对手**：GoodNotes、Muse、RemNote、OneNote、Apple Notes、思源（部分）。
   我们 Android 平板手写已有基础，但缺 OCR、压感、套索（见 A07）。
3. **LLM 知识库几乎全是 Web-only**：8 个里只有 AnythingLLM 与 Khoj 有桌面端。
   「本地桌面 + RAG + 可溯源引用」是被验证但供给不足的组合，这是我们的位置。

## 4. 去重：从「原始功能表述」到「能力项」

### 4.1 为什么必须去重

同一个功能在不同产品里有 3～6 种叫法，直接罗列会得到一份又长又假的列表：

| 同一件事的不同叫法 | 出现产品 | 归并到 |
| --- | --- | --- |
| Backlinks / Linked References / 双向链接 / 反向链接 / References | Obsidian、Logseq、思源、wolai、Capacities、Reflect、Tana | B04 + C14 |
| Database / 多维表格 / 数据表 / Bases / Collection / Set | Notion、wolai、FlowUs、语雀、飞书、Obsidian 1.9、Anytype | B08 + C18 |
| Canvas / Whiteboard / 画板 / 白板 / Board | Obsidian、Logseq、Heptabase、Scrintal、Muse、Miro、语雀、飞书 | B09 + H 组外的画布语义 |
| Spaces / Workspace / Vault / 空间 / 知识库 | Confluence、Docmost、Notion、Anytype、Obsidian、语雀、飞书 | C09 + C01 |
| Smart Folder / Saved Search / 智能文件夹 / 保存的检索 | Apple Notes、Zotero、Outline、Logseq | C13 + G06 |
| Flashcard / 卡片 / Study Set / SRS | Anki、RemNote、Logseq、GoodNotes、Supernotes | H01–H03 |
| Publish / Sites / 发布 / 公开主页 | Obsidian、Notion、FlowUs、语雀 | J01 + J07 |
| E2EE / 端到端加密 / Zero-knowledge | Standard Notes、Obsidian Sync、Joplin、Anytype | K04 + L03 + L05 |

所以口径是：**先按「用户想完成的事」归并，再按「实现上是不是同一件事」拆分**。
举例：「标签」与「属性」在用户那里是两件事（自由标注 vs 结构化字段），但实现上共用一套元数据，
所以我们保留 B03（标签）与 B08（属性）两个能力项，共用一个存储与索引，不建两套。

### 4.2 归并结果

- **182 项能力**（A–N 十四组）。
- 其中 **56 项**在本轮之前就在能力目录里（A01–A14 共 14、B01–B11 共 11、C01–C08 共 8、D01–D09 共 9、E01–E10 共 10、F01–F04 共 4）。
- 本轮**新增 126 项**：
  - A 组 +8（A15–A22）：扫描、浏览器扩展、系统级入口、转发入站、会议接入、网页快照降级、目录监视、阅读来源统一。
  - B 组 +17（B12–B28）：块模型、即时渲染双模、公式、图表、外部编辑器、大纲、多标签分屏、专注、版本对比、写作辅助、链接预览、附件预览、高级表格、代码体验、脚注批注、悬浮预览、同步块。
  - C 组 +12（C09–C20）：空间隔离、层级、集合、嵌套标签、智能文件夹、反向链接面板、图谱、主题页、收件箱、对象类型、命名空间、别名。
  - F 组 +4（F05–F08）：CLI、浏览器扩展、可穿戴、自托管部署。
  - **新增八组共 85 项**：G 检索与发现 14、H 学习与记忆 11、I 协作共享治理 11、J 发布与呈现 8、K 同步备份迁移 10、L 安全隐私合规 11、M 开放扩展自动化 12、N 质量性能可达性 8。
  - 8 + 17 + 12 + 4 + 85 = **126**，加既有 56 项 = **182**。

### 4.3 可复现的覆盖统计

口径：用一份关键词表（155 项能力各配 1–6 个关键词，中英混合）扫描 69 份产品素材，
ASCII 词按**词边界**匹配（否则 `tab` 会命中 `table`、`lock` 会命中 `block`、`ink` 会命中 `thinking`，
第一版就是这么虚高的：4650 → 修正后 3252）。

| 指标 | 数值 | 说明 |
| --- | --- | --- |
| 素材文件 | 70 份（61 产品 + 8 横向维度 + 1 篇横评） | 存于 `.scratch/feature-survey/`，未入库 |
| 声明能力项 | 182 | 见能力目录 |
| 配了关键词的能力项 | 155 | A–C 与 G–N；**D/E/F 三组 27 项未配**（见下方说明） |
| 「产品 × 能力」命中 | 3252 | 粗筛下限，不是功能数量 |
| 有产品证据的能力项 | 152 / 155 | 缺 3 项：J08、L02、M12 |

分组覆盖（有产品证据 / 该组项数）：

| 组 | 覆盖 | 组 | 覆盖 |
| --- | --- | --- | --- |
| A 信息进入 | 22 / 22 | I 协作治理 | 11 / 11 |
| B 编辑写作 | 28 / 28 | J 发布呈现 | 7 / 8 |
| C 组织与知识库 | 20 / 20 | K 同步迁移 | 10 / 10 |
| G 检索发现 | 14 / 14 | L 安全合规 | 10 / 11 |
| H 学习记忆 | 11 / 11 | M 开放扩展 | 11 / 12 |
| — | — | N 质量可达性 | 8 / 8 |

**必须说清的两点**：

1. **D/E/F 三组 27 项没有配关键词**，因为它们是既有能力里的「应用层/本地开放层/平台层」，
   不是靠产品功能页能扫出来的（例如「项目记忆」「MCP 授权」「Android 平板」）。
   它们的证据在 R1–R4 进度文档里，不在本文件。**不要把这 27 项读成「无产品证据」**。
2. 没有产品命中的 3 项是：**J08 站点内搜索与图谱**、**L02 单篇加密**、**M12 URL Scheme**。
   它们仍进方案，但标注为「由范式推导」，不写成「市面普遍已有」。

### 4.4 命中最多与最少的能力（说明什么）

命中最多的 10 项（说明是行业标配，**不做就有明显短板**）：

| 能力 | 命中产品数 | 解读 |
| --- | --- | --- |
| C02 检索 | 60 | 没有检索就没有知识库 |
| K01 同步 | 54 | 「多端」几乎是所有产品的默认承诺 |
| M10 第三方集成 | 54 | 集成度是团队产品的竞争点 |
| J04 多格式导出 | 53 | 导出是防锁定承诺，几乎人人都有 |
| K08 可迁移导出 | 53 | 与 J04 同源（Markdown 既是编辑格式也是迁移格式） |
| C01 知识库范围 | 52 | 「库/空间」是组织的默认单位 |
| A03 手动笔记 | 52 | 基本功 |
| A04 图片与截图 | 50 | 截图是最常见的输入 |
| C09 空间与多库隔离 | 50 | 多库/工作区已经标准化 |
| B01 基础编辑器 | 47 | 基本功 |

命中最少的一批（**不要直接读成机会**，见下方说明）：

| 能力 | 命中产品数 | 解读 |
| --- | --- | --- |
| J08 站点内搜索与图谱 | 0 | 空白：发布站几乎都不带站内搜索图谱（我们把 J01 与 J08 一起做才有差异） |
| L02 单篇加密 | 0 | 空白：要么整库锁，要么不加密，没有「只加密这一篇」的通用做法 |
| M12 URL Scheme 与深链接 | 0 | 关键词未命中；实际 Obsidian 有 `obsidian://` 这类协议，属**关键词漏检**，不是真空白 |
| B19 专注模式 | 1 | 关键词只覆盖 typewriter/focus mode；实际做「专注写作」的产品更多，属漏检 |
| C13 智能文件夹 | 1 | 同上：Apple Notes/Zotero 都有，关键词过窄 |
| G11 检索质量评测 | 1 | 几乎没人公开做检索基准——我们已在做（R2 待人工标注集） |
| H03 填空卡 | 1 | 只有 Anki/RemNote 一类真正做 cloze，通用笔记产品基本没有 |
| L05 零知识架构 | 1 | 只有 Standard Notes 一类明确宣称，多数 SaaS 回避这个问题 |
| C16 主题页/MOC | 2 | 概念存在但少被产品化（多为用户自建约定） |
| L11 敏感信息检测 | 2 | 主要出现在企业版（Guru/Slite），个人产品几乎不做 |

> 上表是**关键词命中数**，不是人工判定的「市面是否普遍」。命中 0–1 的项要分三种情况读：
> ① 真空白（J08/L02/G11/H03/L05/L11 多数如此）；② 关键词过窄导致的**漏检**（B19/C13/M12 已确认是漏检）；
> ③ 概念存在但没被产品化（C16）。**命中 0 不自动等于机会**——先判断属于哪一种。

## 5. 跨产品观察：共识、分歧与我们该学的

### 5.1 已经形成行业共识的（不做就是短板）

1. **写入即可搜**：所有产品都默认「保存后马上能全文搜到」。我们对笔记已经做到，但**附件内的文字**
   （PDF/图片 OCR）还没有，这是最容易被用户感知的落差。
2. **块/段落是可引用的最小单位**：Notion、Logseq、思源、Tana、Craft 都是块模型。
   我们已有块粒度索引（R2 分块），但**块引用/嵌入**还没有（B12）。
3. **多视图是数据库的默认形态**：表格/看板/日历/画廊/时间线。Obsidian 1.9 的 Bases 说明
   连「文件即数据库」的阵营也接受了这件事（B08/B28）。
4. **导出必须能带走**：Markdown + 附件是事实标准；ENEX 是历史包袱；PDF 是阅读格式不是编辑格式。
5. **同步要能自选后端**：Joplin 的 5 种同步目标、Reflect 的 iCloud/Git、Obsidian 的「文件在本地」。
   这直接支持我们「不做我方云账号」的定位。

### 5.2 明显分歧的（必须做选择，不能都学）

| 分歧点 | A 派 | B 派 | 我们的选择 |
| --- | --- | --- | --- |
| 数据在哪 | 云端为真（Notion/Evernote/语雀） | 本地为真（Obsidian/Logseq/Joplin） | **本地为真**，云是可选后端（ADR-0003/0002） |
| 组织单位 | 文件夹/空间（Confluence/BookStack） | 对象/关系（Anytype/Capacities/Tana） | **两个都要**：库是容器（C09），属性关系是视图（C18），同一份内容 |
| 结构化 | 纯文本 + 约定（Obsidian/Foam） | 类型系统（Tana supertag/Anytype type） | **渐进**：先标签与属性（R1/R2），类型系统后置（R5） |
| AI 的位置 | AI 是入口（Mem/Notion AI/Slite「别搜直接问」） | AI 是助手（Obsidian 插件/Craft Assistant） | **AI 是可选层**：默认不联网、不配置也能用完整基础能力 |
| 协作 | 实时多人（Confluence/Outline/Docmost） | 单人优先（Obsidian/Bear/Typora） | **单人优先 + 协作为可选模块**（I 组，需服务端） |
| 加密 | 平台托管密钥（多数 SaaS） | 端到端（Standard Notes/Anytype） | **端到端为可选项**（K04），默认本地不加密但明确告知 |

### 5.3 值得直接借鉴的 6 个具体设计

1. **Obsidian 的「文件即数据库」**：`.base` 文件 + YAML 属性 → 表格/看板/画廊/日历。
   启示：**视图是文件的投影，不是另一份数据**。我们的 B08/B28 必须遵守这条，否则会分裂成两套内容。
2. **Joplin 的同步目标抽象**：同一套同步逻辑接 WebDAV/S3/Nextcloud/Dropbox/OneDrive。
   启示：K02 应该做成「同步后端接口 + 适配器」，而不是为每个服务写一条链路。
3. **Outline 的「集合 + 无限嵌套 + 实时协作 + REST API」四件套**：自托管团队 wiki 的最小完整集。
   启示：如果我们要做团队版，这四条缺一不可，尤其是 API。
4. **Guru 的「自动校验 + 过期治理 + 权限感知回答」**：知识库真正的痛点不是存，是**过期**。
   启示：I09（验证与过期）应该提前到 R4 而不是 R5——我们已经有 review_reminder 的雏形。
5. **RAGFlow 的「可溯源引用」作为一等公民**：每个回答都带原文片段与位置。
   启示：这正是我们 D01 已有的口径（引用可回原件），说明方向对；差距在**重排与引用覆盖率**。
6. **Slite/Guru 的「跨源联合检索」**：把 Slack/Drive/GitHub 的内容也纳入同一检索面。
   启示：G07 是「知识库」与「搜索框」的分界线，但它依赖连接器生态，必须排在后面。

### 5.4 反面教材：我们不做的三件事

1. **不做「AI 自动整理一切」**（Mem 的路线）。用户失去对结构的掌控后，出错时无法纠正；
   我们的口径是「AI 建议，用户确认」（C03/C06/D05 已经这么写）。
2. **不做「必须登录才能用」**（多数 SaaS）。这与本地优先直接冲突。
3. **不做「文档即应用」的低代码平台**（Coda/Airtable 路线）。那是另一个产品，
   我们只需要它们的**视图能力**（B08），不需要按钮/自动化/Pack 生态。

## 6. 纳入方案：182 项怎么排

「全部纳入」不等于「全部同期做」。口径是：**每一项都有一个编号、一个阶段、一条边界**，
没有编号的功能等于没进方案；没有边界的编号等于空头承诺。

### 6.1 阶段分布

| 阶段（首次出现） | 含义 | 项数 | 主体内容 |
| --- | --- | --- | --- |
| **R0** | 已具备/已交付 | 7 | 无账号可用、本地基础、已有卡片与出卡、数据使用声明 |
| **R1** | 在收口 | 42 | 笔记编辑、组织、检索、版本回收站、导出、块模型基础、本地优先 |
| **R2** | 下一批主线 | 55 | 导入与来源、块引用、属性视图、OCR/扫描、公式图表、检索增强、学习卡片 |
| **R3** | 同步与移动 | 23 | 同步引擎、自选后端、E2EE、空间隔离、移动入口、CLI、会议接入 |
| **R4** | 复盘、目标与授权 | 16 | 复盘、目标、画像、项目记忆、MCP 授权、验证与过期 |
| **R5** | 平台化与规模化 | 19 | 多视图、画布图谱、发布站点、协作、Agent/工作流、API |
| **后续/未排期** | 有真实需求再做 | 10 | SSO、审批、单篇加密、2FA、气隙部署、订阅商业化、组织级管控 |
| **贯穿** | 持续维持 | 5 | 性能、无障碍、i18n、崩溃恢复、遥测、安装升级中的持续项 |
| **可选模块** | 标了「可选模块」而非阶段 | 5 | I01/I02/I03/I05/I06（协作域，默认不做；I04 是 R5 不在此列） |
| 合计 | — | **182** | — |

具体归属以 [能力目录](../CAPABILITIES.md) 每条末尾的阶段标记为准；上表是汇总视图，
**任何冲突以能力目录为准**（避免两处数字打架）。

### 6.2 本轮新增能力的分期理由（只讲不显然的部分）

- **A15 扫描 / A16 浏览器扩展 / A17 系统入口**：都属于「入口」，实现成本低但**验收成本高**
  （要真机、要权限），所以放在 R2/R3 跟着对应平台批次走，不单独开批次。
- **A19 会议接入**：2026 年才起量的能力，且强依赖转写质量。放 R3，与语音笔记共用同一条 ASR 链路。
- **B14 公式 / B15 图表**：纯渲染，成本可控，但**失败必须降级**（渲染不了就显示源码）。
  这是「宁可难看也不能白屏」的具体应用，放 R2。
- **B18 多标签分屏 / B19 专注模式**：体验项，不影响数据模型，可以随时插入。
  放 R2 是因为它们直接决定「长时间写作」是否舒服。
- **C15 图谱**：容易做成炫技。口径是**局部图先行**（当前笔记的一跳邻居），
  全局图必须分页/按需加载，禁止全库渲染阻塞编辑器。放 R2 局部、R5 全局。
- **C18 对象类型（supertag 类）**：能力强但概念重，过早引入会让新用户懵。
  放 R5，且必须先有 B08 属性视图作为过渡。
- **G07 跨源联合检索**：依赖连接器生态（OAuth、限流、权限），是大工程。放 R5。
- **G11 检索质量评测**：看起来像内部工具，实际是**对外承诺的前提**。
  没有基准集就不能说「语义检索好用」。已在 R2 起做，但人工标注集是外部阻塞项。
- **I 组协作**：需要服务端、权限模型、冲突解决三件套，且会把「单人体验」做复杂。
  整体标为**可选模块**，R5 起，且默认关闭。
- **J 组发布**：技术上不难，难的是**默认安全**（不能误公开）。所以 J01/J02 都要求显式动作 + 可撤销。
- **L09 合规认证**：这是**取得证书**的事，不是写代码的事。写在方案里是为了提醒：
  没有证书之前，任何文档都不得声称「已合规」。
- **M09 工作流编排**：容易变成低代码平台（见 §5.4 反面教材）。
  口径限定为「知识处理流水线」（导入→提炼→出卡→复习），不做通用业务自动化。

### 6.3 明确不做的（写清理由，避免以后反复讨论）

| 不做 | 理由 | 替代 |
| --- | --- | --- |
| 通用低代码/业务应用搭建（Coda/Airtable 的按钮、Pack、业务系统） | 那是另一个产品；做了会把笔记主线拖垮 | 只做 B08 视图能力；外部业务系统通过 M01 API 对接 |
| 我方托管云订阅与账号体系 | 与「本地优先、无账号可用」直接冲突（ADR-0002/0003） | 用户自选存储 + 自建后端（K02/F08） |
| 自动代发/自动社交发布 | 账号资产风险，且不是知识管理职责 | 只导出成品（D07/J04），发布由用户自己做 |
| 读取其他 App 私有数据库 | 平台不允许，且极易损坏对方数据 | 走系统分享/导出/官方 API（A12） |
| 实时协作转写服务端（会议 SaaS） | 需要持续算力与合规资质，偏离本地优先 | 本地转写 + 用户自选模型（A19） |
| 全库图渲染 / 无限画布当主界面 | 大库必然卡死；且画布当主界面会削弱检索 | 局部图（C15）+ 画布作为可选视图（B09） |

### 6.4 与现有路线图的关系

- [交付路线 R0–R5](../DELIVERY_ROADMAP.md) 是**排序骨架**，本文件不新增阶段，只把新能力塞进既有阶段。
- [产品重规划](../README.md) 的三层结构（笔记/知识库/应用）不变；新增的 G–N 组是**支撑层**，
  不改变产品分层。
- [迁移后章程](../POST_MIGRATION_CHARTER.md) 的「数据先于功能」仍然优先：
  任何新能力如果要求改 schema，必须先有老库迁移路径与老库测试。

## 7. 证据缺口与待核项

### 7.1 本文件自身的缺口（读者需要知道的）

| 缺口 | 影响 | 处置 |
| --- | --- | --- |
| 未实测任何产品 | 能力判断可能滞后或误读（尤其「即将推出」的功能） | 关键结论已标来源；不确定处不作结论 |
| 平台矩阵未逐格核验 | 个别格子可能错（尤其 Linux 与自托管） | 矩阵只作选型参考；对外不引用 |
| 关键词法有漏 | 覆盖率是下限 | 已在 §4.3 说明；D/E/F 组未纳入 |
| 中文产品资料多来自第三方介绍 | 功能细节可能有出入 | 涉及具体承诺时以官方页为准 |
| 未覆盖 Roam、GitBook、Freeform、Figma/FigJam 等 | 可能漏掉个别能力项 | 记在此处，后续按需补 |

### 7.2 需要产品所有者拍板的（会改变排期）

1. **协作（I 组）到底做不做**：做就要接受「需要服务端、需要权限模型、单人体验会变复杂」。
2. **发布（J 组）是产品能力还是附加服务**：如果要自建托管，涉及运营成本与合规。
3. **对象类型（C18/Tana 式）是否值得**：能力强但学习曲线陡，可能伤害「首层简洁」。
4. **企业能力（I07/L09）是否进入路线图**：不进则明确写「不面向企业」，避免半成品。

### 7.3 外部依赖（本机无法补证，与本次调研无关但会影响落地）

Windows 真机首启、Linux VM 首启（安装与首启）、真实 IMAP 账号（Gmail/Outlook 需 OAuth）、
真实商用模型端点、100 条人工标注的检索基准集、5–8 人两周真实试用。

## 8. 复现方式

```sh
# 覆盖统计（读 .scratch/feature-survey/ 下的素材与能力目录）
python3 .scratch/feature-survey/coverage.py

# 能力编号与文档引用一致性（守卫）
python3 tools/check_doc_paths.py
python3 tools/check_doc_consistency.py
```

素材目录 `.scratch/feature-survey/` 已 gitignore，**不入库**；要复核请按文末来源 URL 重新抓取。
覆盖统计脚本依赖关键词表，脚本与关键词表同样在 `.scratch` 内，属于一次性分析工具，
不进入门禁——它判的是「调研覆盖」，不是「代码质量」。

## 9. 来源

每行是该产品采用的主要来源（多为官方功能页/官方文档，少数为第三方评测）。
**抓取方式为搜索结果摘要**，未逐页精读；引用时请以官方页当前内容为准。

| 产品 / 项目 | 主要来源标题 | URL |
| --- | --- | --- |
| Airtable | What's new at Airtable - Airtable | https://www.airtable.com/whatsnew?trk=article-ssr-frontend-pulse_little-text-block |
| Amplenote | Amplenote subscription plans | https://www.amplenote.com/subscriptions/new |
| Anki | Anki | https://www.hkmu.edu.hk/oetools?p=32839 |
| AnythingLLM | AnythingLLM — On-device AI for productivity | https://anythingllm.com/cloud?ref=bnlt.org%2F |
| anytype-publish | A New, Networked Era for Anytype | https://blog.anytype.io/a-new-networked-era-for-anytype/ |
| Anytype | Objects | https://doc.anytype.io/anytype/create/objects |
| Apple Notes | Use Tags and Smart Folders in Notes on your iPhone and iPad | https://support.apple.com/en-us/102288 |
| Bear | Bear | https://bear.app/#price |
| BookStack | BookStack | http://bookstackapp.com/?ref=pattic.org/ |
| Capacities | Mobile app  Capacities | https://capacities.io/mobile-app |
| Coda | What is Coda? | http://www.usydcoda.org/what-is-coda.html |
| Confluence | Global permissions overview | https://confluence.atlassian.com/display/SECURITY/Global+permissions+overview |
| Craft | AI Assistant | http://support.craft.do/vi/ai-assistant |
| Dendron | Dendron | https://www.16idc.com/en-us/provider-detail/dendron |
| Dify | Dify - The Platform for Production-Ready Agentic Workflows | https://dify.ai/?ref=devhunt/ |
| Docmost | Introduction | http://docmost.com/docs |
| evernote-ai | Evernote’s AI Features — FAQ | https://help.evernote.com/hc/en-us/related/click?data=BAh7CjobZGVzdGluYXRpb25fYXJ0aWNsZV9pZGwrCJMA25s%2FKToYcmVmZXJyZXJfYXJ0aWNsZV9pZGwrCBPVmyogKjoLbG9jYWxlSSIKZW4tdXMGOgZFVDoIdXJsSSJBL2hjL2VuLXVzL2FydGljbGVzLzQ1MzUzMTc0NDk5NDc1LUV2ZXJub3RlLXMtQUktRmVhdHVyZXMtRkFRBjsIVDoJcmFua2kJ--ac3d83df4b2cab5bfb7d98821333f26370f768da |
| evernote-platforms | How to install Evernote | https://help.evernote.com/hc/es/articles/209005257-C%C3%B3mo-instalar-Evernote |
| Evernote | Best Note Taking App - Organize Your Notes with Evernote | https://evernote.com/intl/zh-tw?var=2 |
| FastGPT | FastGPT | https://fastgpt.io/wiki |
| 飞书云文档 | 云文档介绍 | https://www.feishu.cn/hc/zh-CN/articles/803525191890-云文档介绍 |
| FlowUs 息流 | FlowUs息流 | https://n.mumingfang.com/archives/xo_link/flowus%e6%81%af%e6%b5%81 |
| Foam | Foam - Your knowledge graph. For you and your AI. | https://foamnotes.com/?ref=tobru.ch |
| GoodNotes | Life’s Lighter with Goodnotes: 5 Reasons Every Student Needs | https://goodnotes.com/blog/why-students-need-goodnotes |
| Google Keep | Google Keep | http://workspace.google.mn/intl/zh-HK/products/keep |
| Guru | Guru for Knowledge Management Automation | https://www.getguru.com/ja/solutions/km-automation |
| Heptabase | Heptabase Updates - AI Agent Mode, Heptabase CLI, and more! | https://wiki.heptabase.com/newsletters/2026-05-29 |
| joplin-sync | Joplin Terminal Application | https://joplinapp.org/terminal |
| Joplin | Joplin guiding principles | https://joplinapp.org/principles/ |
| Khoj | Features | https://docs.khoj.dev/category/features/ |
| Logseq | Logseq: A privacy-first, open-source knowledge base | https://logseq.com/#/ |
| Microsoft Loop | Microsoft Loop | http://adoption.microsoft.com/en-gb/microsoft-loop/ |
| MediaWiki | Extensiones y apariencias integradas | https://m.mediawiki.org/wiki/Special:PermanentLink/7793149 |
| Mem | Mem – The AI Notes App That Keeps You Organized | https://altruistic-ideas-091867.framer.app/ |
| Miro | A Collaborative Digital Whiteboard for Teams  Miro | https://www.miro.com/whiteboard |
| Muse | Write spatially & ink anywhere | https://muse2-website--muse-website.netlify.app/how/textvisual/ |
| Nimbus Note | Nimbus Note | https://www.softwares.com/software/nimbus-note |
| notion-ai | 全新 Notion AI 重磅登场 | https://www.notion.com/zh-cn/product/ai |
| notion-offline | Notion 2.53: Offline mode | https://notion.com/he/releases/2025-08-19 |
| Notion | Databases – Notion Help Centre | https://www.notion.com/en-gb/help/category/databases/all |
| obsidian-bases | Obsidian 1.9 正式对外发布了(1.9.10) | http://all-in-obsidian.li3huo.com/obsidian/obsidian-v1.9/ |
| obsidian-sync | Obsidian pricing | https://www.markdowntools.com/directory/pricing/obsidian |
| Obsidian | Помощь по Obsidian | https://obsidian.md/ru/help |
| Microsoft OneNote | 如何使用 OneNote 最大限度地提高工作效率 | https://tw.office-windows.com/?p=8308 |
| Onyx（原 Danswer） | Onyx Self-Hosted: Installation, Licensing and Comparison wit | https://wz-it.com/en/blog/onyx-self-hosted-installation |
| Open WebUI | What You Can Do with Open WebUI | https://docs.openwebui.com/features/ |
| Outline | Outline: your team wiki, your rules | https://www.virtua.cloud/vps/self-hosted/outline |
| 跨平台笔记对比（第三方） | Best Cross-Platform Note-Taking Apps (2026): 8 Compared | https://www.atlasworkspace.ai/blog/best-cross-platform-note-taking-apps |
| Quivr | Welcome to Quivr Documentation | https://github.com/QuivrHQ/quivr/blob/cbec0caf30a27eb27690c96bd0f3445be3a9c05f/docs/docs/index.md |
| RAGFlow | FAQs | https://ragflow.io/docs/faq |
| Readwise Reader | Readwise Reader | https://readwise.io/read/ |
| Reflect | Think better with ReflectThink betterwith Reflect | https://reflect.app/?utm_source=gtmfolio.com |
| RemNote | RemNote | http://remnote.com |
| Scrintal | Visually Organize Your Work. | https://scrintal.com/features/visually-organize |
| 思源笔记 SiYuan | 思源笔记SiYuan:45K Star本地优先块级双链笔记 Markdown数据库插件 | https://www.tycp.xyz/2455.html |
| Slite | Ask - Stop searching, start asking  Slite | https://slite.com/ask?utm_source=navgood.com |
| Standard Notes | Standard Notes Features | https://standardnotes-app.com/features.php |
| Supernotes | supernotes | https://supernotes.app/pricing/ |
| Syncthing | Syncthing | https://syncthing.net |
| Tana | Tana | https://www.tana.inc |
| Trilium Notes | Trilium Notes | http://triliumnotes.org/en/ |
| Typora | 安装与使用 VLOOK | https://support.typora.io/zh/Install-and-Use-VLOOK/ |
| Wiki.js | Wiki.js | https://repocloud.io/details/?app_id=226 |
| wolai 我来 | wolai我来 | https://m.duote.com/android/1186930.html |
| XMind | Xmind - Mind Mapping App | https://xmind.app/mindmapping/?ref=googlpa&gad_source=1 |
| 印象笔记 | 印象笔记超全使用指南  保存这一篇就够了 | https://www.163.com/dy/article/HSTPGKE50524T31R.html |
| 有道云笔记 | 有道云笔记 | https://note.youdao.com:443/ |
| 语雀 | 语雀,为每一个人提供优秀的文档和知识库工具 | https://yuque.com/?tuyiyi.com/ |
| Zoho Notebook | Experience unmatched productivity with Zoho Notebook | https://zoho.com/notebook/pricing.html?lb=vi |
| Zotero | Meet Zotero. | https://www.zotero.org/?/ |
