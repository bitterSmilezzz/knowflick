# P3「打通多端」功能规格（2026-12-01）

本规格覆盖 [功能点层](../FEATURE_POINTS.md) P3 批次的 **6 个 WP / 20 个功能点**。
按规格分层标准，这份规格是 P3 各 WP 合并的前置条件；文中每个 WP 都给出入口、主流程、
全部状态、数据契约（真实表与命令）、明确不做的边界、可执行的验收清单。

> **状态**：本文件原本是纯规格。实施已开始，逐 WP 的真实状态见下表；**规格条目存在不等于已实现**。
>
> **证据分级**：代码闭环 = 有实现且有自动化用例；已验收 = 另有真机或真实对端证据；阻塞 = 有明确前置条件未满足。

> **实现状态（2026-12-01，逐 WP 如实标注；「代码闭环」≠「已验收」）**
>
> | WP | 状态 | 证据与边界 |
> | --- | --- | --- |
> | P3-1 同步引擎 | 核心链路有自动化验证 | 单端更新、顺序编辑、同版独立改动、删除与恢复、旧分片重放；含本机 `x/net/webdav` 对端 |
> | P3-2 适配器 | WebDAV 双向 + S3 预签名降级 | Nextcloud 路径与应用密码通过本机 WebDAV 夹具，待真实实例验收；S3 按规格降级为预签名模式（`syncback.S3Presigned` + `httpx.PresignedGet/Put`，5 条真实 HTTP 用例），不自研 SigV4 |
> | P3-3 E2EE 同步 | **本机端到端已验；缺真实对端与外部评审** | ADR-0043 方案 B **已接受并已实现**（v2 走 Argon2id、v1 保留解密）。同步分片的信封加密也已落地：`library.ShardSealer` 包装适配器（Upload 前加密、Download 后解密，引擎侧一行不用改）、会话级派生（N 片派生 1 次，有计数断言）、口令凭据 0600 不进 settings/导出、界面入口、旧明文回执（`PlainShards`）。迁移走**远端就地加密**（`RepushRemote`：列举 → 逐个同名加密，跨设备与历史修订一次全覆盖，名字不合规的文件原样不碰），7 条用例 + 5 次退化验证。**2026-12-05 端到端证据**：`tools/verify_sync_encryption_e2e.sh` 在 rclone v1.76 `serve webdav`（本机回环、真实盘）上跑通——旧明文同名加密、新推送全为信封、服务端目录搜不到正文原文、另一库用同口令解密读回、错口令报「无法解密」。**仍缺**：真实 Nextcloud/S3 对端、跨设备全流程、外部密码学评审（ADR-0043 自己写明「不等于通过了一次完整评审」） |
> | P3-4 设备管理 | 代码闭环 | 列表/撤销 + 设置页；撤销边界已写进界面 |
> | P3-5 Android | 5.1–5.2 + 5.4 + 5.3 过渡 | 5.1/5.2/5.4 代码闭环；**5.3 过渡**：离线保存记入 `note-offline-outbox`，导出成功后清空，**不**自动与桌面 WebDAV 合并（同步通道未就绪）；真机未验收。**2026-12-10 补两套本机可复跑的实跑证据**：共享四模块 `jvmTest` 467 项 0 失败（domain 266 / shared-data 164 / shared-ui 17 / desktop 20），Android 装配层 `:app:testDebugUnitTest` 98 项 0 失败（25 个文件），跨端判据与分片协议向量两端字节一致（`TestGenerateShardJudgementVectors` 跑完夹具无改动）。**仍缺**：真机（列表窗格 320dp 拥挤、编辑态输入法、分享/通知等系统入口）|
> | P3-6 CLI | 代码闭环 | 只读三命令 + 授权写入（默认拒绝、撤销后拒、审计全量）；**设置页可读最近审计**（2026-12-01）、写入后裁至一万条 |
>
> **仍未做**：真机验收（**本机无 Android 设备**；macOS 桌面壳已可构建启动，见下）、真实 Nextcloud 实例验收、
> 安卓与桌面 **WebDAV 同步通道上的真·5.3 合并**（与 P3-1.3 同规则自动合并）。
> （5.3 过渡出箱、5.4、S3 预签名、合并快照回退已有代码闭环。回退会**标脏**受影响实体
> （下一次同步推得出去），同版号冲突的历史行**挪进** `sync_displaced_revisions` 而非覆盖；
> 2026-12-01 本机 Go 用例验证，**未做真机全库回滚**。）
> 每个验收条目都标了证据等级，不要因为条号存在就当成已实现。

## 已有基础（写规格前核对过的现状，2026-12-01）

| 现有 | 位置 | 对本批的意义 |
| --- | --- | --- |
| 备份包分片与恢复编排 | `internal/archive/system_backup.go`、`internal/library/restore_core.go` | **P3-1 的序列化与冲突处置大量可复用**：分片集合、条数核对、冲突保本库值、主事务全成或全退 |
| WebDAV 单向上传 | `internal/webdavbackup/webdavbackup.go`（只有一个 `Upload`） | P3-2.1 要补**下载与列举**；现在只有 PUT，没有 GET |
| 口令加密 | `internal/e2ee`（AES-256-GCM + 自研 KDF） | P3-3 复用；但**KDF 有前提问题**，见 §6 |
| 笔记修订号 | `notes.current_revision`、`note_revisions` | P3-1.1 的「revision 递增」在笔记层已成立；同步层要另建跨实体的统一版本 |
| 回收站墓碑 | `notes.is_deleted`/`deleted_at`，备份里 `deleted_records.json` | P3-1.4 的墓碑语义已有先例，同步层要比它更强（见 §1.4） |
| 实体分片序列化 | `backupMaterial`/`backupNote`/`backupArtifact` 等 | 同步**不新造一套序列化**，直接复用这些结构 |
| Android 共享模块 | `apps/android/{domain,shared-data,shared-ui}` | P3-5 的接线口；Android 是独立一套（ADR-0002），不共享桌面 UI |

**结论**：P3 不需要新存储引擎、不需要新壳。需要的是**在既有表上建同步状态**，
并把「全量快照」升级成「增量 + 冲突 + 墓碑」。

## 通用约束（六个 WP 共用，各节不重复）

- **revision 不用时间戳**。本仓踩过 mtime 的坑（Linux 粗时钟约 4ms 粒度，两次不同写入
  可能拿到同一个 mtime）。同步版本一律用**本地递增整数**，时钟只用于展示。
- **墓碑先行**。删除必须留墓碑；否则另一端会把「没有」当成「新增」再传回来，
  删除永远不生效。
- **冲突必须可见**。同一实体两端各自推进时生成冲突副本，**不静默选一边**。
  这是 E03 的硬要求，也是同步与备份最大的差别（备份的冲突策略是「保本库值」，
  同步不能照抄——同步两边都是活的用户数据）。
- **同步单元 = 备份单元**。实体分片结构直接复用备份的 `backupXxx`，
  不新造一套序列化；两边字段漂移会让同一个库导出和同步走两份代码。
- **明文先于密文**。P3-3 排在 P3-1 之后：先让明文同步跑通，再加加密。
  两层同时上，出问题时无法定位是同步错还是解密错。
- **错误全中文 + 下一步**：走 `internal/errtext` 的 `Wrap`，守卫 `check_go_error_messages.py` 会拦。
- **守卫宁可漏报也不误报**：新加的静态检查必须先在退化实现上验证它会报红。

## 1. P3-1 同步引擎（P3-1.1 ~ P3-1.5）→ K01 / E03

### 1.0 数据契约

