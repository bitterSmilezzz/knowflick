# P2「结构化」功能规格（2026-11-30）

本规格覆盖 [功能点层](../FEATURE_POINTS.md) P2 批次的 7 个 WP / 24 个功能点。
**按规格分层标准，这份规格是 P2-2 合并的前置条件**；文中每个 WP 都给出入口、主流程、
全部状态、数据契约（真实表与命令）、明确不做的边界、可执行的验收清单。

> **状态（2026-12-10 核代码更正）**：本文件是**规格**，但**七个 WP 都已落地**，不能再说「都还没有做」——
> 那句话写于 2026-11-30，此后 dcda2dd9 / a5c76df2 / 673dc733 / ef854734 等提交陆续实现。
> 实际证据（library 层 `func Test` 计数）：属性 `note_properties_test.go` 5、视图
> `note_views_test.go` 7 + `view_sort_test.go` 2、别名 `note_aliases_test.go` 5、标签 `tags_test.go` 5、
> 类型 `note_types_test.go` 4、局部图谱 `local_graph_test.go` 5、核实 `verification_test.go` 4、
> 属性随备份往返 `backup_properties_test.go` 5——合计 42 个用例。表也都在 `internal/library/schema.go`：
> `note_properties` / `note_property_values` / `note_types` / `note_type_members` / `note_views` /
> `note_aliases` / `tags` / `note_tags`。
>
> **仍未做**：真实用户量的性能表现（大库下视图求值与图谱渲染）、以及「可砍」三项
> （P2-5 对象类型 / P2-6 局部图谱 / P2-7 验证过期）**是否保留在产品范围**——它们代码已在，
> 但功能点层原本标为可砍，保留与否是产品决定。
>
> 每个验收条目仍标证据等级；「代码闭环」不等于「已验收」。

## 已有基础（写规格前核对过的现状，2026-11-30）

| 现有 | 位置 | 对本批的意义 |
| --- | --- | --- |
| 笔记表 `notes`（含 `tags_json`、`notebook`、`current_revision`） | `internal/library/schema.go` | 属性值要挂在笔记上，主键即 `notes.id`；不需要新内容表 |
| 知识库 `knowledge_bases` + 成员表 `kb_membership(kb_id, note_id)` | 同上，`SetKnowledgeBaseMembership` | **P2-3.2「同一笔记在多库出现而不复制」数据层已成立**——成员是引用不是副本 |
| 标签目前是 `notes.tags_json` 里的**扁平字符串数组** | 同上 | P2-4 要升级成层级；迁移必须无损（见 §4） |
| 笔记检索走 `fts_notes` + 中文 LIKE 兜底 | `library.go` | P2-3.3 别名参与检索要并进**同一条**通道，不另起一套 |
| 卡片向量 / 块引用 / 提醒（`reminders`） | `note_chunk_vectors.go`、`blockReference.ts`、R4 | P2-6 图谱与 P2-7 过期提醒要复用，不各写一套 |
| 能力编号 B08 / C18 / B28 / C13 / C20 / C12 / C15 / B09 / I09 / C05 | [能力目录](../CAPABILITIES.md) | 各 WP 的目标能力 |

## 通用约束（七个 WP 共用，各节不重复）

- **视图是投影，不是副本**。任何视图、类型、别名、标签层级都只存「怎么显示 / 怎么归类」，
  **绝不复制笔记正文**。同一份数据在多视图里改一处，处处更新（P2-2.6 就是这条的验收）。
  这一条是 B08 / B28 / C18 三个能力定义里反复出现的要求，也是本批最容易做错的地方：
  复制数据看起来更快，但一复制就永久分叉。
- **用户数据 vs 可重建**：属性**定义**、属性**取值**、别名、标签层级、视图配置都是用户数据
  ——随备份迁移、删前须确认；派生出来的排序索引、视图缓存可重建。
  **属性已进备份（2026-11-30）**：`note_properties.json` 随 `.kfbackup` 往返，包版本升到 **v14**；
  采集读失败会记缺口中止导出（不生成「看着完整」的包），恢复端按条数核对、
  同 id 冲突保留本库值、同名不同 id 也计冲突不插入、悬空取值跳过。端到端用例覆盖
  「属性 → 写包 → 读包 → 恢复到新库 → 值回来」整条链路。
  **标签 / 别名 / 视图 / 类型 / 核实记录已进备份（2026-12-01）**：合并成
  `note_meta.json`（八类数组），包版本升到 **v15**。合并而不是拆五个文件：
  这五类都得配一套版本门槛与条数核对，拆开成本不成比例。
  同样的读失败即中止导出、条数核对、冲突保留本库值。
  **v15 不要求先有属性**：只用标签没建字段的库也必须能备份——把结构数据绑在属性上
  会造出「有数据却备份不了」的人为限制（已由 `TestLibraryWithoutOcrCorrections…`
  改空库后发现并修正）。
  **两条管线都要改**：服务层 `WriteSystemBackupV4`/`RestoreCoreBackup` 与界面
  `kfBackupBytes`/`restoreKfBackup` 是互不相通的两条路径，只改一条等于「代码写了、
  用户点导出却拿不到」。前端恢复器的版本上限此前 cap 在 v14，会把 v15 包整包拒绝。
- **删目标不级联删值**（P2-1.4）：关系字段指向的笔记被删时，值保留并标为「目标已删除」。
  级联删除看起来干净，实际是用户没要求过的数据丢失。
- **错误全中文 + 下一步**：走 `internal/errtext` 的 `Wrap`，守卫 `check_go_error_messages.py` 会拦。
- **筛选语义只有一份**（P2-1.3）：列表、表格、看板、日历、画廊共用一个筛选求值函数，
  不允许每个视图各写一套比较规则——那是「同一数据在不同视图里显示不同结果」的来源。
- **守卫宁可漏报也不误报**：新加的静态检查必须先在退化实现上验证它会报红。

