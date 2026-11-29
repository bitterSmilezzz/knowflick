# 实现方案研究（2026-11-29）

本文回答第三个问题：**这张统一功能图谱怎么落到代码上。**

输入有三份，职责不重叠：

- [能力目录](CAPABILITIES.md)：182 项能力是什么、边界在哪（**唯一编号权威**）；
- [统一功能图谱](UNIFIED_CAPABILITY_MAP.md)：按用户视角分成 14 域、每域现状等级（**视图**）；
- 本文：**怎么实现**——数据模型改什么、按什么顺序做、每步怎么验收、什么明确不做。

上游计划继续有效，本文不改写它们：
[交付路线 R0–R5](DELIVERY_ROADMAP.md)、[迁移章程](POST_MIGRATION_CHARTER.md)、
[1.0 计划](GA_PLAN.md)（WP1–WP11 与 §6 非目标照旧）。**本文与它们冲突时以那三份为准**，
并把冲突当成需要修的缺陷。

## 0. 先说结论

1. **不做大重构。** 现有底座（SQLite + 块粒度索引 + 事件模型 + 授权模型）能承载绝大多数新能力，
   真正需要动数据模型的只有 5 处：属性/视图、同步状态、发布站点、扩展沙箱清单、**块身份**。
2. **顺序由「断层」决定，不由功能好看程度决定。** 三个断层（读回来 / 结构化 / 多端）→
   对应三批：**补齐可读性 → 建立结构化 → 打通多端**。
3. **每一批都必须能独立交付**：做完一批，产品是可用的；不是做到第三批才第一次能用。
4. **数据先于功能**（章程第一条）：任何 schema 改动都带老库迁移 + 老库测试，缺一不许合并。
5. **1.0 的范围不动**：GA_PLAN §6 已明确 R2/R3 的新来源、同步、OCR/ASR、插件市场、协作、Web 不进 1.0。
   本文的批次排在 1.0 之后，**除了 WP-P0（收口）**——那是 1.0 的一部分。

## 1. 现状：底座能承载什么

先把「已有什么」说清，避免重复造。

| 已有积木 | 位置 | 能支撑哪些新能力 |
| --- | --- | --- |
| 笔记 + 修订 + 块索引 | `notes`/`note_revisions`/`note_chunks`/`fts_note_chunks` | G05 命中定位、B20 版本对比；**B12 块引用还差一步**（见 §2.5） |
| 事件模型（逐次复习） | `review_events`（UUID 幂等 + 归属完整性） | H06 学习计划、H07 热力图、D03 复盘 |
| 类型化内容的先例 | `profile_claims`（kind/content/evidence_json/scope/status） | B08 属性系统可复用「类型化键值 + 证据 + 状态」的建模思路（`meta` 只是 key-value，不可复用） |
| 授权 + 审计 | `mcp_grants`/`mcp_audit`（项目范围、只读、撤销） | L01 库锁、I10 审计、M01 REST 授权 |
| 备份/恢复编排 | `backup.go`/`restore_core.go`/`restore_r4.go` | K01 同步的「增量单元」可直接复用备份分片语义 |
| 加密层 | `internal/e2ee`（AES-256-GCM + 口令派生 + 版本头） | K04 同步加密、L02 单篇加密（同一套头格式） |
| 检索融合 | `card_hybrid.go`/`note_chunk_vectors.go`（身份三元组 + 修订校验） | G04 重排、G07 跨源、B28 视图过滤 |
| 建库与加列 | `internal/library/schema.go` 的 `Create`（幂等 `CREATE TABLE IF NOT EXISTS`）+ `ensureColumn`（幂等 `ALTER TABLE ADD COLUMN`） | 所有新表与新列 |

**结论**：不需要换存储、不需要换壳、不需要拆服务。需要的是**在既有表上加结构**，
而不是「先做一套新架构，再把数据搬过去」。

## 2. 需要改数据模型的五处（其余都是加逻辑）

按「改 schema 的代价」排序，每处都给出迁移与老库测试口径。

### 2.1 属性系统（支撑 B08 / C18 / C20 / B28）

**为什么要新表**：属性是「任意笔记 × 任意字段」，塞进 `notes` 的列会立刻僵化；
塞进 JSON 又无法建索引与排序。