```sql
-- 每个实体的同步版本。惰性建：读取某实体时才补一行，避免打开老库就全表扫描。
CREATE TABLE IF NOT EXISTS sync_state (
  local_seq   INTEGER PRIMARY KEY AUTOINCREMENT, -- 本地推送游标
  entity_kind TEXT NOT NULL,      -- 当前实现纳入 note / material
  entity_id   TEXT NOT NULL,
  revision    INTEGER NOT NULL,   -- 本端每实体递增，不是时间戳
  synced_revision INTEGER,        -- 上次对齐时的版本；NULL = 从未对齐
  local_dirty INTEGER NOT NULL DEFAULT 0,
  base_fingerprint TEXT NOT NULL DEFAULT '', -- 写入所基于的内容摘要（判冲突用）
  deleted_at  INTEGER,            -- 墓碑：只标记不物理删
  origin_device TEXT NOT NULL,
  updated_at  INTEGER NOT NULL,
  UNIQUE (entity_kind, entity_id)
);

CREATE TABLE IF NOT EXISTS sync_devices (
  id            TEXT PRIMARY KEY,
  name          TEXT NOT NULL,
  last_seen_at  INTEGER NOT NULL,
  last_cursor   TEXT,             -- 上次同步到的远端游标（后端自定义，引擎不解释）
  revoked_at    INTEGER
);

-- 冲突副本：两端同一实体各自推进时落在这里，等人工合并。
CREATE TABLE IF NOT EXISTS sync_conflicts (
  id           TEXT PRIMARY KEY,
  entity_kind  TEXT NOT NULL,
  entity_id    TEXT NOT NULL,
  local_json   TEXT NOT NULL,     -- 本端版本（序列化后）
  remote_json  TEXT NOT NULL,     -- 远端版本
  local_rev    INTEGER NOT NULL,
  remote_rev   INTEGER NOT NULL,
  detected_at  INTEGER NOT NULL,
  resolved_at  INTEGER,           -- 空表示还没合并
  resolution   TEXT               -- keep_local|keep_remote|merged
);

-- 被「采用远端」覆盖掉的本地历史行（挪走而不是删除，见 §1.3）。
CREATE TABLE IF NOT EXISTS sync_displaced_revisions (
  note_id TEXT NOT NULL, revision INTEGER NOT NULL, title TEXT NOT NULL, body_md TEXT NOT NULL, saved_at INTEGER NOT NULL
);

-- 已处理过的远端分片（按分片名）。同步重放不该在每次同步时重复判一次冲突。
CREATE TABLE IF NOT EXISTS sync_seen_shards (
  name TEXT PRIMARY KEY
);
```

**为什么需要第三张表**：计划 §2.2 原本只有两张。实现 P3-1.3 时「冲突副本可见 + 人工合并」
必须落库——放内存会在重启后丢，用户隔天回来发现冲突没了、数据被静默选了一边。

**为什么又加了第四张 `sync_seen_shards`**：分片改成内容寻址之后，每个历史版本都各留一个分片，
每次拉取都会重新看到它们。没有回执的话，同一份分片会被反复判一遍（包括凭空造出冲突）。
回执是**可重建的加速信息**：真丢了还能靠 `base_fingerprint` 认出旧副本，所以它按条数裁剪（见 §1.1）。

### 1.1 实体修订跟踪

> **改判据的起因**：原设计只写「每实体 revision 递增」，但那是**每台机器各自的计数器**。
> 两台都从 rev 1 起步时，「对端改到 2、本端还是 1」既可能是「对端改过而本端没动」（该应用），
> 也可能是「两边各改了一次」（该冲突）——**数值上分不开**。
> 按原设计实现的结果就是「A 改、B 没改」也被判冲突，最基础的同步传不过去。
>
> 判据是四样而非一样（`sync_state` 表）：
>
> | 列 | 含义 | 用途 |
> | --- | --- | --- |
> | `revision` | 本端每实体递增计数 | 本端版本号本身，**不可跨机比较** |
> | `local_seq` | 全局单调序号 | 选择「自上次游标以来变了什么」 |
> | `base_fingerprint` | 提交时本端内容的摘要 | 判断「这份远端分片是不是接着本端改的」 |
> | `local_dirty` | 本端是否有未推送改动 | 上传确认用；不清会让本机与自己的旧分片判冲突 |
>
> 另一条必须记住的：`BackfillSyncState`（老库补状态）**不能**把实体记成「脏」。
> 补状态是记账不是用户改动；记成脏会让首次同步之后每台机器都以为本端有未同步改动，
> 于是把对端的正常改动一律判成冲突。
>
> 修过、且都有对应用例与退化验证的缺陷（按发现顺序）：
>
> | 缺陷 | 后果 | 用例 |
> | --- | --- | --- |
> | 只比修订号就判冲突 | 「A 改、B 没改」传不过去（`Applied:0 Conflicts:1`） | `TestSyncAppliesRemoteChangeWhenLocalUntouched` |
> | 补状态记成脏 | 首次同步后每台都以为自己改过 | 同上 |
> | 落库走编辑语义（`Upsert`） | 空库拉到 r2 后自己变成 r1，版本永远对不上 | `TestSyncPullPreservesRemoteRevision` |
> | 分片名撞名 | 后推的静默覆盖先推的（同名只在单方视角成立） | `TestSyncShardNamesDoNotCollideAcrossDevices` |
> | `Pull` 沿用名字字典序 | `…-r10` < `…-r9`，旧版最后应用 → 内容回滚 | `TestSyncPullDoesNotRollBackWithTwoDigitRevisions` |
> | 落库用同步计数器当笔记修订号 | 笔记声称「第 1 版内容是第 11 版的」 | `TestSyncPullKeepsNoteOwnRevision` |
> | 推送后不清脏标记 | 本机与自己刚推的分片判冲突 | `TestSyncPushThenPullAgainDoesNotConflictWithSelf` |
> | 判旧版看同步计数器 | 同版独立改动被误当旧版跳过 | `TestSyncPullStaleShardDoesNotRewindBaseline` |
> | 回执表只增不减 | 拉取路径上最常查的表无限增长 | `TestSyncSeenShardsAreTrimmedToRetention` |

- `local_seq` 用于选择待推送变更，`revision` 用于排序分片。独立设备可以产生同一修订号的不同内容。
- 新分片名为 `kind-id-rN.<SHA-256>`，摘要覆盖整个分片。同修订号的独立改动各有一个分片和冲突标识。旧名称仍可读，缺共同基线时保留内容分歧。
- 内容写入和同步状态推进在同一事务中。上传后的确认只更新对应的 `local_seq`，并保留上传期间发生的新改动。拉取的内容、同步基线与分片回执一起提交。
- 回执能识别已经处理的分片。即使回执缺失，与 `base_fingerprint` 完全匹配的旧内容仍可识别。此时保留当前内容及待推送状态。
- 笔记落库保留载荷的 `current_revision`。回归用例覆盖修订号排序、双库分歧、旧分片重放和恢复传播。`sync_service_test.go` 另覆盖服务层的鉴权、笔记往返和拉取失败后停止推送。

- **主流程**：已接线的实体写入（如笔记编辑、删除、恢复）在同一事务里推进 `sync_state.revision`。
- **惰性建**：没读过的实体不预先建行；第一次写或第一次同步时才建。
- **全状态**：新建（rev=1）／更新（rev+1）／删除（deleted_at 非空、rev+1）／
  从未同步（无行）／已撤销设备（行在但不再推）。
- **不做**：不用时间戳做版本；不把 revision 写进笔记内容（它是同步元数据，不是用户数据）。
- **验收**：`TestSyncStateBackfillIsLazy`——老库打开后 `sync_state` 为空，
  读取一条笔记后只出现该行；`TestSyncRevisionIncrementsOnWrite`——同实体连写两次 rev 1→2。

### 1.2 增量上传 / 下载

- **主流程**：导出「自上次游标以来 `revision` 变化的实体分片」→ 上传；
  下载同理。分片序列化复用 `backupMaterial` 等结构。
- **游标**：不透明字符串，由**后端适配器**解释（见 P3-2.4）。引擎只存
  `sync_devices.last_cursor`。
- **不做**：不做全库重传（那是备份不是同步）；不做「把 SQLite 文件放网盘」。
- **验收**：`TestSyncUploadsOnlyChangedEntities`——改一条笔记，上传分片数 == 1。

### 1.3 冲突副本可见 + 人工合并

- **判定顺序**
  1. 已有分片回执，或远端载荷与本端保存的共同基线完全一致时，跳过该分片。
  2. 笔记历史核对只比较标题与正文。若分片可表示更新的删除态或恢复态，则继续检查完整载荷与基线。
     两端独立写成相同标题和正文时，也可能命中历史核对并跳过。
  3. 本地缺少实体，或远端分片的基线匹配本端当前内容时，可应用。其他内容分歧记入冲突。
     删除与恢复同样需要满足该基线条件。
  4. 自动写入若会使笔记历史倒退或发生同版冲突，保留冲突并继续处理其他分片。
  同一实体的待处理冲突当前只展示最后登记的一条，独立的远端分片仍分别保存在 WebDAV 上。
- **全状态**：无冲突／已检测待合并／已合并（keep_local / keep_remote / merged）／
  本端无该实体（直接采用远端）。
- **入口**：界面「同步冲突」列表，逐条显示两端差异摘要与三个按钮。
- **界面现状（2026-12-01）**：列表已显示**两端各自的标题与正文摘要**（`syncConflictSummary.ts`，8 条单测）；
  解析不了的原文原样展示并标「未解析」，不隐藏冲突。此前只显示「本机 r2 / 远端 r3」，
  用户看不到任何一边的内容却要选，那是盲选。