## 1. P2-1 属性系统（P2-1.1 ~ P2-1.4）→ B08 / C18

**用户故事**：我的笔记里有「书」「会议」「决定」几种东西。我想给一本书记作者、状态、读完日期，
之后按状态筛出「在读」的书；我不想为了这个把它们搬进另一个数据库。

### 交互规格

- **字段类型（P2-1.1）**：文本 / 数字 / 日期 / 单选 / 多选 / 关系 / 公式，共 7 种。
  类型在**建字段时选定**，之后允许改名、改选项、改显示顺序，**不允许改类型**——
  改类型会让已填的值含义漂移（把日期改成文本，"2026-11-30" 变成字符串，排序立刻失真）。
  要换类型只能新建字段、迁移值、删旧字段，这是用户的显式动作。
- **取值编辑（P2-1.2）**：在内容详情的「属性」区（`PropertyValuesPanel.tsx`）逐字段编辑，
  保存失败当场说原因。字段在设置页「笔记字段」（`PropertySchemaPanel.tsx`）里建与删，
  界面明写「类型建好后不能改」。两个面板都只在桌面壳渲染：浏览器体验没有属性存储。
  **空值不占行**：值为空时该行不显示，
  而不是显示「（空）」。判据是「字符串 trim 后为空 / 数字为 null / 多选为空数组 / 关系无目标」。
- **筛选与排序（P2-1.3）**：列表与各视图共用同一语义。支持的操作符按类型分：
  文本（包含 / 等于 / 为空）、数字与日期（= ≠ < > 区间）、单选（是其中之一 / 不是）、
  多选（包含全部 / 包含任一 / 为空）、关系（指向某条 / 无目标）、公式（只读，不参与筛选）。
  **排序空值一律排在后**，不随升降序翻转——空值不是「最小的值」。
- **关系字段（P2-1.4）**：指向笔记 / 卡片 / 素材，可以多目标。目标被删时**值保留**并标
  「目标已删除」，可一键清空该值；目标从回收站恢复后标注自动消失。**不级联删值。**

### 数据与契约

```sql
-- 字段定义：用户数据，随备份迁移
CREATE TABLE IF NOT EXISTS note_properties (
  id           TEXT PRIMARY KEY,          -- 稳定 id：改名不改 id，筛选与视图引用 id
  name         TEXT NOT NULL,
  kind         TEXT NOT NULL
               CHECK (kind IN ('text','number','date','select','multiselect','relation','formula')),
  options_json TEXT NOT NULL DEFAULT '[]',-- 单选/多选的可选值（id + name + color）
  formula_json TEXT,                      -- 公式字段的表达式（只读求值，不写库）
  sort_order   INTEGER NOT NULL DEFAULT 0,
  created_at   INTEGER NOT NULL,
  updated_at   INTEGER NOT NULL
);

-- 属性取值：一条笔记一个字段最多一行；空值不写行（这也是「空值不占行」的落地方式）
CREATE TABLE IF NOT EXISTS note_property_values (
  note_id     TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  property_id TEXT NOT NULL REFERENCES note_properties(id) ON DELETE CASCADE,
  value_json  TEXT NOT NULL,   -- 按 kind 解释：text→字符串，number→数值，date→毫秒或 'YYYY-MM-DD'，
                               -- select→选项 id，multiselect→选项 id 数组，relation→{kind,id} 数组
  updated_at  INTEGER NOT NULL,
  PRIMARY KEY (note_id, property_id)
);
CREATE INDEX IF NOT EXISTS idx_property_values_prop ON note_property_values(property_id);
```

- **为什么值走 `value_json` 而不是每类型一列**：字段类型建好就不改（见上），
  但七种类型的取值形状差别很大；一列 JSON + Go 侧按 kind 解释/校验，比七列空着六列简单。
  代价是数据库层不能直接对值排序——排序在 Go 侧按 kind 解码后做，并在
  `TestPropertySortMatchesFilterSemantics` 里钉住「同一语义筛选与排序一致」。
- **判空口径唯一**：`isEmptyPropertyValue(kind, value_json)` 一处实现，
  「空值不占行」与「筛选 为空」都调它，避免两处口径漂移。
- **命令**（进 `commandTable.ts`，触发 `check_command_parity.py`）：
  `property_list` / `property_create` / `property_update`（改名、选项、顺序）/
  `property_delete` / `property_set_value` / `property_clear_value` / `property_schema_version`。
  **不提供 `property_change_kind`**：改类型不是可支持的操作（见交互规格）。
- **关系目标删除后的标注**：读取时 LEFT JOIN `notes`/`materials`/`cards`，目标缺失即
  `missing: true`。不在目标删除时改写值——那样「目标恢复」就没法自动复原。

### 边界（明确不做）

- 不做公式的完整求值引擎：`formula` 只支持引用同笔记数值字段的四则与求和，
  不支持跨笔记聚合、不支持条件分支。超范围如实报「这个公式超出当前支持范围」。
- 不做字段级权限、不做协同编辑冲突合并（那属 P3）。
- 不改笔记正文格式：属性独立于 Markdown 正文，不进 `body_md`。

### 验收清单

1. **已落地（含界面规则）** `TestPropertyValueRoundTrip`：建字段 → 设值 → 读回 → 清空；
   前端 `domain/propertyValues` 8 项（空值判定、数字/日期格式、公式只读、已删字段残留不算）；
   面板 5 项（桌面/浏览器分支、无字段时指引、无笔记归属不渲染）。
   空值**删行而不是写空值**（`COUNT(*)` 为 0），`isEmptyPropertyValue` 与「不占行」一致。
   过程中修掉一个真缺陷：`json.Unmarshal(null, &float64)` 得到 0 且无错误，
   若不先拦，用户清空数字字段会静默变成「填了 0」。