```sql
-- 字段定义（每库一份）
CREATE TABLE IF NOT EXISTS properties (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  type TEXT NOT NULL,            -- text|number|date|select|multi_select|relation|formula
  config_json TEXT NOT NULL DEFAULT '{}',  -- 选项、关系目标、公式表达式
  created_at INTEGER NOT NULL,
  UNIQUE(name)
);

-- 取值（稀疏：没有值就不存行）
CREATE TABLE IF NOT EXISTS property_values (
  property_id TEXT NOT NULL REFERENCES properties(id) ON DELETE CASCADE,
  entity_kind TEXT NOT NULL,     -- note|card|material|artifact
  entity_id TEXT NOT NULL,
  value_json TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (property_id, entity_kind, entity_id)
);
CREATE INDEX IF NOT EXISTS idx_property_values_entity
  ON property_values(entity_kind, entity_id);
```

**关键设计决定**：

- **值表稀疏**，不给每条笔记补空行——十万条笔记 × 十个字段会变成一百万行空数据；
- `entity_kind` 让属性同时服务笔记/卡片/素材/产物，**不复制四套表**；
- 关系字段（C18）存 `entity_id` 而不是外键，避免「删了目标就级联删值」；
- 公式**只在读取时求值**，不落库——否则改公式要重算全库。

**迁移**：走既有机制——把建表语句加进 `schema.go` 的建表语句集合（`Create` 对老库同样执行，
`IF NOT EXISTS` 保证幂等）；**没有独立的版本号框架，也不新造一个**。老库首次打开时建空表，不做数据回填。
**老库测试**：`TestPropertiesTablesAppearOnOldLibrary`——用旧库（`BuildFixtureLibrary` 造的 v11 形状）打开，
确认新表存在、旧数据逐字段不变、重复打开不报错。

**视图（B08/B28）不建表**：视图 = 「保存的查询 + 呈现方式」，存进 `properties` 同级的
`saved_views`（id/name/entity_kind/filter_json/sort_json/group_json/view_type）。
这一点必须坚持：**视图是投影，不是第二份数据**（调研 §5.3 的 Obsidian Bases 教训）。

### 2.2 同步状态（支撑 K01 / E03 / K10）

**为什么不复用备份**：备份是「全量快照 + 幂等重放」，同步是「增量 + 冲突 + 墓碑」。
两者的**单元**可以复用（按实体分片），但**状态机不同**。

```sql
CREATE TABLE IF NOT EXISTS sync_state (
  entity_kind TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  revision INTEGER NOT NULL,       -- 本地递增，不是时间戳（时钟不可信）
  deleted_at INTEGER,              -- 墓碑：只标记不物理删
  origin_device TEXT NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (entity_kind, entity_id)
);

CREATE TABLE IF NOT EXISTS sync_devices (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  last_seen_at INTEGER NOT NULL,
  last_cursor TEXT,                -- 上次同步到的远端游标
  revoked_at INTEGER
);
```

**关键设计决定**：

- **用 revision 不用时间戳**：本仓已经踩过 mtime 的坑（Linux 粗时钟），时间不能当版本；
- **墓碑先行**：删除必须留墓碑，否则另一端会把「没有」当成「新增」再传回来；
- **冲突可见**：同一实体两端各自推进 → 生成冲突副本，不静默选一边（E03 的硬要求）；
- 同步单元 = 备份包里的同名实体分片，**不新造一套序列化**。

**迁移**：同样走 `schema.go` 建表（幂等）。同步状态**惰性建**——读到时补一行，避免一次性全库扫描。
**老库测试**：`TestSyncStateBackfillIsLazy`——老库打开后 `sync_state` 为空，读取一条笔记后只出现该行。

### 2.3 发布站点（支撑 J01/J02/J06/J08）

```sql
CREATE TABLE IF NOT EXISTS sites (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  root_note_id TEXT,               -- 导航根
  theme_json TEXT NOT NULL DEFAULT '{}',
  indexable INTEGER NOT NULL DEFAULT 0,  -- 默认不进搜索引擎
  created_at INTEGER NOT NULL,
  revoked_at INTEGER
);
CREATE TABLE IF NOT EXISTS site_pages (
  site_id TEXT NOT NULL REFERENCES sites(id) ON DELETE CASCADE,
  note_id TEXT NOT NULL,
  slug TEXT NOT NULL,
  revision INTEGER NOT NULL,       -- 发布的是某个修订，不是「永远最新」
  published_at INTEGER NOT NULL,
  PRIMARY KEY (site_id, slug)
);
```