- **处理方式（2026-12-01 已补齐内容写入）**：`ResolveSyncConflict` 只标记已处理，
  `ResolveSyncConflictWithBody` 才动内容——界面三个按钮走的是后者：
  「保留本机」什么都不写（本端内容本来就是用户要的那份）；
  「采用远端」把冲突里存的远端分片**真的落进本端**并更新同步基线；
  「已人工合并」要求界面提交**合并后的正文**，按本端编辑语义落库：
  **推进笔记修订号**（不推进就会把合并结果写在旧版号上，`note_revisions` 里同一版号
  对应两份内容——这正是本仓在别处严格防住的那类错误）、追加新历史行、重建索引，
  并记成待推送改动。空着提交会被拒，因为那只是把冲突藏起来。
  「采用远端」**不丢本地历史**：同版号已有不同内容时，把本地那一行挪进
  `sync_displaced_revisions` 再写远端内容——历史一行没少（append-only），
  当前修订那一版也与当前态一致。这一点必须解决，否则备份校验会拒绝导出
  （`validateRevisions` 要求「当前修订那一版的历史行与当前态一致」；
  实测「采用远端」当场看不出问题，下一次导出备份直接失败）。
  在工作台设置的「多端同步」中点击「查看被覆盖的本地版本」，可以分页展开并复制原始正文。
  **已纳入备份（2026-12-01，v16）**：`captureDisplacedRevisions` 读侧车表，非空则抬到 v16
  并写 `sync_displaced_revisions.json`；恢复端写回同一张表。端到端用例走真实备份字节
  （导出 → 读回 → 恢复），退化验证关掉写入后用例立刻红（版本停在 v15）。
  **只覆盖 Go 那条管线**（原生菜单导出、WebDAV 上传）：前端「导出按钮」那条
  （`systemBackup.ts`）**没有这个数据源**，因此不会产出 v16——这是如实分界，
  给它加一个永远为空的分支只是假装支持。
  **踩到的坑**：共用赋值循环把 nil 的 `RawMessage` Marshal 成 `"null"`（4 字节），
  只看 `len > 0` 会让空库也被判成「有被覆盖历史」并报结构无效，必须同时排除 `"null"`。
  用例：`TestResolveConflictKeepRemoteKeepsBackupExportable`（退化验证：不挪走历史行时它真的红）。
  「采用远端」走**显式选择**路径：拉取时的保护（拒绝同版历史不同）在这里会让用户
  永远处理不掉冲突（实测点完报「远端分片与本地同一修订号的历史不同」），
  但仍保留底线——不许把笔记修订号改小。
  用例：`TestResolveConflictKeepRemoteAppliesContent`、`TestResolveConflictMergedWritesBody`、
  真实 WebDAV 上的 `TestResolveConflictThroughRealWebDAV`（两端各改→冲突可见→采纳远端→
  本端变成对端内容→冲突列表清空）。三条都做了退化验证：退回「只标记」时它们真的红。
- **不做**：不做自动三方合并（字段级合并属 P4 协同范畴）；不做「静默选一边」。
- **验收**：`TestSyncConflictProducesCopyNotSilentPick`——两端各改同一实体，
  下载后 `sync_conflicts` 有 1 行且本端数据**未被覆盖**。

### 1.4 墓碑

> **2026-12-01 更正（本条原文只写了「删除在另一端生效」，没写实现要满足什么）**。
> 修复前这条链路是**整段断的**，而且三处缺陷叠在一起，每处单独都能让墓碑传不到：
>
> 1. `Library.Delete` 只置 `is_deleted` 就返回，**从不推进同步状态**——
>    删除根本没被推到远端（`sync_state` 停在 rev 1、`deleted_at` 仍为空）；
> 2. `applyShardPayload` 把远端分片交给 `Upsert`（用户编辑语义），
>    **丢掉了 `is_deleted`/`deleted_at`**——就算推过去了也落不了地；
> 3. 真实 WebDAV 的 `TestSyncTombstoneThroughRealWebDAV` 结尾是 `_ = result`
>    加一个「查不到就 return」的分支，**等于零断言**，所以上面两处一直测不出来。
>
> 修复后必须满足：删除与恢复都在**同一事务**里推进同步状态（`markDeletedTx` /
> `clearDeletedTx`）；同步落库走 `applyRemoteNote`（原样写，含删除态），不走 `Upsert`；
> 用例走**产品真实入口** `Library.Delete`，不许手动补 `MarkSyncDeleted` 绕过被测行为。

- **为什么比回收站更强**：回收站是「本库内的软删除」，墓碑是「跨设备声明该实体已不存在」。
  两者同源但不同生命周期：回收站恢复后，墓碑必须同时撤销（rev+1），否则另一端会再删一次。
- **不做**：不物理删除（物理删了就无法区分「删了」与「从没有」）。
- **验收**：`TestSyncTombstoneSuppressesReinsert`——删除后从另一端拉取同实体，
  本端不复活；`TestSyncTombstoneRestoreClearsOnUndelete`——回收站恢复后墓碑清空。

### 1.5 合并前自动快照

> **2026-12-02 修掉一处「注释说 A、代码做 B」的缺陷**：快照原先的条件是
> `len(page.Objects) > 0`，但**分片是内容寻址的、远端永不删除**，这个条件恒真——
> 于是每次拉取（甚至每次打开应用触发的一次同步）都写一份快照，
> 5 份轮转几分钟就被空闲同步耗尽。等真需要回退时，有用的那几份早被挤掉了，
> 正好废掉这个功能存在的理由（注释里写的本来也是「只在真的会应用时写」）。
>
> 改法：快照**懒写**。`applyShard` 接一个 `beforeWrite` 回调，
> 只有在**真的要写本库**（应用或记冲突）之前才调一次；只跳过、不改库的拉取不产生快照。
> 用例 `TestIdlePullDoesNotWriteMergeSnapshot`：首次拉取应用一条 → 1 份快照；
> 再拉一次（分片都见过）→ 仍 1 份。退化验证：还原无条件写入 → 用例立刻红。
>
> **顺带发现两条用例名不副实**（都是被上面那个无条件写入掩盖的）：
> `TestPullWritesSnapshotBeforeApplying` 与真实 WebDAV 的 `TestSyncThroughRealWebDAV`
> 都没有让源端真的改内容，目标端拉取回执一直是 `Applied:0 Skipped:3`——
> 前者因此从未走过「应用」这条路；后者更严重：它声称「真实 WebDAV 端到端」，
> 实际只验到列举与下载，`Applied+Skipped+Conflicts != 0` 被 Skipped 满足。
> 两条都已改成「源端真的改一条 → 目标端断言 `Applied > 0`」。
>
> **2026-12-02 安卓侧补上回退点**（规格原先只写了桌面）：`applySyncedNote` 会覆盖本机笔记，
> 而同步是唯一会「改坏已有数据」的功能——安卓此前**完全没有回退点**，一次坏合并不可逆。
> 现在 `NoteStorage.writeSyncSnapshot` 在应用前把 `notes.local.json` 复制到
> `sync-snapshots/notes-<毫秒>.json`，按 `SyncSnapshotRetention = 5` 轮转（与桌面同值）。
> 与桌面同一取舍：**懒写**，只在 `applySyncedNoteOutcome` 之前写，
> 空闲拉取（全都见过、什么都不应用）不写——否则 5 份轮转会被空闲同步耗尽。
> 安卓与桌面的一处**有意差异**：桌面快照写不出来会中止合并（它有事务），
> 安卓的写入是单文件原子替换，中止只会让用户连这次同步都做不成，所以写失败返回 `null`
> 由调用方提示，不拦合并。
> 4 条用例：应用前留一份、空闲拉取不再写、一次拉取多片只留一份、按份数轮转；
> 退化验证：把快照写入提到循环前 → 空闲拉取那条立刻红。
>
> **回退入口（2026-12-02 补）**：回退点写出来还不够，**没有恢复入口就等于没写**——
> 用户出问题时找不到路可回。`NoteStorage.restoreSyncSnapshot` 提供恢复，
> 三道检查顺序不能换：①名字必须是回退点目录里的普通文件名（拒绝路径分隔符与 `..`，
> 否则 `../notes.local.json` 能把库外的文件写进来）；②文件必须能解析且是完整笔记备份结构
> （坏文件一律拒绝，绝不覆盖权威副本）；③覆盖用原子替换。
> 界面入口在同步面板里「可回退的同步前状态」，每份一个「回退到这里」按钮。
> 恢复是**整库回退**：回退点之后的本机改动会一起没了，所以只能由用户明确点，
> 同步流程绝不自动触发。
> 6 条用例：恢复后内容与历史一起回来、路径类名字被拒、坏文件被拒且不碰本机、
> 结构不对被拒、找不到时报错、没有笔记时不写；
> 两条退化验证：去掉路径校验 → 红；去掉坏文件拦截 → 红。

- **主流程**：每次应用远端变更前，先写一份与 `.kfbackup` 同格式的快照到库目录
  `sync-snapshots/`，命名带 merge 前缀与时间。