2. **已落地（有限）** `TestPropertyKindIsImmutableAndNameUnique`：字段类型不可改是靠
   **库层根本没有改 kind 的写路径**（`UpdateNoteProperty` 的签名里没有 kind 参数），
   不是靠运行时报错——所以「错误中文明说怎么做」那半条**还没有落地**，
   不能在别处调用时期待有提示。改类型只能新建字段再迁移值。
   另外同名 / 同 id 被拒绝。过程中修掉一个真缺陷：新增成功后再查「是否存在」永远为真，
   把每一次成功新增都误报成重名；改为看 `RowsAffected`。
3. **已落地** 关系目标缺失标注（2026-12-10 补齐规格上文写了、实现没跟上的那半条）：
   - `TestRelationValueSurvivesTargetNoteDelete`：目标状态变化**不改写值**
     （`value_json` 里的目标是普通 JSON，不在外键闭包里，不会级联删除）；
   - `TestRelationMarksMissingTargetWithoutRewritingValue`：目标**存在**时不标注；
     目标**不存在**时标注出现，且 `value_json` **一个字节都没改**；
   - `TestRelationIgnoresMalformedTargets`：写法畸形（不是 `[{kind,id}]` 形状）时**不猜**，
     一条都不标——凭空标「目标已删除」会冤枉用户，漏一条提示代价小得多；
   - 前端 `missingTargetsHint` 3 项（单个/多个/无缺失不渲染），面板按它渲染提示。
   **为什么「恢复后标注自动消失」不需要额外写入逻辑**：标注来自读取时的查询，
   值从头到尾没被改写；目标回来，查询就查得到它。软删除目标仍算「存在」，
   所以回收站进出也不会让标注闪烁。
   **口径**：只有 `kind=note` 的目标参与判定（本批只支持笔记间关联）；
   其它 kind 视为「无法判定」，不标——宁可不说。
   **不覆盖**：素材/卡片作为关系目标的缺失标注（目前写值侧也不接受这两类目标）。
   **2026-12-11 又补一条（形状校验与往返）**：规格写的是 `relation→{kind,id} 数组`，
   但写值侧当时**只校验「是数组」**，前端又把 {kind,id} 读成裸 id、存回纯字符串数组——
   结果是存一次就静默丢全部目标（实测：存 `["note-active"]` 后 targets=0，不报错、界面照常显示）。
   现在：
   - 服务端 `normalizePropertyValue` 把 multiselect 与 relation 分开，relation 逐条校验
     kind 与 id 都非空，形状不对整条拒绝并给中文原因；
   - 前端往返保住 kind（note 输出裸 id，其它 kind 输出 `kind:id`；历史裸 id 按 note 解释）；
   - `TestRelationRejectsWrongShape` 钉住四种错误形状都被拒绝；
     `propertyValues.test.ts` 钉住「读出来再存回去形状不变」与非 note kind 不丢。
4. **已落地** 筛选与排序都已实现，且只有一份语义：
   `TestFilterNotesSharesSemanticsWithView`（独立临时筛选与视图对同一条件的条数相同）；
   `TestSortViewRowsEmptyAlwaysLast`（升序 2019→2026→空值，降序 2026→2019→空值仍在后，
   **空值不随升降序翻转**——空值不是「最小的值」）；
   `TestSortViewRowsIgnoresDeletedProperty`（字段已删时排序规则失效但不报错）。
   排序实现在 `SortViewRows`，视图与临时筛选都调它；数字用 %+030.10f 补零，
   让字典序等于数值序（否则 "10" < "9"）。
   界面：`NoteFilterPanel`（临时筛选，不保存成视图，写明「与视图共用同一套语义」）3 项。
5. **已落地** 属性随 `.kfbackup` 往返（包版本 v14）：
   - `TestPropertyBackupRoundTrip`：库层采集 → 恢复到新库，定义与取值都回来；
   - `TestPropertyBackupEndToEndThroughKfBackup`：**端到端**——写真实 `.kfbackup` → 从包里读出
     `note_properties.json` → 走完整恢复事务导入空库 → 读回笔记的属性值；
   - `TestPropertyBackupKeepsExistingValueOnConflict`：同 id 同字段冲突时保留本库值并计冲突；
   - `TestPropertyBackupRejectsDuplicateName`：同 id 不在但**同名**已在时计冲突、不插入
     ——表上没有 UNIQUE(name)，不挡就会造出两个同名字段；
   - `TestPropertyBackupSkipsDanglingValues`：目标笔记不存在的取值跳过（正常写入路径造不出来，
     用直接构造的备份内容验证被篡改的包也能挡住）。
   清单声明条数不符要报错（沿用快照那套可判定性口径）；前端 `systemBackup.test.ts` 有对应用例。
6. **已落地** 标签/别名/视图/类型/核实记录随 `.kfbackup` 往返（包版本 v15，`note_meta.json`）：
   - Go：`TestNoteMetaSurvivesKfBackup`——真实写 `.kfbackup` → 读包（断言 `SchemaVersion >= 15`
     且 `NoteMeta` 非空）→ 走完整恢复事务导入空库 → 逐类验证标签、标签关联、别名、视图、
     类型与核实状态都回来；
   - 前端：`systemBackup.test.ts` 两条——八类齐全时版本取 15 且条数声明为 8（改坏条数要报
     「笔记结构数据快照数量不匹配」）；属性与结构数据同时存在时仍是 15、两者都还原，
     且**删掉 `note_meta.json` 降回 v14 的老包照样读得动**（升版本不能把老包挡在门外）；
   - 反向互通：`goSystemBackup.test.ts` 用 `KF_GO_V15_BACKUP_FIXTURE` 指向 Go 真实出的 v15 包，
     前端恢复器必须读得回（这是两条管线之间的那道闸门，任一端口径漂移都会红）；
   - 恢复端 `restoreNoteMetaInTx` 在**主恢复事务里**执行，整包要么全成要么全退；
     冲突一律保留目标库已有值（与属性取值、OCR 纠错同一策略）。