**关键设计决定**：

- **发布的是修订快照**，不是活笔记——否则改一个字就悄悄改了线上内容；
- `indexable` 默认 0：**默认不被搜索引擎收录**，要用户显式打开（J06）；
- `revoked_at` 撤销后链接立即失效，而不是靠「删文件」；
- 站点渲染在**独立只读命名空间**，不复用编辑器权限路径。

### 2.4 扩展沙箱清单（支撑 M03/M11）

**只登记，不实现**——第三方插件是后续项。现在建表是为了把「权限声明」这件事先定下来：

```sql
CREATE TABLE IF NOT EXISTS extensions (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  version TEXT NOT NULL,
  permissions_json TEXT NOT NULL,  -- 声明式：filesystem/network/notes.read/...
  enabled INTEGER NOT NULL DEFAULT 0,
  installed_at INTEGER NOT NULL
);
```

**不做的部分**：不实现插件运行时、不实现 JS 沙箱。本表进 schema 只是为了让
「权限声明」有地方落，避免以后临时加字段。**如果评审认为过早，可以砍掉这一节**，
其余三处不受影响。

### 2.5 块身份（支撑 B12 块引用与嵌入）

**这是本文最容易被忽略、但一定会挡路的一处。**

现状：`note_chunks` 的主键是 `(note_id, chunk_index)`，`chunk_index` 是**分块序号**。
重新分块（改正文、改分块参数）后同一个 `chunk_index` 会指向**不同的文字**。
拿它做块引用的锚点，结果就是「引用漂移到别的段落」——比引用失效更糟，因为用户不会察觉。

**方案（两选一，推荐 A）**：

| 方案 | 做法 | 代价 | 风险 |
| --- | --- | --- | --- |
| **A 内容指纹锚（推荐）** | 块 id = `hash(正文归一化文本)` 的短前缀；引用存 `{note_id, block_hash, 原文快照}` | 改一个字就换 id，需要「就近匹配」回落 | 改字后引用要重绑；实现要写归一化与相似匹配 |
| B 显式块 id 列 | `note_chunks` 加 `block_id TEXT`，分块时尽量复用旧 id（按偏移与文本相似度） | 要改分块器并回填全库 | 分块器复杂度上升；回填大库耗时长 |

**推荐 A 的理由**：不需要回填全库、不需要改分块算法，且「改了就未必还能引用」本来就是块引用的真实语义。
代价是要实现**回落匹配**：按 `block_hash` 找不到时，用原文快照在附近段落里找最相似的一块，
找到就提示「源块已修改，引用已重绑」，找不到就标「引用失效」——**两种情况都必须说出来**。

**不推荐「直接引用 chunk_index」**：那是最省事、也最会悄悄错的做法。

**验收**：`TestBlockReferenceSurvivesEditBeforeIt`——在某块前面插入一段（导致后续 chunk_index 全部 +1），
引用仍指向原来那段文字；把那段文字整体改写后，引用标为「已修改/已失效」而不是指向别处。
## 3. 三批交付（按断层排序）

### 批次 P0：收口（属于 1.0，不新增能力）

**目标**：让现有 61 项既有能力「能对外说清楚」，而不是加新功能。

| WP | 内容 | 验收 | 依赖 |
| --- | --- | --- | --- |
| P0-1 | 三平台首启（Windows 真机 / Linux VM） | 每档「安装→首启→导入→刷卡→测验→导出→卸载」有证据 | 机器 |
| P0-2 | 真实 IMAP 账号（QQ/163） | 收信→落库→搜索→引用一条链路 | 账号 |
| P0-3 | 真实模型端点 | 出卡/问答/引用质量有对比记录 | 账号 |
| P0-4 | 素材授权确认 | 图标母版与 42 张底图来源可查 | 所有者 |
| P0-5 | 检索基准集 | 100 条人工标注，首 5 命中率 ≥90% | 人工标注 |

> 这五项**全部是外部依赖**，本机只能准备脚本与模板，不能替代证据。
> P0 不做完，后面三批的「已验收」都缺一个对照基准。

### 批次 P1：补齐「读回来」（对应 DM1 断层）

**目标**：存进去的东西能被搜到、能读回原文。