- **为什么**：同步是唯一会「改坏已有数据」的功能。用户发现问题时要能回到合并前。
- **不做**：不做无限历史（按份数上限轮转，默认 5 份）；不自动删除最近一份。
- **验收**：`TestSyncSnapshotBeforeMerge`——一次合并后目录里有一份可被
  `ReadSystemBackup` 读回的快照。

## 2. P3-2 同步后端适配器（P3-2.1 ~ P3-2.4）→ K02 / E02

### 2.1 适配器契约（先定这个，其余三个才有意义）

```go
type Adapter interface {
    // 列出远端对象（按游标增量），返回分片名与游标。
    List(ctx context.Context, cursor string) ([]ObjectRef, string, error)
    // 下载一个分片。
    Download(ctx context.Context, ref ObjectRef) ([]byte, error)
    // 上传一个分片（同名覆盖）。
    Upload(ctx context.Context, ref ObjectRef, data []byte) error
    // 删除一个分片（墓碑同步用）。
    Delete(ctx context.Context, ref ObjectRef) error
}
```

- **硬约束**：新增后端只写适配器，**不动引擎**。
- **names 由引擎定**：分片名规则在引擎里（`kind/entityId/revision`），适配器不解释语义，
  只当字节搬运工。

### 2.2 WebDAV 双向

- **现状**：只有 `Upload`（PUT 一个整包），**没有 GET 与 PROPFIND**。
- **要补**：`List`（PROPFIND + 解析 XML 取条目）、`Download`（GET）、`Delete`（DELETE）。
- **验收**：`TestWebDAVAdapterRoundTrip`——上传、列举、下载、删除四步在一个 httptest 服务上闭环；
  另有**真实服务端**档：`TestSyncThroughRealWebDAV` 等三条用 `golang.org/x/net/webdav`
  起真 WebDAV 服务端跑「A 推 → B 拉 → 冲突落库 → 墓碑不复活」。
  **2026-12-02 补注**：这一档此前名不副实——`TestSyncThroughRealWebDAV` 没有让 A 改内容，
  B 的拉取回执一直是 `Applied:0 Skipped:3`，只验到列举与下载，
  断言 `Applied+Skipped+Conflicts != 0` 被 Skipped 满足。
  现在两条都改成「源端真的改一条 → 目标端断言 `Applied > 0`」，
  所以上面这句「A 推 → B 拉」才是真的成立。
  **引用这三条用例作为端到端证据时，请以 2026-12-02 之后的版本为准。**
  **为什么要两档**：自写的假服务端不校验请求报文，PROPFIND 的 body 曾写成
  `<getcontentlength</getcontentlength>`（少一个 `>`）这种无效 XML 都照样通过，
  而真实服务端直接回 400。**凡是我们自己生成的协议报文，假对端不校验就等于没测。**

### 2.3 S3 兼容（含 MinIO）／ 2.4 Nextcloud

- **S3**：签名 v4，走标准 API；不引入云厂商 SDK（本仓 Go 侧至今零第三方云依赖）。
  **风险**：SigV4 手写易错。对策：先用 MinIO 容器跑真实对拍，再写单测；
  **若三步内跑不通就降级为「只支持预签名 URL 模式」并如实写进限制**，不硬撑。
  **已按降级条款落地（2026-12-01）**：`syncback.S3Presigned` + `httpx.PresignedGet/Put`。
  为什么走降级：签名要逐字节对上才有意义，而本机没有 S3/MinIO 端点，
  手写的 SigV4 无从复算——**没有外部锚点的「看起来对」不能算验证**。
  已验的（真实 HTTP 服务端，5 条用例 + 过期提示退化验证）：
  上传/下载往返、未登记对象给 ErrNotFound、链接过期提示「重新签发」、
  「删除」明确返回不支持、以及**不额外塞 Authorization 头**（预签名链接自带鉴权，
  多塞一个会让签名对不上）。
  **限制必须对外写清**：不能列举增量（预签名是逐对象的，服务端不会给出还有哪些分片）；
  每个对象要单独签发 URL；URL 有有效期；**不支持删除**——所以墓碑只会停止推送，
  不会清理远端已有分片，已删内容在远端仍可见。
  服务层按后端分派（`syncAdapterFor`），未知后端立刻拒绝并列出支持的两种；
  S3 模式下「地址」可选（链接都在登记表里）。
  **真实 S3 / MinIO 端点仍未验收**：那需要容器或云账号，本机没有。