7. **已落地** 标签 id 映射（2026-12-01 修）：目标库已有**同路径但 id 不同**的标签时，
   包里的 `noteTags` 必须按映射换成本库 id 再写。
   - 为什么不映射会丢数据：按 path 去重会跳过该标签，关联仍用包里旧 id 插，
     可达性检查失败后整条跳过——用户恢复完发现笔记一个标签都没了，
     回执上却只写「已存在，跳过」，看不出丢了什么；
   - `parent_id` 同理要按映射换，否则子标签会指向包里那个不存在的父 id（悬空外键）；
   - `TestNoteMetaRestoreMapsTagIDsWhenPathExists` 守这条。**构造条件时不能用 `CreateTag`**：
     标签 id 是按路径确定性散列（`hashTagPath`）出来的，同路径必然同 id，
     用 API 建两次造不出「id 不同」，用例会在退化实现下照样通过（第一版正是这样，属伪证据）。
     真实形成方式是跨机各自建过或 id 规则变过，所以用例直接写库预置一个不同的 id。
8. **两条伪证据已修**（2026-12-01，都是本轮自己造的，记下来避免重犯）：
   - `goSystemBackup.test.ts` 的反向互通用例原先整段包在 `if (schemaVersion === 15)` 里，
     版本不是 15 时**一条断言都不跑**、用例照样绿。改成无条件断言后才立刻暴露
     「夹具其实是 v11」——也就是说此前那句「反向互通已验证」是假的；
   - 夹具变量复用：`KF_GO_SQLITE_BACKUP_FIXTURE` 归 v11 用例所有，v15 用例复用它会拿到 v11 包。
     现改为 v15 用例自己写 `KF_GO_V15_BACKUP_FIXTURE`，并在 `workbench.yml` 的 go-checks
     作业里生成样本再跑前端用例（该作业有 Go 也有 Node）；web-checks 没有 Go，在那边它只会被跳过。
   **未做**：属性字段的公式求值、跨库属性合并策略（后者本批不需要——单库产品）。

## 2. P2-2 保存的视图（P2-2.1 ~ P2-2.6）→ B08 / B28 / C13

**用户故事**：同一批书，我想在表格里看全字段、在看板里按状态拖动、在日历里看读完日期。
我改了一本书的状态，三个地方都得跟着变——不能各自留着旧副本。

### 交互规格

- **四种视图（P2-2.1 ~ P2-2.4）**：
  - **表格（P2-2.1）**：每个启用的属性一列，行是笔记；列宽与顺序属视图配置。
  - **看板（P2-2.2）**：按**单选属性**分组，每列是一个选项；拖到某列即把该字段改成该选项。
    没有单选属性可用时**明确提示**「看板需要先把一个单选字段设为分组依据」，不给空看板。
  - **日历（P2-2.3）**：按**日期属性**排布，未填日期的不显示但**单独列出条数**（「另有 12 条没有日期」），
    否则用户会以为数据丢了。
  - **画廊（P2-2.4）**：按**图片属性**（笔记内首张 `media/image/` 引用或附件图片）展示缩略图；
    没有图片的笔记列出条数，理由同上。
- **视图保存 / 重命名 / 删除（P2-2.5）**：视图配置（类型、筛选、排序、分组字段、列配置）
  存一份配置行，**不存数据快照**。删除视图只删配置，笔记与取值一条不动；
  删除前确认文案要写「只删除这个视图的显示方式，笔记本身不受影响」。
- **多视图一致性（P2-2.6）**：改一处，处处更新。落地方式是**不缓存求值结果**：
  每次渲染都从 `note_properties` + `note_property_values` 现算；
  需要性能时只缓存**可失效的派生索引**，并在写入时按 `property_id` 或 `note_id` 精确失效，
  不做全表刷新。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS note_views (
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  kind           TEXT NOT NULL CHECK (kind IN ('table','kanban','calendar','gallery')),
  filter_json    TEXT NOT NULL DEFAULT '{"conditions":[]}',  -- 与 §1 筛选语义同一套结构
  sort_json      TEXT NOT NULL DEFAULT '[]',
  group_property TEXT,        -- 看板的分组字段（必须是 select 类）
  date_property  TEXT,        -- 日历的日期字段
  image_property TEXT,        -- 画廊的图片字段
  columns_json   TEXT NOT NULL DEFAULT '[]',
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);
```

- **视图与数据分表是这一批的关键决定**。视图行里出现任何正文或取值副本都算设计错误，
  `TestViewHoldsOnlyConfiguration` 会按「视图表里不出现 `body_md` / `value_json`」检查。
- **筛选结构只一份**：`filter_json` 与 P2-1.3 的筛选条件同构，求值走同一个 Go 函数。
  视图自己不做另一套解释。
- **命令**：`view_list` / `view_create` / `view_update` / `view_rename` / `view_delete` /
  `view_query`（按视图求值返回行，含 `hasMore` 与 `total`）。

### 边界（明确不做）

- 不做内联数据库块（在正文里嵌入一个可编辑表格）——B28 里那部分是 R5，本批只做**独立视图页**。
- 不做跨库实时双向同步（B28 明确排除）。
- 不支持视图形状的公式列（公式字段以只读列出现，不参与排序）。

### 验收清单

1. **已落地** `TestViewQueryUsesSharedFilterSemantics`：表格与看板对同一 `filter_json`
   返回同一集合（两个视图 `Total` 相等），且看板分组行数之和等于总数（不丢行）。
   求值只有一份实现：`view_filter.go` 的 `EvaluateViewFilter`，四种视图都调它。
2. **已落地** `TestKanbanDragUpdatesPropertyOnly`：改该单选字段后，笔记 `body_md` 逐字不变；
   取值确实变成新选项。（真实拖拽手势属界面层，库层守的是「只动取值不动正文」。）
3. **已落地** `TestViewDeleteKeepsNotesAndValues`：删视图后另一个视图仍在，
   笔记与取值行数都不变。
4. **已落地** `TestViewHoldsOnlyConfiguration`：按 `pragma_table_info` 检查列集合，
   断言不含 `body_md` / `value_json` / `raw_text` / `text`——视图表里出现这些列就是存了副本。
5. **已落地** `TestCalendarListsUndatedCount`：未填日期的条数单独报出（`undatedCount`），
   且总数大于未填数（至少有一条填了日期）。画廊同理有 `unimagedCount`。
6. **已落地（前端）** `ViewsPanel.test.tsx` 5 项：日历/画廊分别报出未排布条数、
   看板分组（含「未设置」单独一组）、桌面/浏览器分支。
   **「不缓存求值结果」由架构保证**：前端每次切换视图都重新调 `view_query`，
   不复用上一次结果；库层每次调用都从 `note_properties` + `note_property_values` 现算。
   **未做**：真实拖拽手势的端到端验收（需真机，属 §6A 那类）。


## 3. P2-3 别名与多路径（P2-3.1 ~ P2-3.3）→ C20

**用户故事**：同一篇会议记录，我习惯既叫「周会」也叫「2026-11 复盘」。我按其中一个名字都能搜到它；
它还同时属于「工作」和「项目 A」两个知识库，但只存在一份。

### 交互规格

- **别名（P2-3.1）**：一条笔记可以有多个别名。别名与标题同权：搜索命中等价，
  但**标题仍唯一**（标题改重名要提示，别名允许与他人别名重名——重名时搜索结果显示多条，
  不许静默取第一条）。
- **多路径归属（P2-3.2）**：一条笔记可同时属于多个知识库/项目，**成员是引用关系**。
  数据层已成立（`kb_membership(kb_id, note_id)`，见「已有基础」）；本 WP 要补的是
  **界面与检索**：从任一知识库进入都打开同一条笔记，编辑后其它库里的显示同步。
- **别名参与检索（P2-3.3）**：别名并进 `fts_notes` 的**同一次查询**，不另起一张 FTS 表。
  命中别名时，结果条要说明「按别名『周会』命中」，否则用户不知道为何搜"周会"出来了标题不同的笔记。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS note_aliases (
  note_id    TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  alias      TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  PRIMARY KEY (note_id, alias)
);
CREATE INDEX IF NOT EXISTS idx_note_aliases_alias ON note_aliases(alias);
```