| WP | 内容 | 涉及能力 | 验收 |
| --- | --- | --- | --- |
| P1-1 | OCR 流水线（图片/扫描 PDF）：本地模型优先，可关，派生文本单独存 | A04/A10/A15 | 图片里能搜到文字；OCR 失败不影响原件；关掉 OCR 检索回退全文 |
| P1-2 | 网页快照（正文 + 快照 + 抓取时间），失败给「粘贴正文」出口 | A20 | 原页改版后仍能读回当时内容；失败条目明示不可复核 |
| P1-3 | 附件全文索引（PDF 文本层、Office 转换文本） | A10/G01 | 附件内文字进 `fts`，命中能定位到页码 |
| P1-4 | 块引用与嵌入（先做 §2.5 的块身份，再挂引用） | B12/B27 | 前面插入段落不漂移；源块改写后标「已修改/已失效」，不指向别处 |
| P1-5 | 表格公式与列对齐（复用渲染器，不引入电子表格引擎） | B24 | 常用聚合与跨表引用可用；不支持项明确报错 |
| P1-6 | LaTeX 与 Mermaid 渲染（失败降级为源码） | B14/B15 | 渲染失败不白屏；源码可复制 |

**为什么这一批先做**：它把「有限可用」变成「已验收」的成本最低、用户感知最强，
且**不改现有表**（OCR 文本可进 `note_chunks` 的兄弟表或 `fts` 影子表）。

### 批次 P2：建立「结构化」（对应 DM3 断层）

**目标**：从「好用的笔记」跨到「知识库」。

| WP | 内容 | 涉及能力 | 验收 |
| --- | --- | --- | --- |
| P2-1 | 属性系统（§2.1 两表 + 值编辑 UI） | B08 | 能给笔记加字段、按字段筛选排序；老库无损 |
| P2-2 | 保存的视图（表格/看板/日历/画廊） | B08/B28 | 同一份数据四种视图一致；不做第二份数据 |
| P2-3 | 别名与多路径归属 | C20 | 一条笔记可在多处出现不复制；别名进检索 |
| P2-4 | 嵌套标签与批量改名 | C12 | 改名不丢关联；标签可与属性互通 |
| P2-5 | 对象类型（supertag 式，**可选**） | C18 | 类型 = 属性模板 + 默认视图；不做第二套内容 |
| P2-6 | 局部知识图谱（一跳邻居，按需加载） | C15/B09 | 大库不全量渲染；进图不卡主编辑器 |
| P2-7 | 验证与过期（复用引用过期实现） | I09/C05 | 文档可标「已核实/待核实/已过期」；过期不自动删 |

**顺序理由**：P2-1 是 P2-2/P2-5 的地基；P2-3/P2-4 是低成本高收益，可与 P2-1 并行；
P2-5/P2-6 是「概念重」的两项，放在本批后段，**允许砍掉**。

### 批次 P3：打通「多端」（对应 DM9/DM12 断层）

**目标**：让「多端学习工作台」名副其实。

| WP | 内容 | 涉及能力 | 验收 |
| --- | --- | --- | --- |
| P3-1 | 同步引擎（§2.2 三表 + 增量协议） | K01/E03 | 两设备离线各改一条，恢复后都保留且冲突可见 |
| P3-2 | 同步后端适配器（WebDAV → S3 → Nextcloud） | K02/E02 | 同一套逻辑接三种后端；每加一个只写适配器 |
| P3-3 | E2EE 同步（复用 `internal/e2ee`） | K04/L03 | 密文上行、口令不落盘；换设备能解 |
| P3-4 | 设备管理（列表/最后同步/撤销） | K10 | 撤销一台设备后它不能再推 |
| P3-5 | Android 接新笔记契约 | F02/F03 | 移动端能读笔记与块引用，不再只有旧卡片 |
| P3-6 | CLI（只读先行） | F05/M06 | 查询能跑；写入需显式授权 |

**为什么最后**：同步是唯一会「改坏已有数据」的批次（冲突、墓碑、加密），
必须在 P1/P2 把内容模型定稳之后做，否则每次模型变更都要迁移同步状态。

## 4. 依赖与关键路径

```
P0（外部证据）──┐
                ├─→ P1 读回来 ─→ P2 结构化 ─→ P3 多端
底座（已有）────┘        │            │
                          └─ 属性系统 ─┘（P2-1 是 P3 之前最后一个 schema 大改）
```