- **Nextcloud**：在「WebDAV 地址」填写专用目录的完整 HTTPS 地址，例如
  `https://cloud.example.com/nextcloud/remote.php/dav/files/alice/KnowFlick%20Sync/`。
  从 Nextcloud 的「文件设置」复制 WebDAV 基础地址，并追加预先建好的目录。用户名与应用密码填入各自字段。
  现有 WebDAV 适配器已通过带部署前缀、空格目录和应用密码的本机双库往返。真实 Nextcloud 实例待验收。
  [Nextcloud WebDAV 文档](https://docs.nextcloud.com/server/stable/user_manual/tr/files/access_webdav.html)
- **不做**：不做 Dropbox/OneDrive/GDrive（各自是独立 OAuth 工程，逐个验收，见能力目录 K02）。

## 3. P3-3 E2EE 同步（P3-3.1 ~ P3-3.3）→ K04 / L03

> **前置（硬性）**：计划 §2.6 明确要求「P3 上 E2EE 之前必须先做一次密码学评审
> （或直接换成 Argon2id），并把结论写进 ADR」。
> **[ADR-0043](../../adr/0043-e2ee-kdf-decision.md) 已接受并已实现（2026-12-02，方案 B）**：
> 新增容器版本 2 走 Argon2id（参数写入密文头），版本 1 保留解密路径。
> 实现见 `apps/workbench-go/internal/e2ee/e2ee.go`（`VersionArgon2id = 2` / `deriveKeyArgon2id`），
> 6 组用例通过，且已接进 shell_service / archive / card_export 三条导出路径。
> **前置条件已满足，P3-3 不再是「阻塞」状态。**
>
> **P3-3 本身也已落地（2026-12-02，提交 092009f5 / a1f44575 / c8818252）**：
> `library.ShardSealer` 包装同步适配器——Upload 前加密、Download 后解密，引擎侧一行不用改；
> 会话级派生（N 片只派生 1 次，有计数断言）、口令凭据 0600（不进 settings、不进导出）、
> 界面入口、旧明文回执 `PlainShards` 都在。迁移走**远端就地加密**（`RepushRemote`），
> 跨设备与历史修订一次全覆盖，名字不合规的文件原样不碰。
> 未配口令时**行为完全不变**（明文上行）——这是兼容性取舍：已有多设备用户的远端分片是明文，
> 强制加密会让他们全部读不出来。
>
> **仍未安排**：外部密码学评审。ADR-0043 自己写明「本条把引入 Argon2id 这一具体改动落地并留下用例，
> 但不等于通过了一次完整评审」——若后续要做静态数据库加密或多设备密钥轮换，仍应单独安排。
>
> **2026-12-01 补记（已过期，保留备查）**：曾就 ADR-0043 的三问向所有者提问，但问卷**超时自动选择**了
> 「B（Argon2id 版本 2）+ 外部评审」。这是系统的默认值，**不是所有者的决定**，
> 因此**当时**本节状态不变：仍为阻塞、`internal/e2ee` 仍零改动、不按 B 开工。
> （↑ 这是 2026-12-01 的历史判断，**已被 2026-12-02 的 ADR-0043 取代**：ADR 已接受、e2ee 已实现，见本节开头。）
> 三问仍然待答：①选 A/B/C；②若选 B 是否接受引入 `golang.org/x/crypto/argon2`；
> ③是否安排外部密码学评审。
>
> **第二次补记（同日）**：同一组三问又问了一次，仍然**超时自动选择**（又是「B + 外部评审」）。
> 两次都是系统默认值，**至今没有任何一次是所有者本人的答复**，因此本节状态一律不变：
> P3-3 当时仍阻塞、`internal/e2ee` 当时仍零改动（同上下方已被 2026-12-02 取代）。同理，同一份问卷里的
> 「推分支跑 CI」与「签核明文同步」也是超时默认值——推送属对外可见动作、
> 明文同步属数据离机，两者都不能凭自动选项执行或对外声明。
> 在评审出结论前，P3-3 不开工——这不是排期问题，是「现在写就是明知有缺陷还写」的问题。

### 3.1 阻塞原因（必须如实写进任何对外说明）

现状 `internal/e2ee` 的口令派生是**自研迭代 SHA-256 链**
（`key = SHA256(salt)`，之后 `key = SHA256(key || pass || i_le_u32)`，21 万轮）：

1. **它不是 PBKDF2 / Argon2 / scrypt**，没有内存硬度，GPU/ASIC 并行成本显著低于 Argon2id；
2. 代码注释「OWASP 2023 对 SHA-256 的建议值」是**误引**——OWASP 的 210,000 轮
   对应 PBKDF2-HMAC-SHA512，不是这种自定义构造；
3. **换 KDF 会让所有既有加密备份无法解密**（容器版本固定为 1，`deriveKey` 是唯一实现）。
   所以只能「新版本用新 KDF + 旧版本仍按旧 KDF 解」，不能直接替换。

### 3.2 三条可选路线（需所有者拍板，出 ADR 后才开工）

| 路线 | 做法 | 代价 | 风险 |
| --- | --- | --- | --- |
| A | 保持现状，只做评审并如实记录局限 | 最低 | 已知弱 KDF 长期存在；对外不能说「零知识」 |
| B | 新增容器版本 2 用 Argon2id，旧版本仍可解 | 中 | 需要引入 `golang.org/x/crypto/argon2`（本仓首个加密第三方依赖） |
| C | 版本 2 用 PBKDF2-HMAC-SHA512（标准库即可） | 中 | 无内存硬度，但至少是标准原语，不再自研 |

**推荐 B**：Argon2id 是密码学社区当前默认；旧版本保留解密路径即可做到向后兼容。
**但这是产品 + 密码学决策，不是实现细节**，必须所有者确认后写 ADR。

### 3.3 三个功能点（评审通过后按此实现）

- **P3-3.1 密文上行**：分片在上传前经 `e2ee.Encrypt`；服务端只见密文。
- **P3-3.2 换设备解密**：口令派生跨设备一致（同口令 + 同盐 → 同密钥）；
  盐随密文头走，不另存。
- **P3-3.3 口令不落盘**：界面明确写「口令不保存，忘了就无法恢复」——
  这在备份路径已有先例（`UploadBackupToWebDAV` 的口令不落盘），同步路径照同一口径。

## 4. P3-4 设备管理（P3-4.1 ~ P3-4.2）→ K10

- **P3-4.1**：设备列表 + 最后同步时间。数据来自 `sync_devices`。
- **P3-4.2 撤销设备**：撤销后该设备**不能再推拉**。
  **必须如实写清它的边界**：撤销只能撤同步通道，**撤不掉已经下载过的密文**——
  这在 E2EE 场景尤其重要，界面不能暗示「撤销 = 数据已收回」。
- **验收**：`TestRevokedDeviceRejected`——撤销后的设备推拉都返回中文错误。
- **不做**：不做远程擦除（本产品不是 MDM）。

## 5. P3-5 Android 接新笔记契约（P3-5.1 ~ P3-5.4）→ F02 / F03

- **平台边界（ADR-0002）**：Android 是独立一套，**不共享桌面 UI**；
  共享的是 `cards.json`/`settings.json` 与数据契约，不是界面。
- **P3-5.1 只读**：列表 / 正文 / 块引用跳转。
- **P3-5.2 可编辑**：与桌面**同一修订语义**（`current_revision` 递增 + `note_revisions`）。
  **已实现（2026-12-01）**：`NoteEditing` / `NoteMerge` / `NoteStorage` + 详情页编辑入口。
  **导出回桌面（2026-12-01）**：`NoteExport` 把「当前态 + 全部修订」编成桌面导出**完全一致**的两份
  JSON（`notes.json` / `note_revisions.json`），界面「导出给桌面」用系统文件选择器分两次落盘。
  为什么必须有这一环：安卓只读 notes.json、**从不写回**，改完的内容回不到桌面——
  在同步通道（5.3）落地前，导出是唯一能把这些内容带回去的方式。
  **桌面侧的接收端（2026-12-01）**：`Library.ImportAndroidNotes` 读那两份 JSON 并走
  `RestoreNoteWithHistory`（与备份恢复同一口径：保留修订号与时间、本地更新时跳过、
  同修订分歧拒绝），逐条处置并给五类计数——跳过与失败分开报，用户要知道是「已在本地」还是「有分歧」。
  3 条端到端用例：落库且**修订号原样保留**（第 2 版不是被改写成第 1 版）、重复导入幂等、
  本地更新时跳过不覆盖。退化验证：把 Revision 置 0 后「保留修订号」那条立刻红。
  **踩到并修掉的坑**：我第一版用 `Note` 结构解码，而 `Note` 的字段名是
  `body`/`tagsJson`/`revision`，与备份格式 `bodyMd`/`tags`/`currentRevision` 不是一套——
  标题正文静默落空，恢复时报「当前笔记与历史修订不一致」，错误信息完全指不到真因。
  必须用 `backupNote` 解码。
  5 条 Android 侧用例：往返解码、修订按 (noteId, revision) 升序、同一输入字节稳定、
  缺当前修订历史行时给警告、空库导出空数组。退化验证：去掉排序后 77 项里 2 项红。
  **一处判断已于同日纠正**：我原以为桌面 `validateNoteRevisions` 要求「当前修订那一版**必须**有历史行」，
  据此加了警告。用桌面真实校验逐条试过才发现：它只校验**存在的那一行**与当前态是否一致
  （`revision == currentRevision` 时才比 title/bodyMd），没遇到那一行就不检查；
  Go 侧 `validateRevisions` 同一规则。所以缺当前版历史行**不会**导致拒绝，
  报警只会逼用户为一个不存在的错误去重存一遍——警告已移除，并加了一条用例把这个结论钉住。
  规则逐条对照桌面 `note.ts`：基修订号必须相等、只有 title/bodyMd 变化才 +1、
  新建 0→1、冲突携带当前修订、文案同桌面 `NoteConflictError`。
  存储是**一个文件**（`notes.local.json`）装当前态 + 全部修订：契约要求两者同原子提交，
  两个文件会出现「修订号推进了但历史里查不到那一版」。损坏时只报错不写入。
  **已如实记录的一处两端差异**：内容一个字都没变时，桌面 `upsertNote` 仍会把 `updatedAt`
  改成 now（表现是「打开笔记再按保存，它跳到列表顶部」），安卓返回 Unchanged 不写盘。
  安卓不跟随那个行为；合并规则统一（P3-5.3）时要一并处理，别假设两端逐字一致。
  **已做跨端对拍（2026-12-01）**：期望值来自桌面 `note.ts` 的**实际输出**——用 vitest
  跑真实 `upsertNote`／`createNoteDraft` 写进夹具文件，再逐条抄进 Kotlin
  `NoteEditingParityTest`（7 条，`tests="7"` 已核对真实执行）。覆盖：新建到 1、
  内容变化 +1、只改元数据不推进、旧草稿拒绝且带回当前修订、内容未变时两端
  `updatedAt` 的差异。夹具生成用 vitest 而不是 `npx tsx`（后者会被代理拦）。
  临时导出用例用完即删，不留在仓库里。
  退化验证：去掉基修订号校验后 `:domain:jvmTest` 立刻红。
- **P3-5.3 离线队列**：目标态是断网改动排队、联网后与桌面按 P3-1.3 合并。**过渡实现（2026-12-01）**：安卓无 P3 同步通道时，`NoteOfflineOutbox` 记录离线保存的笔记 id，列表提示用户「导出给桌面」；导出成功清空。不含自动合并；真合并待安卓接入同步引擎。
  **跨端判据对拍（2026-12-01）**：桌面 `sync_judgement.go` 与安卓 `SyncJudgement.kt`
  共享 10 条向量，区分跳过历史分片、确认同步基线、应用变更和记录冲突四种动作。较新的
  删除或恢复可以越过历史正文检查，仍须核对基线。内容相同且需要确认同步时，
  桌面更新基线与回执，清理脏标记。两条 SQLite 回归用例分别验证墓碑冲突保留本地笔记
  和相同素材分片能登记同步基线。
  在 `apps/workbench-go` 中运行 `go test ./internal/library -run TestGenerateShardJudgementVectors -write-golden`
  可重新生成 `apps/android/shared-data/src/jvmTest/resources/sync-judgement-vectors.json`。
  常规 Go 测试会检查夹具与当前判据字节一致，安卓 `SyncJudgementParityTest` 回放同一份夹具。
  桌面在判据之后还会检查笔记写入的修订号和历史冲突。
  **分片协议已对齐（2026-12-01）**：分片名 = `kind-<净化 id>-rN.<sha256(分片体字节)>`，
  内容寻址意味着**名字由内容决定**，两端字节不同就互相看不见对方的分片。
  安卓 `SyncShardProtocol` 复刻编码与命名，用桌面生成的 5 条分片向量回放
  （`sync-shard-vectors.json`，`SyncShardProtocolParityTest`）。
  **2026-12-02 补删除态实体向量**：实体级向量原有「普通 / 含 HTML / 带笔记本」三条，
  **没有一条删除态**——而墓碑正是刚打通、最脆弱的那条路径。
  补一条 `isDeleted=true` + `deletedAt=1700000000000` 的笔记向量，
  导出器与安卓 `parseNoteVectors` 都补上这两个字段，把两端墓碑 payload 的字节一致性钉住。
  退化验证：把安卓 `encodeNote` 的 `isDeleted` 恒写成 false → 对拍立刻红 1 条。
  **踩到的坑（结论已于当日纠正）**：Go 的 `encoding/json` 默认把 `<` `>` `&` 转成
  `\u003c`/`\u003e`/`\u0026`，kotlinx 不转。
  我最初以为「嵌 `json.RawMessage` 时不二次转义」——**实测推翻**：用原始字节做对照实验，
  `json.Marshal` 嵌 RawMessage 时**同样**把里面的裸 `<` 转义（除非显式 `SetEscapeHTML(false)`，
  本仓没用）。之前对拍之所以绿，是因为桌面 payload 已是 `json.Marshal` 的结果、本身已转义，
  从字节里切出来再原样嵌入恰好等价——**但这绕过了安卓自己的编码能力**。
  所以导出器补了**实体级向量**（给原始字段、要安卓自己编出 payload），
  安卓 `encodeNote` 复刻 `backupNote` 的字段顺序与转义。
  退化验证：去掉 `goJsonString` 里的 `<` 转义 → **3 条断言红**（含实体级那条）。
  **安卓同步状态已落（2026-12-01）**：`SyncStateStore` 用单个 `store/sync-state.json` 存
  每实体的 revision / syncedRevision / baseFingerprint / localDirty / deletedAt 与分片回执，
  对应桌面 `sync_state` 与 `sync_seen_shards`。语义照桌面：**本端写一律置脏**、
  **版本只增不减**、**确认对齐时同时写基线与回执**（只清脏不记基线，下次拉取认不出已越过的版本）。
  8 条 JVM 用例；退化验证：把「确认时写基线」改成写空串 → `acknowledgeRecordsBaselineAndClearsDirty` 立刻红。
  **安卓 WebDAV 传输已对齐（2026-12-01）**：`WebDavSyncAdapter` 在 `:shared-data`（okhttp 已就位）
  实现与桌面同一套协议——**扁平命名空间**、**PROPFIND Depth:1**、**Basic 鉴权**，
  上传 409/401/403 与列举 401/403/404 各自给中文原因。
  PROPFIND 解析用桌面生成的 **7 条**向量对拍（`sync-propfind-vectors.json`），
  覆盖服务端自带前缀、百分号转义、目录自身、重复名字、无 href 五种情形，
  **外加一条取自真实服务端**（`x/net/webdav`，2026-12-01 补）。
  为什么补最后这条：前六条都是**手写 XML**，只能证明「安卓与我们的解析器
  在同一份我们自己编的输入上一致」。真实服务端会带自己的格式——
  XML 声明写大写 `UTF-8`、每条 `propstat` 里带 `<D:status>HTTP/1.1 200 OK</D:status>`、
  目录自身的 `getcontentlength` 是**非自闭合且返回 404**、中文文件名按 UTF-8
  百分号转义（`%E5%85%B6...`）。采集方式：起 `x/net/webdav` 服务端，PUT 两份分片
  与一份杂项文件，真发一次 `PROPFIND Depth: 1`，把服务端**原始响应体**整段采成向量。
  退化验证：把 `decodeLastSegment` 的字符集换成 ISO-8859-1（中文会解成乱码）→ 该套用例立刻红。
  **解析用 JDK 自带的 StAX 而不是 XmlPullParser**：后者是 Android 专属类，
  `:shared-data` 的 JVM 测试跑不了——而这层解析正是最需要跨端对拍的。
  退化验证：去掉「排除目录自身」→ 对拍立刻红。
  **加密不在这一层**（P3-3 在**上传之前**加密，适配器只搬字节），以后换 KDF 传输层不用重做。
  **推送/拉取编排已接上（2026-12-01）**：`SyncEngine` 把四层串起来——
  推送只推脏实体、远端已有同名分片就跳过；拉取按**数值修订**排序处理同一实体
  （字典序会把 r10 排到 r9 前）；下载后校验内容与文件名一致，不一致报错不写入。
  **2026-12-02 更正**：上面「拉取按数值修订排序」原先只是**桌面的事实**，
  安卓这一侧实际是 `sortedWith(compareBy({ it.name }, { 修订号 }))`——
  先按**分片名**排，而同一实体的分片名必然各不相同（`…-r9.<摘要>` 与 `…-r10.<摘要>`），
  二级「按修订号」永远轮不到；字典序下 `r10` 排在 `r9` 前面，
  旧版会被当成与本端分叉的旧版，**白记一条假冲突**要用户去处理，
  情况更糟时旧内容被当成新版应用，等于回滚。
  已改成与桌面同一口径：**kind → 实体 id → 数值修订**。
  用例 `pullDoesNotRollBackWithTwoDigitRevisions` 按真实链路构造（先推 r9 留在远端，
  再改一版推 r10，此时远端同时有两版），断言「落在 r10 且冲突数为 0」；
  退化验证：改回按名字排 → 冲突数变成 1，用例立刻红。
  顺带记下一个容易踩的事实：**分片修订号取自同步状态计数器**（`sync_state.revision`），
  与笔记内容修订号（`notes.current_revision`）是两套号——
  要让分片名出现两位数，得让同步状态推进到 9 而不是把笔记改到第 9 版。
  **2026-12-02 补上流程语义的第一块跨端对拍**：此前只有**字节层**有黄金向量
  （分片体、payload、PROPFIND），**流程语义**（排序、删除态处置、冲突分类）
  一直靠人读两遍代码——本轮两条缺陷（拉取排序、编辑抹墓碑）都出在这个盲区里。
  现在排序规则抽成桌面纯函数 `ShardNameLess`（`Pull` 实际调用它，
  `OrderShardNamesForPull` 是同一份规则的向量入口），安卓 `ShardOrdering` 复刻，
  用 `sync-shard-order-vectors.json` 四条向量回放（覆盖两位数修订号、多实体、
  不可解析名字、同实体多版）。安卓另有两条独立断言，
  其中 `twoDigitRevisionIsNumericNotLexicographic` 不依赖夹具，
  防止「没人重跑导出器」时这层失守。
  退化验证：把安卓 `order` 改回 `names.sorted()` → 对拍 **3 条全红**。
  **2026-12-02 删除态处置也进了对拍**：规则本体抽成桌面纯函数 `ResolveTombstone`
  （`TombstoneUpdate.resolve` 只是它的 `sql.NullInt64` 适配，两者共用同一份规则），
  安卓 `SyncStateStore.TombstoneUpdate.resolve` 复刻，用
  `sync-tombstone-vectors.json` 六条向量回放：keep 有/无墓碑、set 覆盖/新建、
  clear 清空/空转，覆盖三态与「原本有没有墓碑」的全部组合。
  安卓另有两条不依赖夹具的独立断言：`keepPreservesExistingTombstone`（本轮真缺陷的复现）
  与 `clearIsDistinctFromKeep`（KEEP 与 CLEAR 在有墓碑时必须给出不同结果）。
  退化验证两条：把 KEEP 改成清空 → 3 条全红；把 CLEAR 改成保留 → 2 条红。
  **冲突分类：评估后**不做对拍**（2026-12-02 决定，留档免得重来）**。
  两端判定路径不同但结论等价——桌面查 `note_revisions` 里**该修订号的历史行**（`errShardHistoryDiverged`），
  安卓查**当前行**（同修订号且标题或正文不同）。逐情形核对：
  ①同修订号不同内容 → 两边都判冲突；②同修订号同内容 → 都不算冲突；
  ③远端版本更旧 → 桌面 `errStaleShard`、安卓「远端这一版比本端旧」，都归冲突；
  ④本端没有这篇 → 都是应用。
  要做成向量对拍就得先把两边改成同一个纯函数（桌面多一个「历史行」输入），
  那是一次带风险的等价性重构，收益却只是「确认两个已经等价的实现等价」。
  所以这一块**只保留两端各自的用例**，不建对拍；若将来任一边改了判定条件，
  才需要回头重估这个决定。
  端到端测试用**本地最小 WebDAV 服务端**（JDK HttpServer，会校验 PROPFIND 请求体、
  Basic 鉴权、PUT 内容、GET 404）——假适配器不会暴露请求体写错这类问题。
  **实测抓到一处真缺陷**：okhttp 拒绝带请求体的 GET/DELETE
  （`method GET must not have a request body`），桌面用 `strings.Reader` 传空串所以看不出来。
  退化验证：把推送后确认的基线写成空串 → `pushUploadsShardAndClearsDirty` 立刻红。
  **远端内容已真的落进本机（2026-12-01）**：`NoteStorage.applySyncedNote` 是同步专用的写入入口——
  **不推进本端修订号**（远端那版自带修订号，本端自己加一的话两端版本永远对不上）、
  历史行只追加不删、同修订号内容不同**拒绝**（那是冲突，交给上层记冲突）、远端更旧不覆盖。
  `SyncEngine` 在判据说「应用」时调用它——否则只是「算出来该应用」，用户那边什么也没变。
  **这批用例抓到一处真 bug**：冲突判定原本写成 `标题不同 && 正文不同`，
  应为 `||`——同修订号下只有标题不同会被**静默覆盖**。
  退化验证：去掉落盘调用 → `pullWritesRemoteContentIntoLocalNotes` 立刻红。
  **界面入口已接（2026-12-01）**：`NoteSyncPanel` 在笔记列表里给「同步地址 / 用户名 / 密码」
  与「立即同步」；配置进 `store/sync-config.json`，**密码只进 Android Keystore**
  （`CredentialStore`，账号名 `sync-webdav-password`）——配置文件里查不到 password 字样，
  有测试守着。界面**明写「笔记以明文上传到你填的 WebDAV 地址」**：
  用户不看见这句就等于被默认同意了一件隐私上不该默认的事。
  本地保存现在**一律标脏**（此前只在离线时记，联网状态下的改动永远推不出去）。
  5 条配置用例；工作台门禁 EXIT 0、Android 五模块全绿。
  **删除态已能在两端传递（2026-12-01）**：`NoteStorage.deleteNote/restoreNote` 是墓碑的产生点，
  与桌面 `Library.Delete` / `Restore` 同一口径——**不推进 `currentRevision`、不动历史行**
  （桌面也只写 `is_deleted` / `deleted_at`；安卓若在这里 +1，同一笔记的 payload 在两端字节不同，
  内容寻址的分片名随之不同）。宿主 `deleteOpenNote` / `restoreNote` 用**同一个 now** 同时写
  内容侧的删除态与同步状态里的墓碑（只做前者的话删除永远推不出去，这正是 P3-1.4 记的坑）。
  三条端到端用例走真实入口：`tombstoneTravelsToTheOtherEnd`（A 删 → B 拉 → B 进回收站）、
  `tombstoneSuppressesResurrection`（重放不复活）、`restoreClearsTombstoneOnTheOtherEnd`
  （A 恢复 → B 拉 → B 回主列表、墓碑清空）。4 条 `NoteStorage` 用例钉住「修订号不动」。
  **拉取侧同时修掉三处真缺陷**（不是「未做」，是「会丢数据」）：
  ①拉取后不写同步状态——桌面 `applyShard` 会写 `revision=MAX` / `synced_revision` /
  `base_fingerprint` / `local_dirty=0` / `deleted_at`，安卓只记回执，于是本端一直算脏、
  下一轮重复判定；现在 apply 与 acknowledge 两条分支都调 `state.acknowledge`。
  ②一条冲突让整批拉取中断——`applySyncedNoteOutcome` 分 Applied / Conflict / Failed 三类，
  Conflict 只记不中断（桌面是记冲突并继续），Failed 才让整次同步失败；冲突副本落进
  `SyncConflictStore`（`store/sync-conflicts.json`），只加计数等于静默选边。
  ③同步状态只在循环外读一次——同一实体的后续分片对着过期基线判定，可能把墓碑复活；
  现在状态与本端内容**每片重读**。
  **墓碑更新用显式三态 `TombstoneUpdate.KEEP / SET(v)`，不用裸 null**：null 既可能表示
  「远端没有墓碑」也可能表示「这次不碰墓碑」，两条路含义相反——推送后确认用 KEEP
  （本机刚删的不能被自己抹掉墓碑），拉取用 SET。
  **跨端内容寻址修掉一处致命缺陷**：`SyncEngine.toShardEntity()` 原先漏传
  `notebook` / `archivedAt` / `sourceMaterialId`，而这三个字段进 payload 字节、进而进分片名——
  真实笔记一旦带笔记本，两端算出不同名字，同一篇笔记在两台机器上互相看不见。
  黄金向量原先只覆盖三者为 null 的笔记，所以一直没暴露；现已补一条「带笔记本与归档的笔记」
  实体级向量，并新增一条**走生产路径**的用例（`pushEncodesEveryFieldDesktopEncodes`：
  用 `SyncEngine.push` 推出的分片 payload 与桌面黄金向量逐字节比对，退化即红）。
  **同一处还抓到 JsonNull 泄漏**：kotlinx 的 `JsonNull` 也是 `JsonPrimitive`，
  `jsonPrimitive.content` 返回字面量字符串 `"null"`。`SyncEngine.toNoteView()` 因此把 JSON null
  读成字符串 `"null"`，payload 里出现 `"notebook":"null"`，分片名再次与桌面不同。
  修法是可为空字段一律走 null 安全读取（`nullString` / `nullLong`）。
  这条是被 `restoreClearsTombstoneOnTheOtherEnd` 抓出来的（修复前该用例红）。
  **冲突处理界面已接（2026-12-01）**：`SyncConflictResolver` 照桌面
  `ResolveSyncConflictWithBody` 实现三种方式，**每种都真的改内容**：
  `KEEP_LOCAL` 只标记（本端内容本来就是用户要的那份）；
  `KEEP_REMOTE` 用冲突里存的**整份分片**强制落库并更新同步基线；
  `MERGED` 把合并后的正文按**编辑**语义写入并推进修订号。
  顺序固定「先落内容、再标记已处理」——反过来中间崩掉会留下一份「已处理」
  但其实没处理的冲突，列表里再也看不到它。
  **只标记不落内容就是假动作**：冲突从列表消失、用户以为处理完了，内容其实没变。
  桌面为这件事专门加过带 body 的重载，安卓照同一口径，并且**拒绝空合并**
  （只给一句「已合并」不给内容）。5 条用例覆盖三种方式 + 拒绝空合并 + 不许把修订号改小；
  退化验证：把「采用远端」改成只标记不落内容 → 2 条红。
  **2026-12-02 修掉一处字节保真缺陷**：冲突记录存的是**整份分片原始字节**，
  但 `SyncConflictResolver.parseShardBody` 原先解析成 `JsonObject` 再 `toString()` 重序列化，
  把桌面编的 `\u003c` / `\u003e` / `\u0026` 还原成裸字符——payload 字节一变，
  「采用远端」后写下的 `base_fingerprint` 就与桌面不同，下一轮拉取会重复处理同一份内容。
  改成复用 `SyncShardProtocol.extractPayloadBytes` 从原始字节里切出 payload 子串。
  用例先红后绿：期望原始 payload 指纹 `b06e38…`、实际重序列化指纹 `d46f70…`，修完两者一致。
  面板本体在 `:app`（`NoteConflictPanel`），`shared-ui` 只提供 `conflictPanel` 插槽——
  与 `syncPanel` 同一做法，避免让只依赖 `:domain` 的界面层反过来依赖 `:shared-data`。
  面板**同时显示两份内容**：只显示「有冲突」而不显示两边各是什么，用户没法判断该留哪份。
  **2026-12-02 去掉界面里的手写 JSON 提取器**：面板原先在 `:app` 里自己写了
  一个从冲突原始字节里抠出 `title` / `bodyMd` 的提取器——零测试，
  且引号、换行、HTML 字符的转义很容易出错。改成**记录冲突时就在数据层把
  两份内容的可展示文本算好**（`localTitle` / `localPreview` / `remoteTitle` /
  `remoteBody` / `remotePreview`），界面只读字符串：解析留在有 kotlinx 的
  `:shared-data`，且可单测（8 条冲突存储用例 + 1 条真实流程断言）。
  退化验证：把展示字段改成不填 → 真实流程那条用例立刻红 1 条。
  顺带修掉一个隐患：「按远端正文合并」原先用的是**截断过的预览**，
  合并结果会缺内容；现在用 `remoteBody` 全文。
  **2026-12-02 修掉两端同源的一处墓碑缺陷**：**编辑一篇仍在回收站的笔记**
  原先会把同步状态里的墓碑抹掉。
  根因是「删除态怎么处置」在两处都用 `nil` 表达，而 `nil` 同时意味着
  「普通写，别动删除态」与「恢复，明确清空」——两种相反含义。
  后果很具体：笔记本身仍是删除态（`is_deleted=1`），但推出去的分片不再带 `deletedAt`，
  另一端会把它当成一次普通编辑——**删除永远传不过去**。
  修法：把删除态处置显式化成三态——桌面 `TombstoneUpdate`（`TombstoneKeep` / `TombstoneSet` / `TombstoneClear`），
  安卓 `SyncStateStore.TombstoneUpdate`（`KEEP` / `SET` / `CLEAR`）。
  三条路径各自明确：普通内容编辑 **Keep**（保留现有墓碑）、删除 **Set**（写入删除时间）、
  回收站恢复 **Clear**（明确清空）。
  两侧各一条回归用例（桌面 `TestEditingDeletedNoteKeepsTombstone`、
  安卓 `touchKeepsTombstoneOnOrdinaryEdit`），退化验证都先红后绿。
  附带发现并修掉一处安卓测试的语义漂移：恢复用例原先调无参 `touch` 依赖旧语义「无参=清空」，
  改成三态后它必须显式写 `CLEAR`——这也说明旧 API 的含义本身就不清楚。
  **仍未做**：真机 / 真实 Nextcloud 验收。
- **P3-5.4 平板双栏**：沿用已有能力，不重做。
  **已实现（2026-12-01）**：`NoteWorkspaceScreen` 按**可用宽度**切换，不用设备类别——
  分屏与折叠都会改变宽度。门槛 680dp = 列表窗格 320 + 正文最小 360，与桌面
  `paneLayout.ts` 的 `compactWindowWidth` 同一算法；低于它正文会挤成逐字换行。
  窄窗口保留原来「先列表、后详情」的两屏导航，宽窗口左栏高亮当前打开那篇、
  右栏常驻正文。返回语义集中在工作区里（`listHandlesBack`）：双栏且已选中时
  返回退回列表而不是把整个工作区关掉。
  **把握度的取舍说清楚**：纯按宽度分档，竖屏但达到 680dp 的平板也会进双栏
  （10 寸竖屏约 800dp）。这与 UI_SPEC「允许阅读资料与笔记分屏」一致；
  若要严格按方向分档，需要额外接屏幕方向，本次没做。
  **真机未验收**：列表窗格 320dp 下标题与按钮是否拥挤、编辑态输入框在剩余宽度下的
  表现，都只能靠离屏渲染与编译保证。
- **验收**：Android 侧 `:domain` 与 `:shared-data` 的 JVM 测试（只需 JDK 17）。
  **真机验收另计**：Android 装配层需要 SDK，本机是否具备需先确认。

## 6. P3-6 CLI（P3-6.1 ~ P3-6.2）→ F05 / M06

- **P3-6.1 只读查询**：笔记 / 卡片 / 统计，JSON 输出。
- **P3-6.2 显式授权写入**：默认拒绝，授权后记审计（复用 `mcp_grants`/`mcp_audit` 的模型）。
- **验收**：`TestCLIReadOnlyAgainstFixtureLibrary`（真实库文件，非 mock）；
  `TestCLIWriteDeniedWithoutGrant`。
- **不做**：不做交互式 shell；不做写入的批量脚本。

## 7. 明确不做（汇总，避免各处重复）

- 不做协作（DM7）——属 P4，需服务端形态；
- 不做托管发布站点（DM8）——先做本地导出与单页分享；
- 不做「把 SQLite 文件放网盘」作为多端方案（能力目录 K01 明令排除）；
- 不做 Dropbox/OneDrive/GDrive（各自独立 OAuth 工程）；
- 不做自动三方合并与字段级合并（属 P4 协同）；
- 不做远程擦除设备；
- **不做「在密码学评审出结论前先写 E2EE 同步」**。

## 8. 依赖与交付顺序

```
P3-2.1 适配器契约 ─┬─→ P3-2.2 WebDAV 双向 ─→ P3-1 引擎（明文） ─→ P3-4 设备管理
                   └─→ P3-2.3 S3 / P3-2.4 Nextcloud（可并行）

P3-1 明文跑通 ─→ 【密码学评审 + ADR】 ─→ P3-3 E2EE 同步
P3-5 Android 与 P3-6 CLI 不依赖 P3-1，可并行
```

**先做 P3-2.1 契约的理由**：契约不定，引擎写完就要为三个后端各改一遍。
**先明文后加密的理由**：两层同时上，出问题无法定位。

## 9. 每批的「完成」定义（不写「支持」二字）

| 项 | 可执行的完成定义 |
| --- | --- |
| P3 整批 | 两台设备（macOS + Windows 或 Android）离线各改同一篇的**不同段落**，恢复网络后两边都保留改动，冲突项可见并能人工合并。**当前实测**：同一篇被两端从同一修订改出不同正文时，引擎**不自动合并段落**——两边各自保留本地版本，各生成一条携带对方正文的冲突，由用户人工合并（`TestSyncSameNoteDifferentParagraphsBecomesConflictThroughRealWebDAV` 钉住该行为，2026-12-01） |
| P3-1 | 上述闭环在**明文**下跑通（两台真实机器或一个 httptest 后端 + 两个库实例） |
| P3-2 | 同一套引擎接 WebDAV 与 MinIO 两个后端，只换适配器 |
| P3-3 | 评审 ADR 落地 + 密文上行、换设备能解、口令不落盘三项各有真实用例 |
| P3-4 | 撤销一台设备后它推拉都被拒（有中文错误） |
| P3-5 | Android 能读笔记与块引用；可编辑后与桌面修订语义一致 |
| P3-5.3（过渡） | 断网保存后列表出现待回传提示；导出两份 JSON **成功后**提示消失（`note-offline-outbox.json` 被删）；**不做**自动合并 |
| P3-6 | CLI 查询跑得起来；写入无授权被拒 |

## 10. 真机验收清单（P3 落地后照此执行）

写作体例与 P1 §6A、P2 §10 一致：证据只认界面可见文本、库内可查的行（`sqlite3`）、
文件系统字节；**截图只作辅助**，不得据截图下「成功」结论。

**共同前置**：两台机器各装一份构建，各用**独立库**；第一台建同步目录并写入设备名。

1. **两台离线各改一条**：两台都断网，各改同一篇笔记的**不同段落**；
2. 恢复网络后各同步一次；
3. 期望：两边都保留改动；若同一段落被两边都改，出现冲突条目而不是静默选边；
4. `sqlite3` 查 `sync_state` 该笔记 rev 递增、`sync_conflicts` 有对应行；
5. **墓碑**：一台删除某笔记并同步，另一台同步后该笔记不复活；
6. 到一台的回收站恢复它，同步后另一端墓碑清空、笔记回来；
7. **合并前快照**：同步目录里存在一份能被读回的 `.kfbackup` 快照；
8. **撤销设备**：撤销另一台后，它再同步被拒且给中文原因。

**安卓侧另有单独清单**（不在这 8 条里）。**2026-12-01 更正**：原文写「安卓尚未接入 P3 同步引擎」，
该结论**已过期**——安卓已有 WebDAV 传输、判据、分片协议与推拉编排（P3-5.3），
也有删除/恢复产生的墓碑。但本节第 1–8 条仍然**不能直接套用到安卓**，原因是验收手段不同：
这 8 条靠 `sqlite3` 查 `sync_state` / `sync_conflicts` 表，而安卓**没有数据库**，
同步状态与冲突副本分别是 `store/sync-state.json` 与 `store/sync-conflicts.json`。
拿第 4 条去验安卓会查不到表，误判成「没生效」。
安卓的自动化侧已由 JVM 用例覆盖（`SyncEngineTest` 15 条，含三条墓碑端到端、
两条冲突不中断整批、基线写回；`SyncJudgementParityTest` / `SyncShardProtocolParityTest`
回放桌面黄金向量）。**真机仍未经人点过**：本机无 Android 设备，
这一条与桌面侧的真机验收同样挂着。
安卓 5.3 的过渡路径（断网改 → 列表提示待回传 → 导出成功 → 提示与队列文件消失）仍然有效，
它覆盖的是「同步通道没配好」的情形，与上面的推拉通道并不冲突。

**桌面壳构建（2026-12-01）**：`./tools/build_workbench_go.sh` 在 macOS 本机**成功**，产出
`apps/workbench-go/bin/knowflick`（24 MB，Mach-O arm64）；脚本顺带重新生成 Wails 绑定，
新命令 `ListMcpAudit(generation, limit)` 与 `RestoreMergeSnapshot(generation, snapshotPath)`
在 `apps/workbench/go-preview/bindings` 中**确实存在**（此前只在模拟 invoke 里验证过）。
启动后窗口标题 `KnowFlick`、界面正常渲染（`KnowFlick Workbench 0.9.0-rc2`、
`store/knowflick.db（只读）`、收件箱 0 条）。**这只证明壳能跑起来，不等于任何验收条目通过**——
§10 那 8 条仍需按步骤人工点按钮。本机 `osascript` 无辅助功能权限、无法自动点击，
且实例打开的是**用户真实库**，故不代为操作。

**跑完请把结果写进本节**（哪条通过、哪条失败、失败现象），不要只勾一个「已验收」。