- **别名为什么单独建表而不是塞进 `tags_json`**：别名参与检索、要能反查「这个词命中哪些笔记」，
  塞进 JSON 数组后每次检索都要全表扫。标签是分类，别名是名字，语义也不同。
- **FTS 同步（实现口径）**：别名拼进 `fts_notes` 的 **body 列**（`body + "\n" + 别名`），
  不新增 fts5 列——建表语句是老库契约，加列要重建整个索引，拼 body 更省且语义一致
  （「按别名搜到」与「正文里有这个词」对用户是同一件事）。
  写入点收在 `syncNoteFTS` 内部：**所有保存路径都经过它**，逐处补调用点会漏——
  漏一处的表现是「保存一次笔记，之前的别名就搜不到了」（有用例守）。
  删除别名时在同一事务里重建索引。**别名参与检索必须有 LIKE 兜底**——中文两字别名
  （「周会」）只走 FTS5 会落空；兜底实现是 `MatchNoteAliases` 的 LIKE 查询。
- **命令**：`note_alias_list` / `note_alias_add` / `note_alias_remove`。

### 边界（明确不做）

- 不做「别名指向不存在的笔记」（悬空别名）——别名必须挂在真实笔记上。
- 不做别名自动生成（从标题或 AI 推测），只接受用户显式添加。

### 验收清单

1. **已落地** `TestAliasParticipatesInSearch`：加别名后直接查 `fts_notes` 能 MATCH 命中
   （断言索引真的写进去了，不是只查应用层）；`MatchNoteAliases` 返回带别名的标注；
   删别名后索引重建、FTS 与标注都不再命中——不重建就会「删了还能搜到」。
2. **已落地** `TestAliasChineseTwoCharLikeFallback`：两字中文别名能命中，部分匹配（只记得一个字）也命中。
3. **数据层已成立 + 界面待验收** `TestNoteInMultipleKnowledgeBasesIsSingleRow`：
   `kb_membership(kb_id, note_id)` 是引用关系，加入两个库后 `notes` 仍是一行；
   本 WP 补的是界面与检索，**跨库编辑后另一库显示同步**仍需真机验收。
4. **已落地** `TestAliasDuplicateAcrossNotesListsBoth`：两篇笔记用同一别名时搜索返回两条，
   不静默取第一条。
5. **已落地（守索引不丢）** `TestSavingNoteKeepsAliasIndex`：保存笔记后别名仍在索引里。
   这条守的是「所有保存路径都经过 `syncNoteFTS`」——若哪天有人在别处另写一份 FTS 插入语句，
   别名就会在保存后被静默冲掉。

## 4. P2-4 嵌套标签（P2-4.1 ~ P2-4.3）→ C12

**用户故事**：我的标签现在是一个平铺的字符串数组。资料一多，「工作/项目A/会议」这种层级
只能靠写长名字凑；我想真的建层级，还能一次把「工作」下面的标签全改名。

### 交互规格

- **层级（P2-4.1）**：标签用路径表达（`工作/项目A/会议`），以 `/` 分段。
  浏览时按层级折叠展开；**同名不同父是不同标签**（`工作/会议` 与 `生活/会议` 是两个）。
  层级深度上限 8 级——超过就拒绝并说明，避免用户造出无法浏览的深链。
- **批量改名（P2-4.2）**：改名一个父标签，其下所有子标签**一并改**，关联笔记一条不丢。
  改名是**重写路径前缀**，不是删旧建新（后者会丢关联、产生重复标签）。
- **标签与属性互通（P2-4.3）**：标签可作为筛选条件（「标签是 工作/项目A」）。
  落地方式是筛选求值把标签作为**一个虚拟属性**（`kind: tags`），走同一套筛选函数，
  不另写标签专用筛选器。