- **P1 可与 P0 并行**：P1 不需要外部账号，只要本机算力。
- **P2 依赖 P1 的块身份**：视图与看板要能定位到块，否则「卡片」点进去只能到整篇（§2.5）。
- **P3 依赖 P2 的属性**：同步必须知道「哪些实体要同步」，属性决定了实体的边界。
- **P3-3 依赖 P3-1**：先有明文同步跑通，再加加密，否则两层问题混在一起无法定位。

## 5. 每批的「完成」定义（不写「支持」二字）

| 批次 | 完成定义 |
| --- | --- |
| P1 | 任选 10 份真实材料（含扫描件、网页、Office），其中至少 8 份的**关键句**能在应用内搜到并跳回原文对应位置 |
| P2 | 用属性建一个「项目看板」，能在表格/看板/日历三种视图间切换且数据一致；老库升级后原有笔记属性为空但可编辑 |
| P3 | 两台设备（macOS + Windows 或 Android）离线各改同一篇的不同段落，恢复网络后两边都保留改动，冲突项可见并能人工合并 |

这三条都是**可执行、可复现、外部可验证**的，不是「功能上线」。

## 6. 风险与对策

| 风险 | 后果 | 对策 |
| --- | --- | --- |
| OCR 质量差被当成「功能没用」 | 用户不再信任检索 | 明确「OCR 是派生、可回看原图」；质量差时给「手动补文字」入口 |
| 属性系统做成第二套数据 | 笔记与视图分裂 | 硬约束：**视图是投影**；任何「复制到视图表」的实现直接否掉 |
| 同步把库改坏 | 数据丢失（最不可接受） | 同步只写新增表 + 墓碑；**永不原地改用户正文**；每次合并前自动快照 |
| 加密与同步同时上 | 问题无法定位 | 先明文同步跑通再加 E2EE（P3-3 排在 P3-1 之后） |
| 批次范围膨胀 | 永远发不出去 | 每批有「完成定义」；P2-5/P2-6 明确可砍 |
| 1.0 被拖住 | 商用节点延误 | 本文三批**全部排在 1.0 之后**；P0 才是 1.0 的一部分 |

## 7. 明确不做（与调研一致）

- 通用低代码/业务应用（Coda/Airtable 路线）——只做视图，不做按钮/自动化/Pack；
- 我方云账号与托管订阅——用户自选存储（K02/F08）；
- 协作整域（I01–I08、I11）——默认不做，只留 I09；
- 自动代发与社交发布——只导出成品；
- 会议 SaaS 式实时转写服务端——只做本地转写（A19 的边界）；
- 全库图渲染 / 无限画布当主界面——只做局部图（C15）。

## 8. 需要所有者拍板的（会改变本文结构）

这四项在 [调研 §7.2](research/2026-11-29-cross-product-capability-survey.md) 已列，这里给出**推荐默认**，
以便不拍板也能推进：

| 问题 | 推荐默认 | 若改变，影响 |
| --- | --- | --- |
| 协作（DM7）做不做 | **不做** | 要做则新增 P4 批次与服务端形态，本文 §2 需加权限/评论表 |
| 发布（DM8）是产品能力还是附加服务 | **先做本地导出与单页分享，不做托管站点** | 要做则 §2.3 提前到 P2，并需运营与合规评估 |
| 对象类型（C18）值不值 | **先做属性 + 视图，类型后置且可砍** | 提前会拖慢 P2，且伤害「首层简洁」 |
| 企业能力（I07/L09）进不进路线图 | **不进**，文档明确写「不面向企业」 | 进入则需 SSO/审计/合规认证三条独立工程 |

## 9. 验证与守门

本文档本身要过三道守卫（与其它现状文档同口径）：

```sh
python3 tools/check_doc_paths.py        # 引用的仓库路径真实存在
python3 tools/check_capability_ids.py   # 引用的能力编号真实存在
python3 tools/check_capability_partition.py  # 图谱与目录不重不漏
python3 tools/check_doc_consistency.py  # 文档写的门禁内容与实际一致
```

代码侧的验收口径不变：`./tools/verify_workbench.sh`。**文档通过不等于功能通过**——
每批的「完成定义」必须另取证据，并按章程分级登记到 [验收运行记录](ACCEPTANCE_RUN.md)。