### 数据与契约

```sql
-- 标签成为独立实体（旧 tags_json 迁移过来，见下）
CREATE TABLE IF NOT EXISTS tags (
  id         TEXT PRIMARY KEY,
  path       TEXT NOT NULL,        -- '工作/项目A/会议'；同名不同父靠完整路径区分
  parent_id  TEXT REFERENCES tags(id) ON DELETE CASCADE,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  UNIQUE(path)
);
CREATE TABLE IF NOT EXISTS note_tags (
  note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  tag_id  TEXT NOT NULL REFERENCES tags(id) ON DELETE CASCADE,
  PRIMARY KEY (note_id, tag_id)
);
```

- **迁移必须无损**：旧 `notes.tags_json` 里的每个扁平标签，迁移时按 `/` 拆段建层级，
  并保留全部 `note_tags` 关联。`tags_json` **暂不删除**（读时以 `note_tags` 为准，
  写时双写一段时间），迁移完成后一次性切读——因为老版本客户端只认 `tags_json`，
  备份回退到老版本时不能丢标签。这是已知的兼容窗口，写进规格而不是藏着。
- **改名实现**：一个事务内 `UPDATE tags SET path = replace_prefix(path, ...)` 并重建受影响行的
  `parent_id`；**不改 `note_tags`**（关联是按 id 的，改路径不影响关系）——这正是「批量改名不丢关联」的落地方式。
- **命令**：`tag_list` / `tag_create` / `tag_rename`（带子树） / `tag_delete` / `note_tag_set`。

### 边界（明确不做）

- 不做标签的颜色/图标（那是显示细节，不影响语义，后续再说）。
- 不做「删除父标签自动删子标签」：删除父标签时子标签**升为顶级**，用户的标签不该被连坐。

### 验收清单

1. **已落地** `TestTagHierarchyDistinguishesSameLeafName`：`工作/会议` 与 `生活/会议`
   是两个标签（逐级建 `工作`、`工作/会议`、`生活`、`生活/会议`）；打标签后读回只认自己那条。
2. **已落地** `TestTagRenameCascadesWithoutLosingNotes`：改名父标签后子树三条路径一并更新，
   走的是同一组 tag id，所以 `note_tags` 关联与笔记数不变；旧路径一条不留。
3. **已落地** `TestTagDeletePromotesChildren`：删父标签后子标签升为顶级（`parent_id` 为 null），
   关联笔记仍带标签——外键是 CASCADE，必须**先提升再删**，否则整棵子树被连坐删光。
4. **已落地（含启动自动迁移）** `TestLegacyTagsJsonMigratesWithoutLoss`：旧 `tags_json` 的
   每个标签都迁进 `note_tags`；`tags_json` **原样保留**（兼容窗口）；重复迁移计 0 条新增（幂等）。
   另外 `Open` 时会自动迁移一次（失败只记日志、不阻塞打开），否则标签页永远是空的、
   用户会以为标签丢了。**由此带来一条用例纪律**：标签用例不能按「只有我建的标签」计数——
   夹具的旧标签也会被迁进来，断言要按路径存在性而不是总数。
5. **待实现** `TestTagAsFilterUsesSharedSemantics`：标签筛选与属性筛选走同一函数（属 §2 视图阶段）。
   前端 `domain/tagTree` 7 项（同名不同父、按路径排序、缩进、输入拆分参数化）+ 面板 3 项。


## 5. P2-5 对象类型（可砍）（P2-5.1 ~ P2-5.2）→ C18

> **可砍标注**：功能点层把本 WP 标为「可砍」。规格仍写清，但**优先级低于 P2-1 ~ P2-4**；
> 若时间不够，先交付前四个 WP，本 WP 顺延——这不算缩范围，功能点层本来就这么排的。

**用户故事**：我有一批书。每本书都要作者、状态、读完日期三个字段，我不想每加一本都手填一遍字段定义。

### 交互规格

- **类型 = 属性模板 + 默认视图（P2-5.1）**：一个类型记住「要哪几个字段 + 默认用哪个视图」。
  给笔记应用类型时，按模板补齐字段（缺就建、有就复用，**不重复建同名字段**），
  并记住该类型的默认视图。
- **应用 / 移除类型（P2-5.2）**：移除类型**不删已填的值**——用户填的内容不是类型的附属品。
  移除后字段仍在（变成普通字段），只是不再被类型管理。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS note_types (
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  property_ids   TEXT NOT NULL DEFAULT '[]',  -- 模板字段（引用 note_properties.id）
  default_view   TEXT REFERENCES note_views(id) ON DELETE SET NULL,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS note_type_members (
  note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
  type_id TEXT NOT NULL REFERENCES note_types(id) ON DELETE CASCADE,
  PRIMARY KEY (note_id, type_id)
);
```

- **类型不拥有字段**：`property_ids` 只是引用。删类型不删字段（`ON DELETE SET NULL` 对视图、
  字段保留），以免「删一个类型顺手删掉用户所有取值」。
- **命令**：`type_list` / `type_create` / `type_update` / `type_delete` / `note_type_set`。

### 验收清单

1. **已落地** `TestApplyTypeReusesExistingField`：库里已有「作者」字段、类型模板里也有一个
   **同名但不同 id** 的「状态」字段时，应用类型**不新建任何字段**（按名复用，不按 id）；
   应用后每个字段名只有一个。
   `TestApplyTypeCreatesMissingField`：模板里指向不存在的字段 id 时**不凭空造字段**，
   但笔记确实挂上了类型（成员关系写入）。
   按名而非按 id 复用的理由：字段 id 在模板里是引用，换库后 id 可能对不上，
   而用户认得的是名字；按 id 复用会让同一批书在新库里得到重复字段。
2. **已落地** `TestRemoveTypeKeepsValues`：移除类型后取值一条不少（逐字比对 `value_json`）、
   字段仍在、成员关系已删除。
3. **已落地** `TestDeleteTypeKeepsFields`：删类型不删字段（类型不拥有字段）。
4. **已落地（界面）** `NoteTypesPanel` 3 项：新建入口、写明「不删已填的值」、
   没有笔记归属时不显示「应用到这篇」。

## 6. P2-6 局部图谱（可砍）（P2-6.1 ~ P2-6.3）→ C15 / B09

> **可砍标注**：同 P2-5，优先级低。另有一条硬约束来自 B09：「局部加载，不能用全库图渲染阻塞主编辑器」。

**用户故事**：写这篇笔记时我想看看它跟哪些内容有关，但我不想等整库的图渲染出来。

### 交互规格

- **一跳邻居（P2-6.1）**：当前笔记的邻居按三条边：引用 / 被引（复用现有块引用与
  `readNoteReference` 的解析）/ 同标签。**只渲染一跳**，点邻居才再加载它的一跳。
- **过滤（P2-6.2）**：按标签 / 属性 / 时间过滤邻居；过滤只影响**显示**，不改变图数据。
- **按需加载（P2-6.3）**：每次只为**当前笔记 + 一跳邻居**查询，节点数超上限（默认 50）
  时返回 `truncated: true` 与「还有 N 个未显示」，界面必须显示这句而不是悄悄截断。

### 数据与契约

- **不需要新表**：邻居从 `note_tags`（P2-4）、块引用索引、`note_property_values`（关系字段）现算。
- **不做全库图**：这是明确的范围边界——全库图属 R5 的 B09 全局部分，不在本批。
- **命令**：`graph_neighbors`（`noteId` + 过滤条件 + 上限），返回节点与边。

### 边界（明确不做）

- 不做力导向布局的持久化（布局每次现算，不写库）。
- 不做跨笔记全文相似度连边（那是向量通道的事，本批只做引用 / 标签 / 关系三种确定边）。

### 验收清单

1. **已落地** `TestGraphNeighborsOnlyOneHop`：链 center→mid→far，只查到 note-mid，二跳的 far 不出现。
   `TestGraphNeighborsIncludesBacklink`（谁引用了本篇）、`TestGraphNeighborsIncludesSameTag`
   （同标签）、`TestGraphSkipsDeletedTargets`（已删目标不连边——悬空边点开是空的）也覆盖。
2. **已落地** `TestGraphTruncatesWithExplicitCount`：上限 5、12 个候选时返回 5 个节点、
   truncated 为真、remaining > 0（**不悄悄截断**）。
3. **口径修正**：原验收写「前端用例断言查询参数带 noteId 与上限」，实际改了做法——
   renderToStaticMarkup 不执行 useEffect，靠「调用记录」断言会得到零次调用；
   用 toString() 判断签名是伪证据（撑不起「不全库查询」这个不变量）。所以这条不变量
   由 **Go 侧用例守**（GraphNeighbors 只接受单个 noteId + limit，没有「全库」开关），
   前端只保留能真跑的 5 项（浏览器/桌面分支、摘要文案、超限提示）。
   **实况修正**：引用边的解析在 Go 侧必须自己扫正文（knowflick://note/<id>），
   因为 **Go 侧没有引用索引表**——规格原文写「复用 readNoteReference」，那套解析其实在前端。

## 7. P2-7 验证与过期（P2-7.1 ~ P2-7.3）→ I09 / C05

**用户故事**：这份预算口径是三个月前核过的。我想让它标着「已核实 / 待核实 + 谁核的 + 什么时候」，
到期提醒我复核，而不是悄悄变旧。

### 交互规格

- **核实状态（P2-7.1）**：笔记（以及素材）可标 `未核实 / 待核实 / 已核实`，带**责任人**与**时间**。
  「责任人」是自由文本（本地单用户产品里没有账号体系，不要假装有审批流）。
- **过期提醒（P2-7.2）**：到复核日期时提醒，**复用既有提醒策略**——实现上不是一张 Go 表，
  而是前端纯函数 `domain/reviewReminder.ts`（R4/D09 的主动回顾）：到期复核只借它的
  **安静时段判定 `inQuietHours`** 与「退订 / 暂停」两个开关，**不借频率**（回顾是每周一次，
  到期复核是「到日子就该看见」，节奏不同）。落地在 `domain/verificationReminder.ts`。
  提醒不阻塞、不自动改状态；被安静时段挡着时要说清是「被挡着」而不是「没有到期项」。
- **复核记录（P2-7.3）**：每次确认都留一条记录（谁、何时、从什么状态到什么状态）。
  过期**不自动删**内容、也不自动把状态改成「已过期」——那是系统替用户下判断。

### 数据与契约

```sql
CREATE TABLE IF NOT EXISTS content_verifications (
  target_kind  TEXT NOT NULL CHECK (target_kind IN ('note','material')),
  target_id    TEXT NOT NULL,
  state        TEXT NOT NULL CHECK (state IN ('unverified','pending','verified')),
  owner        TEXT NOT NULL DEFAULT '',   -- 责任人，自由文本
  note         TEXT NOT NULL DEFAULT '',   -- 复核说明
  due_at       INTEGER,                    -- 下次复核时间（空表示不提醒）
  updated_at   INTEGER NOT NULL,
  PRIMARY KEY (target_kind, target_id)
);
CREATE TABLE IF NOT EXISTS verification_log (
  id           TEXT PRIMARY KEY,
  target_kind  TEXT NOT NULL,
  target_id    TEXT NOT NULL,
  from_state   TEXT NOT NULL,
  to_state     TEXT NOT NULL,
  owner        TEXT NOT NULL DEFAULT '',
  note         TEXT NOT NULL DEFAULT '',
  changed_at   INTEGER NOT NULL
);
```

- **`verification_log` 只增不改**：复核记录是审计，删了就无法回答「谁在何时确认过什么」。
- **命令**：`verification_get` / `verification_set` / `verification_log_list`。

### 验收清单

1. **已落地** `TestVerificationSetWritesLog`：设置状态写一条日志（from 为上一个状态）；
   **同状态重复设置计 0 条新日志**（那不是一次确认，写进去会让审计显得比实际更勤）。
2. **已落地** `TestDueVerificationDoesNotAutoChangeState`：过了 `due_at` 后
   `state` 仍是 `verified`，只多一个**派生**标记 `dueForReview`；笔记仍在（未被删）；
   到期列表能查到它；时间未到时不标。
   `TestDueVerificationSkipsDeletedContent`：回收站里的内容不进到期列表。
   `TestVerificationRejectsBadInput`：非法状态与未知类型被拒
   （「已过期」不是状态值——它由提醒表达，不由状态表达）。
3. **已落地** `TestReminderRespectsQuietHours` 等价覆盖：前端 `domain/verificationReminder`
   6 项（含参数化的安静时段 / 退订 / 暂停三条），断言这三种情况都**不弹提醒**且
   **仍如实说明原因**——安静时段说的是「被挡着」而不是「没有到期项」。
   前面三条是 Go 库层，这一条是前端纯函数（提醒策略本来就不该在库层）。
4. **已落地（界面）** `VerificationPanel` 9 项：三个状态按钮、写明「到期不改状态、不删内容」、
   「复核记录只增不改」；日期与毫秒互转往返一致，非法输入返回 null 而不是悄悄当成今天。

## 8. 交付顺序与依赖（批内）

| 顺序 | WP | 依赖 | 理由 |
| --- | --- | --- | --- |
| 1 | P2-1 属性系统 | 无 | 其余 WP 的字段基础；筛选语义在这里定型 |
| 2 | P2-4 嵌套标签 | 无（与 P2-1 可并行） | 标签升级要迁移旧数据，越早越好；P2-1.3 的筛选要用它 |
| 3 | P2-3 别名与多路径 | P2-4 的标签表 | 别名与标签都要进同一条检索通道 |
| 4 | P2-2 视图 | P2-1 + P2-4 | 视图要吃属性和标签筛选 |
| 5 | P2-7 验证与过期 | 提醒机制（已有） | 独立，可与上面并行 |
| 6 | P2-5 对象类型（可砍） | P2-1 + P2-2 | 类型要引用字段与视图 |
| 7 | P2-6 局部图谱（可砍） | P2-4（同标签边）+ 块引用 | 邻居来源依赖标签与引用 |

**合并门槛**：本规格是 P2-2 合并的前置条件（与 P1 规格同一套分层标准）。
换句话说，**P2-1 落地时本规格必须已经在仓库里且与实现一致**，不能先写代码后补规格。

## 10. 真机验收清单（P2 剩余项照此执行）

P2 的库层与界面都已落地并有自动化用例；下面这张表列的是**只能在真机上做**的验证。
写作体例与 P1 规格 §6A 一致：证据只认界面可见文本、库内可查的行（`sqlite3`）、文件系统字节；
**截图只作辅助**，不得据截图下「成功」结论。

**共同前置**：

1. `./tools/build_workbench_go.sh`；
2. 用独立库跑：`apps/workbench-go/bin/knowflick -library /tmp/kf-accept/p2.db`；
3. 先在设置页建两个字段（一个单选「状态」含选项「在读/读完」、一个日期「读完日期」），再建一条表格视图。

**① 看板拖拽（对应 §2 验收第 2 条）**

- 把一张卡片从「在读」列拖到「读完」列；
- 期望：卡片出现在新列；`sqlite3` 查 `note_property_values` 该字段值已变；
- **同时查 `notes.body_md` 逐字未变**——这条是「只动取值不动正文」的真机证据。

**② 多视图一致性（对应 §2 验收第 6 条与 §1 第 4 条）**

- 同一批笔记开表格视图与看板视图各一个；
- 在看板里改某篇的状态，**切回表格**（不重启应用）；
- 期望：表格里同一行的该字段显示新值。若需重启才更新，就是缓存没清，属缺陷。

**③ 别名检索（对应 §3 验收第 1、4 条）**

- 给一篇笔记加别名「周会」，在搜索框输入「周会」；
- 期望：能命中该笔记；再给另一篇加同名别名，期望**两条都出现**（不是只取第一条）；
- 删掉别名后再搜，期望搜不到。

**④ 标签层级与改名（对应 §4 验收第 2 条）**

- 建 `工作/项目A/会议`，把父标签「工作」改名为「职业」；
- 期望：层级树里三处路径都变成「职业/…」；关联的笔记仍带标签（点开笔记看标签区）；
- 删「职业」父标签，期望子标签升为顶级而非消失。

**⑤ 核实与到期提醒（对应 §7 验收第 3 条）**

- 给一篇笔记设「已核实」+ 下次复核日期设为昨天；
- 期望：界面显示「已到期，该复核了」但**状态仍是已核实**（不被自动改成「已过期」）；
- 把回顾频率设成「关闭」或在安静时段（默认 22:00–08:00）打开，期望不弹提醒但文案说明原因。

**⑥ 局部图谱（对应 §6 验收第 1 条）**

- 一篇被引用的笔记打开「关联」区；
- 期望：只列一跳邻居，且不出现「邻居的邻居」；节点多时显示「还有 N 个未显示」。

**跑完请把结果写进本节**（哪条通过、哪条失败、失败现象），不要只勾一个「已验收」。

## 9. 本批明确不做（汇总，避免各处重复）

- 不做内联数据库块、不做跨库实时同步（B28 排除）；
- 不做字段级权限与协同冲突合并（P3）；
- 不做全库知识图（B09 的全局部分属 R5）；
- 不做公式的跨笔记聚合与条件分支；
- 不做标签颜色图标、不做别名自动生成；
- 不做「删除父标签连坐子标签」「关系目标删除级联删值」——这两条都属用户没要求过的数据丢失。

