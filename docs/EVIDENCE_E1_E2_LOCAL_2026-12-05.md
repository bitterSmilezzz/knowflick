# E1 / E2 本机端到端证据（2026-12-05）

> 这份记录只写**本机真跑出来**的东西，以及**它不能替代什么**。
> 计划里的验收门槛没有因为这份记录而放宽：E1 仍缺异构对端与外部密码学评审，E2 仍缺商用端点凭据。

## 为什么要有这份记录

`.scratch/` 不进 Git，另一台机器看不到。跨会话、跨机器的验收结论必须落在仓库里，
而计划文档（[PROJECT_REVIEW](product/PROJECT_REVIEW_2026-12-03.md)）是给「还剩什么没做」看的，
不适合放完整复跑步骤。所以证据与做法单独一份。

## E1 同步加密：`tools/verify_sync_encryption_e2e.sh`

```sh
./tools/verify_sync_encryption_e2e.sh
```

它起一个**独立进程的 WebDAV 服务**（`rclone serve webdav`，只监听 `127.0.0.1` 的随机端口，
盘目录在临时目录里），再跑 `apps/workbench-go/internal/syncback/webdav_sync_e2e_test.go`。

覆盖的四件事：

| # | 判据 | 怎么判 |
| --- | --- | --- |
| 1 | 设置口令前是明文 | 服务端盘上那片能被 `json.Valid` 解析，且含正文原文 |
| 2 | 旧明文**同名就地加密** | `RepushRemote` 回执 `Sealed=1`、`Shards` 仍是原对象名；对象名集合不变 |
| 3 | 之后的新推送也全是密文 | 服务端目录每一片都是信封（`e2ee.IsEnvelope`），且搜不到任何一段正文原文 |
| 4 | 另一库能解密、错口令必须失败 | 错口令报「无法解密」；对口令的独立库应用 2 片并读回最新正文 |

**反向验证**（都已实跑，各自报红）：

- 把新推送改成不加密（模拟「开了口令却明文上行」这类最坏的静默失败）→ `服务端分片 … 不是密文信封`；
- 跳过远端就地加密（传空口令）→ `重加密远端分片需要口令`。

**这条证据不能替代的**（写在这里，防止下一个人把它当成 E1 已验收）：

- 服务端不是 Nextcloud / S3。核对 rclone v1.76.0 源码后确认，它内部同样用 `golang.org/x/net/webdav`；
  所以它证明的是「**独立进程 + 真实 HTTP + 真实文件系统落盘**」，不是异构协议实现。
- 只在本机回环上跑：没有公网、代理、真实证书与真实鉴权。
- 没有跨物理设备（两个库在同一台机器上，各有独立目录与独立凭据文件）。
- 外部密码学评审未安排。

## E2 真实模型端点：`tools/verify_model_endpoint_e2e.py`

```sh
python3 tools/verify_model_endpoint_e2e.py
```

默认打本机回环端点 `http://127.0.0.1:3425/v1`（可用 `KF_MODEL_E2E_BASE_URL` 覆盖）。
脚本先列模型、逐个探测，**优先选能直接返回正文的档**，再跑 Go 侧
`apps/workbench-go/real_model_e2e_test.go`——它走的是项目自己的
`PreviewService.CompleteChat` → `httpx.ChatComplete`，请求体与前端 `domain/aiChat.ts` 同形状。

判据三条：

| # | 判据 | 2026-12-05 实测 |
| --- | --- | --- |
| 1 | 出卡 | 3 张，`details` 均 ≥ 80 字（前端 `cardsFromModelText` 的下限） |
| 2 | 问答引用原文 | 答案含原文的「叶肉」与「维管束鞘」 |
| 3 | 引用逐字落在原文 | 去掉引号后 `strings.Contains(原文, 摘句)` 成立 |

**它能证明到什么程度（2026-12-06 实测）**：脚本跑完会去核对**上游自己的路由日志**，
并打印 `provider=codex status=200`。也就是说请求真的打到了外部服务商，不是本机 mock 出来的假通过。
读不到日志时它打一句「未核对」并**不当成失败**（日志位置因环境而异，不能把环境差异算成产品结论）。

它**仍不能证明**：直连商用端点时的配额、限流与退避（中转层把这些抹掉了）；模型质量（要人读）。

### Open Design / DeepSeek V4.1 Flash（2026-12-08）

```sh
KF_MODEL_E2E_MODEL=opendesign/deepseek-v4.1-flash-eco python3 tools/verify_model_endpoint_e2e.py
```

`KF_MODEL_E2E_MODEL` 指定完整模型名后**只验该模型**；名不在列表里就报错退出，不会静默改用别家
（端点后面挂的是路由组，各家额度分开计费，「碰巧选中一个能用的」证明不了指定那家能用）。

实测：出卡 3 张（`details` 均 ≥ 80 字）、问答命中原文两类细胞、引用逐字落在原文；
Magpie 路由日志 `provider=opendesign status=200`。

**三条判据都可复跑**（2026-12-09 复查确认）：Python 入口只负责探端点与选模型，
真正的判据在 **Go 侧 `TestRealModelEndpointEndToEnd`**（`apps/workbench-go/real_model_e2e_test.go`），
由 `verify_model_endpoint_e2e.py` 用 `go test -run ^TestRealModelEndpointEndToEnd$` 调起：

```
1. 出卡：真实提示词 + 3200 token 预算，解析必须得到至少一张卡；每张 `details` ≥ 80 字
2. 问答：只依据原文回答，答案必须同时含「叶肉」与「维管束鞘」（编造会红）
3. 引用：要求逐字摘一句，结果必须真的出现在原文里（编造来源会红）
```

**这里我犯过一次错，值得记**：复查时只搜了 `tools/*.py` 就写下"这三条没有可复跑的脚本"，
差点把 E2 降级成"不可复跑"。实际判据在后端 Go 用例里——**判断"有没有工具"要看整条调用链，
不能只看自己顺手搜的那一层**。

**实跑发现一个真实缺陷并已修（2026-12-09）**：引用判据原来只给 500 token。
推理档会先把额度花在 `reasoning_content` 上，正文拿到 `finish_reason=length`、`content: null`，
判据就报「引用没有逐字落在原文上」——**这是误诊**：模型没编造，是预算不够。
而 `CompleteChat` 只返回 `string`、看不到 `finish_reason`，判据无法分辨"空"是编造还是截断。

已把引用判据的预算从 500 提到 3200（与出卡同档），并在代码里写明为什么不能靠空字符串判断。
修后实跑：`EXIT=0`、`PASS`，输出为「出卡 3 张（details 均 ≥ 80 字）、问答引用了原文两类细胞、
引用逐字落在原文」。

**稳定性已量化（2026-12-09，连跑三次）**：

| 次 | 退出码 | 结果 |
| --- | --- | --- |
| 1 | `0` | 出卡 4 张，问答与引用均通过 |
| 2 | `0` | 出卡 2 张，问答与引用均通过 |
| 3 | `0` | 出卡 3 张，问答与引用均通过 |

3/3 通过，出卡张数在 2–4 之间波动（属模型正常变化，判据要求 ≥1 张且 `details` ≥ 80 字，
所以都合格）。修之前两次里一次因 500 token 截断失败——**那次失败正是这次修复的依据**。

**仍然不能证明**：不能把 3/3 当成"商用上游稳定"的结论。它证明的是这条判据在当前端点、
当前时段不会因为预算问题误诊；商用端点的限流、退避、跨时段可用性是另一类指标，
需要持续的运行数据，不是三次调用能得到的。

**官方直连的那一半**（同日测）：`https://amr-link.open-design.ai/v1/models` 用同一凭据返回 HTTP 200
（模型名是 `deepseek-v4.1-flash`，与经中转看到的 `-eco` 后缀不同）；但 `/chat/completions` 返回
**HTTP 402 `insufficient_balance`**。所以「中转能跑」与「直连能跑」是**两件不同的事**，不能互相代替。
直连的钱包余额、配额与限流仍待验。

**它仍不能证明**：经中转时看到的配额与限流（被中转层抹掉了）；模型输出质量（要人读）。

**踩到的坑（已写进脚本）**：端点上第一个可用档是推理档，它会把 `max_tokens` 先花在
`reasoning_content` 上，3200 token 的 JSON 到不了最后的 `]`，表现为「模型输出里没有合格卡片」。
那是**档位选型问题，不是代码问题**——所以脚本把带 `reasoning_content` 的档排在纯正文档之后，
**并打印出被排后的名字**（2026-12-09 更正：此前这里写「跳过」，实际实现是「排后」；
两种写法都要求可见，静默排后会让人说不清「这次验的是哪家」）。这条判据已有反向测试：
`tools/test_verify_model_endpoint_e2e.py`（10 条，三次退化各自报红），已接入本机门禁。

**这条证据不能替代的**：商用付费端点的配额、限流与退避；模型输出质量的人工评估。

### 现有分支的 macOS arm64 自动取证（2026-12-09）

```sh
./tools/package_workbench_go.sh --out .scratch/macos-release/candidate-389ccce9
./tools/verify_macos_acceptance.sh --dmg .scratch/macos-release/candidate-389ccce9/KnowFlick-Workbench-0.9.0-rc2-macos-arm64.dmg
```

| 判据 | 实测结果 |
| --- | --- |
| 产物 | 13 MB DMG；`Mach-O 64-bit executable arm64`；`Signature=adhoc`（无证书，与 0.9 口径一致） |
| 安装与签名 | `hdiutil verify` 与 `codesign --verify --deep --strict` 均通过 |
| 隔离首启建库 | `PRAGMA quick_check=ok`、`user_version=1`（写进 `KNOWFLICK_DEBUG_DATA_ROOT`，未碰用户库） |
| 单实例 | 第二实例退出码 0、进程数 1、窗口数 1 |

脚本退出码 **2**（「含跳过项」）：安装/首启/单实例通过；**胶囊窗口可创建性**因本会话读不到菜单栏、
**⌥Space 唤起**因会话不接收注入按键各自 SKIP。两项都必须由人在真键盘上确认——不记失败，也不记通过。

**产物命名要注意**：脚本读 `apps/workbench/package.json` 的版本（当前 `0.9.0-rc2`），
所以这份产物的名字是 rc2 而不是 rc3。发 rc3 前必须先改 `package.json` 与 CHANGELOG，
否则标签与产物名会不一致（`tools/check_release_matrix.py` 只守档位与已发布说明，不守这个版本号）。

同一分支另通过 Go 服务层复跑了首启业务闭环（`tools/verify_firstrun_five_steps.sh`，隔离库）：
导入素材 → 转卡 → 取牌堆 → 评分落库且重放幂等 → 导出可读备份包，退出码 0；
DMG 的 `hdiutil verify` 为 VALID、`SHA256SUMS.txt` 自校验 OK。
**要分清**：这是**本机**产物与其 SHA-256；发布门槛第 3 条要的 GitHub 构建 provenance
只有 tag 触发的 CI 才产得出，本地无论怎么跑都替代不了。

另跑 `./tools/verify_workbench.sh go`，本机 Go 门禁退出 0，包括单测、竞态、构建和桥接类型检查。

**隔离重装（2026-12-09）**：由 `TestZZGenerateRealLibraryForManualCLI` 生成真实 SQLite 测试库。
从同一份 arm64 DMG 拷贝应用、校验签名，用包内二进制读取笔记和卡片。移走首次安装的应用副本，
从 DMG 再拷贝一份到原位置后，两次 `notes`、`cards` 的只读 JSON 输出逐字相同（各 1 条），
SQLite 库的 SHA-256 一致，`PRAGMA integrity_check` 为 `ok`。
该项取证覆盖隔离目录中的包文件替换和库读回，可用 `./tools/verify_macos_acceptance.sh --reinstall-only --dmg <候选安装包路径>` 复跑。
实际 Finder 安装、重装后通过界面打开原库、测验及真人交互仍待验。

### 物理麦克风：已有真机证据（0.9.0-rc1，不是本轮）

这条**不是本轮跑的**，但发布门槛第 6 条要求「各有一项」，所以在这里给它一个落点，免得每次都被当成空白：
0.9.0-rc1 在 MacBook Air 内置麦克风（macOS 27.2）上走完「安装包启动 → 系统授权 → 录制 → 停止 → 保存 →
重启后附件仍在」，音频 opus/48 kHz 单声道、`ffprobe` 可解码，素材行带 `media_path` 与时长，
`PRAGMA integrity_check` 为 ok。详见 [FIRST_VERSION_ACCEPTANCE](FIRST_VERSION_ACCEPTANCE.md)「真实麦克风」条。
**仍未验**：Windows / Linux 的麦克风与权限路径（ADR-0044 下暂缓，不进门槛）。

## 数据升级（2026-12-09）

发布门槛要求「0.1.0 → 0.9 升级不丢库」。此前只有 schema 迁移的单测，从没拿真实老库跑过。
现在有 `tools/verify_library_upgrade.py`：只读拷贝 → 用产品的**可写入口**打开（跑真实迁移）→
逐表比行数 → `quick_check` / 外键 → 源库 SHA-256 未变才算过。

| 项 | 实测 |
| --- | --- |
| 老库（用户真实库副本） | `user_version=0`、49 张表、`materials=3`、`cards=2`、`meta=1` |
| 升级后 | `user_version=1`、79 张表、用户数据表逐表行数一致、`quick_check=ok`、无外键违例 |
| 预期写入 | `meta` 多一条 `note_chunk_revision_verified`（结构标记，非用户数据） |
| 源库 | SHA-256 未变（只改副本） |
| 退化验证 | 升级后删一行卡片 → 立刻报 `cards 行数 2 → 1` 并退出 1 |

**踩到的坑**：第一版用 CLI 的 `notes`（只读命令）打开副本，`user_version` 一直是 0，
看起来像「升级没发生」——其实只读入口本来就不迁移不盖章。验升级**必须用可写入口**。

**它不覆盖**：迁移失败后的回滚、双开竞争（双开见 `verify_wal_crash.py`）。

### 从「已发布版本」升级：这台机器上能跑，而且跑了（2026-12-09）

上面那条的软肋是「手上得先有一份老库」。计划里「0.1.0 → 0.9 升级不丢库」标着「未验」，
理由一直是**本机没有那些版本的安装包**——这个理由站不住：Release 页上就有。

`tools/verify_published_upgrade.py` 把缺的那一步补上，而且刻意用**老版本自己的二进制**建库：
表结构由那个产物决定，不是我照文档仿出来的。

| 步 | 实测（`workbench-v0.1.0` → 当前产物 `0.9.0-rc2` 的二进制） |
| --- | --- |
| 已发布产物 | `KnowFlick-Workbench-0.1.0-macos-arm64.dmg`，10,638,646 字节，SHA-256 `31b007127c7636b6…`，`lipo` 确认 arm64 |
| 用它的二进制建库 | `user_version=0`、**45 张表**（这个版本真实的结构） |
| 按该结构写入内容 | `notes=3`、`materials=2`、`cards=2`、`review_events=1`、`note_revisions=1` |
| 用当前源码的可写入口迁移 | `user_version` 0 → 1，45 → **75 张表**，`quick_check=ok`，无外键违例。原日志的「CLI 读到 2 篇笔记」实际统计了分页对象的字段，且当时没有调用指定二进制；该读数不能用作 CLI 证据。 |
| 逐字比对 | `notes`/`materials`/`cards`/`review_events`/`note_revisions` **全部逐字一致** |
| 源库 | SHA-256 未变（升级只发生在拷贝上） |

**这条路径上修掉的两个真问题**：

1. **「行数一致」不等于「内容没坏」**。第一版只比行数，而迁移完全可能保留行数、改掉字段
   （时间戳归一化、JSON 重排、默认值回填）。补逐字比对时又踩到第二层：第一版手写了一份要比的列清单，
   **漏了 `cards.interval_days`**——把复习间隔改掉一格，比对照样报「一致」。现在列不写死，
   取升级前后表结构的**交集**：迁移会预期地加列，老库原有的每一列都必须原样还在。
   反向测试 `tools/test_verify_library_upgrade.py`（9 条）里有一条专门钉住这次漏检。
2. **不要用外层的东西猜内层的结果**。内层工具只在**自己的**临时副本上升级，
   外层读原库判断「版本推进了没有」必然是 `0 → 0`，第一次跑就误报了一次红。
   改成内层输出 JSON（`--json-out`），外层读它——判据只能来自真正发生过升级的那份库。

**它不覆盖**：`--from-tag` 以外的历史版本；不经过 GUI 点击（建库与迁移走二进制自身的
首启与 `OpenForWrite`，但没有人点过界面）。

### 退路：发布说明那句「装回上一版即可」其实有前提（2026-12-09 实测）

发布说明承诺「回滚：卸载当前版本、装回上一版即可」。实测三条：

| 检查 | 实测 |
| --- | --- |
| 装回 `0.9.0-rc2` 打开**升级后**的库 | 能开；它没有版本守卫（`rc2` 里没有 `schema_version.go`） |
| 当前产物打开 `user_version=9` 的库 | **明确拒绝**：「资料库由更新版本的应用创建（结构版本 9，本程序支持到 1），请升级后再打开」；且 `user_version` 仍是 9，**没被降级改写** |
| 升级时是否真的写下快照 | 是：`store/backups/pre-upgrade-<时间戳>.db`，0600，335,872 字节，`user_version` 与升级前一致 |

所以「装回旧版」这条腿**在升级之后就断了**（新库拒绝旧版，这是设计不是缺陷），
真正可用的退路是那份升级前字节快照。`tools/verify_upgrade_rollback.py` 把它演练一遍：
老库 → 升级（写出快照）→ 把快照放回原位 → 能再次打开、可见笔记数与升级前一致。
实测读到 2 条可见笔记（第 3 条是故意写入的软删条目，回退后**仍是软删**，没被丢掉）。

退化验证：拿一个`user_version=1`（不需要迁移）的库跑同一套流程，立刻报
「升级时没有写出升级前快照——退路不存在，这条承诺不成立」并退出 1。

安装指南的回滚一节已按实测改写。**但发布说明草稿的顶部摘要当时并没有改**——
它仍写着「回滚：卸载当前版本、装回上一版即可」，与同一份草稿引用的指南自相矛盾，
而读者最先看到的就是摘要。2026-12-09 复查时才发现并改掉：现在摘要直接写明
「装回上一版打不开新库」以及真正可用的退路是升级前快照。
**教训**：正文改对不等于承诺改对——要按读者实际阅读顺序（先摘要后细节）检查。

## 包内许可文件的内容核实（2026-12-09，不止"非空"）

`verify_macos_acceptance.sh` 对许可只断言「`Resources/KnowFlick-Licenses.txt` 非空」。
这次把内容也核了一遍：

| 项 | 实测 |
| --- | --- |
| 大小 | 357,109 字节 |
| 行数 | 7,302 行 |
| 分段数 | **149 段**（每段一个组件，`=== <组件> <版本> / LICENSE ===`） |
| 关键依赖 | Go、Wails v3.1.0、golang.org/x/crypto v0.57.0、google/uuid v1.6.0 等，**都带版本号** |

所以「许可随包」这条不只是有个文件——它列全了实际链接进二进制的 Go 依赖及其版本。

**仍然不能证明什么**：不证明每个组件的许可文本与实际使用方式相符（那要法务读）；
不覆盖前端 npm 依赖的许可（本文件主要收 Go 侧）；不覆盖图标与底图的美术来源——
那一项在 [第三方组件与许可](https://github.com/bitterSmilezzz/knowflick/blob/workbench/p3-multidevice/THIRD_PARTY_NOTICES.md)
（**仓库根目录**，不在 `docs/`）里仍标为"来源与授权记录缺失，项目所有者确认前不按 MIT 再许可"。

## go 分片的守卫数量与开销（2026-12-09 实测）

go 分片现在有 10 道守备代码的检查。有人可能担心"守卫太多会拖慢门禁"，实测各道耗时：

| 守卫 | 耗时 |
| --- | --- |
| `check_gate_scopes` | 0.01s |
| `check_go_guard_coverage` | 0.02s |
| `check_command_parity` | 0.02s |
| `check_source_pollution` | 0.05s |
| `check_user_facing_content` | 0.05s |

合计约 **0.15 秒**，而同一分片里的 `go test ./...` 要几分钟——守卫的开销可以忽略。
**结论：不该因为"怕慢"而把守卫挪出分片**；真正的成本在 Go 编译与测试，不在静态检查。

## 隔离重装：2026-12-09 实跑 PASS（`EXIT=0`）

发布门槛第 4 条要求走完「卸载 / 重装」。自动化能覆盖的那一半，这次实跑了一遍：

```
./tools/verify_macos_acceptance.sh --reinstall-only --dmg <候选 DMG>
→ PASS：隔离目录重装前后笔记、卡片与数据库哈希一致，integrity_check=ok
```

它做的序列是：拷包 → 用安装包内的 CLI 读回真实库 → 移走包 → 再拷回 → 再读，
比对了 JSON 与库的 SHA-256。

**它不能证明什么**（与真人验收单第 7 节对应）：
- 不覆盖「经 Finder 安装」这一段（自动化是直接拷 `.app`）；
- 不覆盖「由界面打开原库」——那条只能真人点；
- 不覆盖真正的卸载（删除 `/Applications` 里那份、清 LaunchServices 记录）。

所以这一项的状态仍是「自动化覆盖了一半，另一半需真人」。

## 本机完整 web 门禁：EXIT=0（2026-12-09，含本轮全部新增守卫）

在这几轮加了大量守卫与测试之后，完整跑一遍 web 分片（不是子集）：

```
./tools/verify_workbench.sh web   →  Command exited with code 0
失败行（FAIL / Traceback）：0
```

覆盖的包括本轮新增的：剪藏不带 Cookie、发布说明可选中、说明三段、分片归属（含 4 条测试）、
无遥测与验收索引的反向测试，以及既有的文档/契约/职责/设计令牌等。

**它不能证明什么**：web 分片不含浏览器冒烟与 Go 单测——那两项在 `all` 分片或云端
job 里；本机这次只跑了 web，所以"本机绿"不等于"全部绿"。

## 两条 workflow 的并发组互不影响（2026-12-09 核对）

`workbench.yml` 与 `workbench-release.yml` 的 concurrency 都写成
`group: ${{ github.workflow }}-${{ github.ref }}`，组键里含 **workflow 名**，
所以它们是两个不同的组——**同时跑一轮发布演练与一轮门禁不会互相取消**。本轮实测如此
（`48164401609` 发布演练与 `48166796844` 门禁并行，互不干扰）。

差别在取消策略：

| workflow | `cancel-in-progress` | 含义 |
| --- | --- | --- |
| `workbench.yml` | `true` | **同一 workflow 同一 ref** 后一轮会取消前一轮——这条坑我踩过两次，现在由 `dispatch_workbench.py` 预检拦住 |
| `workbench-release.yml` | `false` | 发布过程不允许被后来者打断 |

**它不能证明什么**：不证明不同 ref 之间互不影响（组键含 ref，不同 ref 本来就是不同组）；
也不证明 GitHub 侧的并行额度足够——那是账号级限制，不是仓库配置。

## 隐私文档那几条「靠默认行为」的承诺，逐条核对（2026-12-09）

`PRIVACY.md` 的「什么时候会联网」是一份很具体的清单。逐条对着代码核过：

| 文档说 | 代码实际 | 结论 |
| --- | --- | --- |
| 硬编码域名只有 `api.github.com` / `raw.githubusercontent.com` / `api.bilibili.com` / `huggingface.co` | 扫描生产代码，正是这四个，无多余 | **一致** |
| 剪藏「只发 GET」 | `fetchraw.go` 只有 `http.MethodGet`（唯一一处 NewRequest） | **一致** |
| 剪藏「不带 Cookie」 | 全仓无 `CookieJar` / `Jar:` 字段 | **一致**，但**靠默认行为**——已加 `check_no_cookie_jar.py` |
| 「HTTP 只允许本机回环」 | `ValidateURL` 只放行 https 或回环 http，且拒绝带凭据的地址 | **一致**，且**比重定向更严** |
| 回环判定与三端同口径 | `isLoopbackHost` 只认 `localhost` / `127.0.0.1` / `::1`，`::ffff:127.0.0.1` 不算 | 由 `check_loopback_parity.mjs` 守着 |

**重定向的 URL 策略与跳数**：桌面抓取剪藏时，每一跳都重新调用 `ValidateURL`。原来的 `len(via) >= 5` 把初始请求计入上限，实际只跟随 4 跳。修正后允许第 5 跳，第 6 跳返回「跳转次数过多」。本地 HTTP 夹具覆盖了这个边界、最终地址和跳转地址的协议检查。

```go
client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
    if len(via) > 5 { return errors.New("跳转次数过多") }
    if _, err := ValidateURL(req.URL.String()); err != nil { return err }
    return nil
}
```

从实现可以确认，初始请求与跳转目标使用同一套 URL 策略。非回环 HTTP 的判定由 `ValidateURL` 单测覆盖，
跳转时重新检查协议由回环夹具覆盖。真实网页经外网抓取并解析入库仍需单独验收。

**仍然不能证明什么**：没有运行时抓包；「不发 Cookie」靠的是静态扫描加默认行为，
显式 `Header.Set("Cookie", ...)` 这种写法扫不到（但在代码评审里一眼可见）。

## 单实例独立入口：2026-12-09 实跑 PASS（`EXIT=0`）

`tools/verify_single_instance_macos.sh` 单独跑一次：

```
PASS：第二个实例已退出（退出码 0），只剩 1 个 KnowFlick 进程
```

这条与 `verify_macos_acceptance.sh` 里的单实例检查**不是重复**：前者组装最小 `.app` 单独验锁，
后者在完整安装包里验「第二实例退出 + 窗口数 ≥ 1」。两条都过，说明锁在两种装配下都成立。

**它不能证明什么**：不证明窗口被前置（macOS 14+ 弃用了强制激活，自动化里 frontmost 不保证切换）。

## OCR：引擎在本机可用，但小字号准确率有限（2026-12-09 实测）

`internal/library/ocr.go` 的图片导入依赖**系统 Vision**（`exec.LookPath("swift")` 找不到就返回
`ErrEngineMissing`，功能降级而不是崩溃）。这条路径此前**只有单元测试**
（`TestEmbeddedScriptsAreNotEmpty`、`TestParseLinesKeepsConfidenceAndText`），
没有拿真实图片跑过一次。

本机实测（`swift 6.4.2`，`VNRecognizeTextRequest`，`zh-Hans` + `accurate`）：

| 项 | 结果 |
| --- | --- |
| 引擎是否存在 | **是**（`/usr/bin/swift` 存在，Vision 可用） |
| 识别一张合成图（原文 `KnowFlick OCR 验收 2026`） | 得到 `KnovFlick OeR5 2026`——**部分字符错认** |

**这说明什么**：引擎能跑、能出文字，本机不是"降级到 ErrEngineMissing"的状态；
但 12px 级的小字在合成图上就会把 `w` 读成 `v`、`C` 读成 `e`、中文「验收」整个丢掉。
所以**不能拿"OCR 有实现"当成"图片里的文字能被可靠提取"**。

**它不能证明什么**：没有验真实文档照片、扫描件、倾斜/低对比度图片，也没有验
产品把识别结果并入笔记与检索的那段链路（`library/ocr.go` 落库部分只被单元测试覆盖）。
要验这条，需要真人拿一份实际扫描件走一遍导入。

## 安装验收的 `EXIT=2` 是"通过但有跳过"，不是失败（2026-12-09 实跑）

修完护栏之后，安装验收在本机第一次真正跑起来（同一份候选 DMG）：

| 检查 | 结果 |
| --- | --- |
| 品牌与随包许可 | `ok app 名、二进制名、CFBundleName 一致，许可正文随包，无 preview 残留` |
| 隔离首启建库 | `ok 资料库 quick_check=ok，user_version=1` |
| 单实例 | `ok 第二实例退出码 0，进程数 1，窗口数 1` |
| 胶囊窗口可创建性 | SKIP（AX 读不到菜单栏） |
| 跨应用 ⌥Space 唤起 | SKIP（会话不接收注入的全局快捷键） |

**退出码是 2，不是 0，也不是 1**——脚本的语义是 `0=全通过 / 1=有失败 / 2=通过但含跳过`。
只看 "EXIT≠0" 就记成失败会得出相反结论；反过来只看 "PASS" 两字就记成全部通过，
也会把两个 SKIP 项当成验过了。两项跳过都必须由真人补：

- 胶囊窗口可创建性：要 AX 覆盖菜单栏（本会话拿不到）；
- ⌥Space 跨应用唤起：要真键盘（`cmd+space` 在本会话唤不出 Spotlight，
  这是环境限制而非应用缺陷）。

## 护栏修对了、但判据太严：一次自己造成的误伤（2026-12-09）

上一轮我把验收护栏从"只看 notes"改成"数 notes|materials|cards"，本机读到 `0|3|2` 就拒绝继续，
理由是"这台机器上有真实内容"。

**这次它挡住了本来该跑的验收**：`verify_macos_acceptance.sh` 全程用
`KNOWFLICK_DEBUG_DATA_ROOT=${TMP}/data` 启动，**从不写用户库**。所以"用户库有内容"
对它根本不构成风险——真正的风险是"漏带隔离参数"，而那条由每个启动点自己保证。

结果是一台有真实数据的机器上，安装验收永远跑不了（实测被挡住一次，`EXIT=1`）。

改成**只提示不拒绝**之后，同一次验收跑通：

```
ok 资料库 quick_check=ok，user_version=1
ok 单实例：第二实例退出码 0，进程数 1，窗口数 1
PASS（含跳过项）
```

**教训**：护栏的判据要针对**风险本身**，而不是针对"看起来危险的信号"。
把"机器上有真实数据"当成危险，等于把隔离做得好的路径也一起禁掉。
判断"该不该拦"要问：这一步**会不会真的写它**。

（这次还有个前置小事故：验收先报"已有 KnowFlick 在运行"——是我上一轮测内存时
留下的残留进程（数据根 `/tmp/kf-rss3`）。确认它是我自己的残留、不是用户实例之后才清掉。）

## 一次跨文档交叉核对：七条门槛与 ADR-0044 的一致性（2026-12-09）

逐条比对 `docs/product/GA_PLAN.md` 的七条门槛与差距表，前六条完全对应。**第 3 条查出问题**：

> 3. **来源可验证**：…并配一页「无签名安装指南」（macOS Gatekeeper、**Windows SmartScreen** 的具体放行步骤）

ADR-0044 已把 Windows 暂缓，安装指南里那一节也标着「0.9.0-rc2 及更早版本；其后暂缓」，
但第 3 条没同步标注——**读起来像 Windows 仍在门槛内**。已改成只涉 macOS 并把 Windows 那半划掉。

**顺带核实的其余几处**（都准确，无需改）：

| 文档 | 写法 | 判断 |
| --- | --- | --- |
| `WINDOWS_ONBOARDING.md:93` | 「Windows / Linux 按 ADR-0044 暂缓，本机仍可出 Windows 可执行文件**做自测**」 | 准确——划清了自测与发布的边界 |
| `PRIVACY.md:13` | 列出三平台数据目录 | 准确——`internal/dataroot` 确实有三条分支 |
| `CONTEXT.md` | 没有"升级前快照"这类词 | **正确**——那是工程细节，领域语言不该收；CONTEXT 里已有的"快照"指统计派生数据，含义不同 |

**这类不一致的特点**：每份文档单独看都没错，只有交叉对照才暴露；而它最容易误导的正是
"新接手的人照着门槛清单去准备 Windows 验收"。

## 实跑 `THIRD_PARTY_NOTICES.md` 的三条复核命令，查出一处错误（2026-12-09）

文档给了三条复核命令，我逐条实跑：

| 命令 | 能跑吗 | 结论 |
| --- | --- | --- |
| `go version -m <二进制>` | **能** | 列出 go1.27.4 与模块表，与包内许可的版本对得上 |
| `GOOS=windows go list -deps -tags production …` | **能** | 输出模块清单（含 go-toast v2.0.3、go-humanize v1.1.0 等） |
| `npm ls --omit=dev --all --parseable` | **能跑，但文档说的是错的** | 见下 |

**错误**：文档写「前端生产依赖（应为 react / react-dom / scheduler **三个**）」，
实测是 **120 个**——除 react 系之外还有 mermaid、chevrotain、iconify、d3 一整串。
已改成实测数字并注明"此前误写成三个"。

**发行物本身没有问题**：包内 `KnowFlick-Licenses.txt` 实际收了 **126 段**，
其中含 react 19.3.0、react-dom 19.3.0、mermaid 12.4.0、@mermaid-js/parser 2.0.0 等——
前端依赖**已被覆盖**。所以这是**纯文档错误**，但危害不小：它让人以为前端没有第三方依赖，
从而漏掉整套许可义务。

**一处我没能核实的（如实写这里）**：npm 报告的 120 个生产包与许可文件的 126 段
**不是一一对应**——126 段里还含 Go 侧模块与 `PATENTS` 文件，而 120 个 npm 包里有些是
间接依赖（可能合并进上游包的许可，未必单独列出）。我没有做到"逐个 npm 包对应到一段许可"，
所以**不能声称"前端依赖 100% 覆盖"**，只能说"主要依赖确实在列"。

## IMAP「只读」承诺：检查设在唯一出口（2026-12-09 核对）

`PRIVACY.md` 写着：客户端只发 `LOGIN` / `EXAMINE` / `UID SEARCH` / `UID FETCH BODY.PEEK[]`，
写类命令（`STORE`/`DELETE`/`EXPUNGE`/`COPY`/`APPEND`/`MOVE` 等）**在协议层被拒绝**——
"导入邮件不会在服务器上标记已读或改动邮箱内容"。

核对结果，这段实现的方式值得记：

```go
var writeOnlyPrefixes = []string{"STORE ", "DELETE ", "EXPUNGE", "COPY ", "APPEND", "MOVE ",
                                 "CREATE ", "RENAME ", "SUBSCRIBE", "UNSUBSCRIBE"}

func (s *Session) Command(command string, allowLiteral bool, now func() time.Time) (Response, error) {
    if err := EnsureReadOnly(command); err != nil {   // ← 唯一入口，最开头
        return Response{}, err
    }
    ...
    io.WriteString(s.raw, tag+" "+command+"\r\n")     // ← 实际写 socket
}
```

**为什么这个设计是对的**：`Session.Command` 是唯一的命令发送出口，`EnsureReadOnly`
在**写 socket 之前**就拦。如果检查散落在各调用点，新增一个写命令就可能绕过它；
放在唯一出口则"绕过"在结构上不可能发生。

**它不能证明什么**：不证明服务端不会因为其他原因改动邮箱（如服务端自身的保留策略）；
不覆盖非 `Command` 路径发出的字节（当前代码里没有这样的路径，但这条靠的是"只有一个出口"
这个结构，不是穷举）。

## 隐私承诺的第二轮抽查：无自动更新器、无账号注册（2026-12-09）

`PRIVACY.md` 里两条"没有做什么"的承诺，这次对着代码核了一遍：

| 承诺 | 检查方式 | 结果 |
| --- | --- | --- |
| 「**没有自动更新器**，新版本从 GitHub Releases 手动下载」 | 搜 Go 与前端代码里的 update/check/latest 类逻辑 | **成立**：后端无更新检查，前端无 `checkUpdate`/`autoUpdate`/`latestVersion` |
| 「**不注册账号**」 | 搜 signup/register/oauth/login-account | **成立**：唯一的 `register` 是 `registerSyncState`（同步基线登记），与账号无关 |

**这类"没有做什么"的承诺最难验**：你不能靠"搜不到"证明它不存在，只能靠"搜了这些关键词、看了这些位置"。
所以这里写清检查范围（Go 全量 + 前端全量），而不是笼统说"确认无此功能"。

**它不能证明什么**：不证明运行时不会联网（那由 `check_no_telemetry` 部分覆盖、
真正的证明需要抓包）；不覆盖依赖库内部的自发请求。

## 注释引用检查：从"工具路径"扩到"方法名"（2026-12-09）

新增 `check_comment_tool_refs.py` 后，顺手抽查了另一类注释引用——**Go 方法名**：

| 注释里写的 | 实际定义 | 结论 |
| --- | --- | --- |
| `library.Open` | `internal/library/library.go:81` | **存在**，准确 |
| `library.OpenForWrite` | `internal/library/write.go:31` | **存在**，准确 |
| `httpx.ChatComplete` | `internal/httpx`（调用点 `chat_service.go:20`） | **存在**，准确 |

**为什么只抽查不自动化**：方法名引用的判据是"这个名字是否存在"，但注释里常写简称
（`Open` 而不是 `library.Library.Open`），自动化匹配会产生大量假红——
这正是前几轮"满屏误报等于没有守卫"的教训。所以这条**只做人工抽查并记录结论**。

**它不能证明什么**：不保证所有注释里的方法名都准确（只抽查了 3 处高频引用）；
不判断注释描述的行为是否仍然正确。

## 类过时位置说明的又一次实例：注释指向已删除的 Rust 层（2026-12-09）

核 `PRIVACY.md` 的联网清单与代码是否一致时，顺带读到 `subscription.ts` 的头注释：

> 真正的网络抓取走宿主已有的 `fetch_clip`（**Rust reqwest**，有 URL 白名单与体积上限）

Rust 壳已随 [ADR-0042](../adr/0042-remove-tauri-rust.md) 整体删除，现在抓取走 **Go 侧 `internal/httpx`**。
注释没跟着改——**新接手的人会去找一个不存在的 Rust 实现**。

已改成指向 Go 侧并注明"Rust reqwest 已随 ADR-0042 删除，这个注释此前没跟着改"。

**这与之前那条 S3 注释的教训同源**：注释提供的"去哪里看"信息会过期，而过期的位置说明
比没有说明更糟——它把人引向不存在的地方。区别是：S3 那条让我**判断错了状态**，
这条只是让人**找错地方**；两者都靠"实际跑一遍 / 实际 grep 一遍"才发现。

**顺带确认的事实**：文档说"前端订阅只拼 URL、真正抓取走宿主"，与代码一致——
`subscription.ts` 里确实只有纯函数与 URL 拼接，没有独立联网（`PRIVACY.md` 那张表是准的）。

## 硬编码计数的一次全量扫描（2026-12-09）

修完"18 vs 20"那次过期计数后，顺手扫了一遍 `docs/` 下所有形如「N 个工具/守卫/项/档」的表述：

| 位置 | 内容 | 是否需要同步 |
| --- | --- | --- |
| `MACOS_RELEASE_GAP_2026-12-09.md:145` | 21 个工具 | **是**——已由 `check_tool_count_claims.py` 守着 |
| `FEATURE_COMPLETION_TRACKER_2026-10-19.md:37` | MCP 暴露 5 个工具 | 否——是历史快照，不是当前声明的计数 |
| `product/ACCEPTANCE_RUN.md:1219` | 1 个项目/目标/画像声明… | 否——是某次验收运行的记录 |
| `product/R4_PROGRESS.md:19` | 备份包编号里的日期数字 | 否——不是计数 |

**结论**：只有一处是"会漂移的声明"，其余都是历史记录或字符串里的数字。所以
`check_tool_count_claims.py` 只盯那一份文档是对的——**把历史快照也纳入同步检查，
会让守卫天天误报**（这也正是前几轮"满屏误报等于没有守卫"的教训）。

## 本机 web 门禁再次全绿（2026-12-09，含平台范围守卫与新覆盖守卫）

```
./tools/verify_workbench.sh web → EXIT=0
FAIL / Traceback：0
'暂缓标注完整' 与 '覆盖完整' 各出现 1 次 —— 两个新守卫都真的执行了
日志 414 行（上一轮 408 行，多了 6 行正是这两个守卫的输出）
```

日志行数的变化本身也是一条弱证据：它说明确实多了东西在跑，而不是"看起来没坏"。

**仍然不覆盖**：浏览器冒烟与 Go 单测（在 `all` 分片或云端 job 里）。

## 守卫接入的完整性：36 道 check_*.py 全部在门禁里（2026-12-09）

用脚本枚举而不是靠印象（这是这轮学到的做法）：

```
tools/check_*.py 共 36 道
未接入门禁的：无（全部已接入）
```

**为什么值得记**：这轮反复出现"某道守卫没在正确的分片里跑"（四次）和"某道守卫没有
可复跑测试"（四道）。"有没有接入"是更基础的一层——写了一道守卫却没接进任何门禁，
它等于不存在，而且在提交记录里看起来"已经做了"。

**它不能证明什么**：不证明每道守卫跑在**正确**的分片（那由 `check_gate_scopes` 与
`check_go_guard_coverage` 守）；不证明每道守卫真的能报红（那要各自的 `test_*.py`）。

## 云端验证的覆盖策略：哪些提交被单独验过（2026-12-09）

这些数字**会随时漂**，所以不写死——给测量基准与重算命令，谁读谁核：

- 提交总数：`git rev-list --count origin/main..HEAD`
- 云端轮次：`gh run list --branch workbench/p3-multidevice --limit 200 --json databaseId` 的行数
- 各类提交数：`git log --format=%s origin/main..HEAD | grep -cE '^(docs|test)'`（`fix|ci` 同理）

2026-12-09 第二次核对（HEAD `f58d50b9`）：提交 444、云端轮次 71、
全分支 `docs`/`test` 类 230、`fix`/`ci` 类 78。
（上一版写的是 409 / 106 / 50 / 84 / 22——那时只统计了本会话的提交，口径不同。）
数字对不上是必然的——**不是每个提交都值得单独跑一轮**。实际策略：

| 提交类型 | 本会话数量 | 是否单独跑云端 |
| --- | --- | --- |
| `docs` / `test`（文档与用例） | 84 | **合并验证**：攒几轮后统一跑一次 |
| `fix` / `ci`（改门禁、改代码） | 22 | **逐个验证**：每个都单独 dispatch 一轮 |

**为什么这样分**：文档改动不会改变可执行行为，但**门禁脚本改动会**——改错一道守卫，
它可能静默失效（这轮已经出现过两次），必须立刻在云端跑一遍。

**它不能证明什么**：不证明"每个中间提交都单独绿过"。被合并验证的那些提交，
严格说只是"在它之后的代码上跑过"——如果某个文档提交引入了不一致，只有后续某轮才会暴露。
对文档类改动这个风险可接受；对代码类不行，所以代码改动一律单验。



我一度根据 `/tmp/web2.log`（289 行）判断 `check_human_gap_coverage` 没在 web 分片执行，
还准备把它写成"守卫没执行"的缺陷记录。

**实际那次日志是更早一轮后台运行留下的旧文件**——我拿旧日志判断新代码。

重新完整跑 web 分片（当次新日志 408 行）：

```
EXIT=0
FAIL / Traceback：0
'覆盖完整：真人单 7 节，差距表都提到了' 出现 1 次 —— 守卫确实执行了
```

**教训与「别用文件 mtime 判断内容变没变」同源**：判断结果要看**当次运行**产生的日志，
不要沿用旧文件。这次差点把一个正常工作的守卫记成坏的。

## E1 三条真实链路：2026-12-09 逐个实跑（不是看注释）

上一轮我因为一句过期注释误判了 S3 PUT 的状态。这一轮把 E1 的三条链路**逐个真跑**，
用输出而不是文档描述来判断：

| 链路 | 实际输出 |
| --- | --- |
| S3 预签名（GET + PUT） | `真实 S3 下载成功：13 字节`；`篡改链接被拒且错误可操作`；`真实预签名 PUT 上传并读回成功：20 字节` |
| WebDAV / Nextcloud 风格前缀 | `上传 2 片、列举解出 2 个名字（含空格）、读回成功` |
| 同步加密跨进程 | `进程 B：从磁盘读回口令，解密应用 2 个分片并读回最新正文` |

三条都是**真实服务端**（`rclone serve s3` 会真校验 SigV4、`rclone serve webdav` 是真 WebDAV），
不是 `httptest` 替身。

**仍然不能证明什么**：这三条都跑在 rclone 提供的兼容服务上，**不是真实的 Nextcloud / S3 产品**；
跨物理设备、真实网络抖动、服务端配额与限流都没覆盖；也没有外部密码学评审。
所以 E1 的状态仍是「有真实协议的锚点，但没有异构的真实产品」。

## 发布来源可验证性：三个版本，三种结论（2026-12-09）

WP11 的门槛写着「attestation 验证命令成功」，但发布 workflow 里**没有任何一步在发布之后
真的跑过这条命令**。补上 `tools/verify_release_provenance.py` 之后，第一次跑就把话说清楚了：

| Release | 产物完整性（SHA-256 对得上 Release 的 digest） | 来源（`gh attestation verify`） |
| --- | --- | --- |
| `workbench-v0.1.0` | **一致** | **不可验证**（HTTP 404，那个版本没产生 provenance） |
| `workbench-v0.9.0-rc1` | 一致 | 可验证 |
| `workbench-v0.9.0-rc2` | 一致 | 可验证 |

**这两列必须分开读**，而且我中途读错过一次：先按「Release 有没有 attestation」去查，
三个都显示有，就写进了安装指南说「0.1.0 也能验证」；改成真的跑 `gh attestation verify`
才发现 0.1.0 返回 404——查询接口能查到 bundle，不等于 verify 能通过。
安装指南已改回准确说法（`docs/INSTALL_UNSIGNED.md`）：链路上的分界是 0.9 第一批，
不是 0.1.0；对 0.1.0 只能说「没有可验证的来源」，不能说「产物有问题」（它的字节没问题）。

工具的判据也按这个分：历史版本验不通**不报红**（追溯不了），但必须点名；
只有 `--require` 指定的版本（发布流程里就是刚发的那个）两项都必须过。
退化验证：`--require workbench-v0.1.0` 立刻报「是本次必须可验证的版本，但 provenance 验不通」并退出 1。

**它不覆盖**：Windows / Linux 产物（ADR-0044 下暂缓）；attestation 之外的双重签名或公证。

## 无签名安装指南：那两步终于被执行过一次（2026-12-09）

WP11 的验收写着「新用户照指南三步内装好」，而指南的核心主张是两句：
**未公证的包会被 Gatekeeper 拦下**、**右键打开或 `xattr -dr com.apple.quarantine` 之后能正常启动**。
这两句此前从没被执行过——之前装的是 `curl` 下载的包，**不带隔离属性**，
所以「会被拦下」这一步根本没发生，等于没验。

`tools/verify_unsigned_install.py` 把缺的那步补上，并且刻意把两件事分开：

| 检查 | 实测（`workbench-v0.9.0-rc2` 的 DMG） |
| --- | --- |
| 打上浏览器下载的隔离属性（`0081;…;Safari;`） | 成功；此时 `spctl --assess` 判 **rejected** |
| 指南第 3 条 `xattr -dr com.apple.quarantine` | 属性被清掉（`No such xattr`） |
| 清掉之后再判 `spctl` | **仍然 rejected** |
| 清掉之后**真的启动一次** | 成功，建出资料库 335,872 字节 |

**关键区分**：`spctl` 看的是**代码签名与公证**（本仓 ad-hoc 签名必然 rejected），
而真正决定能不能启动的是**隔离属性**（只有浏览器下载才带）。
清掉隔离属性后 spctl 依旧 rejected，应用却正常建库——把这两者混成一句
「验不过就是装不上」，会让用户以为指南里的办法没用，恰好是反的。

退化验证：给一个 `exit 1` 的假 app 跑同一套流程，工具立刻报
「清掉隔离属性后仍然没能启动」并退出 1——不是靠把检查写死成失败。

**它不覆盖**：右键「打开」与「系统设置 → 仍要打开」两条 GUI 路径
（要真人点系统弹窗，自动化拿不到）。三条里只有 `xattr` 那条可自动化，所以这里只验它。

## E3 macOS arm64：自动取证能覆盖到哪

两个脚本分别管「安装/首启」与「首启五步业务闭环」，都只认 AX 树、文件系统、数据库三种证据。

### `tools/verify_macos_acceptance.sh`

```sh
./tools/verify_macos_acceptance.sh --dmg dist/workbench/KnowFlick-Workbench-0.9.0-rc2-macos-arm64.dmg
```

2026-12-05 实跑结果（DMG 由 `tools/package_workbench_go.sh` 从 `a7b066c6` 现场构建）：

| 项 | 判据 | 结果 |
| --- | --- | --- |
| 安装 | `hdiutil verify` + `codesign --verify --deep --strict` + 二进制 `file` 为 arm64 | 通过 |
| 首启建库 | 隔离数据目录里出现 `store/knowflick.db`，`PRAGMA quick_check=ok`，`user_version>=1` | 通过（user_version=1） |
| 单实例 | 第二个实例退出码 0、进程数 1、**且 AX 树里窗口数 ≥ 1** | 通过（窗口数 1） |
| 跨应用 ⌥Space 唤起 | 前台换成别的 App 后发真按键，AX 树里出现「快速捕捉」 | **SKIP（环境限制）** |

⌥Space 为什么是 SKIP 而不是 FAIL：这台机器上连 **⌘Space 都唤不出 Spotlight**——当前会话不接收注入的
全局快捷键事件。先把环境限制记成产品缺陷是本仓明确要避免的一类误判，所以脚本先做一次系统级自检，
自检不过就记 SKIP 并说明「必须真人确认一次」。**不要把这行读成「已经验过」。**

排查过程留档（都不成立，不要重复踩）：包装自身的快捷键注册在启动时成功（主进程日志里没有
「全局快捷键未注册」）；菜单栏读不到是 AX 权限只覆盖窗口不解；`cliclick` 的 `kp:` 不接受
「修饰键+键」组合（实测 `Invalid key "alt"`），且 `System Events` 能读前台却注入不了按键。

### `tools/verify_firstrun_five_steps.sh`

```sh
./tools/verify_firstrun_five_steps.sh
```

走真实服务层，不做 mock：`CaptureMaterial` → `ConvertMaterialToCard` → `LoadReviewDeck` →
`RecordReview` → `saveSystemBackup`。2026-12-05 实跑：素材落库、转卡成功、牌堆取到该卡且正文继承素材、
评分写入复习历史且**同一事件重放幂等**、卡片 `reviewCount` 由 0 推进到 1、备份包为可读 zip 且含清单条目。

**三条反向探针**（各自报红后才算这条验收成立）：不落评分 → 红；卡片正文不继承素材 → 红；备份写成非 zip → 红。

> 其中一条探针抓到过**假断言**：原写法 `if reviewCount < 1`，把上界放宽成 `< 0` 仍然绿，
> 说明它分辨不出「状态没推进」。已改成双向判等（前 0 → 后 1）。反向探针的价值就在这里。

它**不覆盖**：通知横幅是否真的出现在通知中心、Finder 物理拖拽、VoiceOver 朗读、标点挤压眼判。

## 本机门禁的一个环境坑：共享的 Vite 优化缓存

这台机器上有一个**跑了两天的 dev server**（launchd 拉起，`vite --port 1425`）也指向
`apps/workbench`。它和门禁自带的 Vite 共用同一份 `node_modules/.vite` 优化缓存，
两边会互相清，表现为多套冒烟同时报：

```
Failed to fetch dynamically imported module: http://localhost:1420/node_modules/.vite/deps/react.js
```

**这不是产品缺陷**。注意两点，别重复踩：

1. 缓存位置是**契约**——有 3 套冒烟（`goal_scope_smoke` / `notes_editor_smoke` /
   `settings_plugins_smoke`，共 15 处）直接 `import('/node_modules/.vite/deps/react.js')`。
   所以**不能**把缓存目录挪到别处（试过 `--cacheDir`，Vite 8 没这个参数；
   改成 `vite.config.ts` 读环境变量后，那 3 套反而全红——因为路径没了）。
2. 正确做法是门禁**启动前清空** `node_modules/.vite`，让本轮自己重建。
   已写进 `tools/verify_workbench.sh` 的 `start_ui_server`。

单独复跑那 3 套验证过：清空后全绿（`goal_scope` / `settings_plugins` 完成，
`notes_editor` 228 项通过）。

## E1 异构服务端：终于能抓出「偏向 x/net」的解析缺陷（2026-12-06）

此前 E1 只有一个服务端（rclone），而核对源码后确认它内部同样是 `golang.org/x/net/webdav`——
**它能证明「独立进程 + 真实盘」，证明不了「换个实现也能读」**。这个缺口已补上：

装 **wsgidav 4.4.1**（`x/net/webdav` 谱系之外的实现）到隔离 venv，由脚本拉起：

```sh
python3 -m venv .scratch/review/wsgidav-venv
./.scratch/review/wsgidav-venv/bin/pip install wsgidav cheroot
./tools/verify_sync_encryption_e2e.sh --both      # wsgidav + rclone 都跑
```

它与 rclone 的真实差异（不是「换了个端口」）：

| 维度 | wsgidav | rclone (x/net/webdav) |
| --- | --- | --- |
| 命名空间前缀 | `ns0:multistatus`（自动生成） | `D:` |
| 额外字段 | `quota-used-bytes` / `quota-available-bytes` / `creationdate` | 无 |
| 鉴权 | 默认强制 Basic（脚本注入 alice/s3cret） | 无 |
| 目录自身 href | `/` | `/dav/` |

2026-12-06 实跑：**两种服务端都命中全部判据**（旧明文同名加密、新推送全为密文、
服务端搜不到正文、另一库解密、错口令明确失败）。

### 这条异构覆盖不是摆样子：`tools/probe_heterogeneous_coverage.sh`

反向探针已从「文档里的一次人工实验」变成**可复跑脚本**。它把 `parsePropfind` 临时改成只认
字面量 `D:multistatus`，跑两个服务端，期望 **wsgidav 红、rclone 绿**；两者都绿就报红——那说明
异构覆盖抓不住偏 x/net 的缺陷。脚本退出时会自动还原源码（已实测还原后无残留、E1 仍通过）。

为什么不做成常驻门禁：它要改生产源码再还原，不适合塞进每次提交的门禁。
**改过 `parsePropfind` 的解析方式后手动跑一次。**

原来的手工实验记录：

把 `parsePropfind` 改成**只认字面量 `D:multistatus`**（很多手写解析器/正则就是这么写的）：

- wsgidav → **红**（`PROBE：只认 D: 前缀`）
- rclone → **绿**（它本来就发 `D:`）

也就是说：**只有异构服务端才抓得住这类缺陷**，rclone 那一路永远抓不到。
同时记一个反例，避免下次误判——把解析器改成「`xml.Unmarshal` 后额外检查有没有 `D:` 前缀」
**不会红**：Go 的 `encoding/xml` 按本地名匹配、忽略前缀，那种写法其实不构成缺陷。
要构造真缺陷，就得让它依赖前缀字面量。

### 仍未覆盖

- Nextcloud / S3 的**真实产品行为**（重定向、`/remote.php/dav/` 前缀、真实证书链）；
- 公网与真实 TLS；外部密码学评审。

### 跨进程解密：最接近「另一台设备」的那条（2026-12-06 新增）

`tools/verify_sync_encryption_crossproc.sh` 把推送端与拉取端拆成**两个独立的 `go test` 进程**：

| 进程 | 做什么 |
| --- | --- |
| A | 建库 → 写口令 → 写笔记 → 改一版 → **加密**推送 2 个分片 |
| B | **现建空库**（模拟刚装好应用的新设备）→ 从环境变量拿到同一个口令并落盘 → **从磁盘读回**口令 → 解密拉取 → 读回最新正文 |

与同进程那条的区别：两条之间没有共享任何内存，密钥要重新派生、凭据要从磁盘读回。
2026-12-06 在 wsgidav（异构 + Basic 认证）上实跑通过。

**反向探针**：把进程 B 的拉取口令换成错的 → 明确报
「无法解密远端同步分片：口令可能与此前不一致」，退出码 1。已还原后复跑通过。

仍未覆盖：真实 Nextcloud / S3 的产品行为、真实网络与证书、外部密码学评审。

## 发布链路：演练跑通，并逮到一个真实阻断（2026-12-06）

`workbench-release.yml` 的 `release` job 平时只在打 tag 时跑，所以「`fetch-depth: 0` 的修复对不对」
一直拿不到云端证据。这个洞可以用**演练模式**补：`workflow_dispatch` 带 `tag` 输入时只组装不发布
（上传那一步有 `startsWith(refs/tags/workbench-v)` 保护）。

```sh
gh workflow run 'Workbench Release (Go)' --ref workbench/p3-multidevice -f tag=workbench-v0.9.0-rc2
```

| 轮次 | 提交 | 结果 |
| --- | --- | --- |
| 第一次 | `e09cafd5` | **失败**：`./tools/assemble_workbench_release.sh: Permission denied`（126） |
| 第二次 | `565ad9dd` | 两个 job 全绿 |

第一次的失败是**真问题**，不是演练姿势不对：`assemble_workbench_release.sh` 在 git 里是 `100644`，
而 workflow 用 `./` 直接调用。意味着**真打 tag 时一定挂**，而且平时永远发现不了——
它只在 tag 上跑。修法 `git update-index --chmod=+x`，并加 `tools/check_workflow_exec_bits.py`：
扫所有 workflow 里以 `./` 直接调用的 `.sh`，要求 git 模式是 `100755`（反向探针：降成 100644 → 报红并点名）。

第二次演练的具体证据：

- `release` job 在 `fetch-depth: 0` 的检出上跑通 `check_release_matrix.py`，**拿到全部 3 个发布 tag**，
  没触发「缺 tag 报错」那支；
- 组装与 SHA256SUMS 都过（`✓ 组装完成：out`）；
- 演练前后 **tag 仍是 6 条、Release 仍是 3 个**，没有新增。

仍未有证据的：真正的 tag 推送触发出 Release 附件与 provenance 那一段——那需要真的发一次版。

## E1 的另一条腿：S3 预签名适配器有了真实锚点（2026-12-06）

该适配器的注释里写着「本仓本机没有 S3/MinIO 端点，手写 SigV4 无从复算」，
所以它一直只用 `httptest` 替身测——**验的是我们对预签名的理解，不是真实 S3 会怎么响应**。

`rclone serve s3` 提供了这个外部锚点，而且它会**真的校验 SigV4**（实测三态）：

| 请求 | 结果 |
| --- | --- |
| 带签名 GET | **200**，拿到内容 |
| 不带签名 GET | **403** |
| 篡改签名 | **403** |
| PUT 到预签名 GET 链接 | **403**（签名覆盖 HTTP 方法） |

`tools/verify_s3_presigned.sh` + `s3_presigned_e2e_test.go` 在真实服务上验了三条：
预签名 URL 能取回字节、没登记的对象返回 `ErrNotFound`（正常业务态）、
篡改链接被服务端拒绝且适配器给出「请重新签发」这种可操作的错误。

**更正（2026-12-09，原文错了）**：这里原来写着「`rclone link` 只签发 GET，所以预签名 PUT
那一路仍未验」。**这句话是错的，而且它让我自己误判过一次**——我看到脚本第 3 行那句注释，
就下结论说"Upload 从未在真实服务上验过"。实际跑一遍才发现脚本第 57 行起专门验了 PUT：

```
真实 S3 下载成功：13 字节
篡改链接被拒且错误可操作：…预签名链接已过期或无效，请重新签发后更新配置
真实预签名 PUT 上传并读回成功：20 字节
PASS：S3 预签名适配器在真实 S3 兼容服务上通过（GET 与 PUT 两路）
```

机制是 `tools/presign_s3_url.py`：用标准库实现 SigV4 查询串签名，给 `rclone serve s3`
签发**真实的预签名 PUT**（rclone 会真的校验签名）。所以 PUT 那一路**有真实锚点**，
不是只有 httptest 替身。

**教训**：描述性注释会过期，而过期的注释比没有注释更糟——它会让人（包括写它的我）
据此下错结论。判断"某项验过没有"要看**实际跑什么**，不要看注释怎么说。
脚本头那句"只能验 GET"已同步改成准确说法。

反向探针：把「错误里应含预签名」改成「应含一个不会出现的词」→ 报红；还原后通过。

### 一个会让修复自我撤销的缺陷（2026-12-06，本轮最值得记的一条）

补上 `assemble_workbench_release.sh` 的可执行位之后，我发现**它又变回了 100644**。
逐步定位（每跑一步查一次权限）后确认：

```
check_release_assembly.py       -> -rwxr-xr-x   没变
test_check_release_assembly.py  -> -rw-r--r--   ← 就是这一步
```

原因在反向测试里：它先 `ASSEMBLE.unlink()` 制造「脚本缺失」，再在 `finally` 里用
`write_text()` 恢复内容。而 **`write_text` 只写内容，并按默认权限重建文件**——
可执行位就此丢失。也就是说：**每跑一次这个反向测试，修复就被撤销一次**，
而它正好在门禁里（`verify_workbench.sh` 与 CI 的 web-checks 都会跑）。

修法：恢复内容时一并 `chmod` 还原原来的 `st_mode`。修后实测：

```
before=-rwxr-xr-x
（跑 test_check_release_assembly.py）
after=-rwxr-xr-x      可执行位保住
```

为什么这条值得单独写：它属于「修好了又自己坏掉」那一类——只看单次结果永远是绿的，
只有把「跑之前 / 跑之后」的权限各查一次才看得见。

**预签名 PUT 也补上了（同日）**：`rclone link` 只签 GET，但 rclone 服务端**接受**预签名 PUT。
机器上没有 boto3，所以 `tools/presign_s3_url.py` 用标准库实现 SigV4 查询串签名
（算法公开、逐字节可核对），给 rclone 签出真实的 PUT 链接：

| 验证 | 结果 |
| --- | --- |
| 自签 PUT 被 rclone 接受 | **PUT 200**，文件真的落盘（16 字节） |
| 适配器 `Upload` 用真实 PUT | **成功**，随后读回内容一致（20 字节） |
| 篡改 PUT 签名 | 上传失败并报「预签名链接已过期或权限不足」 |

所以 S3 适配器现在 **GET 与 PUT 两路都有真实锚点**，不再是替身。
（`presign_s3_url.py` 只是**验收工具**：产品仍然只接受用户签好的链接，不自己签名。）

## WebDAV 在真实 Nextcloud 风格前缀下（2026-12-06）

Nextcloud 的地址形如 `/remote.php/dav/files/<user>/KnowFlick%20Sync/`，
而 PROPFIND 响应里的 href **也会带这一整段**。手写 XML 能编出这种样例，
但「服务端到底返回什么前缀」是它自己决定的——所以要用真实服务端验。

`tools/verify_webdav_prefix_e2e.sh` 用 `rclone serve webdav --baseurl` 起一个真会返回前缀的服务端，
并先断言「响应里确实有 `/remote.php/dav/files/alice/KnowFlick%20Sync`」——
前缀没生效就立刻失败，不会退化成「其实在测无前缀」。

2026-12-06 实跑：上传 2 片（其中一个名字含空格）、列举解出 2 个名字、读回成功。
反向探针：把期望数量改成 3 → 报红；还原后通过。

**踩到的坑（已写进脚本）**：`--baseurl` 收的是**未编码**的空格（`KnowFlick Sync`），
而请求 URL 用 `%20`。两边都写 `%20` 会 404——因为 baseurl 被当成字面路径去匹配。

仍未覆盖：真实 Nextcloud 的重定向与证书链。

## 为什么这些脚本不在 CI 里跑

`tools/check_gate_parity.py` 只查一个方向：**CI 直接调用的脚本，本地门禁里也得有**。
这三个是反方向——只能在 macOS 本机跑，所以不进 workflow：

| 脚本 | 不能进 CI 的原因 |
| --- | --- |
| `tools/verify_macos_acceptance.sh` | 要 `hdiutil` / `codesign` / `swiftc` 与真实 GUI 会话；ubuntu runner 上一样都没有 |
| `tools/verify_firstrun_five_steps.sh` | 本身跨平台，但需要 `KF_FIRSTRUN_E2E=1` 的显式开关（默认 skip），进 CI 等于静默少测 |
| `tools/verify_sync_encryption_e2e.sh` | 要真实 WebDAV 服务端（rclone），CI 上没有 |
| `tools/verify_model_endpoint_e2e.py` | 要本机模型端点，CI 上没有凭据 |

所以它们的「通过」只代表**本机这次**，不能写进云端证据；计划里对应的行也都标了「本机已验，缺 X」。

## 云端交叉验证（2026-12-06）

| 提交 | 运行 | 结果 |
| --- | --- | --- |
| `3c98065d` | [47561951557](https://github.com/bitterSmilezzz/knowflick/actions/runs/47561951557) | 前端 / Go 单测 / Go 竞态 / 冒烟 全绿 |
| `16dc0bfd` | [47563707589](https://github.com/bitterSmilezzz/knowflick/actions/runs/47563707589) | 四项再次全绿（异构验收改动之后） |
| `3d052b73` | [47566998575](https://github.com/bitterSmilezzz/knowflick/actions/runs/47566998575) + [文档 47565548010](https://github.com/bitterSmilezzz/knowflick/actions/runs/47565548010) | 四项全绿；文档一致性也绿 |
| `8cc212c0` | [47570098038](https://github.com/bitterSmilezzz/knowflick/actions/runs/47570098038) | 四项全绿（真人验收单与用户数据护栏之后） |
| `423bff27` | [47571193132](https://github.com/bitterSmilezzz/knowflick/actions/runs/47571193132) | 四项全绿（跨进程验收之后） |
| `17893c8d` | [47574119215](https://github.com/bitterSmilezzz/knowflick/actions/runs/47574119215) | 四项全绿（E2 引用判据收紧之后） |
| `9c4bdb85` | [47581185350](https://github.com/bitterSmilezzz/knowflick/actions/runs/47581185350) | 四项全绿（S3 预签名真实锚点之后） |
| `9fdd9c41` | [47583558746](https://github.com/bitterSmilezzz/knowflick/actions/runs/47583558746) | **失败**：`presign_s3_url.py` 裸 print 中文（与上一轮同类坑） |
| `875769f0` | [47585619785](https://github.com/bitterSmilezzz/knowflick/actions/runs/47585619785) | 四项全绿（改用 emit 之后） |
| `1a843ef5` | [47587137115](https://github.com/bitterSmilezzz/knowflick/actions/runs/47587137115) | 四项全绿（Nextcloud 前缀验收之后） |
| `5a39596e` | [47589343928](https://github.com/bitterSmilezzz/knowflick/actions/runs/47589343928) | 四项全绿（reviewHistory 补齐测试之后） |
| `137b7b16` | [47591341499](https://github.com/bitterSmilezzz/knowflick/actions/runs/47591341499) | 四项全绿（mergeCard 补齐规则测试之后） |
| `a8f83140` | [47654555939](https://github.com/bitterSmilezzz/knowflick/actions/runs/47654555939) | 四项全绿（拼音评分档位 + 复盘建议补到 100% 行覆盖之后） |
| `62806867` | [48072785589](https://github.com/bitterSmilezzz/knowflick/actions/runs/48072785589) | 四项全绿（导入主体搬成 `importOne.ts`、141 行 IO 首次有直接用例之后） |
| `73e982c2`（2026-12-09） | [48115413614](https://github.com/bitterSmilezzz/knowflick/actions/runs/48115413614) | 第十五轮四项全绿。Linux runner 安装 GTK/WebKitGTK 耗时 26 分 06 秒，Go 门禁随后用时 2 分 40 秒并通过。 |
| `0f5ffa54`（2026-12-09） | [48125674756](https://github.com/bitterSmilezzz/knowflick/actions/runs/48125674756) | 第十六轮四项全绿（验收脚本漏杀修复之后）。同一步 GTK/WebKitGTK 安装这次只用 29 秒——上一轮那 26 分钟是 runner 侧偶发，不是代码问题。 |
| `f7c6610e`（2026-12-09） | [48127589941](https://github.com/bitterSmilezzz/knowflick/actions/runs/48127589941) | 第十七轮四项通过。该轮的真实 IMAP 用例在缺少测试账号时跳过，真实服务商收信仍待验。 |
| `e3bd978c`（2026-12-09） | [48129906528](https://github.com/bitterSmilezzz/knowflick/actions/runs/48129906528) | 第十八轮四项全绿（IMAP 验收改用生产建库与手动同步入口之后）。该轮的「真实服务商收信」仍跳过，夹具那条在同一判据上跑通。 |
| `78174223`（2026-12-09） | [48131406505](https://github.com/bitterSmilezzz/knowflick/actions/runs/48131406505) | 第十九轮四项全绿（E2 选型判据补反向测试、真人验收单补测验与重装两节之后）。 |
| `6e7c559b`（2026-12-09） | [48132707657](https://github.com/bitterSmilezzz/knowflick/actions/runs/48132707657) | 第二十轮四项全绿（老库升级验收工具之后）。 |
| `39597408`（2026-12-09） | [48134869004](https://github.com/bitterSmilezzz/knowflick/actions/runs/48134869004) | 第二十一轮四项全绿（写入中强杀与双开验证之后）。 |
| `20734183`（2026-12-09） | [48136129780](https://github.com/bitterSmilezzz/knowflick/actions/runs/48136129780) | 第二十二轮四项全绿（关于/隐私入口守卫之后）。 |
| `6cf409b5`（2026-12-09） | [48137378554](https://github.com/bitterSmilezzz/knowflick/actions/runs/48137378554) | 第二十三轮四项全绿（验收工具索引与守卫之后）。 |
| `8737f2d7`（2026-12-09） | [48141050623](https://github.com/bitterSmilezzz/knowflick/actions/runs/48141050623) | 第二十四轮四项全绿。**这一轮之前有一轮红过**：`244b5a02` 让生产代码引用了测试文件里的类型，`48139934390` 的竞态 job 报 `undefined: failingQuerier`；本机 `go test` 当时是绿的（测试构建里符号可见），修正后复绿。 |
| `54f9154f`（2026-12-09） | [48142457270](https://github.com/bitterSmilezzz/knowflick/actions/runs/48142457270) | 第二十五轮四项全绿（CI 步骤改名 + 事务内 PRAGMA 用例之后）。 |
| `14cd38f7`（2026-12-09） | [48144078749](https://github.com/bitterSmilezzz/knowflick/actions/runs/48144078749) | **失败**：前端守卫 `check_go_error_messages.py` 报 `library.go` 把底层错误直接拼进用户消息（`…（%s）：%w`，会半中半英）。根因是我为「提示带上副本路径」自拼了字符串，绕过了 `errtext.Wrap` 的口径。修正提交 `1728c982`。**该轮 run 的最终结论是 `cancelled`，要分三段读**：前端守卫在 19:38:18 就已失败（真实红灯，根因如上）；Go 单测跑到 19:43:18 被下一轮 `48145333716` 按 `concurrency.cancel-in-progress` 取消——**不是失败，也不是通过，不能算作结论**；同轮竞态与冒烟 success。 |
| `a0280c22`（2026-12-09） | [48145333716](https://github.com/bitterSmilezzz/knowflick/actions/runs/48145333716) | 第二十七轮**四项全绿**（`errtext.Wrap` 修正之后）。这一轮把上一轮被取消的 Go 单测补上了：`1728c982` 修好文案、`9931a0b3` 把 Go 文案守卫也放进 go 分片，两项在同一轮一起验过。 |
| `316f057c`（2026-12-09） | [48150504824](https://github.com/bitterSmilezzz/knowflick/actions/runs/48150504824) | 第二十八轮**四项全绿**（从已发布版本升级 + 逐字比对之后）。 |
| `d26c8d02`（2026-12-09） | [48188228941](https://github.com/bitterSmilezzz/knowflick/actions/runs/48188228941) | 第四十九轮**四项全绿**（触发路径守卫 + 补登 30 条 paths 之后）。同提交另有一轮 [48189462539] 也是四项全绿——那是我在同一分支多开的一轮，属于重复派发（见下），不额外算一轮结论。 |
| `d8274d5a`（2026-12-09） | [48200175128](https://github.com/bitterSmilezzz/knowflick/actions/runs/48200175128) | 第五十五轮**四项全绿**（第五十四轮归档之后）。 |
| `a98d42a9`（2026-12-09） | [48234048739](https://github.com/bitterSmilezzz/knowflick/actions/runs/48234048739) | 第六十五轮之后同提交的又一轮（我多开的重复派发），四项全绿，不另算轮次。 |
| `de369adc`（2026-12-09） | [48242190542](https://github.com/bitterSmilezzz/knowflick/actions/runs/48242190542) | 第六十七轮之后同提交的又一轮（重复派发），四项全绿，不另算轮次。 |
| `92466bf1`（2026-12-10） | [48368799363](https://github.com/bitterSmilezzz/knowflick/actions/runs/48368799363) | 第九十二轮**四项全绿**（新增底图清单↔文件一一对应守卫之后）。 |
| `0354d8b3`（2026-12-10） | [48375668583](https://github.com/bitterSmilezzz/knowflick/actions/runs/48375668583) | 第九十三轮**四项全绿**（D05 画像建议的真实模型验收 + 素材授权待答项之后）。 |
| `c4eacb23`（2026-12-10） | [48380663620](https://github.com/bitterSmilezzz/knowflick/actions/runs/48380663620) | 第九十四轮**四项全绿**（「不内置遥测」补运行时证据 + 工具计数同步 21 之后）。 |
| `7d1be0ab`（2026-12-10） | [48387922947](https://github.com/bitterSmilezzz/knowflick/actions/runs/48387922947) | 第九十六轮**四项全绿**（底图守卫登记 Go 归属之后）。 |
| `62e2ce33`（2026-12-10） | [48390901620](https://github.com/bitterSmilezzz/knowflick/actions/runs/48390901620) | 第九十七轮**四项全绿**（隐私承诺结构守卫 + 契约文件与随包素材的区分之后）。 |
| `01780187`（2026-12-10） | [48396334615](https://github.com/bitterSmilezzz/knowflick/actions/runs/48396334615) | 第九十九轮**四项全绿**（补交差距表计数之后）。 |
| `20a817c3`（2026-12-10） | [48400606998](https://github.com/bitterSmilezzz/knowflick/actions/runs/48400606998) | 第一百轮**四项全绿**（提交前自查工具之后；本次提交就是用它自查 5 个文件后做出的）。 |
| `f26ace16`（2026-12-10） | [48403614940](https://github.com/bitterSmilezzz/knowflick/actions/runs/48403614940) | 第一百零一轮**四项全绿**（文档命令路径守卫之后）。 |
| `3d9b0ec1`（2026-12-10） | [48407537452](https://github.com/bitterSmilezzz/knowflick/actions/runs/48407537452) | **失败（真实红灯）**：前端门禁报 `UnicodeDecodeError: 'utf-8' codec can't decode byte 0x97`——我的空扫描自检里 `subprocess.run(..., text=True)` 要解码中文子进程输出，而 `test_windows_console` 以 cp1252 跑它。其余三项 success。修正提交 `b840b73f`。 |
| `b840b73f`（2026-12-10） | [48413683206](https://github.com/bitterSmilezzz/knowflick/actions/runs/48413683206) | **失败（真实红灯，第二轮）**：编码修好后前端仍红，报 `解包失败——无法构造空扫描场景`——`--worktree` 分支把 work 指向 copy/ 后仍无条件跑 `tar -x`，而 `archive.stdout` 是空 `b""`。本机 bsdtar 对空 stdin 返回 0，云端 GNU tar 不是，所以本地从未复现。修正提交 `ca5d4088`。Go 单测在本轮长时间未结束（超过 29 分钟），该轮结论以前端失败为准。 |
| `a519ac16`（2026-12-10） | [48419217578](https://github.com/bitterSmilezzz/knowflick/actions/runs/48419217578) | 第一百零二轮**四项全绿**（两处平台修复都验证：cp1252 编码 + worktree/ tar 分支分开之后）。 |
| `80593558`（2026-12-10） | [48425700877](https://github.com/bitterSmilezzz/knowflick/actions/runs/48425700877) | 第一百零三轮**四项全绿**（\`/tmp\` 存量自检 + AGENTS 规则补全之后）。 |
| `44e5ae6d`（2026-12-10） | [48427295844](https://github.com/bitterSmilezzz/knowflick/actions/runs/48427295844) | 第一百零四轮**四项全绿**（当前 HEAD 产出安装包并用新包复跑三项验收之后）。 |
| `be7eb705`（2026-12-10） | [48429320987](https://github.com/bitterSmilezzz/knowflick/actions/runs/48429320987) | 第一百零五轮**四项全绿**（在当前代码上把数据安全五项全跑一遍之后）。 |
| `71d08270`（2026-12-10） | [48431281479](https://github.com/bitterSmilezzz/knowflick/actions/runs/48431281479) | 第一百零六轮**四项全绿**（纠正真人验收单第 6 节描述的功能不存在之后）。 |
| `5f68678d`（2026-12-10） | [48434661311](https://github.com/bitterSmilezzz/knowflick/actions/runs/48434661311) | 第一百零七轮**四项全绿**（文档界面文案守卫 + 评分四档改正之后）。 |
| `13616a41`（2026-12-10） | [48436476768](https://github.com/bitterSmilezzz/knowflick/actions/runs/48436476768) | 第一百零八轮**四项全绿**（真人单第 1 节去重 + 第 3 节「恢复确认」改正之后）。 |
| `f196b153`（2026-12-10） | [48548619029](https://github.com/bitterSmilezzz/knowflick/actions/runs/48548619029) | 第一百二十七轮四项全绿：把 VoiceOver 读不到界面从一句话变成可复跑判据（当轮读数 KnowFlick 内容节点 0、对照 Finder 135），并写进 rc3 已知限制与 GA_PLAN。**⚠️ 当轮结论已于当日被复测推翻**：界面内容其实对 AX 暴露，那 0 来自探针无元素去重撞 5000 上限后仍退出 0 + 判定脚本固定等 6 秒（窗口要约 12 秒才出现）。更正见下一轮登记与 `docs/MAC_ARM64_HUMAN_ACCEPTANCE.md` 第 4 节。四项全绿只说明当时那套代码按预期运行，不说明结论正确。 |
| `2084e143`（2026-12-10） | [48566188284](https://github.com/bitterSmilezzz/knowflick/actions/runs/48566188284) | 第一百二十八轮四项全绿：收回「界面不暴露给 AX」的结论（探针去重、菜单/内容按角色分离、命中测试、显式 PID、截断 exit 3；判定脚本 `--app` 必填、只观察隔离实例、SKIP 口径；自检打桩跑真实 `main()` 钉住五种结局），六份文档按复测收窄。**同轮修掉一处 CI 平台假设**：自检漏打桩 `sys.platform` 短路，run 48561198843 在 ubuntu 上前端门禁红（`[真未暴露] exit=2`/`[已暴露] exit=2`），本地 darwin 永远看不出来；抽成 `platform_supported()` 并补一条「非 macOS 记 SKIP」用例后转绿。复测证据在隔离实例上：非菜单节点 58–59、5/5 命中点落 `AXWebArea`、界面文案 ≥25 条、`truncated=0`。仍列为限制的是 VoiceOver 真人朗读质量。 |
| `69ec8064`（2026-12-10） | [48573361927](https://github.com/bitterSmilezzz/knowflick/actions/runs/48573361927) | 第一百二十九轮四项全绿（覆盖本轮最终代码状态）：给上一轮加的「窗口外精确查询」补三条回归用例（窗口外按 id 精确查、精确查也查不到时仍报错、lookup=None 时行为与既有调用一致）。同时把「本地绿、CI 红」的教训写进自检注释：凡被 `main()` 读取的全局条件（平台、环境变量、默认路径）都必须能打桩。 |
| `c3084718`（2026-12-10） | [48578537375](https://github.com/bitterSmilezzz/knowflick/actions/runs/48578537375) | 第一百三十轮四项全绿：把「本地绿、CI 红」的平台假设教训写进 AGENTS.md 的已知陷阱（凡被入口读取的全局条件都要能打桩，且至少一条用例复位桩验 SKIP 语义；只在本机验证过的钩子不算验过）。本轮另含 `040b83fd`（证据登记）经 48576355718 四项绿。 |
| `8b0b2a4c`（2026-12-10） | [48595403914](https://github.com/bitterSmilezzz/knowflick/actions/runs/48595403914) | 第一百三十一轮四项全绿：补上关系字段的目标缺失标注（P2 规格写了、实现没跟上的那半条）。Go 侧读取时按 kind 解析 `{kind,id}` 目标并查存在性，缺失写进 `missingRelationIds` 而**不改写 `value_json`**；畸形写法与非 note 目标不猜不标。前端 `missingTargetsHint` 纯函数 + 面板提示。反向验证两种变异都真实报红，并顺带抓到我自己的设计缺陷（预填后过滤会把「目标存在」误报成缺失，已改成按真实查询结果写回）。 |
| `f0bbad65`（2026-12-10） | [48605254817](https://github.com/bitterSmilezzz/knowflick/actions/runs/48605254817) | 第一百三十二轮四项全绿：证据登记提交本身也过云端门禁（证据表 151 行全部核过）。 |
| `322111e0`（2026-12-10） | [48607993097](https://github.com/bitterSmilezzz/knowflick/actions/runs/48607993097) | 第一百三十三轮四项全绿：修「列表/侧栏隐藏时窗格拖不动」——`startResize` 无条件扣掉另一个窗格的宽度，即使它当时隐藏；700 宽窗口下侧栏只能到 navMin(160) 而实际可用 340。规则抽成 `paneLayout.paneResizeCeiling`（纯函数）并接回 hook。过程中两次自我纠偏：误以为差异在「没扣下限」（算术证明可见情形等价，那段是死代码已删）；第一版变异验证没报红，重写成隐藏/可见同窗口对比后才钉住。反向验证把 occupied 改回旧行为 → 报「expected 160 to be 340」。覆盖率 52.66%→提升 0.91pt。 |
| `1a030c77`（2026-12-10） | [48610618960](https://github.com/bitterSmilezzz/knowflick/actions/runs/48610618960) | 证据登记提交四项全绿（证据表 153 行全部核过）。 |
| `62d12419`（2026-12-11） | [48617664538](https://github.com/bitterSmilezzz/knowflick/actions/runs/48617664538) | 关系目标查询分批：实测 modernc.org/sqlite 参数到 32767 报 `too many SQL variables`，而关系目标数量无上限；改按 `sqlInClauseBatch=500` 分批，顺带删掉死变量 otherIDs。用例三版才对：1500 规模无分辨力 → 40000 用 %04d 会重复（去重后只剩 10000）→ 改唯一 id 并把真实存在的目标放最后一批，变异才如实报「只查了前面的批次」。 |
| `db8e0864`（2026-12-11） | [48620328547](https://github.com/bitterSmilezzz/knowflick/actions/runs/48620328547) | 补向量也分批（同一参数上限）：`embeddingTexts` 的 ids 来自前端传入的 limit、无硬性上限；批次常量抽到 `sql_limits.go`（`sqlInClauseBatch=500`）供两处共用。用例两版才对：第一版只断言 `done==count`，而只查第一批时 `HashEmbedding("")` 照样算出向量并计入 done，漏查被无声吞掉；改为直接测 `embeddingTexts` 覆盖数后，变异如实报「只覆盖 500/1200 张卡片」。同时核查 `ListUnembedded`/`ListStale`/`SaveBatch`：参数固定，无同类风险。 |
| `7774cdda`（2026-12-11） | [48622554197](https://github.com/bitterSmilezzz/knowflick/actions/runs/48622554197) | 证据登记提交四项全绿（证据表 156 行全部核过）。 |
| `2250830b`（2026-12-11） | [48627232235](https://github.com/bitterSmilezzz/knowflick/actions/runs/48627232235) | 关系值往返丢 kind 导致目标静默消失：实测存 `["note-active"]` 后 `targets=0`（不报错、界面照常显示）。两侧同修——服务端 relation 逐条校验 kind/id 非空、形状不对整条拒绝；前端往返保住 kind（note 输出裸 id，其它 kind 输出 `kind:id`，历史裸 id 按 note 解释）。同时纠正一条锁住错误行为的旧用例。变异（退回只输出裸 id）报「expected 'm1' to be 'material:m1'」。 |
| `108e4d05`（2026-12-11） | [48629124189](https://github.com/bitterSmilezzz/knowflick/actions/runs/48629124189) | 收紧写入形状后旧备份会整包恢复不了（我上一条改动引入的回归）：恢复路径补兼容——只对 kind=relation 且每项都是字符串时规范成 `{kind,id}`，真坏包仍拒绝。第一版只改了 range 副本、没写回 items，新用例当场报「恢复后应规范成 [{kind:note,id:note-active}]，实际 ["note-active"]」。 |
| `862d9737`（2026-12-11） | [48631252807](https://github.com/bitterSmilezzz/knowflick/actions/runs/48631252807) | 证据登记提交四项全绿（证据表 159 行全部核过）。 |
| `c16348cf`（2026-12-11） | [48633925195](https://github.com/bitterSmilezzz/knowflick/actions/runs/48633925195) | 已发布构建留下的旧形状关系值读取侧认不出来：属性功能 dcda2dd9 早于 rc2 基点 41803740（`merge-base --is-ancestor` 实证），说明 rc2 安装包已带该功能、当时存的是 `["note-1"]`。`relationTargetsOf` 只认 `[{kind,id}]`，解析失败返回 nil → 界面「有内容」而 targets=0，连缺失都标不出。改为先试新形状再试旧形状（按 kind=note 解释），**不迁移不改写**。变异（旧形状分支永不命中）报「应只标出 note-gone，实际 []」。 |
| `72a746e1`（2026-12-11） | [48639016757](https://github.com/bitterSmilezzz/knowflick/actions/runs/48639016757) | 补升级/重开这一层的旧形状证据：现有升级回归比的是「表内容逐行相等」，对这条缺陷是**通过**的（值一个字都没变），但值没变不等于读得出。新增 `TestLegacyRelationShapeSurvivesReopen`（写旧形状→Close→OpenForWrite→读取必须解析出目标）。用例写坏两版都是同一类错误：只断言「没有缺失」，而解析失败时同样「没有缺失」；改成直接看「解析出几个目标」后变异才报「应解析出 1 个目标，实际 []」。 |
| `6e1cf140`（2026-12-11） | [48643277609](https://github.com/bitterSmilezzz/knowflick/actions/runs/48643277609) | rc3 说明补记关系值行为变更：从 rc2 升级的用户会在保存时遇到**新报错**（形状不对当场拒绝），说明里必须有解释否则等于静默改行为。写明三处改动（保存校验 / 读取兼容旧形状 / 恢复规范化），并**明确不承诺**「升级会自动修好 rc2 里已丢掉的关联」——那些关系在 rc2 保存时就已成空值；把这次修复写成「已修复丢数据」会是假的。三个发布文档守卫 exit 0。 |
| `a46ff302`（2026-12-11） | [48648214001](https://github.com/bitterSmilezzz/knowflick/actions/runs/48648214001) | 证据登记提交四项全绿（证据表 163 行全部核过）。 |
| `c8d2bb42`（2026-12-11） | [48650592515](https://github.com/bitterSmilezzz/knowflick/actions/runs/48650592515) | 修正基线工具里两处旧归因（「本会话拿不到窗口级 AX，连 Finder 都 -1719」）：该句只覆盖 System Events 一条路径，纯 CF API 下 Finder 与窗口就绪后的被测应用都读得到；第二处还是**面向使用者的运行时输出**，会让人以为这台机器测不了冷启动。改为如实说法：不测是本工具没做，不是做不到。**同时实证 HEAD 可出包**：a46ff302 打包成功，DMG 14,004,740 字节、hdiutil verify 通过、隔离实例启动建库正常（schema 含 note_properties/note_property_values）、基线 DMG 13.4 MB 与物理占用 37 MB 均在阈值内。 |
| HEAD `84884f51` 产物验收（2026-12-11） | 本机打包 `.scratch/head-package-3`（14,004,740 字节，`hdiutil verify` VALID） | **本轮新证据**：此前这些验收只对 rc2 旧包跑过。
| `15db5ab4`（2026-12-11） | [48658881391](https://github.com/bitterSmilezzz/knowflick/actions/runs/48658881391) | 四项全绿。同轮另跑三条持久化/业务链路（均 exit 0）：`verify_firstrun_five_steps.sh` 五步实证（素材落库→转卡→牌堆继承正文→评分 good 写入且重放幂等→备份 5974 字节含库文件），**属服务层证据、不是安装版界面证据**；`verify_backup_restore.py` 恢复后逐表行数一致（notes=2 / note_revisions=2 / materials=1 / cards=1 / artifacts=1 / note_chunks=2）、标题正文逐字一致；`verify_wal_crash.py` 强杀后库可打开（quick_check=ok）、双开同时写不互相破坏。 |
| `7c0b6839`（2026-12-11） | 本机核对 HEAD `84884f51` 产物 | 素材类事实实测：**包内 webp=0，且整包没有任何 png/jpg/webp**（比旧读数更强，说明没打进任何位图）→ 底图对当前产物确实不构成发布阻塞；产物内**含** `AppIcon.icns` → 派生图标随包分发，而母版 `AppIcon.iconset` 被 `.gitignore:24` 忽略（`git check-ignore` 可验）、仓库无来源授权记录 → **图标是本版唯一素材类发布阻塞**。未自行给出授权结论（属所有者决定）。 |
| 从已发布 rc2 升级（2026-12-11） | `verify_published_upgrade.py --from-tag workbench-v0.9.0-rc2`（下载真实发布产物 10,664,128 字节、SHA-256 `d230e015…`） | **补齐差距表里标为「仍缺」的那一项**：用 rc2 自己的二进制建库（`user_version=0`、45 张表、5 张表各写入数据）→ 用当前源码迁移 → `user_version` 0→1、表 45→75、**5 张用户可见表逐字一致**、`quick_check=ok`、无外键违例、二进制只读 CLI 读到 2 篇笔记、**源库 SHA-256 未变**（升级只发生在副本上）。GA_PLAN 相应行已由「仍缺」改为「已跑通」。 |
| `6a9f66c6`（2026-12-11） | [48670888494](https://github.com/bitterSmilezzz/knowflick/actions/runs/48670888494) | 升级验收从「只核对 notes 条数」扩到**三条只读读路径**（notes/cards/stats），并与**同一个库升级前**的读数对照。实测真实 rc2 → 当前 HEAD：notes=2、cards=2、stats(totalCards=2, totalMaterials=2)，exit 0。**又一次「只记录不断言」的失误已修正**：第一版把 cards 只写进 checks，变异（cards 恒空）照样 exit 0；加断言后变异如实报「升级前后卡片条数不一致（2 → 0）」。 |
| `f247d1af`（2026-12-11） | [48674318793](https://github.com/bitterSmilezzz/knowflick/actions/runs/48674318793) | **发现并修掉验收自身的缺陷**：`build_old_library` 原来「一看到 db 文件就 terminate」，而老版本首启是分批建表——同一个 `workbench-v0.1.0` 三次跑出 29 / 30 / 45 张表，rc1 一次 29 一次 45。拿被半路截断的库比「升级前后一致」，结论不成立（「一致」可能只是两边都不完整）。判据改为「表数连续两次采样相同且 >0」，修后三次均 45。同轮加 `--all-tags` 遍历全部已发布版本（0.1.0 / rc1 / rc2 全过 exit 0），并修掉「子进程输出被吞」——第一版只打一句「某版本未通过」，原因看不到。 |
| `e4dacc1a`（2026-12-11） | [48679548333](https://github.com/bitterSmilezzz/knowflick/actions/runs/48679548333) | **修掉一条一直在云端假绿的门禁**：`test_verify_library_upgrade.py` 的夹具指向 `.scratch` 本机缓存，缓存不在时两处 setup 走 `skipTest`——模拟新机器得到 `Ran 9 tests / OK (skipped=9)`。它在 `verify_workbench.sh:471` 被直接调用，CI 也没有 `.scratch`，因此**9 条全跳过而 job 一直绿**。改为缓存缺失时自建最小老库（列集按 `_seed` 清单写全，第一版漏 `event_id` 一跑就报错，正说明测试真在执行）。无缓存模拟：`ran=9 skipped=0 failures=0 errors=0`；变异（`compare_content` 永不报差异）→ `FAILED (failures=2, errors=5)`。 |
| `b3a62e43`（2026-12-11） | [48681806647](https://github.com/bitterSmilezzz/knowflick/actions/runs/48681806647) | 补两条**从未在云端执行过**的跨端用例：核对四个夹具变量在 CI 的出现次数（V15=2、SQLITE 仅在注释、**HASH=0、SYSTEM_BACKUP=0**），后两条因此在 CI 上一直 `it.skipIf` 静默跳过。新增 CI 步骤「先 Go 导出夹具、再带变量跑前端用例」。**CI 日志给出对照**：同一文件在有夹具的步骤里 `✓ hashParity (1 test)` 真跑，在前端门禁 job 里 `↓ 1 skipped`。**未修项（2026-12-11 同日更正）**：`KF_GO_SQLITE_BACKUP_FIXTURE` 那条仍跳过，但**原因不是「Rust 链断了」**——这个说法我当天核实后发现是错的，实测 `TestWriteSystemBackupV4FromSeededLibrary` 用纯 Go 的 `BuildFixtureLibrary` 就能生成 10,762 字节夹具，完全不需要 Rust。真实原因是**夹具内容与用例断言绑定**：用例写死 `note-deleted` 在前、`deletedAt: 1700000000004`、`subscriptionsExcluded: 1`，而 `BuildFixtureLibrary` 造出的顺序/时间戳/订阅数都不同。让夹具去迎合断言等于「为让测试变绿而改夹具」，所以停在如实记录，没有硬接。 |
| `f70ca1a0`（2026-12-11） | [48689197445](https://github.com/bitterSmilezzz/knowflick/actions/runs/48689197445) | 给 v4 备份包补一条**按 id 断言**的用例（同一份语义：回收站笔记/成员关系/附件字节/修订，但不依赖数组顺序与具体时间戳），并接入 CI：先用 `TestWriteSystemBackupV4FromSeededLibrary` 导出带回收站与附件的真实包，再 `-t "按 id 断言"` 跑它。旧那条绑定特定夹具的用例**原样保留**并加注说明——喂当前夹具时它必红，那正是它绑定夹具的证据，不是把它改绿的理由。本地实跑：Go ok、前端 `1 passed | 3 skipped`。 |
| `0e38e36a`（2026-12-11） | [48691823074](https://github.com/bitterSmilezzz/knowflick/actions/runs/48691823074) | 按实测更正两处文档失真：① 物理占用区间 36.7–37.2 → **39–40 MB**（HEAD 39/40/39、rc2 基点包 40，**新包没比旧包多占**，属测量条件变化不是回归；旧区间会把 40 判成超范围）；② 「冷启动需 AX，本会话拿不到」这句已被推翻的归因（rc3 草稿与 GA_PLAN 各一处），改为「本工具没做、不是做不到」，并说明 775 ms 与实测约 12 秒很可能不是同一段、不可比。**未改**差距表里两处 37 MB——那是当时实测量值的如实历史记录。 |
| `c0665a30`（2026-12-11） | [48693852919](https://github.com/bitterSmilezzz/knowflick/actions/runs/48693852919) | 基线工具注释/help 里「历史实测 36.8–38、留约 26% 余量」已过期（当轮四次实测 39–40，余量约 20%）。**上限 48 未收紧**并写明理由：40→60 的 1.5 倍退化仍抓得到，而本机不同次测量有 ±1 MB 波动，收到 44 只剩 10% 余量易误报。同时删掉自检脚本里写死的「实测约 37」。**反向验证取真实退出码**：`--max-footprint-mb 30` → 报「物理占用 39 MB 超过上限 30.0 MB」、**exit 1**（先前 `| tail` 取到 0 是管道末端码，已改用临时文件）。 |
| `cd447122`（2026-12-11） | [48697540133](https://github.com/bitterSmilezzz/knowflick/actions/runs/48697540133) | 新增守卫 `check_frontend_skip_fixtures.py`：前端所有 `it.skipIf` 依赖的夹具变量必须在 CI 出现或登记豁免——**把前两轮手工发现的假绿变成自动判据**。反向验证（模拟 CI 无任何夹具变量）精确报出 goSystemBackup 与 hashParity 两个文件、退出码 1；自检 7 条（三写法识别 / 无 skipIf 不虚高 / 缺变量报红 / 豁免可用 / 空扫描假绿）。**边界写明**：不覆盖 Go 侧 40 处 `t.Skip`（多需真实服务）、不覆盖「变量设了但值不对」。接入门禁后 128 道守卫全部被执行。 |
| `25fad4c9`（2026-12-11） | [48699823539](https://github.com/bitterSmilezzz/knowflick/actions/runs/48699823539) | 把「Go 侧跳过为什么不管」从印象改成**逐条核查的分布**：`t.Skip` 共 55 处＝导出夹具 22 / 真实语音 4 / 真实图片 OCR 5 / 其它环境变量 6 / 仅 macOS 3 / 文件系统能力 4 / 真实 IMAP 1 / 真实同步对端 1 / 生成模式与 PDFKit 各 1，**没有一处是「跨端互操作但因 CI 不设变量而从未执行」**。另记：22 个 `KF_GO_*_FIXTURE` 里只有 3 个有调用者（正是本轮接进 CI 的那三个），其余 19 个是可选导出工具——不等于缺陷，但「要验跨端一致性得先确认对应那个已接上」是前两轮假绿的病根。 |
| `ecee2083`（2026-12-11） | [48705500806](https://github.com/bitterSmilezzz/knowflick/actions/runs/48705500806) | 用例统计漏数 `it.skipIf`：旧正则 `\b(?:it\|test)\s*\(` 要求 `it` 后紧跟 `(`，而 `it.skipIf(!x)(...)` 里是 `.`——**恰好漏掉我这几轮在修的那 5 条**（goSystemBackup 4 + hashParity 1），1378 → **1383**。**顺带修掉我自己写坏的自检**：第一版把正则抄进测试文件，变异照样通过（测的是副本不是被测代码）；抽出 `count_tests_in_text()` 让自检调用后，变异才报「AssertionError: 1 != 2 : it.skipIf 没有被算进用例数」。 |
| `4ecc6ac5`（2026-12-11） | [48707281348](https://github.com/bitterSmilezzz/knowflick/actions/runs/48707281348) | 三类统计口径全部核实：前端 **1383**（上轮修正 +5）、Go **646**（`^func Test` 口径 —— 若含 Benchmark 是 649，但那 3 个用 `b *testing.B` 无任何断言、只测耗时，**不该计入**，口与理由已写进 docstring）、冒烟 **19**（`run_all_smokes.sh` 的 SUITES 块实际 19 条，口径从 SUITES 解析而非数 `*_smoke.mjs`）。 |
| `51bf330c`（2026-12-11） | [48710644877](https://github.com/bitterSmilezzz/knowflick/actions/runs/48710644877) | 新增 [证据可信度审计](../../audits/2026-12-11-evidence-trust.md)：把这一轮发现的六处假绿（截断老库 / 升级测试 9 条全跳过 / 两条 CI 夹具变量从未设置 / 统计漏数 it.skipIf / 我自己的自检抄副本）连同「怎么发现的、怎么修的、修完实测值」一并落到仓库，并给出**四步复核路径**供他人自行验证。同时如实写明仍未解决的项（旧用例绑定夹具而跳过、E3 真人七项与外部条件、基线数字会漂移）。 |
| 审计文档自身可复跑性验证（2026-12-11） | 无代码改动 | 把 [审计文档](../../audits/2026-12-11-evidence-trust.md) 第五节承诺的四条复核命令**逐条实跑**：`test_check_frontend_skip_fixtures` → 0、`check_doc_consistency` → 0、`check_evidence_runs` → 0（178 行核对）、`verify_published_upgrade --all-tags` → 0（0.1.0 / rc1 / rc2 三版均 45 张表、均通过）。**结论**：文档里写的不只是记录，其承诺可兑现——这正是这份审计试图建立的性质。 |
| `900c8fa3`（2026-12-11） | [48715581336](https://github.com/bitterSmilezzz/knowflick/actions/runs/48715581336) | 修掉 `artifacts/` 与 `out/` 未被 gitignore（组装脚本的默认目录，跑一次就出现在 `git status`；一次 `git add -A` 会把几十 MB DMG 带进库，而 AGENTS.md 要求产物不入 Git）。**同轮用真实产物验通发布组装链路**（未打任何 tag）：`workbench-v0.9.0-rc3` → 版本校验拒绝 exit 1；`workbench-v0.9.0-rc2` → 校验通过、选中 `workbench_RELEASE_0.9.0-rc2.md`、SHA256 OK、组装完成 exit 0。**未触发真发布**——那会创建公开 Release 与来源证明，需所有者授权。 |
| `54998dd4`（2026-12-11） | [48718255876](https://github.com/bitterSmilezzz/knowflick/actions/runs/48718255876) | **修掉真实可达的凭据泄漏**：`RedactSecrets` 此前零测试，补测试后立刻抓到 `"请求头 Bearer abcdefghijklmnop"` **原样返回**——它按空格切词，Bearer 与 key 成两个词，前者 6 字符不够 `prefix+8`、后者无前缀且 < 32，两个都不判。而前端 `redactSecrets` 用正则 `Bearer\s+[A-Za-z0-9._-]{8,}` 抹得掉；Go 注释却写「与前端同一套口径」，那句话本身不实。httpx 自己就用 `"Bearer " + apiKey` 拼头，服务商 401 回显时错误文本直进界面。修法：先做 Bearer 成对替换再走逐词判据。新增 3 组用例（五种前缀要抹、普通文本不能误抹、长度阈值边界）；变异（去掉 Bearer 处理）如实报「凭据没有被抹掉，输出仍是：请求头 Bearer abcdefghijklmnop 被拒绝」。 |
| `9d57393f`（2026-12-11） | [48720793594](https://github.com/bitterSmilezzz/knowflick/actions/runs/48720793594) | 补**端到端**凭据泄漏用例：前一版只测 `RedactSecrets` 函数本身，不能证明「所有进界面的路径都记得调它」。新用例用 `httptest` 起一个**回显凭据的 401 端点**，走真实 `ChatComplete`，断言错误消息带 401、不含凭据原串、含脱敏标记（httptest 给 127.0.0.1，符合只允许 https 或回环 HTTP 的口径）。参照是前端 `store.redact.test.ts` 里那条测 `completeChat` 抛错的同类用例。变异（`RedactSecrets` 改恒等）如实报「错误消息里回显了凭据」。 |
| `d685b222`（2026-12-11） | [48723813909](https://github.com/bitterSmilezzz/knowflick/actions/runs/48723813909) | 「与前端同一套口径」这句不实：实测只有**覆盖范围**一致，**实现方式**（按词判+预扫 Bearer vs 正则）与**替换文案**（`[已隐藏]` vs 两档）都不同。试过统一文案，结果打红既有 `TestRedactSecrets`（它断言 `[已隐藏]`，属已确立契约）——**回退文案改动，只把注释写成三条可核对的声明**。diff 确认 `httpx.go` 仅注释变化、Bearer 处理逻辑未动。 |
| 门禁覆盖完整性核查（2026-12-11，本机） | 无代码改动 | 磁盘 58 个 `check_*.py`，门禁引用 55 个，**只有 3 个不在门禁**：`check_evidence_runs`（要 gh 登录与网络）、`check_staged_completeness`（提交前手动跑，门禁时工作树本就带改动）、`check_tmp_artifacts`（依赖本机 /tmp 存量）——三者均已在 `check_gate_paths_coverage.py` 登记豁免并写明判据由各自自检守住。`check_gate_paths_coverage` 与 `check_gate_parity` 均 exit 0。**方法更正**：我最初「把 58 个守卫逐个无差别跑」得到 2 个失败，那 2 个正是被设计成不进门的豁免项（ax 探针缺 `--app` 记 SKIP、tmp 存量只报告）；按门禁实际调用清单核对才是正确口径。 |
| 启动耗时三口径 + 锁屏判定 + 两处 ubuntu 假红（2026-12-11 晚） | [48740349812](https://github.com/bitterSmilezzz/knowflick/actions/runs/48740349812) | `3bad6806` 四项全绿（前端 / 浏览器冒烟 / Go 单测 / Go 竞态）。**启动按三个检查点分开测**：直接 exec 10 次「发出启动 → CG onScreenOnly 出现该 PID 窗口」全部 **189–195 ms**（`open -n` 10 次 293–331 ms；进程内轮询，单次 CG 调用 6–12 ms）。**历史「约 12 秒」测的不是窗口，而是内容就绪**；775 ms 用的是窗口级 AX 判据，对本应用无分辨力（`AXWindows` 那一项 `CFEqual(app,win)` 为真）。**锁屏是本轮主发现**：窗口照样被创建（上面读数都在锁屏下取得），但 WebView 不渲染，AX 到 20 秒仍 `nonMenuNodes=1`，`activate` 也拽不回前台（`frontmost` 一直是 `com.apple.loginwindow`）——于是验收脚本那盏「窗口数 >= 1」在锁屏下**永远通过而什么都没说明**。新增 `tools/measure_startup_macos.py`（三检查点、锁屏只测窗口、读不到记「未测到」而非「慢」）并按 `check_gate_paths_coverage` 的口径接入门禁；`verify_macos_acceptance.sh` 启动前读 `CGSSessionScreenIsLocked`，锁屏直接记 SKIP（exit 2）。**两处假红都由云端抓出、本机看不出来**：① 锁屏 heredoc 在 ubuntu 取不到 CoreGraphics → 加 `skipUnless(darwin)`（run 48737131148 与 48738870016 各暴露一处）；② 子进程用例里在本进程打桩 `sys.platform` 不影响被测子进程 → 改成 `--expect-platform` 注射进子进程，并补一条钉住「非 macOS 记 SKIP」。仍未取到：**解锁会话下的 `t_webarea` / `t_content`**——锁屏读数不能外推，也不能写成性能回归。 |
| 锁屏不渲染补对照 + 清掉「窗口约 12 秒」残留（2026-12-11 晚） | [48744568569](https://github.com/bitterSmilezzz/knowflick/actions/runs/48744568569) / [48743561957](https://github.com/bitterSmilezzz/knowflick/actions/runs/48743561957) | `17d6dee8` 与 `aacfff00` 两轮各四项全绿。**锁屏不渲染现在有对照**：同一登录窗口会话里 TextEdit 起得来但 `cgcount=0`、Finder `cgcount=0`、本应用 `cgcount=1`（只是它自己建了窗口骨架），AX 到 16 秒仍 `nonMenuNodes=1`——那个会话里**谁都拿不到可显示窗口**，所以「内容不渲染」不是本应用缺陷，「未测到」这个记号因此有依据。**产物不缺前端**：二进制内有 `assets/dist/index.html` 与 `AssetFileServerFS` 报错串，包内无独立 html/webp 副本，内容不渲染与 web 资源无关。**清掉 6 处旧口径**（HUMAN_ACCEPTANCE / GA_PLAN 两处 / rc3 草稿两处 / check_ax_content_exposure / verify_release_baseline）：它们一边驳斥旧结论、一边仍沿用「窗口取约 12 秒」这个已被推翻的前提，而实测 CG 窗口 189–195 ms。证据表里 2026-12-10 那一行保留原样——那是当时语境的如实登记，上方已有推翻标注。仍未取到：解锁会话下的 `t_webarea` / `t_content`。 |
| 安装版测验链路自动化 + 修两处只在此层出现的缺陷（2026-12-11 晚） | [48760639891](https://github.com/bitterSmilezzz/knowflick/actions/runs/48760639891) / [48759166337](https://github.com/bitterSmilezzz/knowflick/actions/runs/48759166337) | `709ace5c` 与 `df884da6` 两轮各四项全绿。**E3 第 6 项原先记为「只有真人能做」的那一层已自动取证**：新增 `tools/ax_click_macos.swift`（AXPress，不做坐标点击）在**解锁会话的安装包**上真的走完「展开应用 → 点知识测验 → 点显示答案解析 → 点良好 → 本轮温故复习完成」。**并因此查出两处只在安装版出现、浏览器模式看不到的真实缺陷**：① 桌面读卡走 `BrowseCards`（编辑摘要，无学习状态）→ 四档全 `NaN 天`、点评分被 Go 侧判「事件与学习状态不一致」拒绝，故从不落库；② 同一路径把页固定截到 `PageSize`(60)，而前端按「返回条数 < 请求条数」判下一页 → 超过 60 张卡的库从第 61 张起桌面读不到。改法是新增 `cards.ListWorkspace`（完整 Card + 编辑用 version）并让 `db_load_cards` 指向它。**对照证据**（同一隔离库同一张卡，旧包 vs 新包）：旧包四档 `NaN 天`；新包 `1/1/3/8 天`；点良好后 SQLite `review_count=1, repetition=1, interval_days=3.0` + 一条 `good/fsrs`，重启后事件仍在、四档按新状态变化、`quick_check=ok`，旧包在同一库上仍零写入。回归四条用例均做变异验证（截断 60 → 报 `60 <nil>`；退回摘要语义 → 学习字段全零；锁屏判据两方向；桥接参数与 `previewIntervals` 有限性）。**归因更正**：上一轮曾把四档 NaN 归给「锁屏不渲染」，那是错的——锁屏只让 AX 内容不出现，NaN 是卡数据缺字段，解锁后依然复现。 **后续更正**：这条记录对应当时的候选包。知识测验写入学习状态是与页面承诺冲突的旧行为，现行判据见[验收单第 6 节](MAC_ARM64_HUMAN_ACCEPTANCE.md#6-安装版的知识测验与温故复习)。 |
| 知识测验与温故复习的复习写入隔离（2026-11-12，macOS arm64 本地候选包） | [48807437906](https://github.com/bitterSmilezzz/knowflick/actions/runs/48807437906) | `e8fa72e7` 四项全绿。知识测验原先承诺「不影响温故复习的到期安排」，但桌面端 `recordHistory={inShell()}` 在安装版里仍写复习事件。**同一隔离库同一张卡对照**：知识测验评为「良好」后显示「本轮知识测验完成」，卡片学习字段与事件数不变；温故复习评为「良好」后写入三天间隔与一条 `good/fsrs` 事件，重启后仍可读回、`quick_check=ok`。本地候选 DMG `hdiutil verify` 通过（`62dcbefb…`）。浏览器评分冒烟 23 项，新增「知识测验不改复习安排」按资料库逐字一致判定；截图核对测验页评分前后分别显示四档与「本轮知识测验完成 / 温故复习的到期安排保持原样 / 再测一轮」。另守住宿主启动标记 `__TAURI_INTERNALS__`（原 `go-preview/main.tsx` 无单测），并登记进两条 CI paths。两端分片各返回真实退出码 0，文档路径与一致性守卫通过。**未验**：跨设备与真人验收仍见验收单。 |
| 测验不写库的静态契约 + 独立复习页开关对齐（2026-12-11 晚，本机） | 三项自检 | `go-preview/ReviewDeck.tsx` 的 `<QuizView>` 原先把 `recordHistory` 写死为真值，只有 `onChange` 按模式切换——换个回调实现就会让测验又改复习安排。已改为 `recordHistory={mode === "review"}`。新增 `quizNoSchedule.test.ts` 用**静态契约**钉住三处传递点（QuizPage 只传 cards、独立复习页两个开关都按模式切换、Workspace 的测验分支不传持久化回调），两个变异各使一条用例失败、还原后 3 条全过，`tsc --noEmit` 通过。**为什么用静态契约**：这三个组件依赖桌面壳与懒加载，渲染测试成本高且易因无关改动假红；而这里的风险是「顺手把回调又传回去」，静态检查能精确抓到。**未跑云端**：纯前端契约，本地 web 分片为准。 |
| 版本号跨文件同步守卫（2026-12-11 晚） | [48815770125](https://github.com/bitterSmilezzz/knowflick/actions/runs/48815770125) | `e5e7cba8`。切 rc3 时版本号散在三处：`package.json`（打包脚本唯一来源）、`package-lock.json` 的根 `version` 与 `packages[""].version`。**lock 此前无任何守卫比对**——只改 manifest 会让 `npm ci` 失败或产物元数据错位，旧守卫要到**打 tag** 才发现（组装脚本实测退出 1：tag 是 rc3、package.json 还是 rc2）。新增 `check_version_sync.py` 逐条核对三处是否相等、并确认该版本能在发布说明里挑到（判据看**文件真的存在**，第一版按名字判被自检抓到）。变异：只改 manifest → 报 2 处；只改 lock 根 → 报 1 处。过程中发现自己写的 f-string 嵌了未转义双引号、输出成字面量占位符，已修正并复核。6 条自检；接入门禁与两条 CI paths；rc3 草稿补上「切版本号要一起改的位置」。**未改版本号本身**：切 rc3 与公开发布仍需所有者授权。 |
| 缺发布说明时组装改为失败（2026-12-12） | [48979215522](https://github.com/bitterSmilezzz/knowflick/actions/runs/48979215522) | `bd6a463d`。`assemble_workbench_release.sh` 在找不到本版发布说明时原先只发 `::warning::` 并**退出 0**——隔离视图复现：版本对得上、docs 里无该版说明，仍然「✓ 组装完成」。而 `--print-notes` 会打印空路径，`--publish` 要到更晚才报错（既有防线：草稿名与草稿标记都会被 `check_release_note_is_final.py` 拒绝）。改为 `::error::` + `exit 1`，错误提示写明「先补说明、草稿可用 -DRAFT 后缀」。两条分支隔离验证：缺说明 → 1；有草稿 → 0（SHA256SUMS 自校验仍 OK）。正常 rc2 真实产物演练仍退出 0。`check_release_assembly` 及其三条反向探针、`check_release_notes_present`、`check_gate_parity` 均通过；本地 web 分片退出码 0。rc3 草稿补记「切版前先把草稿改成正式文件名」。**未打 tag、未发布**。 |
| rc3 草稿更正过期待办 + 体积表在改动后复测（2026-12-12） | [48980730796](https://github.com/bitterSmilezzz/knowflick/actions/runs/48980730796) | `7f08353a`。草稿「发布前还要做的事」原写「真机补验测验及重装后的界面读回」——这句**已过期**：两项在 2026-12-11 起都已自动取证（见 `e8fa72e7` 与 `fcb5684a` 两轮）。按过期清单排期会做已经做完的事，故改为注明「仍需真人的只剩鼠标手感与换机安装」。另在体积表下补 2026-12-12 复测：含本轮修复的候选包 DMG 13.4 MB、物理占用 40 MB、`ps -o rss` 128 MB，与上表同量级、`verify_release_baseline.py` 退出 0——作用是标明数字在改动后仍成立，不是新基线。`check_doc_paths` / `check_release_notes_sections` / `check_release_note_is_final` / `check_doc_consistency` 均通过。**仅文档**：未改代码、未打 tag、未发布。 |
| rc3 切版演练整条跑通 + 步骤顺序提醒（2026-12-12） | [48982154655](https://github.com/bitterSmilezzz/knowflick/actions/runs/48982154655) | `e6e840f8`。`tools/prepare_rc3_rehearsal.sh <仓库根> <尚不存在的目录>` 在 `git archive HEAD` 的隔离副本上**七步全通、退出 0**（源提交 e6e840f8）：① package.json → 0.9.0-rc3；② 草稿转正式说明；③ 守卫里写死的草稿路径 1 处；④ workflow paths 2 处；⑤ 指向草稿的文档引用 2 处；⑥ 相关守卫（档位 / 说明可选中 / 路径 / 一致性 / 门禁对账）；⑦ 组装脚本版本与说明校验。**仍未做**：真实切换版本号与打 tag——演练只在隔离副本里改，仓库版本仍是 0.9.0-rc2。同轮发现两处读法/流程坑并写进草稿：跳过「改名去草稿标记」直接跑守卫会红且返回 1（不是缺陷）；`cmd | tail` 会把退出码 1 吞成 0，发布守卫这类读数不能带管道。演练目录 24 MB 已清理（前缀确认后才删）。仅文档与流程，未改产品代码。 |
| 演练入口只能填同版本 tag（2026-12-12） | [48983600698](https://github.com/bitterSmilezzz/knowflick/actions/runs/48983600698) | `7e940403`。`workbench-release.yml` 的 dispatch 演练本意是「对既有 tag 核来源、不发布」，但**实测多一层限制**：演练同样跑「校验命名并生成 SHA256SUMS」，而它用 `--tag "$TAG"` 校验产物名，产物按当前 manifest 版本构建。填 `workbench-v0.9.0-rc2`（与 package.json 一致）退出 0；填 `workbench-v0.9.0-rc1` 退出 1，被「tag 里的版本与 package.json 不一致」拦下。所以**切版本号必须排在演练之前**：切完再拿 `workbench-v0.9.0-rc3` 跑演练才有意义。已写进 workflow 注释与 rc3 草稿；YAML 解析、`check_release_matrix` 与 13 条用例均通过。**未改触发条件、未打 tag**。 |
| 两处与现状不符的发布描述（2026-12-12） | [48985235661](https://github.com/bitterSmilezzz/knowflick/actions/runs/48985235661) | `1738f54f`。① `INSTALL_UNSIGNED.md` 回滚段写「保留 0.1.0 与 0.9.0」，但**没有名为 `0.9.0` 的 Release**——`gh release list` 核对为 `0.9.0-rc1` / `0.9.0-rc2` 两个预发布版加 `0.1.0` 正式版；按旧写法去找会找不到。② `GA_PLAN.md` 发布动作写「CI 出四档产物」，而 ADR-0044 与 workflow 矩阵现在只出 macOS arm64 一档，照「四档」核对附件会以为缺了三个。**同轮核对后判定不需要改的两处**：`workbench-v0.9.1-rc1` / `v1.0.0` / `v0.9.0` 都属未来计划中的 tag，不是对已发布版本的引用；`0.1.0` 的 provenance 404 属预期（其发布说明从未提过 attestation）。本机复跑 provenance：rc1、rc2 均为「完整性=一致，来源=可验证」；0.1.0 退出 1 且给出 404 原因。**未触发 dispatch 演练**（会消耗云端额度并改动远端状态，需所有者授权）。仅文档。 |
| 通知投递判定抽成可测函数 + 证据守卫退出 cp1252 执行名单（2026-12-12） | [48990184551](https://github.com/bitterSmilezzz/knowflick/actions/runs/48990184551) | `d65d0790`。**四项全绿**。① 验收单第 1 项「切到后台才弹横幅」依赖的三条判定（在桌面壳里 / 页面不可见 / 有可处理提醒）此前内联在 `Workspace` 的轮询 effect 里、**零测试覆盖**，而文档写「这四条有单测钉着」——不准确：`shouldSendSystemReviewNotification` 只管频率/暂停/安静时段/周期闩锁。新增 `shouldDeliverSystemReviewNotification` 把四条串成一处判定，两处调用点改走它，内联短路删掉；`reviewReminderDelivery.test.ts` 10 条（单条否决 / 全满足 / 安静时段 / 周期闩锁）+ 静态契约盯住 effect 不许再内联。三处变异（删壳判 / 删可见性判 / 删空提醒判）各自只让对应用例报红。夹具用**本地日历**构造时间戳——固定毫秒数换到 Asia/Shanghai 正好是早上 6 点，落在 `quietHours 22→8` 里，把「四条都满足」误判成被安静时段拦下；TZ=Asia/Shanghai 与 TZ=UTC 各跑一遍均 7 项通过（含新增的安静时段用例）。② 判据是 `document.visibilityState === "visible"` 而**非**「窗口在前台」：Wails 里窗口被遮挡时页面通常仍算可见，验收等不到横幅应先试**最小化**，验收单已按此更正第 3 步。③ 顺带修一个真实缺陷：`check_evidence_runs.py` 被 `test_windows_console.py` 的「按真实调用方式跑一遍」选中，为证据表每行各跑一次 `gh run view`（实测 `ps` 抓到 `gh run view 48161416839`，单进程 `lsof` 无连接、CPU 累计 0.98s），web 门禁因此多出约六分钟网络等待、看起来像卡死；它自己的 docstring 与 `check_gate_paths_coverage.py` 的豁免都已写明「只在基准机跑」。加进 `NEEDS_EXTERNAL_RESOURCES`（**只跳过执行**，仍须 import emit），并新增用例钉住「豁免不等于退出名单」——把它挪进 `SKIP` 即报红（实测 FAILED failures=1）。该测试耗时由 6 分钟级降到 131s / 5 项 OK（加新用例后 143s / 6 项）。④ `Workspace.tsx` 删内联后行数 2,652，文档声明的 2,643 已回填（`check_doc_consistency` 要求实测一致）。本机 `KF_SKIP_BENCH=1 verify_workbench.sh web` / `go` 均退出 0；`check_doc_paths` / `check_doc_ui_phrases` / `check_gate_paths_coverage` / `check_version_sync` / `check_shell_marker` 全部通过。前端用例声明由 1407 增至 1417 条。⑤ **顺带查出一个假绿**：证据表从「SHA 在第一列」改成「描述 | run | SHA」之后，`check_evidence_runs.py` 的正则只认旧列序，**最近 20 行（1091–1111）从未参与核对**，而工具照样打印「182 行全部核过」。修法：① 加 `ROW_LINK_FIRST` 认新列序；② 一行多 run 的行（实测 7 行）按**位置**配对，不再把第二个 run 配给第一个提交；③ `main` 里加 `coverage_gap` 闸门——带 run 链接却解析不出的行点名报红并退出 1，排在 audit 之前。修完 205 行全部核过（原先只手到 182），120 行是顶端本身、85 行是祖先提交。变异：拆掉 `if gap:` 闸门报 `FAILED (failures=1)`、拆掉列序②支持报 `FAILED (failures=4, errors=1)`；补 main 闸门自检时发现原 23 条里**没有一条盯着接线**（判据函数有测试、接线没有），已补 2 条。⑥ **云端抓到一个只有 argv 不同才复现的缺陷**：上条修复（`5cf50701`）派发的 [48995177230](https://github.com/bitterSmilezzz/knowflick/actions/runs/48995177230) 前端 job **FAILED (errors=2)**，其余三项绿。原因：新加的 `_run_main_with_text` 直接调 `guard.main()`，而不带参数就解析 `sys.argv`——unittest 进程的 argv 里带 `-p test_check_evidence_runs.py`，argparse 认不出即 `SystemExit: 2`。本机一直绿，因为我跑的是 `python3 tools/test_check_...py`，argv 干净。修法：`main(argv=None)`，测试显式传 `[]`；同时把漏核闸门提到最前（它不依赖网络，且未解析的行 audit 一个都不会报）。复现方式改成与 CI 同一种：`python3 -m unittest discover -s tools -p test_check_evidence_runs.py` → 25 条 OK；变异拆掉 `if gap:` → FAILED (failures=1)。修复提交 `09616650` 的 [48996994182](https://github.com/bitterSmilezzz/knowflick/actions/runs/48996994182) **四项全绿**。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 验收单与 GA 计划里过期的现状描述（2026-12-12 第 183 轮） | [48999606883](https://github.com/bitterSmilezzz/knowflick/actions/runs/48999606883) / [49000371429](https://github.com/bitterSmilezzz/knowflick/actions/runs/49000371429) | `f51f1347` 与 `753d538e` 两轮各四项全绿。**同轮复核了「已经自动化」那张表**——它此前只有历史通过的说法，没人保证现在还站得住：15 个脚本全部仍在；能离线复跑的当场重跑，`check_text_spacing_trim.mjs` 仍是 1072→1072（差 0.00）、`dropTarget` + `keyboardSelection` 19 条用例通过（表里写 6 + 13）、`verify_macos_acceptance.sh` 重跑为「安装/首启建库、单实例（含屏幕上窗口）2 项 PASS，胶囊创建与 ⌥Space 记 SKIP」——**与之前一致，没有变成假绿**；要网络/真实对端/GUI 深交互的几项未重跑，表里保留原说法并写明这一点。**修掉四处与实际不符的现状描述**：① 验收单标题写「E3 剩下的 5 项」而正文是 7 节，第 6、7 项自 12-11 起已有自动取证，按旧标题数会漏做；② `GA_PLAN` 法务/隐私行写「只有 MIT LICENSE」，而 `THIRD_PARTY_NOTICES.md`(123 行)、`docs/PRIVACY.md`(105 行)、`docs/DATA_EGRESS.md`(68 行)都在，真正缺口只有图标美术的来源与授权；③ 可靠性行写「崩溃处理仍未做」，而 `crash_report.go`（前端异常进按天日志、服务边界兜 panic）、`shell/crashReporter.ts`、启动 `quick_check` 写日志、`app.Run` 顶层兜底、写路径 panic 兜底都已落地并有测试与接线守卫，仍缺的是**面向用户**的异常退出提示；④ 性能行的表格摘要仍写「775 ms / 73 MB / 13.1 MB」，而正文早已更正为 DMG 13.4 MB、物理占用 39–40 MB、RSS 119–128 MB（口径差异会把「没涨」读成「涨 47 MB」）、以及 775 ms 属 AX 口径不可比（CG 层 189–195 ms）——只看摘要的人会取错数，故把订正搬进表里。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 「看着绿」三类判据缝（2026-12-13 第 184 轮） | [49102867041](https://github.com/bitterSmilezzz/knowflick/actions/runs/49102867041) | `7003fdd7`。**同日实测到三类假绿，都不是逻辑错误而是判据与现实的缝**：① **恒绿**——`check_doc_ui_phrases` 在源码全移走后取到 **0** 个标签（正常 **587**），文档里所有「按钮「X」」断言照旧「找得到」，打印「都能在代码里找到」并退出 0；它也因此一直没进 `check_empty_scan_guards` 的名单（名单只登实测过的）。修法是 `problems()` 开头加下限 + 登进名单，自检 9→11 条。**做法教训**：查恒绿必须把**所有扫目录的守卫**都试一遍——本轮把 27 个逐个在隔离副本里跑，13 个退出 0，逐个看输出后确认只有它是确凿的（其余有的本就不扫源码，如 `check_version_sync` 读 manifest）。② **跳过即通过**——`check_shared_test_count` 在 web 分片跑，而 web 分片不跑 Android jvmTest，于是每次都走「跳过」分支退 0：日志看着绿，一个数字都没比；它的自检犯同一个错（`measured() is None` 时也 `return 0`），自检跟着恒绿。修法是加 `KF_REQUIRE_INPUT=1` 开关（缺输入算失败），不设时输出改为「跳过（未核对任何数字）」；门禁里**不**设开关（CI 的 web job 同样没有 build/test-results，设了只会假红），注释写明「这条在这里从不真核」。③ **判据认不出正确写法**——给 ① 加下限时写 `if not source`（`len(source)==0` 也不认），而 `test_check_empty_scan_guards` 的判据只匹配 `scanned == 0` / `not any(` / `is_dir()` / `<变量> == 0`，于是被判「看不到下限」、web 门禁在 `test_check_empty_scan_guards` 报红（`533733c9` → `8f6280be` 改为 `not any(source)`）。另记一条：注释里写 `tools/build_android.sh` 全路径会被 `check_gate_paths_coverage` 当成「门禁调用了它」，报「没进 workbench.yml 的 paths」（`6bb745aa` 改措辞，不动 paths）。三条都写进 AGENTS.md 的已知陷阱。web 门禁第三次重跑 EXIT=0。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 缺口表守卫只看「提没提」+ 缺口表三处过期状态（2026-12-13 第 185 轮） | [49113185700](https://github.com/bitterSmilezzz/knowflick/actions/runs/49113185700) | `36e41a10`（缺口表订正在 `c54abacc`）。**权威状态表自相矛盾而守卫全绿**：`MACOS_RELEASE_GAP` 总览第 4 行写「E3 真人 7 项全部未验」、4b 开头写「七节全部未验、**全部不能自动化**」，而其中**测验页**与**重装后界面读回**自 2026-12-11 起已自动取证（AX 驱动在安装包上走完揭示→四档评分并对照确认测验不写复习安排；重装后由界面读到徽标/标题正文/库哈希一致）。读者按这份表安排真人验收会把已自动化的部分再做一遍。`check_human_gap_coverage` 全程绿——它的 docstring 自己写着「不判断状态标注对不对（那要人读）」，只是没人核过这块。**同轮补上能自动判的那部分**：真人单已声明有项目「已有自动取证」时，缺口表不能再一刀切写「全部未验 / 全部不能自动化」。实现上抽出 `active_text` / `says_all_unverified_today` / `claims_some_automated` 三个纯函数，并排除两类「已更正的旧说法」——以「> 」开头的引用块、以及同一行带「订正/原写/原文/此前写」的更正说明（更正文字常把旧说法原样引用一遍；算进来守卫会永远红、进而被关掉）。自检 6→11 条；变异「去掉引用块排除」与「去掉更正标记排除」各自报红——**第一版用例的引用行恰好含「原文写」，被更正词那层拦住、变异抓不到**，已补一条只依赖引用块排除的用例。**另订正结论段的工具数 27→30**（`check_acceptance_index` 实测 30 个）。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 覆盖率基线锁定成果 + 反向测试硬编码基线的判据过期（2026-12-13 第 186 轮） | [49116857952](https://github.com/bitterSmilezzz/knowflick/actions/runs/49116857952) | `0e7fb045`。**把已经涨上来的覆盖率锁住**：`check_coverage_baseline` 自己在输出里提示「已高于基线 1.18pt，可以把 BASELINE_LINES_PCT 调到 52.95 锁定成果」——不锁的话覆盖回落到 51.77% 时谁都不会察觉。当场重跑两次一致（52.95%，6601/12465 行），基线 51.77 → 52.95（容差 0.1 仍在，实际闸门是「低于 52.85% 才红」）。**改基线立刻打出一处过期判据**：云端 run `49115774764` 的前端 job 在「覆盖率守卫的反向测试」这一步红，而它红的原因跟覆盖率无关——`test_check_coverage_baseline.py` 里写死 `"51.77" not in text`，基线一变必然失配。改成「必须出现**当前**基线的值」（从守卫源码里读出 BASELINE_LINES_PCT 再比对，读不出就报错，不许静默放过）。变异验证：把基线临时改回 51.77 → 测试仍退出 0（证明不再依赖具体数字）；把守卫输出里的基线数字去掉 → 测试退出 1（证明判据仍要点名两个数字）；把基线临时调到 53.5（高于实测）→ 守卫退出 1。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| store.ts 浏览器分支补测 + 覆盖率 53%（2026-12-13 第 187 轮） | [49119345048](https://github.com/bitterSmilezzz/knowflick/actions/runs/49119345048) | `b0493de1`。**只补真有分支的那一个函数，不凑数字**：`store.ts` 行覆盖 13.93%（34/244）是被所有界面用着的核心模块，但它 120 多个导出里绝大多数是 `return invoke(...)` 的薄转发——给它们套 mock 只是刷百分比，而命令名与参数已由 `check_command_parity` 交叉核对（207 条命令全部指向真实 Go 方法）。真正有分支且错了会出事的是 `completeChat` 的**浏览器分支**，补 9 条：① 请求头按服务商分化（Anthropic 用 x-api-key + anthropic-version 且不发 Authorization；其余用 Bearer；无 key 时两个都不发）；② 超时（TimeoutError/AbortError）与跨域被拒给出**不同**提示——用户据此决定该等还是该换服务商；③ 两种响应格式都认（`choices[0].message.content` 与 `content[0].text`），都没有时回落到原始文本而不是空串（空串会让界面白屏）；④ 非 2xx 的错误原文先走 `redactSecrets` 再截断（部分服务商 401 里回显 key）。**变异三处，各自只让对应用例报红**：Anthropic 头退化成 Bearer、去掉超时区分（2 条红）、去掉错误脱敏。`store.ts` 行覆盖 13.93% → 16.39%；总覆盖 52.95% → **53%**（6607/12465），基线同步上调到 53（容差 0.1，实际闸门低于 52.9% 才红），反向测试照旧通过。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 在 HEAD 上重建安装包 + 查出「首次按 ⌥Space 无反应」（2026-12-13 第 188 轮） | [49122981346](https://github.com/bitterSmilezzz/knowflick/actions/runs/49122981346) | `570dd04b`。**这几十轮改动之后安装包从未重建过**（最近的候选包还是 12-11 的），所以本轮在 HEAD 上重跑 `package_workbench_go.sh`：DMG 13.4 MB、`hdiutil verify` CRC32 VALID、`verify_release_baseline` 退出 0（物理占用 39 MB、RSS 127 MB，与发布记录同量级），`verify_macos_acceptance.sh` 的品牌/许可/首启建库(`quick_check=ok`)/单实例四项全过。**⌥Space 那一步从 SKIP 变成 FAIL**，顺着查到真实缺陷：`toggleCapsule` 的新建分支 `s.capsuleWindow = window` 之后**直接 return、没调 `window.Show()`**——新建窗口不会自己出现，于是**用户第一次按 ⌥Space 毫无反应**，要按第二次才走到 Show 分支。补上 `window.Show()`，并加 `shortcut_capsule_test.go` 静态契约（创建分支里必须有 Show、且不能写在 return 之后）；变异删掉那行 → `FAIL: 创建胶囊窗口的分支里没有 window.Show()`。**证据边界必须说清**：修复后重建安装包实测连按三次 ⌥Space，`cgcount` 仍是 1——但这**不能**证明修复无效：应用日志里**没有任何「全局快捷键未注册」的报错**（`main.go` 在注册失败时会打印），即注册成功；而 2026-12-11 解锁态复测已确认本会话不接收注入的全局快捷键（⌘Tab 发下去前台都不变）；`cliclick` 能激活 Finder 是因为那是应用激活、不走全局热键监听。所以「修复对不对」有测试守着，「安装包里第一次按就出现」仍要真人在真键盘上确认。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 菜单表每条快捷键都必须真的被装进菜单（2026-12-13 第 189 轮） | [49125117650](https://github.com/bitterSmilezzz/knowflick/actions/runs/49125117650) | `6de0e292`。**顺着上一轮那个 ⌥Space 缺陷往同类风险查**：`check_shortcut_parity` 只核「Go 菜单表与前端提示表写法一致」，但**写法一致不等于真的绑上了菜单**。菜单只有一个消费点 `addShortcuts(menu, group, emit)`，按 group 过滤——若有人往表里加一条挂在新分组（如 `menuWindow`）的快捷键却忘了在 `buildMacMenu` 里调 `addShortcuts`，那条快捷键会**静默消失**，而所有现有测试仍会绿。当前实际是健康的（4 个分组 app/file/edit/view 全部被装载，共 10 条），但缺口没有守卫。补两条互补判据：① 表里出现的每个分组，`menu_service.go` 必须有对应 `addShortcuts` 调用；② `menu_service.go` 装载的每个分组，表里必须有内容（`addShortcuts` 对空分组不报错，反方向漏同样静默）。**分组名同时认常量与字符串字面量**——第一版只认 `menu[A-Za-z]+`，变异用 `Menu: "window"` 写就抓不到（实测踩到），已修。变异两方向各自报红：表里加 `Menu: "window"` → 「有条目挂在 "window"，但 menu_service.go 没有调用 addShortcuts」；`menu_service.go` 加 `addShortcuts(viewMenu, "help", emit)` → 「装载 "help" 分组，但表里没有任何条目挂在它下面」。`go test ./...` 33 个包全绿。**未切 rc3、未打 tag、未合并 main**（均无授权）。 |
| 版本切到 0.9.0-rc3 + 草稿转正式名（2026-12-13 第 190 轮） | [49129292220](https://github.com/bitterSmilezzz/knowflick/actions/runs/49129292220) | `ecb5418b`。**按 `tools/prepare_rc3_rehearsal.sh` 的七步在隔离副本先跑通（EXIT=0），再照差异改真实工作树**——共 6 处：`apps/workbench/package.json` 与 `package-lock.json`（根 version + `packages[""]`）→ `0.9.0-rc3`；`.github/workflows/workbench.yml` 两处 paths（push 与 pull_request）；草稿 `workbench_RELEASE_0.9.0-rc3`（原名带 `-DRAFT` 后缀）转正为同名正式说明，并移除开头「Status: not released」与切版说明块；发布说明里两处自引用旧名改掉、两步标为已完成；`tools/test_check_release_notes_sections.py` 里写死的草稿路径。**切版当场打出三处过期判据**：`test_check_release_matrix` 三条用例都 `glob('workbench_RELEASE_*-DRAFT.md')`，草稿转正后报「仓库里应有待发布草稿」——那是**把某一时刻的仓库状态写死成判据**。「待发布」与文件名无关：版本没 bump 时用 `-DRAFT`，bump 之后就是同名正式文件。改成 `pending_note()`：按 `package.json` 的 version 找「版本名.md」或「版本名-DRAFT.md」；变异改成永远返回 None → 3 条用例报红，不会静默跳过。验证：`check_version_sync` / `check_release_note_is_final --require-sections` / `check_release_notes_sections` / `check_release_matrix` / `check_doc_paths` 全过；`verify_workbench.sh web` 与 `go` 分片均 EXIT=0；Wails 导出 3 Services / 263 Methods（与命令表 207 条的服务划分一致）。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| rc3 安装包构建与校验 + 核查版本号三处口径（2026-12-14 第 191 轮） | [49131483028](https://github.com/bitterSmilezzz/knowflick/actions/runs/49131483028) | `e0e1d3ef`（切版提交 `ecb5418b` 四项全绿、本条修正后 `e0e1d3ef` 四项全绿）。**用 rc3 版本实际构建安装包**：产物 `KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg`，`hdiutil verify` CRC32 VALID，`verify_release_baseline` 退出 0（DMG 13.4 MB、物理占用 39 MB、RSS 121 MB；发布说明写的 13.4 MB 与 39–40 MB 与实测一致），SHA-256 前缀 `77ad9005`。**安装验收**：安装/首启建库(`quick_check=ok`)/单实例（含屏幕上窗口）全过。**核查三处版本号口径**（切版后最容易出错的地方）：① 产物文件名保留完整 `0.9.0-rc3`；② macOS `CFBundleShortVersionString` 是 `0.9.0`、`CFBundleVersion=1731`——这是**有意设计**（`package_workbench_go.sh` 第 31–33 行写明：plist 与 NSIS 的 VIProductVersion 只接受数字段，预发布标识留在产物名里，DEB 用 `~`）；③ 应用内「版本与隐私」面板显示 `appVersion`，它直接 read `package.json` 的 version（`src/shell/bridge/app.ts`），因此**显示的是完整的 `0.9.0-rc3`**。三处都对，切版闭环。**⌥Space 这一步本轮记 SKIP 而不是上一轮的 FAIL**：脚本先做系统级自检（发 ⌘Space 看前台是否变化），本轮自检未过即判「会话不接收注入的全局快捷键」。同一个脚本两轮结果不同，说明这取决于会话状态而非产品——所以它仍是真人项，不能当成「上轮的修复已验证」。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| rc3 发布说明通读：补两处行为变更 + 组装实测更新（2026-12-14 第 192 轮） | [49134127148](https://github.com/bitterSmilezzz/knowflick/actions/runs/49134127148) | `8736c514`。**通读发现三类偏差**：① **「相对 rc2 的变化」漏了本版最重要的两处**——知识测验不再写入复习安排（页面一直承诺「不影响温故复习的到期安排」，而安装版里确实在写：同一张隔离卡实测 `review_count=1` / `interval_days=3.0` / 一条 `good/fsrs`），以及修复「首次按 ⌥Space 毫无反应」（新建窗口后漏了 `Show()`）；这两条此前**只在证据与验收清单里出现，没进变化清单**，而它们都会影响用户实际体验。② **「发 rc3 之前必须先改版本号」那段的对照已过期**——原文写「直接打 rc3 tag 会在组装阶段失败，因为版本号没同步」，而 `package.json` 现在已是 `0.9.0-rc3`，该结论不再成立；加时间标注说明那是 2026-12-09 的条件，并**补 2026-12-14 实测**：`assemble_workbench_release.sh --tag workbench-v0.9.0-rc3` 现在**退出码 0**、`✓ tag 与 package.json 版本一致`、`✓ 发布说明：workbench_RELEASE_0.9.0-rc3.md`、`SHA256SUMS.txt` 自校验 `OK` 且哈希与构建产物完全一致（`77ad9005fc874f83662fa2dfd85742c1c8d0e18ce1735b2b06b6d527593661a8`）。③ **发布待办补一条真人项**——⌥Space 首次按下是否真出现窗口：本机会话不接收注入的全局快捷键（发 ⌘Space 唤不出 Spotlight、⌘Tab 切不动前台），同一个验收脚本在不同会话下会分别记 SKIP 与 FAIL，代码层有静态契约守着 `Show()` 但装机后的首次触发只能真人确认。保留 2026-12-09 那两条对照，因为它们说明「都是退出码 1 但原因完全不同」这件事本身。说明 193 → 216 行。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| 验证「包里跑的是不是最新源码」+ 把它固化成测试（2026-12-14 第 193 轮） | [49136582553](https://github.com/bitterSmilezzz/knowflick/actions/runs/49136582553) | `ff375d29`。**这是一个此前没验过的维度**：安装包里嵌的前端是不是最新源码——测试全绿但包里跑旧逻辑，是最难发现的一类问题。**第一次几乎误判**：用 `strings` 查中文全部查不到，看起来像「包是旧的」；实际是 `strings` 只认 ASCII、中文多字节抓不到（工具限制）。改成按 **UTF-8 字节**在二进制里查，四条文案全部 FOUND（`本轮知识测验完成`、`温故复习的到期安排保持原样`、`KnowFlick · 回顾提醒`、`全局快捷键未注册`），另有 `PRIVACY.md` 也命中。**同时核清嵌入方式**：`main.go` 是 `//go:embed all:assets`（整目录、`all:` 前缀保证带 `.`/`_` 的文件也进），所以不存在「index.html 对但某个懒加载 chunk 旧」的部分缺失。**固化成 `embed_ui_strings_test.go`**：`TestEmbeddedBundleIsCurrent` 只比对 index.html 与主 bundle 名，能发现「只跑 Vite 没重新 go build」，但回答不了「某个具体行为改动进没进包」；新测试走 `fs.WalkDir` 把所有嵌入的 `.js` 拼起来查这四条文案。两条反向保护：一个 `.js` 都没扫到时直接失败（不许扫描根失效变恒绿）、四条用 `t.Errorf` 逐条报（一次看出漏哪几个）。变异：换成不存在的文案 → `FAIL 界面文案 "…" 不在嵌入的前端里，说明包跑的不是当前源码`。`go test ./...` 33 包全绿。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| 用 rc3 打开真实库副本 + 两个取证陷阱（2026-12-14 第 194 轮） | [49138744523](https://github.com/bitterSmilezzz/knowflick/actions/runs/49138744523) | `5cb4955a`。**第一次用真实用户数据验证**（此前所有实验都是隔离夹具）：把 `~/Library/Application Support/KnowFlick/store` 复制到临时目录，用 rc3 打开副本——日志「资料库完整性检查通过」，库仍是 `user_version=1` / 80 张表 / `quick_check=ok`，**没有触发迁移、没有破坏数据**；真实库全程只读，事后复核 `user_version=1` / `quick_check=ok` 未变（`PRAGMA user_version` 只读方式读出 1，程序支持到 1，不会命中「由更新版本创建」那条拒绝）。**同时踩到并查清两个取证陷阱**：① **直接运行 `KnowFlick.app/Contents/MacOS/knowflick` 会看到 `KnowFlick Go Preview` / `bundleID=app.knowflick.go-preview`**，看着像硬门槛第 1 条（用户可见面不得出现「预览 / preview / Go 版」）被违反；实际是**本机残留的 LaunchServices 记录**——打包脚本构建时已把 `CFBundleName`/`CFBundleDisplayName` 写成 `KnowFlick`、bundle id 写成 `app.knowflick.workbench`（`diff` 源 plist 与产物 plist 可证），用 `open -a` 启动时系统登记就是 `"KnowFlick"` / `app.knowflick.workbench`，**无 preview 残留**。② **`strings` 查中文会误判「包里是旧前端」**（它只认 ASCII），要按 UTF-8 字节查；这条已由 `embed_ui_strings_test.go` 守住。两个陷阱都写进 `MAC_ARM64_HUMAN_ACCEPTANCE` 新增的「取证陷阱」一节，避免下次再判错。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| rc3 无网络启动实测 + schema 迁移覆盖核查（2026-12-14 第 195 轮） | [49140959219](https://github.com/bitterSmilezzz/knowflick/actions/runs/49140959219) | `ddb4fd01`。**「启动不联网」在 rc3 上复测**：`verify_no_network_on_start.py --app` **EXIT=0**——先验「观测方法有分辨力」（对照进程的 LISTEN 能被 `lsof` 测到），再 30 次采样（每秒一次），**零条非回环连接**；此前记录是 2026-12-10 的 20 次采样，已把 rc3 读数补进 `PRIVACY.md`。该工具自己写明边界：不覆盖配置模型/IMAP/WebDAV 之后的连接、依赖库内部短连接、流量层面。**同轮核了两件此前没验过的事，结论都是健康、故不改代码**：① **schema 版本迁移**——`schemaBaselineVersion=1` 与真实库 `user_version=1` 一致，不需要迁移；迁移后盖章与「未来版本明确拒绝打开」都已有用例（`schema_version_test.go`，用例注释写明做过退化验证）。设计上 `SchemaSQL` 用 `CREATE TABLE IF NOT EXISTS` 对老库无害，`user_version` 只记基线之后的增量。② **真实库版本检查**——只读方式读 `PRAGMA user_version` 得 1，程序支持到 1，不会命中「资料库由更新版本的应用创建」那条拒绝。**踩到一个进程名大小写陷阱**：`pkill -f 'knowflick'` 匹配不到 `open` 启动的实例（构建产物的 `CFBundleExecutable` 叫 `KnowFlick`，大写），而 `verify_no_network_on_start.py` 用 `pgrep -x KnowFlick` 才认得；遗留实例已关闭、副本目录已清理。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| 删 local_graph 的死代码 + 派发独立审查（2026-12-14 第 196 轮） | [49143377396](https://github.com/bitterSmilezzz/knowflick/actions/runs/49143377396) | `d23103fb`。**本轮换了个方法**：不再由我「设想还能查什么」，而是**派一个独立审查者**（separate session）专门找「我可能系统性忽略的」东西，方向指定为用户数据安全、升级路径、错误处理真实性、发布脚本，并明确要求不要重复我已知的那几类。**同时我自己查到一处注释与实现不符的死代码**：`internal/library/local_graph.go` 里写着「边只保留两端都在返回集合里的：半截边在图上是个断头」，紧接着建了 `present` map，然后 `_ = present` 丢掉、**无条件 append 所有边**——那段过滤从未生效。**但核对数据流后确认它不是「缺失的过滤」而是死代码**：`Edges` 只从 `kept` 逐条生成，`kept` 由 `neighbors` 过滤而来，而 `neighbors` 只含被引用/同标签的**其他**笔记、不含 `noteID` 本身，所以两端必然都在集合里、`present` 恒为满集。（我最初按「补上过滤」改，但变异「改成 `if false`」后测试照样绿，才反推出那个判断恒真——所以正确做法是删掉死代码而不是补一个恒真分支。）同时补一条用例钉住不变量「每条边的两端都在 Nodes 里」，将来若有人改成「一次查询拿全部边再按节点裁剪」它会先红。`go vet` 干净；`go test ./...` 33 包全绿。**未打 tag、未推送 Release、未合并 main**（均需所有者授权）。 |
| 修 Restore 绕过 syncNoteFTS 导致别名索引丢失（2026-12-14 第 197 轮） | [49146893945](https://github.com/bitterSmilezzz/knowflick/actions/runs/49146893945) | `348e31b8`。**独立审查 M1 的第一条落地修复**：`Restore` 自己写 `INSERT INTO fts_notes (note_id,title,body)`、只插三列，绕过 `syncNoteFTS`——而**别名后缀正是在那里拼进 body 列的**（`body + aliasIndexSuffix(aliases)`）。后果：删除 → 恢复一篇带别名的笔记后，**全文搜索按别名搜不到它**，且无任何提示，要等用户下次编辑保存才修好；`syncNoteFTS` 的注释本就写着「所有保存路径都经过这个函数，逐处补调用点会漏」，`Restore` 正是漏掉的那处。改成 `syncNoteFTS(ctx, tx, id, title, body, false)`。**判据改过一次，值得记**：第一版用 `MatchNoteAliases` 断言「恢复后别名仍可搜」，但那个方法走的是 `note_aliases` 表与 `notes` 的 JOIN、**与 FTS 无关**，删了恢复也不影响它——变异（把 Restore 改回自己 INSERT）照样绿，才反推出判据测错了对象；第二版直接 `SELECT body FROM fts_notes` 断言含别名，变异立刻红且报错直接打出 body 原文。`go test ./...` 33 包全绿。**审查报告里其余中低危项仍未修**（备份非原子写、settings 写回竞态、卡片恢复伪造 updated_at、两处 ALTER 错误被丢弃），以及 H1/H2 同步缺口待所有者决定是否本版修。**未打 tag、未推送 Release、未合并 main**。 |
| 修独立审查的中低危四项（2026-12-14 第 198 轮） | [49149625571](https://github.com/bitterSmilezzz/knowflick/actions/runs/49149625571) | `b7c62d90`。**① 两处 ALTER 错误被丢弃**（`schema.go`）：原来 `_, _ = db.ExecContext(ALTER ...)` 并注释「列已存在属预期」，但上面已用 `hasColumn` 判过不存在——SQLite 错误不区分原因，磁盘满/库被锁/表被改坏都会走进被丢弃的分支、迁移照常盖章，症状跑到很远的地方（写向量时 no such column）才暴露。改成与 `ensureColumn` 一致的语义。**② 备份写用户目录非原子**（`backup_copy_service.go`）：原来直接 `os.WriteFile` 到最终名，中途失败会留下**叫完整名字的残缺 .kfbackup**；改成 CreateTemp+Write+Sync+Rename（`card_export.go` 本就是这么做）。**测试的局限已写清**：它只守「失败后不留残留」，**抓不住**「代码又改回 os.WriteFile」——只读目录下两者都失败，变异实测照样绿。**③ 恢复卡片用 createdAt 冒充 updated_at**（`restore_core.go`）：改成优先 `editedAt`；同时查清更上游的事实——**cards 的 columnList 根本没有 updated_at**，正常保存路径从不维护这列，而 `schema.go` 为它建了索引 `idx_cards_updated`，那个「按更新时间排序」的意图从未生效；彻底修要动跨语言行格式，已在注释写明。**④ settings.json 窗口几何写回竞态**（`window_geometry.go`）：**只记录不修**——它「读整份→改 window 节→整份写回」，与 `SaveSettings` 的整份覆盖互不相认且不持 `PreviewService.mu`，彻底修要注入锁或回调，属服务层改动。`go test ./...` 33 包全绿。**H1/H2 同步缺口仍待所有者决定**。 |
| **修 H1/H2：同步静默丢改动**（2026-12-14 第 199 轮） | [49152534012](https://github.com/bitterSmilezzz/knowflick/actions/runs/49152534012) | `22bd0020`（修复提交另见前一条 run）。**独立审查查出的两条高危，本轮全部修完。** **H1**：`Upsert` 只在 title/body 变化时才推进 `sync_state`（`touchSyncStateTx` 藏在 `afterContentChange` 里），于是只改 `is_pinned`/`is_favorite`/`notebook`/`archived_at`/`exclude_from_profile` 时 UPDATE 已提交而 `local_seq` 不动；`SetNoteTags` 写完标签直接 Commit、同样不推进。**H2**：素材 `UpsertMaterial`/`DeleteMaterial`/`UndeleteMaterial` 既不推进同步也不写墓碑，删除会在两台机器之间**还魂**。**修法的关键细节**：内容变化仍由 `afterContentChange` 推进，**内容未变时由 else 分支补一次**——两处都调会双倍推进。我先后退过一次：先试「无条件推进」，`TestRepushAllOverwritesSameName` 立刻红（分片名含 revision，多推一次就换名，与「重推同名覆盖」冲突，而那个语义是加密封存迁移的前提）；改成只在 else 分支补，测试全绿。素材删除补 `touchSyncStateTx`、恢复补 `clearDeletedTx`。**变异两个方向都抓住**：删 else 分支 → 「只改收藏也必须推进同步版本（之前 0、之后 0）」；删素材墓碑 → 「删素材必须留墓碑，否则删除会在两台机器之间还魂」。新增 `sync_coverage_test.go` 三条用例；`go test ./...` 33 包全绿（Go 测试声明 658 → 663 条）。**同时更正上一版发布说明与差距表里「同步只保证正文同步」这条限制**——它已不成立；保留的真限制是「无真实 Nextcloud/S3 对端、无外部密码学评审」。**未打 tag、未推送 Release、未合并 main**。 |
| 复查两条「只记录不修」：设置回滚窗口位置已修 + cards.updated_at 结论更正（2026-12-14 第 200 轮） | [49155014333](https://github.com/bitterSmilezzz/knowflick/actions/runs/49155014333) | `d812e430`。**上一轮把这两条记成「需结构改动、不在发布前夜做」，复查后发现判断过早。** **① settings.json 的 window 节被回滚——真修了**：前端 `encodeSettings` 第一行就是 `...file.raw`，把从磁盘读到的整份 JSON 展开再覆盖已知字段，所以传来的 text 里带着**它读到那一刻**的 window；而窗口几何是 600ms 防抖异步落盘的、走另一条路径且不持那把锁。用户拖动窗口→立刻改主题保存→刚拖好的位置被写回旧值。**修法不需要改签名**：`PreviewService.SaveSettings` 写入前用**磁盘上的** window 节替换 incoming 那份（`preserveWindowSection`），解析失败就原样写入（不比改之前更差）。变异：`next["window"] = window` 改成 `_ = window` → 「窗口位置被回滚了：得到 x=10 y=20，磁盘上是 700/400」。**② cards.updated_at 结论更正**：上一轮写「那个按更新时间排序的意图从未生效」，更准确的说法是**根本没有这个意图**——`cards` 的所有查询（`cards.go:83/110`、`deleted.go:16/31`）都按 `created_at` 排序，**没有一处读 updated_at**，备份走 `cards.Card` 结构体 JSON 也没有这列。所以它是死列+死索引，**不该去补维护逻辑**；彻底清理属破坏性 schema 变更，按迁移规程另做。两条新用例覆盖 window 保留与「磁盘无 window 时不凭空造」。`go test ./...` 33 包全绿。**未打 tag、未推送 Release、未合并 main**。 |
| 用最新代码重建安装包并在包上验证本轮修复（2026-12-14 第 201 轮） | [49157586604](https://github.com/bitterSmilezzz/knowflick/actions/runs/49157586604) | `242227a5`（重建基于修复提交）。**先查出一个真问题**：已有 rc3 包构建于 00:09，而同步/设置/备份三处修复都在之后提交——**包里跑的不是最新代码**。所以用当前 HEAD 重建（`.scratch/rc3-verify/`，DMG 13.4 MB）再验。**验证方法与一次自我纠正**：想确认「包里有没有新代码」，先按错误文案里的中文串去二进制里找，有一条怎么都找不到——**因为那是注释，Go 编译会丢弃注释、只保留函数名与字符串常量**。改用函数名（`preserveWindowSection`、`cardUpdatedAtForRestore`）与真会进二进制的错误文案后 **4/4 命中**。同一轮还犯过相邻的错：凭印象写了「保存笔记失败」当对照，而源码里根本没有这句话——**判据里的字符串必须先去源码查证存在**。另验证包内 CLI 可用（`stats` / `notes` 都正常读隔离库）、新建库结构正确（`user_version=1`、76 表、`quick_check=ok`、`cards.updated_at` 存在）。两个陷阱已写进验收单（第三个「注释不进二进制」）。**这三个「验证包内代码」的判据问题都不需要新守卫**：Go 编译器保证源码函数进二进制，唯一风险「没重新构建」已由 `embed_test` 守着。**未打 tag、未推送 Release、未合并 main**。 |
| 最终包的安装验收与交付快照（2026-12-14 第 202 轮） | [49160062199](https://github.com/bitterSmilezzz/knowflick/actions/runs/49160062199) | `064c439b`。对 `.scratch/rc3-verify/`（由当前 HEAD 重建、含同步/设置/备份三处修复）跑 `verify_macos_acceptance.sh`，**分项如实记录**：✅ DMG 校验与安装；✅ 产物品牌与随包许可（app 名/二进制名/CFBundleName 一致、许可正文随包、无 preview 残留）；✅ 隔离数据目录首启（`quick_check=ok`、`user_version=1`）；**⏸️ 单实例与窗口存在性未验证**——屏幕处于锁屏（`ioreg` 确认 `CGSSessionScreenIsLocked` 存在），窗口会被创建但 WebView 不渲染，「窗口数 >= 1」在锁屏下永远成立、说明不了任何事（脚本实测 20 秒仍 `nonMenuNodes=1`）。**脚本自己写明「本次可自动项【未】验证，不能记成通过」——这条不记成通过**，解锁后重跑即可补上。包指纹：14,008,952 字节、SHA-256 `0db721808e87d70bd235fa30911251d59f59b25e48fe3f718c4c1a5489b7137b`。快照与分项已写进 `MAC_ARM64_HUMAN_ACCEPTANCE` 新增的「交付快照」节。**未打 tag、未推送 Release、未合并 main**。 |
| 复核四个新测试的变异有效性（2026-12-14 第 203 轮） | [49162206537](https://github.com/bitterSmilezzz/knowflick/actions/runs/49162206537) | `bc014aa2`。**这轮不找新问题，而是回头验证自己加的守卫真的在守。** 四个新测试各做一次变异，全部报红且错误信息精确：`shortcut_mounted`（表里挂 "win" 分组 → 「没有调用 addShortcuts」）、`embed_ui_strings`（换不存在的文案 → 「不在嵌入的前端里」）、`shortcut_capsule`（删 `window.Show()` → 「首次按 ⌥Space 会毫无反应」）、`sync_coverage`（删 else 分支推进 → 「只改收藏也必须推进同步版本」）。**另查空输入保护**：前三个都有「扫到 0 个就 Fatal」的下限；第四个缺一条，且 `syncRevisionOf` 在**任何**查询错误时都返回 0——调用方断言 `after <= before`，两侧都因查询错误返回 0 时 `0 <= 0` 成立、测试报「必须推进（之前 0、之后 0）」，**看上去像「没推进」，实际是查询坏了，会把排查引向错误方向**。改成只有 `sql.ErrNoRows`（合法的「还没有同步状态」）才返回 0，其他错误直接 `t.Fatalf`。这类「错误信息把原因指错」我这几轮反复遇到，所以哪怕不影响能否抓 bug 也修了。`go test ./...` 33 包全绿。**未打 tag、未推送 Release、未合并 main**。 |
| **用已发布 rc2 做升级与回滚闭环**（2026-12-14 第 204 轮） | [49164703340](https://github.com/bitterSmilezzz/knowflick/actions/runs/49164703340) | `d242e29a`。**此前所有升级实验都用 rc3 自己建的库，从没用过真正的 rc2 产物**——这是个实质缺口：真实用户升上来的是 rc2 库。本轮从 Release 下载 `workbench-v0.9.0-rc2` 的 macOS arm64 包（**10,664,128 字节**，与发布清单一致），做完整闭环：**① rc2 建库** → `user_version=0`、**46 张表**；**② rc3 打开迁移** → `user_version=1`、**76 张表**、`quick_check=ok`，日志「资料库完整性检查通过」；**③ 升级前自动快照** → `store/backups/pre-upgrade-20261213-211305.db`，`user_version=0`、46 表（rc2 库原样副本）；**④ 用 rc2 重新打开该快照** → `quick_check=ok`——**回滚可行**。结论：**从已发布版本升级是安全的，升级前会自动留一份能被旧版本打开的快照**。这条此前只有「设计上应该如此」的说明，现在有实测。复跑素材留在 `.scratch/rc2-release/`。**未打 tag、未推送 Release、未合并 main**。 |
| 补齐版本兼容第三个方向：降级到更新版本建的库（2026-12-14 第 205 轮） | [49167351941](https://github.com/bitterSmilezzz/knowflick/actions/runs/49167351941) | `9ae1f6b0`。上一轮做了 rc2→rc3 升级与回滚闭环，本轮核查**用户装了更新版本后退回旧版本**会遇到什么。**实测与核查**：① **只读打开容忍**——`library.Open` 用 `mode=ro`、`migrate=false`，`ensureSchema`/`checkSchemaVersion` 根本不执行，实测 `user_version=2` 的库只读打开**退出码 0、库未被改动**（`user_version` 仍 2、表数仍 1）；符合代码注释的意图「看数据本身不写库，不该因为版本新就拒绝浏览」。② **可写打开拒绝**——`library.OpenForWrite` → `ensureSchema` → `checkSchemaVersion`，版本高于基线时返回「资料库由更新版本的应用创建（结构版本 N，本程序支持到 1），请升级后再打开」。③ 两条都有用例：`TestFutureSchemaVersionIsRejected`、`TestReadOnlyOpenToleratesFutureVersion`，本轮复跑均 PASS。**过程记录**：一开始在 GUI 上测 `user_version=2` 得到退出码 0，看起来像「没有拒绝」；顺着查到应用启动时窗口先起、库后开，且只读探测走 `library.Open`——所以那两个现象各自都符合设计，不是缺口。**至此版本兼容三个方向都有据**：rc2→rc3 升级（实机闭环）、rc3→rc2 回滚（快照可被旧版打开）、新库→旧程序（只读容忍、可写拒绝）。`/tmp` 已清空。**未打 tag、未推送 Release、未合并 main**。 |
| 单实例其实验得了——更正「因锁屏未验证」并记一次误判（2026-12-14 第 206 轮） | [49169529105](https://github.com/bitterSmilezzz/knowflick/actions/runs/49169529105) | `7a71f700`。**上一轮记的「单实例与窗口存在性：未验证（锁屏）」不准确**：那一项的核心两条**不依赖屏幕渲染**。本轮单独验证并通过——干净环境起第一个实例 → 常驻 1 个进程、库正常建出（`knowflick.db`/`-shm`）；再起第二个实例 → **退出码 0、进程数仍为 1、无报错输出**（静默让位）。所以「同一时刻只允许一个实例」已有实测证据，只有「屏幕上有可见窗口」那条要等解锁。**同轮踩到一次误判，值得记**：先用 `pgrep -x KnowFlick` 数进程一直得 0，一度以为「启动即退出、库都没建」；实际是两个原因叠加——① 这个包的进程名是**小写 `knowflick`**，`pgrep -x KnowFlick` 匹配不到；② 05:13 有个**遗留实例一直持有单实例锁**，新启实例被它挡下后静默退出，**那本来就是正确的单实例行为**，被我读成「启动失败」。正确做法：数进程用 `pgrep -fl 'KnowFlick.app/Contents/MacOS'`（按命令行匹配），且验证前先确认无遗留实例。已清理所有遗留实例与 `/tmp` 目录（含一个被遗留实例持续写入的 `kf-upg-*`）。`/tmp` 现为空、进程 0。**未打 tag、未推送 Release、未合并 main**。 |
| 核实「为什么锁屏下窗口数不算数」：CG 有窗口但是空壳（2026-12-14 第 207 轮） | [49171803558](https://github.com/bitterSmilezzz/knowflick/actions/runs/49171803558) | `ec466447`。上一轮我怀疑「脚本拒判锁屏」可能过度保守，于是去验锁屏时 CG 层到底能不能看到窗口。**结果证明脚本是对的**：锁屏时 CG 层**确实看得到窗口**（`cgcount=1`、972×649、layer=0），用 Finder 对照是 `cgcount=0`——**判据本身有分辨力**；**但同一时刻 AX 层只读到 `labels count=1`（应用自己），内容并没有渲染**。所以「CG 有窗口」与「界面渲染出来了」是**两个层**，前者在锁屏下会给出**假阳性**：窗口被创建了，却是个空壳。脚本拒判这一项是必要而非过度保守。这条值得写下来——以后看到 `cgcount=1` 就以为「界面正常」会误判，要同时看 AX 层有没有内容节点。清理后 `/tmp` 为空、无遗留进程。**未打 tag、未推送 Release、未合并 main**。 |
| 逐条核对发布说明五条变化均属实（2026-12-14 第 208 轮） | [49174888555](https://github.com/bitterSmilezzz/knowflick/actions/runs/49174888555) | `4411387a`。**这轮复查发布说明本身**（228 行、6 条变化、8 条已知限制），逐条核对代码，**五条变化全部属实**、没有写「没做的改动」：① 发布范围收窄到 macOS arm64（ADR-0044，`check_release_matrix` 守着）；② 同步通道加密改远端就地加密（`RepushRemote`）；③ 关系字段取值形状收紧；④ 知识测验不再写复习安排——`QuizPage.tsx` 确实只有 `<QuizComponent algorithm="fsrs" cards={cards} />`；⑤ 修复首次按 ⌥Space 无反应——`shortcut_service.go` 里 `window.Show()` 在。**顺带发现我自己的检查方法有假阴性**：核第 ⑤ 条时用 `grep -A2 's.capsuleWindow = window'` 只看了后 2 行就判「没有 window.Show」，实际 Show 在第 6 行——**差一点把一个已修好的问题误报成「代码没改」**。这与我这几轮反复记的教训同源：判据要能真正覆盖目标。另有前一轮同类：用 `pgrep -x KnowFlick` 数进程一直得 0，实际进程名是小写 `knowflick`。知识测验那条补了「可自行核对」（写明 QuizPage 只传 cards、ReviewDeck 按模式切换 recordHistory），让读者能对照源码确认而不只是相信文字。**未打 tag、未推送 Release、未合并 main**。 |
| 补强「只读容忍未来版本」判据 + 一次文档文案误引用（2026-12-14 第 209 轮） | [49178136097](https://github.com/bitterSmilezzz/knowflick/actions/runs/49178136097) | `ff12f333`（重跑后四项全绿）。**发现上一轮的判据不充分**：断言「rc3 只读打开 `user_version=2` 的库、库未被改动」时用的是「表数仍为 1、版本仍 2」——**应用根本没打开库时这两个值也一样**。重做：用**完整的 rc2 库**（46 表）抬到 2，再用 rc3 CLI 只读查询，它**真的读出了结果**（返回合法 JSON 而非报错）、版本仍 2 未被改写——这才证明「确实打开了且没改动」。**同一轮查清一件体验上的事**：GUI 启动时库**并非立刻打开**（`preview.go` 的 `s.open` 由前端请求触发），所以用户装了新版本再退回旧版本时，启动界面**不会当场**提示库版本过高，要等界面请求数据才报错；逻辑本身正确（`TestFutureSchemaVersionIsRejected` 直接调 `OpenForWrite` 验过）。**两次云端红都是非代码原因**：① `check_doc_ui_phrases` 报「「库版本过高」在代码里找不到」——我用引号把它括起来，而那条守卫把这种写法当成「引用界面原文」去逐字找，真实错误串是「资料库由更新版本的应用创建…」；改成不用引号包。② 紧接着 Go 单测 job 报「安装 Linux 系统依赖失败（已重试 3 次）」——**CI 的 apt 源临时故障**，与改动无关，`gh run rerun --failed` 后四项全绿。**未打 tag、未推送 Release、未合并 main**。 |
| 核实 DMG 安装布局与包内属性（2026-12-14 第 210 轮） | [49180816363](https://github.com/bitterSmilezzz/knowflick/actions/runs/49180816363) | `9efc2c22`。**此前从没核实过「用户拿到 DMG 挂载后看到什么」**——而拖拽安装的体验全看这个。实测（不依赖屏幕渲染）：挂载后 `KnowFlick.app` 在、`Applications` 符号链接在（`readlink` 确认指向 `/Applications`）。缺了这个快捷方式，用户得自己去找「应用程序」文件夹，是常见的安装摩擦点。**包内属性**：只有 `com.apple.provenance`（构建产生的正常属性），**没有 `com.apple.quarantine`**——隔离属性由下载渠道加、不是打包时产生的；这与「首次打开需手动放行」一致，也说明安装指南里的 `xattr -dr` 步骤仍然必要。**未打 tag、未推送 Release、未合并 main**。 |
| 补「先拖到应用程序，不要直接从 DMG 运行」+ 一次操作失误（2026-12-14 第 211 轮） | [49182933779](https://github.com/bitterSmilezzz/knowflick/actions/runs/49182933779) | `03c607bf`。**安装指南的 macOS 节通篇没提「不能直接从 DMG 运行」，而它是真实的坑**：2026-12-14 实测，给挂载点里的 app 打上隔离属性（模拟浏览器下载）后运行，日志出现 `sandbox_extension_issue_file_to_process failed … Operation not permitted`；应用当时仍能启动，但这类报错会让「装好了没有」说不清。已在指南最前面补两条理由：① 挂载点只读、`xattr -dr` 对那里不可靠；② 上面的 sandbox 报错。**同一轮我自己犯了一次错并如实记下**：测这条时用 `timeout` 跑挂载点里的二进制、**忘了设 `KNOWFLICK_DEBUG_DATA_ROOT`**，它因此打开了用户的真实库（只做只读完整性检查）。事后核实真实库 `user_version=1`、80 表、`quick_check=ok`、文件 mtime 仍是 11-06，**未被改动**；但这违反了「真实库只读、实验一律用隔离根」的纪律。**未打 tag、未推送 Release、未合并 main**。 |
| 写新的交接文档替代过期 11 天的旧版（2026-12-14 第 212 轮） | [49185254198](https://github.com/bitterSmilezzz/knowflick/actions/runs/49185254198) | `e55cc9d6`。**HANDOFF_2026-12-02 停在 12-03**，而版本已切到 rc3、代码改了几十处、门禁也变了——那份文档已不能用来接手。新写 `docs/HANDOFF_2026-12-14.md`，读一份即可接着干：**关键数字**（版本 `0.9.0-rc3`、包 `.scratch/rc3-verify/`、14,008,952 字节、SHA-256 `0db72180…137b`、分支 `workbench/p3-multidevice`、仅 macOS arm64）**逐项核对过**；**已验证清单**（云端与本机门禁、版本兼容三向、单实例、安装布局、启动不联网）；**必须所有者做的事与理由**（打 tag、解锁看窗口、⌥Space、图标授权、IMAP、真人四项）；**这轮修了什么**（独立审查 7 项 + 1 项确认不需修，含「我曾误判设置回滚窗口需要结构改动」那条）；**容易再犯的坑**（判据要覆盖目标·三次实例、别把工具限制当环境限制、注释不进二进制、`strings` 查不到中文、直接跑二进制会看到旧标题、实验一律用隔离数据根）。**未打 tag、未推送 Release、未合并 main**。 |
| 交接文档补齐验收单第 6、7 节的真人部分（2026-12-14 第 213 轮） | [49189496804](https://github.com/bitterSmilezzz/knowflick/actions/runs/49189496804) | `f033190c`。新交接文档写完后**对照验收单 7 节核「必须你来做」那张表**，发现一处遗漏：第 6 节（安装版测验与温故复习）与第 7 节（重装后从界面读回原库）**虽已有自动取证，但「鼠标点一次的手感」与「换一台机器装一次」仍要真人**；原来把这两节整体归进「已验证」，会让接手人以为完全不用做。已补一行说明。这是**交接文档最容易出的错**：把「主体已自动验过」写成「整节不用做」，接手人就会漏掉尾巴。**未打 tag、未推送 Release、未合并 main**。 |
| **解锁后单实例与窗口存在性全部通过**（2026-12-14 第 214 轮） | [49191573875](https://github.com/bitterSmilezzz/knowflick/actions/runs/49191573875) | `b6e3c585`。屏幕在 09:00 解锁（`CGSSessionScreenIsLocked` 计数由 1 变 0），**立即重跑** `verify_macos_acceptance.sh`：`ok 单实例：第二实例退出码 0，进程数 1，屏幕上窗口数 1`。**「屏幕上窗口数 1」这一项通过了**——此前因锁屏只能记「部分验证」（锁屏下 CG 层看得到窗口、AX 层无内容节点，是空壳）。现在三条判据齐全：**退出码 0、进程数 1、屏幕上有可见窗口**。`EXIT=2` 是预期：⌥Space 因本会话不接收注入的全局快捷键记 SKIP，脚本对 SKIP 返回 2。**至此自动化能验的项目全部通过**，剩下都需要真人或授权：打 tag、图标授权、⌥Space 真键盘、真实 IMAP、真人四项（通知横幅/Finder 拖拽/VoiceOver/标点眼判）与第 6、7 节的手感与换机。**未打 tag、未推送 Release、未合并 main**。 |
| 修正验收脚本把「首启五步」误列为必须真人（2026-12-14 第 215 轮） | [49193952446](https://github.com/bitterSmilezzz/knowflick/actions/runs/49193952446) | `94012bce`。**发现一处自相矛盾**：`verify_macos_acceptance.sh` 有两处（第 19 行注释、第 445 行总结）把「首启五步业务闭环」列进「不覆盖（必须真人）」，而仓库里 `verify_firstrun_five_steps.sh` 明明能验它。**本轮实测**：`--- PASS: TestFirstRunFiveSteps (0.03s)`，五步全成功——① 素材落库；② 转卡成功；③ 牌堆 1 张、正文继承素材；④ 评分 `good` 写入历史且重放幂等；⑤ 备份 5974 字节含库文件。把它列进「必须真人」会让接手人去做已能自动验的事，也让发布门槛看起来比实际更紧。两处都改，并在注释里点明「首启五步不在这里，但也不是必须真人」；交接文档的「已验证通过」清单同步补上这条。**未打 tag、未推送 Release、未合并 main**。 |
| 系统性对账「文档声称 vs 实际」又清两处（2026-12-14 第 216 轮） | [49196138296](https://github.com/bitterSmilezzz/knowflick/actions/runs/49196138296) | `2c84b0cb`。上一轮发现验收脚本把「首启五步」误列为必须真人后，**这轮专门对账所有「必须真人 / 未验证」表述**（只查 macOS arm64 发布相关）。**改了两处，同一类过期**：① `MACOS_ACCEPTANCE_INDEX` 第三节原列 7 项，含「安装版测验」与「重装后由界面打开原库」——**这两项已自动取证**（`ax_click_macos.swift` 走完揭示→四档评分并对照确认测验不写复习安排；`verify_reinstall_ui_macos.py` 覆盖式重装后从界面确认徽标/标题正文/库哈希），真正只剩五项；② `MACOS_RELEASE_GAP` 结论段「第 4 节的 7 项真人验收」同上，实际 5 项。两处都加了时间标注说明**原来为何这么写**（口径变过），而不是直接抹掉。**另核实发布说明的「发布前还要做的事」是准确的**（已标第 6、7 节自动取证、⌥Space 说明也对），不改。至此 macOS 发布相关文档里「声称必须真人」的表述已与实际一致。**未打 tag、未推送 Release、未合并 main**。 |
| 对账「已验证通过」表述：AX 节点数 rc3 上已变为 78（2026-12-14 第 217 轮） | [49199460440](https://github.com/bitterSmilezzz/knowflick/actions/runs/49199460440) | `257bef37`。继续对账，**这轮查的是「已验证通过」表述是否仍成立**（代码改了几十处，有些读数可能失效）。`MACOS_ACCEPTANCE_INDEX` 写「2026-12-10 复测确认界面内容已暴露（非菜单节点 **58–59** 个）」。**实测 0.9.0-rc3（隔离实例）**：`axtree visited=216 menuNodes=138 nonMenuNodes=78 maxDepth=12 truncated=0`——**确实变了，78 不是 58–59**（新增同步/设置等界面元素）。但**结论没变**，界面内容仍对 AX 暴露（`AXStaticText=17`、`AXButton=16`、`AXCheckBox=5`、`AXGroup=26`）。更新写法：保留两组读数并点明**判据是「有没有内容节点」而不是具体数字**——节点数会随版本增加，把某个数字当判据会在下次改界面时误报。**这系列的共同教训：文档里的具体读数最容易过期，而它们常被当成判据。** 首次用 `labels` 命令得到 `count=2`、与文档差很多，改查探针用法后才知道「非菜单节点」对应的是 `axtree` 的 `nonMenuNodes`——**又一次「判据用错命令」**。**未打 tag、未推送 Release、未合并 main**。 |
| 补齐 0.9.0-rc3 的 CHANGELOG 分节（2026-12-14 第 218 轮） | [49204882172](https://github.com/bitterSmilezzz/knowflick/actions/runs/49204882172) | `136c657a` 四项全绿。**从 GA_PLAN §7「发布动作」逐条对出来的缺口**：第 3 条写「CHANGELOG 分节」，rc1/rc2 都有，**rc3 一条都没有**（`grep -n rc3 CHANGELOG.md` 零命中）。后果不是排版问题——用户从 Release 页进去看不到「这版相对上版改了什么」，只能去翻 `docs/` 的发布记录。补六条，逐条对照 `docs/workbench_RELEASE_0.9.0-rc3.md`「相对 0.9.0-rc2 的变化」，不新增该说明里没有的说法。**只改文档、不动产物**：本轮没有重建安装包，DMG 仍是 14,008,952 字节 / SHA-256 `0db72180…9b7137b`，与上一轮登记的完全一致；构建后（04:06）的两个提交 `bc014aa2`（仅 `sync_coverage_test.go`）与 `94012bce`（仅验收脚本）**都不含生产代码**，所以包内代码与当前源码一致这一条仍成立。**另核实一条容易被误当成 0.9 缺口的事项**：GA_PLAN §1 差距表「可靠性」行第三列写「仍缺：异常退出时面向用户的提示」——该表是**三列结构**（项 / 现状 / 到 1.0 要做什么），这句属于**1.0 待办**，不是 0.9 硬门槛；本轮**没有**动它，也没有为此重建 rc3（重建会改变 DMG 哈希与整套验收读数，而它不在发布门槛内）。守卫：`check_doc_consistency` / `check_doc_ui_phrases` / `check_release_notes_sections` / `check_version_sync` / `check_human_gap_coverage` 均 EXIT=0，`check_evidence_runs` 整表 241 行全核。**未打 tag、未推送 Release、未合并 main**。 |
| 在干净副本里按真 tag 路径完整演练发布组装（2026-12-14 第 219 轮） | 无代码改动（本机演练） | 不再只凭「本机跑过」：`git archive HEAD` 解到隔离目录，按 workflow 的真实顺序跑一遍—— ① `check_release_matrix.py` 退出 0（矩阵、组装脚本、待发布文案三处只认 macOS arm64）； ② `assemble --tag workbench-v0.9.0-rc3` 退出 0，`SHA256SUMS.txt` 自校验 OK 且与产物哈希逐字一致； ③ `--print-notes` 选中的是正式说明 `workbench_RELEASE_0.9.0-rc3.md`（不是 DRAFT）。 **三条反向判据都取到真实退出码**：版本与 `package.json` 不符 = **1**、缺产物 = **1**、tag 前缀不符 = **2**—— 有区分度，不是恒绿。**顺带纠正一个方法错误**：第一遍写成 `… | tail -3` 读到 `EXIT=0`， 那其实是 tail 的退出码；重取才得到 1/1/2。屏蔽真退出码的写法会让「该失败的东西失败了」看起来像通过。 **另记一条已被推翻的怀疑**：上次正常退出后 `store/` 仍留 `-wal`/`-shm`，看着像「退出没走收尾」； 但基线实测普通 `sqlite3` 干净关闭时同样留着它们（0 字节 WAL + 32KB SHM，孤立 `t.db` 断言过）， 所以它**不是**判据，据此推断「`OnShutdown` 没执行」不成立。**未打 tag、未推送 Release、未合并 main**。 |
| 给「当前版本必须有 CHANGELOG 分节」补守卫（2026-12-14 第 220 轮） | [49210269382](https://github.com/bitterSmilezzz/knowflick/actions/runs/49210269382) | `068d5dba` 四项全绿。上一轮补了 rc3 分节，但**没有任何东西守着它**——这次是靠人偶然 `grep rc3 CHANGELOG.md` 才发现缺的，下次照旧会漏。新增 `tools/check_changelog_entry.py`：判据刻意窄，只对**已有正式发布说明**的版本要求（-DRAFT 不算，否则每次 bump 都误报）、必须锚定 `## [Workbench <版本>]`（CHANGELOG 里 mac 与 android 是两条版本序列，历史上真有 `## [android-v0.9.0]`，裸版本号会互相误中）、容忍 ` - 日期` 后缀但不接受 rc30 冒充 rc3。8 条反向测试 + 变异验证：恒绿(has_section→True) 报红 3 条、去掉 Workbench 锚定 报红 3 条、无条件要求分节 报红 1 条、按纯前缀匹配版本 报红 1 条；**第四处变异（去掉收尾展开）实测不报红**——`\]` 本身就是边界，这一点如实记下，不当成验过。**同时把 `CHANGELOG.md` 加进两条 paths**：独立审查指出它此前不在任何触发路径里，那样只改 CHANGELOG 时云端不会跑，守卫等于只在「顺手改了别的文件」时才生效（正是「登记了却不跑」那类假绿）；用 `workflow_paths` 实测 push 与 pull_request 两个事件都命中。门禁双向对账通过：门禁调用 112 个脚本、110 已登记、2 显式豁免、0 仅本机。**顺手修掉上一轮我自己造成的表格破坏**：第 219 轮被写成多行，Markdown 会把它渲染成段落而不是表格行——证据表是逐行对账的，行结构坏了 `check_evidence_runs` 就解析不到那一轮。**未打 tag、未推送 Release、未合并 main**。 |
| 发布说明的两处数字核对：哈希归属 + 当前包实测内存（2026-12-14 第 221 轮） | [49214141577](https://github.com/bitterSmilezzz/knowflick/actions/runs/49214141577) | `a86f5a2a` 四项全绿。**通读发布说明（用户真正会读的那份）发现两处会误导**：① 组装那段写「`SHA256SUMS.txt` 自校验 OK，且其中的哈希与构建出的 DMG 完全一致（`77ad9005…`）」——那是 00:09 的构建；此后又修三处代码，04:06 重建得 `0db72180…`（14,008,952 字节），**当前交付包是后者**。只留旧哈希会让读者按新包核对时对不上号。已改成两个时点、两个哈希都写清，并注明两者都只是本机构建、CI 的包与 provenance 仍待发布后核对。② 内存表说物理占用 39–40 MB，本轮对**当前包**四次实测为 **36 / 36 / 36 / 37 MB**（RSS 119 MB），差约 3 MB。**原因判不出**（采样时点、WebView 缓存状态、系统版本都可能影响），但都远在上限 48 MB 内，不构成回归；已把这个差别写进说明，避免后来者把任一组数当常量。顺带修 `verify_release_baseline.py` 的输出排版：原拼成「均在基线内；；同为 RSS 口径」，多出的分号会让人以为中间漏了一段说明。**一条方法记录**：我先用 `python3 -m unittest discover -s tools -p test_check_release_baseline_threshold.py` 跑这个自检，得到 `NO TESTS RAN`——它自带 `main()`、不是 unittest 类。**差点据此报「有测试却没跑」**；直接 `python3 tools/test_check_release_baseline_threshold.py` 才拿到真实结果（「基线上限 48.0 MB、两个参数名都在、超限文案写明判据」），且它**确实**在门禁 `verify_workbench.sh:485` 被调用。判断「某个测试有没有在跑」不能只看 unittest 的汇总行。**未打 tag、未推送 Release、未合并 main**。 |
| 发布链路本身缺守卫：打 tag 那条 workflow 不做版本与 CHANGELOG 检查（2026-12-14 第 222 轮） | [49222084249](https://github.com/bitterSmilezzz/knowflick/actions/runs/49222084249) | `984bea2e` 四项全绿（`c8284f36` 那一轮**真的红过**，见下）。**这是一个此前完全没被看见的结构缺口**：PR 门禁 `workbench.yml` 里守着版本同步与 CHANGELOG，但**打 tag 走的是另一条 workflow `workbench-release.yml`**，那条只跑 `check_release_matrix.py`。也就是说，版本号没同步、或 CHANGELOG 缺本版分节，**在发布那一刻都不会被拦**——rc3 的 CHANGELOG 一条都没有却一路走到发布前，正是这个缺口放过的。两处改动：① 发布 workflow 在「上传到 Release」**之前**新增一步跑 `check_version_sync` 与 `check_changelog_entry`（放在上传前是有意的：这里红就等于没发出去，不会留下一个说明不全的公开 Release）；② 新增 `check_release_workflow_gates.py` 守住这件事本身——7 条用例覆盖「检查排在后面」「上传步骤被删」「两个检查都缺」三种误判方向，三处变异各自报红 1 / 3 / 1 条。门禁覆盖 112→113 个脚本、111 已登记、0 仅本机；`workbench-release.yml` 也加进两条 paths（否则只改它时云端不跑）。**这一轮最有价值的是云端抓到了我自己看不见的错误**：`c8284f36` 的前端守卫报 `test_windows_console`——新守卫打印中文却用了裸 `print`，而仓库规定必须走共享 `emit`（Windows 控制台是 cp1252，裸 print 中文会乱码或抛异常）。**本机跑绿是因为本机是 UTF-8**，这个错误从本机视角根本不可见；修法 `984bea2e` 改用 `emit`，并在 `PYTHONIOENCODING=cp1252` 下实跑两个新守卫确认输出正常、退出 0。这就是「本地绿、CI 红」的典型形态，也是 CI 存在的理由。**未打 tag、未推送 Release、未合并 main**。 |
| 解锁态实跑完整验收 + 把「通知横幅」的前置条件自动构造出来（2026-12-14 第 223 轮） | 无代码改动（本机取证） | 屏幕解锁后（`CGSSessionScreenIsLocked = False`）跑 `verify_macos_acceptance.sh --dmg`：**退出码 2（通过但含跳过，不是失败）**——安装/品牌/许可、隔离首启建库（`quick_check=ok`、`user_version=1`）、单实例含屏幕上窗口数 1 全部通过；跳过两项环境限制（胶囊无菜单入口、⌥Space 在无头会话收不到注入按键）。**这一轮真正推进的是「通知横幅」那一项**：验收单说它要真人，因为它依赖「有可处理事项 + 页面不可见 + 配置允许」三件事同时成立，而空库永远不满足。我用 AX + 隔离库把它**构造了出来**：① 展开「应用」分组（`AXDisclosureTriangle title=应用` 可 AXPress）、点「复盘」（`AXButton title=复盘`，match=1）；② 直接往隔离库写 5 条 `inbox` 素材（`reviewReminders` 的默认阈值 `inboxThreshold = 5`），重启后界面读到 5 条（`素材一…素材五` 逐条可见），复盘页变成 **`AXHeading title=可处理事项（1）`**——从 0 变 1，前置条件成立；③ 点「启用系统通知」（`AXCheckBox`，match=1，退出码 0）。**但 `settings.json` 里没有写进 `systemNotificationsEnabled`**：读源码 `ReviewFactsView.tsx`，开关开启分支是「先申请权限 → 拿不到就**不写设置**并给一句提示（`未获得系统通知权限，设置保持关闭…`）」，所以没写说明权限那一步没过——而**权限框是系统进程、AX 读不到**，本会话既无法确认也没法替用户点「允许」。**结论要分开写**：可处理事项的前置条件已能自动构造（这条以后不必再靠真人造数据），但「横幅到底弹不弹」仍必须真人——它卡在系统授权那一步，不是卡在应用逻辑。这一项**没有**被我偷偷改成通过。**顺带核掉一个自己怀疑的点**：测试中曾出现 `settings.json` 的窗口几何是 `0,0,0,0`，看着像「窗口没了」。用最小尺寸复现后确认 `resolveWindowBounds` 工作正常——`0,0,0,0` 被改写为 `0,31,380,440`，CG 层 `cgcount=1 / width=380 height=440`，窗口真实存在且可交互。不是缺陷，不报。全程隔离数据根，真实库未被触碰；收尾后无 KnowFlick 进程、`/tmp` 为空。**未打 tag、未推送 Release、未合并 main**。 |
| 周复盘/简报标题与统计区间不一致，改为显示真实日期区间（2026-12-14 第 224 轮） | [49239448821](https://github.com/bitterSmilezzz/knowflick/actions/runs/49239448821) | `bda2adce` 四项全绿。**这是本轮唯一一处真实的产品缺陷修复**，两处同一类、此前**零测试覆盖**：① `reviewFacts.ts` 的 `periodLabel("week")` 用 `ceil(getDate()/7)` 算「本月第几个 7 天块」，而聚合用的 `periodStart` 是「周一为始」——**两者不是同一段**。实测 6 个可复现错位：12/14 显示「12月第 2 周」而数据是 12/14–12/20；11/30 显示「11月第 5 周」而数据跨到 12/6；12/31 显示「12月第 5 周」而数据跨年；1/4 显示「1月第 1 周」而起点在 2025/12/29。② `briefing.ts` 的 `weekLabel` 同样用 `ceil(getDate()/7)`，而它的窗口本来就是「最近 `lookbackDays` 天」的**滚动窗口**，跟自然周、跟月内 7 天块都无关——标题更是纯误导。**改法**：标题直接写实际覆盖的区间，且区间用**同一个 `periodStart`** 算，两边不会再漂。跨月写「11月30日–12月6日」，跨年补年份写「2025年12月29日–1月4日」（否则会被读成同年）。**验证要分开说**：`periodLabel("week")` 此前只有 day/month 两条用例，`briefing` 的 `weekLabel` **完全没被覆盖**——直接改完跑绿不能证明任何事。补了 3 条边界用例（跨月 / 跨年 / 自定义回溯天数），两处**精确变异各自只让对应的那一条报错**（其余 14 / 1 条通过），说明用例盯的是修复点而不是搭便车。第一次的粗变异替换了整个 `week` 分支、连带破坏 `periodStart`，报红 14 条——那种变异**证明不了判据精确**，重做成只改标签起点才算。**测试抓到我自己的错**：跨年那一处我先只判了「同年」，输出里却没带年份，新用例当场报 `Expected 2025年12月26日–… Received 12月26日–…`，修完才绿。`KF_SKIP_BENCH=1 verify_workbench.sh web` **退出 0**（含 203 个测试文件、290 个点击处理器、课契约与设计令牌等全部守卫）；`tsc --noEmit` 0 错误；`check_doc_ui_phrases` / `check_doc_consistency` 均通过。**⚠️ 这轮改动了前端源码，因此现有交付包 `0db72180…` 已过期**：前端经 `//go:embed all:assets` 内嵌进二进制，改源码必须重建才会生效。重建与否需所有者决定，本轮**未重建、未打 tag、未推送 Release、未合并 main**。 |
| 把周标签修复写进用户能看到的两份文案（2026-12-14 第 225 轮） | [49245110282](https://github.com/bitterSmilezzz/knowflick/actions/runs/49245110282) | `45b8813e` 四项全绿。**先查归属再写**：用 `git log -S` 追到该缺陷引入自 `b0bca848`（2026-10-25，R4/D03 底座），所以 **rc1 / rc2 都有**，它确实属于「相对 rc2 的变化」，不是本轮新引入的问题。补两处：① 发布说明「相对 0.9.0-rc2 的变化」加第 7 条，写清三个**用户可自行对照**的形态（12/14 显示「12月第 2 周」而数据 12/14–20、11/30 跨月、12/31 跨年），并说明认知简报更严重（它的窗口本就是滚动 7 天）；② CHANGELOG 的 rc3 分节加一行。**为什么这算发布工程而不是排版**：不写的话，用户升级后看到标题变了却不知道是修复，或拿旧说法核对新界面，两者都会导致「以为版本装错了」。守卫：`check_release_notes_sections` / `check_release_matrix` / `check_release_note_is_final --require-sections` / `check_changelog_entry` / `check_doc_consistency` / `check_doc_ui_phrases` 全部通过。**仍未做**：源码已改而交付包 `0db72180…` 未重建（重建需所有者明确授权，未取得）；未打 tag、未推送 Release、未合并 main。 |
| 把「修复真进了包」变成有区分度的判据（2026-12-14 第 226 轮） | [49253838176](https://github.com/bitterSmilezzz/knowflick/actions/runs/49253838176) | `61b62cca` 四项全绿。上一轮修了周标签，但「安装包里跑的到底是不是新逻辑」没有判据——`embed_ui_strings_test.go` 只查四条与本轮无关的文案。**第一版判据我写错了**：加的是 `知识洞察` 与 `–`，而**这两条在旧包里也存在**（旧文案 `第 N 周知识洞察` 里就有「知识洞察」，`–` 来自别处），所以它们是**恒绿的**，等于没守任何东西。实测新旧构建的差异后换成两条有区分度的：① 正向 `日–`（区间由「…日」+ U+2013 + 「…日」拼成，旧文案里没有这个组合）；② **负向**——旧措辞 `周知识洞察` 必须零命中。两条一起才构成「真的换了」：只看新形态可能是别的文案，只看旧形态消失可能是被删了。**两处变异各自报红且报的是对应那句**：把正向判据换成本版不存在的文案 → 报「界面文案 … 不在嵌入的前端里」；把负向判据反过来（`!Contains`）→ 报「嵌入的前端里仍有「周知识洞察」旧措辞」。为了能验证判据，本轮真的重跑了 `vite build` 生成 `apps/workbench-go/assets/dist`（该目录被 gitignore，不入库）；`go vet` 干净、`go test ./...` **33 包全绿**、无 FAIL。**仍未做**：交付包 `0db72180…` 尚未重建（重建与打 tag 都需所有者明确授权）；未推送 Release、未合并 main。 |
| 修掉「已知限制」第 3 条里「未修」与「已修」并存（2026-12-14 第 227 轮） | [49258365143](https://github.com/bitterSmilezzz/knowflick/actions/runs/49258365143) | `724cb3eb` 四项全绿。**这一节是用户最会认真读的地方，而它连着说了两件相反的事**：先写「2026-12-14 独立审查新发现的缺口，**本版未修**」，隔三行又写「**2026-12-14 已修**」。根因不是写错日期，是**改完没回头改那句旧措辞**——同步失效确实已修（`e3e12664`），只有「本版未修」是残留。改法：把那句改成「本版修掉了它的一个静默失效」，并把「仍未验的那一段」收成同步加密那一条。**顺带清掉一处拼接错乱**：原文是「…也没有外部密码学评审。：分片可加密上行…」——句号后挂了悬空冒号，且与开头「同步没有真实端点、没有密码学评审」重复。这是我早前一轮编辑时留下的，本轮一并对齐。守卫：`check_release_note_is_final --require-sections` / `check_release_notes_sections` / `check_doc_ui_phrases` / `check_doc_consistency` / `check_release_matrix` 全部通过。**仍未做**：交付包 `0db72180…` 尚未重建；未打 tag、未推送 Release、未合并 main。 |
| 按当前源码重建 rc3 并在包内核对修复真的进去了（2026-12-14 第 228 轮） | [49263007334](https://github.com/bitterSmilezzz/knowflick/actions/runs/49263007334) | `f362ab63` 四项全绿。上一轮修了周标签，但前端经 `//go:embed all:assets` 进二进制，**旧包 `0db72180…` 不含这个修复**。本轮重建：**14,009,010 字节**（比旧包多 58 字节）、SHA-256 `a662b9f6…`、`hdiutil verify` **VALID**（CRC32 `$DBBB7832`）。**包内核对是决定性判据**：按 UTF-8 字节在 `Contents/MacOS/KnowFlick` 里查——新形态「日–」**4 次**、旧形态「周知识洞察」**0 次**、收尾词「知识洞察」1 次。旧包测不出这个差别，这正是「包跑的是不是当前源码」的可判形态。新包已跑三项：① `verify_macos_acceptance.sh` **退出 2**（DMG 校验与安装、品牌与随包许可、隔离首启建库 `quick_check=ok`/`user_version=1` 全通过；**单实例与窗口一项因锁屏记 SKIP**——脚本明写锁屏下「窗口数 ≥ 1」永远成立、说明不了任何事，拒绝记通过）；② `verify_release_baseline.py` 退出 0：DMG 13.4 MB、**physical footprint 37 MB**、RSS 116 MB，均在基线内（上限 48 MB）；③ `verify_no_network_on_start.py` 退出 0：**30 次采样零条非回环连接**，且先做分辨力对照（对照进程的 LISTEN 能被测到）。文档同步四处：`HANDOFF` 关键数字、验收单交付快照、发布说明的内存节与「两个哈希是哪个包」那段。**旧哈希不做全局替换**——证据表里的历史行与标了「已过期」的段落保留原文，那是当时的事实。**仍未做**：锁屏导致单实例/窗口一项未验（解锁后要补）；未打 tag、未推送 Release、未合并 main。 |
| 第 277 轮：Tone UI Phase 4 — 第一层减法：纯墨主操作、应用四组、「更多」菜单（2026-12-16） | — | 所有者反馈「功能按钮平铺冗余；可多层展示但第一层要简单；UI 元素与整体布局都按 Tone UI」。**① 主操作纯墨**：`--primary = var(--ink)`（浅 #1a1a17 / 深 #f0f0ec）、`--primary-ink` 反白、`--primary-hover`；`.ws-primary`、顶栏「+ 记录」（原先无底色，现在唯一黑色 CTA）、胶囊发送、聊天气泡改用它；系统 AccentColor 只留焦点环与文字链接（Tone 1% 功能色）；删 `--accent-solid` / `--accent-ink`，邮件 checkbox 改 `var(--accent)`。**② 侧栏应用四组**：`APP_NAV_GROUPS` = 学习（知识问答/知识测验）· 洞察（认知简报/复盘/统计）· 记忆（我的记忆/目标/项目记忆）· 产出（产物库/创作台）；当前组自动展开 → 第一层从 10 行变 4 组；温故复习仍固定一级；`.ws-subgroup-summary` 当前组加粗、组内行缩进 22px。**③ ActionMenu**：⋯ 图标触发（aria-haspopup=menu / aria-expanded），面板常驻 DOM 用 hidden 切换（旧测试按文字点 button 的路径不断），打开焦点进第一项，Esc 关闭还焦点，↑↓ 循环，点外面关；SSR 测试 2 条。**④ 页面分层**：认知简报第一层只留「复制 Markdown」，重新分析/存入产物库进「更多」，反馈改 `.ws-action-status` 状态行（已按当前卡片重算）；创作台只留主操作「按证据生成大纲」（改 primary），导出 Markdown/保存为产物进「更多」；产物库头部只剩标题+菜单（刷新/返回简报进「更多」）。**⑤ 测试/文档**：brain_ui_smoke 真实打开菜单后操作并断言第一层只有主操作（+ 菜单收起）；usability_journey 键盘路径加「学习子组按 Enter」；check_doc_consistency 证据串更新、PROJECT_REVIEW 行数回填 2,652→2,703（-675→-624）；UI_DESIGN_SPEC §11.6。验证：tsc ✓；vitest 204 files / **1527 passed** / 5 skipped ✓；check_design_tokens ✓；doc 守卫 ✓；brain_ui_smoke / creative_smoke / usability_journey_smoke / workspace_ui_smoke / taste_usability_gate 全 EXIT=0（taste 含 380px、深浅 AA、焦点环、路由 15 入口）；浏览器 1040×760 截图核对收件箱（黑记录按钮）、应用四组、认知简报更多菜单（打开态 + 重新分析状态行）、创作台。commit `cde5c888`（CI 修复 `bcc8b2c9`）。**CI**：Workbench [49690112824](https://github.com/bitterSmilezzz/knowflick/actions/runs/49690112824) 四项 success；首跑 49688256274 两红——check_doc_ui_phrases 只认 `label=` 属性、不认 APP_NAV_GROUPS 的 `label:` 数据字段（知识测验标签漏采）、brain_ui_smoke 菜单点击 ev 返回 undefined 在 CI 的 agent-browser 上 JSON.parse 失败；修为 regex 认 `label\s*[=:]` + 点击返回 true，本地 brain smoke 41 checks 通过；docs workflow 步骤本地全过（38 tests）。未打 tag、未发布。 |
| 第 276 轮：Tone UI Phase 3 — 15px 排版、双环焦点、overlay 玻璃、宽度锁定 loading（2026-12-15） | — | 承接第 275 轮的待办。**① 排版**：字号阶梯 `--text-meta 12 / --text-sm 13 / --text-control 14 / --text-body 15 / --text-title 17`；`workspace.css` 与 `mail.css` 里散落的 12/13/14px 字面量全部收敛到令牌（仅剩 16px+ 标题）；按钮改用 `--text-control`，正文行高 1.6→1.65。**② 焦点**：`--shadow-focus: 0 0 0 2px var(--bg), 0 0 0 4px var(--accent)` 替代常规控件 outline；浏览器实测「记录」按钮 `outline:none`、`box-shadow` 为 2px 暖白隔断 + 2px 系统蓝外环；贴边的拖拽条/阅读区/行内链接/胶囊窗口仍用内缩 outline。**③ 玻璃三原语**：`--glass-bar-bg`（顶栏）、`--glass-floating-bg`（搜索历史/toast/dialog/窄窗导航）、`--glass-pill-bg`（分段控件当前段），一律 `blur(18px) saturate(1.35)`；`@supports` 与 `prefers-reduced-transparency` 两层退化实色。实测顶栏 `background` alpha 0.78 + `blur(18px) saturate(1.35)`，当前段 alpha 0.76。**④ 宽度锁定 loading**：新增 `BusyLabel`（同格叠放、隐藏方 `visibility:hidden` 仍占宽 + `aria-hidden`），接到 10 处异步按钮；2 条单测；浏览器实测设置页「保存设置」空闲文案 48px / 忙碌文案 58px（hidden）/ 按钮 78px = 58 + 内边距 18 + 边框 2。**⑤ 动效**：清掉全部 3 处 `transition: all`（复习揭示/评分/分段按钮），改列具体属性。**⑥ 规范**：UI_DESIGN_SPEC §11.4/11.5。验证：`tsc --noEmit` ✓；vitest 203 files / **1525 passed** / 5 skipped ✓；check_design_tokens ✓；check_doc_consistency / check_doc_ui_phrases ✓；workspace_ui_smoke EXIT=0（含 13 页 380px）；taste_usability_gate 全 PASS（浅深 AA、24px 点击目标、焦点环）EXIT=0。commit `87b35687`。未打 tag、未发布。 |
| 第 275 轮：按 Tone UI 方向重构设计 Phase 1+2（2026-12-15） | — | 项目所有者看过 Tone UI 两站后要求用其设计美学与动效理念重构应用设计。**① 色板**：`tokens.css` 浅/深色板换 Radix Sand 暖中性（浅 bg #f7f7f5 / surface #ffffff / ink #1a1a17 / muted #504f4a；深 #111110 / #191918 / #f0f0ec / #b3b1a9；selected/hover 同步暖化）；danger 换 Tone 红 #ce2d32。WCAG 实算：muted 7.65/8.21/7.32:1（bg/surface/sunken），深色 8.80/8.19:1，control 3.32/3.11:1，danger 5.19:1。**② 圆角**：Tone 阶梯 sm 6 / control 10 / panel 16 / xl 22 / pill 9999；硬编码 4px(27)+8px(16)+22px(1)+999px(2)=46 处全部收敛到令牌（仅剩 2px 装饰条与 50% 圆点）。**③ 动效**：160ms / cubic-bezier(0.23,1,0.32,1)；按钮 :active 0.98（90ms，禁用不响应）；非集合页 `<main key={page}>` 重挂载 + 180ms/6px page-enter；prefers-reduced-motion 全部归零。**④ 层次**：设置卡 --shadow-card、浮层 --shadow-popover。**⑤ 守卫与规范**：UI_DESIGN_SPEC 新增 §11（取代 §2 色调 / §3 圆角投影 / §7 动效节奏，并标注）；check_design_tokens.py 改按 §11 判圆角，新增「圆角令牌值漂移」判据（自检 10→12 条：旧 4px 字面量现在报红、panel 改回 8px 报红、裸 22px 报红）。验证：`tsc --noEmit` ✓；vitest 202 files / 1523 passed / 5 skipped ✓；workspace_ui_smoke EXIT=0（含 380px 全页断言）；taste_usability_gate 全 PASS（浅深 AA、24px 点击目标、12 控件焦点环）EXIT=0；check_design_tokens ✓；check_doc_consistency / check_doc_ui_phrases ✓；1040×760 浏览器截图核对收件箱空态与设置页。commit `c05a040a`。未打 tag、未发布。 |
| 第 274 轮：修窗口几何全零→最小 380×440 的布局问题（2026-12-15） | — | 读 ai-test 会话写入 `ai-note` 的 #44「Tone UI」后复查 UI：发现 `settings.json` 的 `window` 全 0 时 `resolveWindowBounds` 把它夹到最小 380×440 → 应用每次开在最小单栏（用户：布局还是差一点）。修：`resolveWindowBounds` 把 `width<=0||height<=0` 视作未保存→fallback（居中 1080×720）；`save()` 拒绝写入未就绪 0 尺寸；加 2 条子测试。实测：重置 window 后启动为 **1080×720 @ (195,80)**（此前 380×440 @ (0,34)），三栏布局恢复。`go test .` ✓。commit `d07022ec`。 |
| 第 273 轮：去掉旧壳顶栏（2026-12-15） | — | 用户指出「打开资料库」仍是旧壳残留：删除 `go-preview` 的 `.preview-shared-bar`（资料库名 / 打开资料库 / 启用编辑）与 `ChooseLibrary`/`EnableEditing` 接线，窗口只剩共享 `Workspace`；`preview.css` 再精简。重新打包装到 `/Applications/KnowFlick.app` 并运行：截图为共享工作台自身工具栏，无旧顶栏；二进制「旧版界面」「版本与隐私」=0，「关于 KnowFlick」2（设置页）。commit `037b2044`。 |
| 第 272 轮：删除旧版 Preview 界面，迁到纯共享工作台壳（2026-12-15） | — | 重写 `go-preview/main.tsx` 为纯壳（保留 bridge 标志/崩溃上报/Wails 事件转发/胶囊窗口/错误边界，挂共享 `Workspace`；资料库菜单只留「打开资料库/启用编辑」，去掉「旧版界面」）。删 15 个旧 Preview 组件（AskPanel/AsrPanel/CardLibrary/ClaimLibrary/KnowledgeBases/MaterialLibrary/NoteAttachmentPicker/NoteHistory/PreviewMailbox/PreviewSettings/ReviewDeck/SettingsPanel/sharedAdapters/attachments/embeddingConfig）+ 精简 `preview.css`。`WorkspaceSettings` 末尾新增「关于 KnowFlick」节（版本 + 隐私/许可链接），移除顶栏「版本与隐私」。`quizNoSchedule.test` 删去旧 ReviewDeck 静态契约；`check_about_entry.py` 改看设置页并更新测试。验证：go-preview tsc ✓、workbench tsc ✓、go-preview vite build ✓、vitest 1523 ✓、Go build ✓、guards ✓。 |
| 第 271 轮：响应式布局收官 CI 全绿（2026-12-15） | [49487471668](https://github.com/bitterSmilezzz/knowflick/actions/runs/49487471668) **success** | `d1dac38e`（smoke 380px 断言扩到 13 页）：前端 / race / 浏览器冒烟 / Go 门禁 四项 success。响应式目标收尾：380–1440 全宽度 + 14 页面 + dialog 扫描 0 溢出；5 处缺陷已修；smoke 断言全页。 |
| 第 270 轮：响应式修复 CI 全绿 + smoke 扩到全页（2026-12-15） | [49485692357](https://github.com/bitterSmilezzz/knowflick/actions/runs/49485692357) **success** | `0adbfb62` 四项 success（前端/race/冒烟/Go）。随后把 smoke 的 380px 断言从 3 页扩到 13 页（带数据流程末尾）：EXIT=0；提交 `d1dac38e` 已推并触发新 CI。另测 380px capture dialog（340 宽无溢出）、其余导航入口（手写/语音/转写/笔记转卡/全部笔记/邮箱/订阅源/导入文件/收藏/已归档）无溢出。 |
| 第 269 轮：响应式布局审计 + 380px 溢出修复（2026-12-15） | — | 多视口浏览器扫描（380/480/600/700/820/900/980/1040/1280/1440 × 14 页面）发现 380px 溢出三页：认知简报（`.ws-briefing-head` 3 按钮 nowrap）、创作台（`.ws-creative-body` 240+184 列；长 excerpt 的 `.ws-creative-candidate` align-start 到 1395px）、设置（`.ws-settings-form section` auto 列 362、`.ws-field-grid` 1fr1fr 各 174）。修：≤700px 媒体查询 + 去 briefing inline nowrap + 候选子项 max-width:100%/overflow-wrap:anywhere。验证：380 全页面 badCount=0（空态+有素材）；workspace_ui_smoke（新增 3 条）**EXIT=0**；vitest 1524 ✓；tsc ✓。commit `0adbfb62`。 |
| 第 268 轮：main 合并后 CI（2026-12-15） | Workbench 49452011497 **success** · 文档一致性 success · Android 49452011534 failure · Desktop 49452011594 failure | main 到达 3e464812。Android：R8 missing class `javax.xml.stream.XMLInputFactory`（`WebDavSyncAdapter.parsePropfind`）；Desktop：Windows(msi) `:shared-data:jvmTest` 164→32 失败 IllegalStateException（Linux deb、macOS dmg 成功）。两 workflow 只在 main push 跑，上次 main 成功 11-29（be8194bb）→ 840 提交期间潜伏；按 ADR-0044 属暂缓平台，记录不修，不阻塞 0.9 macOS 交付。 |
| 第 267 轮：完全授权后合并 main（2026-12-15） | 文档一致性 49452011569 success；Workbench [49452011497](https://github.com/bitterSmilezzz/knowflick/actions/runs/49452011497)、Android 49452011534、Desktop 49452011594 in_progress | 所有者「完全授权」→ goal resume（修订 8）→ `origin/main` 为 merge-base（be8194bb）、分支领先 840 落后 0 → `git checkout main && git merge --ff-only origin/workbench/p3-multidevice` → push main `be8194bb..88445ecc`。远端 main SHA = 88445ecc。 |
| 第 266 轮：post-release CI 全绿（2026-12-15） | [49442200570](https://github.com/bitterSmilezzz/knowflick/actions/runs/49442200570) **success** | `69f57756`：前端（含 emit 修复）/race/浏览器冒烟/Go 门禁四项 success。0.9.0-rc3 已发布，发布后修复全绿。 |
| 第 265 轮：CI 抓到新脚本未用共享 emit（2026-12-15） | [49441178598](https://github.com/bitterSmilezzz/knowflick/actions/runs/49441178598) failure → [49442200570](https://github.com/bitterSmilezzz/knowflick/actions/runs/49442200570) | `test_windows_console.py` 报 `github_release_notes.py` 打印中文却没用 `from windows_console import emit`（Windows cp1252）。改用 emit（stdout + stderr）后：test_windows_console **6 ✓**、release note 14 ✓、matrix 13 ✓。commit `69f57756`。 |
| 第 264 轮：清理 HANDOFF 残留的 tag 前字样（2026-12-15） | — | 删掉「打 tag 前建议…」过期句子（tag 已发）；dispatch workbench CI [49441178598](https://github.com/bitterSmilezzz/knowflick/actions/runs/49441178598)（`6dcceae7`）盯新提交全绿。 |
| 第 263 轮：Release 正文相对链接修复（2026-12-15） | — | 发布后实测 GitHub Release 页 6 个链接 5 个 404（正文按仓库根解析 docs-relative 链接；rc2 同病）。① `gh release edit --notes-file` 只把链接前缀 docs/（文字未改），复检 6/6 200；② 根因修复：新增 `tools/github_release_notes.py`，`assemble_workbench_release.sh` 发布分支用归一化后的正文 `--notes-file`（仓库文档原样不动）；③ `test_check_release_note_is_final.py` 14 ✓、`test_check_release_matrix.py` 13 ✓（两条反向测试改临时 -DRAFT.md，不再依赖 rc3 未发布）；gate 守卫 ✓。commit `2a24b1da`。 |
| 第 262 轮：发布附件验收通过（2026-12-15） | `.scratch/acc-released-261.log` | 对 `gh release download workbench-v0.9.0-rc3` 的 DMG（`597d9138…`）跑 `verify_macos_acceptance.sh --dmg` → **EXIT=2**：品牌/许可、隔离建库 `quick_check=ok`、**窗口项 PASS（窗口数 1、第二实例退出码 0、进程数 1）**；仅 ⌥Space 注入与胶囊菜单 SKIP。 |
| 第 261 轮：0.9.0-rc3 已发布（2026-12-15） | [49438340768](https://github.com/bitterSmilezzz/knowflick/actions/runs/49438340768) **success** · [Release](https://github.com/bitterSmilezzz/knowflick/releases/tag/workbench-v0.9.0-rc3) | 授权后推 tag `workbench-v0.9.0-rc3` → `ddfaa831` → package job（3m47s）成功 → 组装并上传 Release 附件（22s）成功。Assets：DMG 13,989,662 B，SHA-256 `597d9138733bd7c4845dacf3b7fe5c8a52dabca90b6154da6333b489be64e905`（`shasum -c` OK）、SHA256SUMS.txt；CFBundleVersion **1843**；prerelease、非 draft；`verify_release_provenance.py --require workbench-v0.9.0-rc3` → 完整性一致、来源可验证。`gh release download` 存 `.scratch/released-rc3/`。 |
| 第 260 轮：所有者授权后打并推送 `workbench-v0.9.0-rc3` tag（2026-12-15） | [49438340768](https://github.com/bitterSmilezzz/knowflick/actions/runs/49438340768) 已触发 | 用户口头授权「我授权」→ goal resume（revision 6）→ annotated tag 指向 `ddfaa831` 并 push origin。triggered push run（package → 组装/attest/publish → provenance 验证）排队中。 |
| 第 259 轮：tag 前守卫与 CI 包基线复验（2026-12-15） | — | `check_version_sync.py` ✓、`check_changelog_entry.py` ✓、`check_release_matrix.py` ✓；对 CI 包 `d6166322…` 跑 `verify_release_baseline.py` → **RC=0**（DMG 13.3 MB、物理 40 MB、RSS 128 MB）；`verify_unsigned_install.py` → **EXIT=0**（xattr 后能启动建库）。仍无 rc3 tag；须授权。 |
| 第 258 轮：fetch-depth 修复后 CI 包 CFBundleVersion=1837（2026-12-15） | [49430499638](https://github.com/bitterSmilezzz/knowflick/actions/runs/49430499638) **success** | 新 artifact SHA `d6166322…`、13,989,677 B；Info.plist CFBundleShortVersionString 0.9.0、**CFBundleVersion 1837**（修复前 1）。对照前一 CI 包（8b14c626…）仅构建号/时间差异。正在对新包复跑验收。 |
| 第 257 轮：解锁后验收窗口项通过（2026-12-15） | 见 `.scratch/acc-ci-256.log` | 对 CI artifact（SHA `8b14c626…`）跑 `verify_macos_acceptance.sh --dmg` → **EXIT=2**：安装、品牌/许可、隔离建库 `quick_check=ok` 全过；**单实例：第二实例退出码 0、进程数 1、屏幕窗口数 1 → PASS**（此前因锁屏一直 SKIP）。仍 SKIP：⌥Space 注入按键（会话限制，只能真人）、胶囊窗口菜单无入口。真人项：通知/Finder/VoiceOver/标点。 |
| 第 256 轮：Release 打包成功但 CFBundleVersion 受浅 clone 影响（2026-12-15） | [49366120095](https://github.com/bitterSmilezzz/knowflick/actions/runs/49366120095) **success** | 下载 artifact：SHA `8b14c626…`、13,989,667 B、`hdiutil verify` VALID；包内「日–」×4、「周知识洞察」×0。与本地包（`3753e243…` / 14,013,357 B / CFBundleVersion 1814）不同：**CI 浅 clone 使 `git rev-list --count HEAD`=1** → CFBundleVersion=1（Info.plist），二进制也因 build path 不同而不同。修：package job checkout 加 `fetch-depth: 0`（`ae6781e3`）；新 run [49430499638](https://github.com/bitterSmilezzz/knowflick/actions/runs/49430499638) 已 dispatch。 |
| 第 255 轮：Release 第三轮 dispatch（2026-12-15） | [49366120095](https://github.com/bitterSmilezzz/knowflick/actions/runs/49366120095) **in_progress** | 本次拿到 runner（非长期 queued）；轮26 提交时仍在跑。绿后拉 artifact 对比 `3753e243…`。 |
| 第 254 轮：手动发布包自检通过（2026-12-15） | — | `shasum -a 256 -c .scratch/rc3-head-234/SHA256SUMS.txt` **OK**；`hdiutil verify` **VALID**。尚无 `workbench-v0.9.0-rc3` tag。 |
| 第 253 轮：手动发布清单 + SHA256SUMS（2026-12-15） | — | `.scratch/rc3-head-234/SHA256SUMS.txt` + `workbench_MANUAL_RELEASE_0.9.0-rc3.md`。 |
| 第 252 轮：取消僵死 Release run（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) → cancelled | 长期 **queued**、steps=0，`gh run cancel` 释放队列。发版路径：授权 tag / 非高峰 dispatch / 本机 DMG `3753e243…`。 |
| 第 251 轮：轮22 盯 49363111801（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) **queued** | 触发 11+ min 仍无 step（job steps=0）；上一跑 49359380299 同类 15min failure。本机 SHA 仍 `3753e243…`。等待：授权 tag / 手动 DMG / runner 空闲。 |
| 第 250 轮：49363111801 持续 queued（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) | Goal 轮21 仍 queued（无 conclusion）。发版阻塞未变：tag 授权、runner、真人项。建议：非高峰重跑 release 或本机 DMG 手动发布。 |
| 第 249 轮：Goal 轮 20 快照（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) queued | **可自动项已就绪**：047abcf0 门禁 success；本机 DMG 3753e243…；文档/tag 清单/HANDOFF 退路。**阻塞**：① 所有者授权 tag ② GH macOS runner ③ 真人/GA 项。objective 不可 complete。 |
| 第 248 轮：49363111801 仍 queued ~7min+（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) queued | 第二轮回排队；无 artifact。发版路径见 HANDOFF：tag 授权 / 本机 DMG 3753e243… / 稍后重跑。 |
| 第 247 轮：49363111801 仍 queued（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) | 重试 run 触发后仍排队；HANDOFF 已写 runner 失败时的本机 DMG 退路。tag 仍须授权。 |
| 第 246 轮：重试 Release 打包（2026-12-15） | [49363111801](https://github.com/bitterSmilezzz/knowflick/actions/runs/49363111801) queued | 49359380299 runner 容量失败后再次 `workflow_dispatch`（不打 tag）；+90s 仍为 queued。备案 DMG `3753e243…` 不变。tag 须授权。 |
| 第 245 轮：Release CI 因 runner 容量失败（2026-12-15） | [49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299) **failure** | 非代码：`The job was not acquired by Runner… after multiple attempts`（macOS arm64 托管 runner 排队超时）。本机备案 DMG `3753e243…` 仍有效；`047abcf0` 门禁 success。可重跑 dispatch 或授权 tag 后重试；亦可用本机包做对外分发前的验收。 |
| 第 244 轮：Release run 排队 >13min（2026-12-15） | [49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299) **queued** | job 151901945330 自 18:22Z 起 queued、steps 未开始（GitHub macOS runner 容量，非构建失败）。本机备案 DMG `3753e243…` 仍有效。正式发版 push tag 也会占用同类 runner。 |
| 第 243 轮：Release run 仍 queued（2026-12-15） | [49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299) | 触发约 6–10 min 后仍为 **queued**（macOS runner 排队，非代码问题）。绿后拉 `workbench-dmg` artifact 核 SHA。tag 授权弹窗超时。 |
| 第 242 轮：盯 Release 打包 run（2026-12-15） | [49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299) queued→待绿 | HEAD `4f3ad17f`（仅文档在 047abcf0 之后）；未打 tag。绿后下载 artifact 核 DMG SHA 并写入本行。授权 tag 弹窗超时。 |
| 第 241 轮：Release 仅打包演练（2026-12-15） | [49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299) 排队/进行中 | **未推 tag**。`workflow_dispatch` 且 tag 留空 → CI 按当前 HEAD 打 macOS arm64 DMG，供与 `3753e243…` 对照。打 `workbench-v0.9.0-rc3` 仍须所有者授权。 |
| 第 240 轮：发布清单（2026-12-15） | — | 新增 `workbench_RELEASE_TAG_0.9.0-rc3.md`；047abcf0 门禁已绿；打 tag 仍须授权。 |
| 验收索引对齐 tag 前 DMG + HANDOFF 下一步（2026-12-15 第 239 轮） | — | `MACOS_ACCEPTANCE_INDEX.md` 增加当前交付快照；HANDOFF 建议命令指向 `rc3-head-234` 并注明 CI 已绿。打 tag 弹窗超时，仍须所有者授权。 |
| CI 047abcf0 四项全绿（2026-12-15 第 238 轮） | [49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) **success** | Ubuntu **Go 门禁**（含反向互通+夹具）27m；前端/race/浏览器冒烟均 success。本机 `go test ./internal/library ./internal/materials` 绿。Tag 前 DMG `3753e243…`（`rc3-head-234`）。打 tag 仍待所有者授权。 |
| 第 237 轮：等 macOS 门禁 job（2026-12-15） | [49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) | `047abcf0`：浏览器冒烟/前端/race **success**；**Go 单测** 单独 **in_progress**（14 步，已 20+ min，日志未完成前不可判）。弹窗授权 tag **超时**；打 tag 仍阻塞。 |
| 第 236 轮：盯 CI + 本机冒烟（2026-12-15） | [49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) 进行中 | `047abcf0`：前端/race/浏览器冒烟 job 已过。本机 `verify_workbench`：首次因浏览器槽占用全挂；槽空闲后 `run_all_smokes` 仍 1+ 失败（1420 未起 / Vite 动态 import）。云端浏览器冒烟已绿，不以本机并发环境为发布阻塞。 | `047abcf0` 前三项 job 已过；本机 `verify_workbench` 冒烟因 **浏览器测试槽占用**（并行 `run_all_smokes`）批量失败——环境约束非代码回归；待槽释放后重跑 `run_all_smokes.sh`。 |
| tag 前 DMG 按 047abcf0 重建（2026-12-15 第 235 轮） | CI [49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) 进行中 | `.scratch/rc3-head-234/`：14,013,357 B、SHA `3753e243…`、`hdiutil verify` VALID、`verify_release_baseline` 绿。本机 `tsc` 绿。云端四项待 `047abcf0` 跑完。 |
| 交付文档对齐 HEAD DMG + 修 notesEditorGuards 类型（2026-12-15 第 234 轮） | （待推送后补 run） | 验收单/发布说明/HANDOFF 增加 **2026-12-15** 交付快照（`4ec0e861…`），旧 18:12 包标过期。`notesEditorGuards.test.ts` 用 `emptyNotesState` 修 tsc（`membership` 缺失导致 CI/本机门禁红）。 |
| 按 HEAD 重建 rc3 DMG + 修来源标签守卫（2026-12-15 第 233 轮） | （待推送后补 run） | `package_workbench_go.sh --out .scratch/rc3-head-233`：14,013,359 字节、SHA-256 `4ec0e861…`、`hdiutil verify` VALID；包内「日–」4 次、「周知识洞察」0；`verify_release_baseline.py` 绿。`verify_macos_acceptance.sh --dmg` **EXIT=2**（锁屏 SKIP单实例，其余自动项过）。CI `04c4e465` 因测试夹具误写 `SourceType: capture` 触发「来源标签」红；改为 `manual` 后 `check_source_labels.py` 绿。HANDOFF 交付快照已指向新 DMG。 |
| 前端覆盖率门禁回归：抽出 notesEditorGuards 并补测（2026-12-15 第 232 轮） | （待推送后补 run） | `NotesView.tsx` 新增冲刷/导出逻辑未测，全量 `npm test` 后行覆盖 52.87% 跌破基线 53%（容差 0.1）。抽出 `notesEditorGuards.ts`（`noteForExport` / `flushAllDirtySessions` / `flushDirtySessionsForBackup`）+ 6 条单测；全量覆盖 **52.98%**，`check_coverage_baseline.py` **EXIT=0**。同步更新 `HANDOFF_2026-12-14.md` 记 230–231 轮与「DMG 须按 HEAD 重建」提醒。 |
| 独立审查修同步与笔记丢稿：6 处真缺陷（2026-12-15 第 231 轮） | （待推送后补 run） | **同步（Go）**：① `UpdateMaterialStatus` 现与 `touchSyncStateTx` 同事务；② `SaveImportedMaterial` 插入后登记 `sync_state`（剪藏/订阅/邮件摘要路径）；③ `BackfillSyncState` 含回收站笔记，且 `registerSyncState` 从实体表读 `deleted_at` 写墓碑（已删笔记/素材不再「删除还魂」）。**笔记 UI**：导出 Markdown/合集用 `effectiveNote()`；备份 flusher 冲刷全部脏会话；跨笔记替换/撤销/重做前先 `flushAllDirtySessions`+`refresh` 再重算命中，失败则拒绝并提示（不再静默丢后台会话草稿）。守卫：`go test ./internal/library/` **全绿**（+4 条判据）；`go test ./internal/materials/` 绿；`npx tsc --noEmit` 绿。**CI**：`6ef976ab` 对应 workflow **SUCCESS**（49341136764）。**仍未做**：未重打 rc3 DMG；未打 tag / 未推送 Release / 未合并 main。 |
| 去掉 ⌥Space 验收里的伪证据：真读日志 + 分拆前台前提（2026-12-15 第 230 轮） | （待推送后补 run） | **独立审查第 229 行里一句「应用日志里没有全局快捷键未注册」是错的**——当时脚本从没打开隔离数据根下的按天日志，却把这句写进标准输出，属于本仓明令禁止的伪证据。本轮改法：新增 `shortcut_registration_status`（`failed` / `ok` / `unknown` 三态；**没日志 ≠ 注册成功**）；合成 ⌥Space 后若日志含失败句 → **exit 1 真缺陷**；日志干净 → SKIP 并写明依据；无日志 → SKIP「无日志可核注册状态」。**另一处**：Finder 没到前台时不再打印「当前会话不接收注入按键」（没测过就不写），改 `FINDER_FRONT` 与 `SELFCHECK` 两个变量，避免 ⌥Space 跳过项记两次。守卫：`python3 tools/test_verify_macos_acceptance.py` **23 条全绿**（+7，含三份日志夹具 + 静态契约）；`bash -n tools/verify_macos_acceptance.sh` 通过。本机 `./tools/verify_workbench.sh` **EXIT=0**（前端+Go+静态守卫+浏览器冒烟全过；`desktop_external_write_smoke` 按设计 SKIP）。**仍未做**：未重跑整包验收 DMG（需解锁且不抢前台）；未打 tag、未推送 Release、未合并 main。 |
| 解锁后补验单实例，并把 ⌥Space 的判据从 FAIL 更正为 SKIP（2026-12-14 第 229 轮） | `229a8fd0`（云端未跑该项，只有脚本改动） | 屏幕解锁后重跑完整验收，**退出码从 1 变成 2**（通过但含跳过，不是失败）。**补验成功的一项**：单实例与窗口存在性——第二实例退出码 0、进程数 1、屏幕上窗口数 1。上一轮锁屏时这一项按脚本设计记 SKIP（脚本明写锁屏下「窗口数 ≥ 1」永远成立、说明不了任何事），本轮解锁后才真的验到。**更正一项判据**：⌥Space 原先判 FAIL（前台确实是 `com.apple.finder`、cliclick 退出 0、胶囊没出现）。查 Wails 源码后确认**不是产品缺陷**：全局热键走 Carbon `RegisterEventHotKey`（`wails/v3/pkg/application/global_shortcut_darwin.go` 注释也写明「与 CGEventTap / NSEvent global monitor 不同，不需要辅助功能权限」），那是**系统级 HID 热键注册、不经过普通事件队列**；cliclick 发的是合成事件，Carbon 不会把它当热键触发。所以这条自动化路径对这类热键本来就无效——既不能记 FAIL，也不能反过来当通过，改记 SKIP。**可自动的那部分反而核到了**：应用日志里没有 `全局快捷键未注册：…`（`main.go` 注册失败时会打印那句）→ **注册本身是成功的**。这比原来的「跳过什么都没验」多了一层结论。**顺带修掉自检自身的脆弱点**：`osascript … Finder activate` 会静默失败（实测当时前台仍是 Tabbit Browser），于是系统级自检读到另一个 App、判据失效，把「环境不接收注入按键」错记成「产品没响应」。现在先轮询确认 Finder 真到前台再发键；切不过去就直接 SKIP 并写明当前前台是谁。脚本自检 **16 条全过**。**过程记录**：中途我把 `fi` 误写成 `]`，`bash -n` 当场报 `syntax error: unexpected end of file`，改完才通过——这类结构错误不能靠「看起来差不多」。另有一次用空提交承载说明，随即 `git reset --soft` 撤销，改回「先写证据再提交」。本轮起按所有者要求改为**后台操作**：验收在后台跑，不切换前台、不弹窗。**未打 tag、未推送 Release、未合并 main**。 |
| 重装后从界面读回原库 + 量准 AX 文本缺口范围（2026-12-11 晚） | [48765071272](https://github.com/bitterSmilezzz/knowflick/actions/runs/48765071272) | `fcb5684a` 四项全绿。**E3 第 7 项又补上一半**：新增 `tools/verify_reinstall_ui_macos.py`，覆盖式重装后**启动界面**确认侧栏徽标显示 1 条笔记、笔记页可打开，并核对重装前后库哈希一致、`quick_check=ok`（本机实跑退出 0）。**判据不是笔记标题**：实测笔记编辑器内容不暴露给 AX（只有 `AXGroup` 结构），拿标题当判据会假阴性；改用侧栏徽标（来自 `readNotes(dir)`，是真从库读出的数）。**同轮量准了缺口范围，避免被读成「整个界面都读不到」**：设置页 359 个非菜单节点、120 个 `AXStaticText`/13 个 `AXTextField`/21 个 `AXHeading`；卡片详情可读 `AXHeading title=卡片标题`；测验页可读四档与卡标题；**当时写成「只有笔记编辑器那块是 AXGroup-only」是错的**：那是空态取样（未选中笔记时编辑器本就没有内容）。选中后 nonMenuNodes 从 78 涨到 186、AXTextField 从 0 到 10，标题与正文都读得到，**没有已知的 AX 文本缺口**；同轮还发现探针 labels 默认只列 40 条、元素多的屏会被截断，已加 --limit 并把 truncated 当失败。自检 6 条（含「非 macOS 记 SKIP」的真子进程注射、徽标解析、缺口必须被写明），接入门禁。**尚未验**：VoiceOver 的朗读质量（念得顺不顺、长文漫游是否连贯）——那是体验问题，不是「读不到」。 |
| 更正：笔记编辑器其实可读 + 探针 labels 加 --limit（2026-12-11 晚） | [48771128322](https://github.com/bitterSmilezzz/knowflick/actions/runs/48771128322) | `670e7fa4` 四项全绿。**上一轮「笔记编辑器不暴露给 AX」是错的**：当时没选中笔记，看的是空态。选中后 `nonMenuNodes` 78 → 186、`AXTextField` 0 → 10，列表项 `AXStaticText` 含标题与正文、编辑器给出 `AXTextField title=笔记标题`——**没有已知的 AX 文本缺口**。同轮还发现探针 `labels` 默认只列 40 条、元素多的屏会被截断，看起来像「没有这个元素」；已加 `--limit`（默认仍是 40，避免整屏文案倒进终端），工具里把 `truncated != 0` 当失败。`verify_reinstall_ui_macos.py` 判据因此补成**两层**：徽标证「界面读到了库」，列表项 + 选中后的标题输入框证「界面读得出内容」；实跑退出 0。**教训**：「取样看不到」与「本来就没有」是两件事——空态取样和截断取样都会把前者写成后者，要下否定结论先确认取样条件。5 处文档与证据表该行已同步更正并保留更正过程。 |
| 解锁态复测按键注入 + 修掉通知开关的错误路径（2026-12-11 晚） | [48774299220](https://github.com/bitterSmilezzz/knowflick/actions/runs/48774299220) | `27085d16` 四项全绿。**⌥Space 的 SKIP 结论在解锁后依然成立，且对照更强**：AXIsProcessTrusted=True（授权在）、⌘Tab 发下去前台应用完全没变（连系统级快捷键都收不到）、⌘3 在应用前台时也不切页——这是会话/焦点层面的事实，与锁屏无关，也不是快捷键注册问题。已写进 `verify_macos_acceptance.sh` 的 SKIP 理由。**同轮修掉验收单第 1 项的错误路径**：原文「设置页 → 打开系统通知」，而设置页没有这一项；开关实际在**复盘页**（`ReviewFactsView` 的 `systemNotificationsEnabled`，`aria-label=启用系统通知`）。按原路径找不到开关会误判成「没有通知功能」。另补：安装版 bundle id 是 `app.knowflick.workbench`，与 Go 侧单实例锁的`com.knowflick.workbench` 不是同一字符串。**过程记录**：本轮中途屏幕再次锁上（`session_locked=1`），随即所有界面读数变成 `labels count=1`；上一轮加的锁屏判定让这类状态记 SKIP 而不是缺陷，避免了又一次误判。 |
| 拖拽去向抽成纯规则并补测试（2026-12-11 晚） | [48778326255](https://github.com/bitterSmilezzz/knowflick/actions/runs/48778326255) | `23020032` 四项全绿。`knowflick:dropped-files` 这条链（Go 发事件 → go-preview 转发 →Workspace 按扩展名分流）此前**零测试覆盖**；它决定拖进来的 `.kfbackup` 是「恢复」还是「当普通文件导入」，判错会把备份包当文本塞进笔记。抽出 `dropTarget.ts` 并补 6 条测试（含「混着一件备份时**整批**走恢复」「扩展名不区分大小写」「空批次无去向」），两个变异各自报红并点名。**一次方法失误也记下**：首次做大小写变异时 Python 转义写错、替换没生效，测试自然全绿——重做后才作数；变异验证本身也要确认「变异真的落上了」。同轮 `check_doc_consistency` 抓到 `PROJECT_REVIEW` 里 Workspace 行数声明静默过期（2,642 → 实测 2,644），已回填。验收单第 3 项同步写清：**你要验的是物理拖拽这条路通不通**，分流规则已有守门。 |
| 标点挤压那条结论变成可复跑测量（2026-12-11 晚） | [48782677837](https://github.com/bitterSmilezzz/knowflick/actions/runs/48782677837) | `88432aa2` 四项全绿。`text-spacing-trim 在本机零效果` 这条结论此前**只有一次性记录、没有脚本**，而验收单第 5 项「眼判」正靠它支撑。新增 `tools/check_text_spacing_trim.mjs`：量同一段全角标点文本设与不设的**渲染宽度**。2026-12-11 复跑：`supports = true`，不设 1072.00 px / 设了 1072.00 px，**差 0.00**（当年 208→208，样本更长、结论相同）。所以「不新增该属性」有据可查，不是没试过。**边界写死在输出里**：只说明「有没有变化」，不说明「好不好看」——字距是否悦目只能人眼判；有变化与没变化两种情况都有明确结论句。5 条契约自检，两个变异各自报红（只用 supports 判 → 报红；删掉「不说明好不好看」那句 → 报红）。接入门禁并登记进验收索引。**仍未验**：安装版 WebView 与浏览器之间的排印差异，以及好不好看。 |
| 方向键与 Shift 范围多选抽纯规则 + 随机对拍（2026-12-11 晚） | [48789225566](https://github.com/bitterSmilezzz/knowflick/actions/runs/48789225566) | `55e44af6` 四项全绿。这段逻辑原先内联在 Workspace 的 keydown 里、**零测试覆盖**，而它算出的区间直接喂给 `runOnSelectedCards` / `archiveSelectedMaterials`——两者都会真的 `storeCardList` 写库，端点错一个就是改错一整段数据。抽出 `keyboardSelection.ts`，补 10 条行为用例 + 3 条随机对拍（把原内联逻辑逐字抄成基准，固定种子跑 3000 / 2000 组比对）。**对拍当场抓到一处真实不等价**：无锚点且无选中项时，旧代码 `Math.max(0, findIndex(...))`把 -1 夹成 0，一次 Shift+方向键就选中「开头到光标」整段；初版写成返回空集合。改它会改变批量操作作用集合、属产品决策，故改为精确复刻，并钉进用例与 SMOOTHNESS 的已知行为。两个变异各自报红（区间差一 → 7 条失败；方向反了 → 3 条失败）。同轮守卫抓到两处并已修：对拍断言写在 for 循环里会静默通过 → 改为物化数组并在循环外断长度；PROJECT_REVIEW 的 Workspace 行数声明过期（2,644 → 2,646）。**未验**：真实键盘操作下的手感（这一段属真人走查）。 |
| 改准 Shift 多选边界严重性 + 补齐已自动化清单（2026-12-11 晚） | [48792320502](https://github.com/bitterSmilezzz/knowflick/actions/runs/48792320502) / [48794062697](https://github.com/bitterSmilezzz/knowflick/actions/runs/48794062697) | `9f232fc7` 与 `d9008bef` 各四项全绿。**上一轮把那个边界说得过重，本轮改准**：`Workspace.tsx:778` 的 `selected` 是 `filtered.find(...) ?? filtered[0]`，无显式选中时自动回退到第一项，所以锚点几乎总有值；真正会走到「无锚点」的只剩「已有选择的第一个 id 已被筛掉/删除」。所以**不是要紧缺陷、不必单独修**；行为保持不变（改它会改变批量操作作用的集合），但文档、代码注释与用例措辞都按事实改准，避免后来者被上一轮描述误导去修一个很少发生的边界。同轮补齐验收单末尾的「已经自动化、不需要你再做」表：安装版测验评分、重装后界面读回、拖拽去向、键盘多选、标点测量、启动耗时三检查点**都没列进去**，照旧表读会重复做或误判覆盖，现补 6 行并写清各自证据与量到的数值。 |
| 给 EnableFileDrop 加守卫（2026-12-11 晚） | [48797185720](https://github.com/bitterSmilezzz/knowflick/actions/runs/48797185720) | `ac8ffba1` 四项全绿。`EnableFileDrop: true` 是「一行配置决定一条功能」，此前**零测试覆盖**：macOS 原生层不显式开启，WebView 就收不到拖进来的路径，前端 `knowflick:dropped-files` 链路**静默失效**（不报错、不写日志、用户拖了没反应），误删或改成 false 都不会被任何现有测试发现。把主窗口选项抽成 `buildMainWindowOptions()` 并断言四条（开关为 true、标题/URL 非空、四个尺寸为正、最小尺寸不大于初始尺寸）。两个变异各自报红并点名（改成 false → 「…静默失效」；MinWidth 1200 → 「最小尺寸大于初始尺寸」）。`go vet` 与 `go test ./...` 全过；Go 测试声明 652 → 653。验收单第 3 项据此把覆盖层次写清：**前端规则与原生开关都有守卫**，剩下要真人验的确实只是「拖一下有没有反应」。 |
| 解锁会话补齐三检查点 + 修掉反转结论的计数缺陷（2026-12-11 晚） | [48747174227](https://github.com/bitterSmilezzz/knowflick/actions/runs/48747174227) | `ed1b02aa` 四项全绿。机器解锁后（`CGSSessionScreenIsLocked` 键不存在）实跑：**直接 exec** 窗口 348/375/369 ms、内容区 **519/607/556 ms**；**`open -n`** 窗口 415/447/488 ms、内容区 **587/617/644 ms**。补测中发现一个**会把结论反转**的缺陷并修掉：工具原先自己按 `STRUCTURAL_ROLES` 累加，而探针的角色行（带 "other "/"menu " 前缀）不在首行里 → 永远数成 0，解锁会话下也报「未测到」，把「已渲染」误记成「测不到」；改成直接用探针首行 `nonMenuNodes`（与历史 58–59 同一口径）。**能力边界如实写**：`t_webarea` 与 `t_content` 在子进程探针口径下通常不可分辨（读到那一刻节点数已是 58–59）；中间态 `nonMenu=8` 只在每轮仅读 `axtree` 的更快序列里看到。工具因此一并报出各检查点被捕捉到的节点数，并明写不得因两个时间相等就说「内容瞬间填满」。自检 12 条（新增 3 条钉住口径），两个变异（改回自累加 / 去掉节点数上报）各被一条用例抓到。 |
| 从 HEAD 重建产物 + 解锁态跑完整验收组（2026-12-11 晚，本机） | 无代码改动 | 从 `aad4609c` 重新打包：DMG 14,004,606 字节、SHA-256 `b4a78faef703067d4eec29f39dd417584400b4fc6f768f71090757efa2fc1ce0`、`hdiutil verify` 通过。**解锁会话下第一次把这几项真跑通**（此前全程锁屏，锁屏判定会提前退出）：① `verify_macos_acceptance.sh --dmg` → **退出 2**（含跳过，不是失败）：安装/品牌/许可、首启建库 `quick_check=ok`/`user_version=1`、单实例且屏幕上窗口数 1 均通过；跳过两项环境限制（胶囊无菜单入口、⌥Space 在无头会话收不到注入按键）；② `--reinstall-only` → **退出 0**：重装前后笔记/卡片/库哈希一致、`integrity_check=ok`；③ `check_ax_content_exposure.py` → **退出 0**：非菜单节点 59 个（结构类 37），5/5 命中点落在窗口内容范围（对照 Finder 结构类 4）——与历史 58–59 吻合；④ `verify_no_network_on_start.py --seconds 12` → 退出 0，对照进程 LISTEN 可测，12 次采样零非回环连接；⑤ `verify_release_baseline.py` → 退出 0，DMG 13.4 MB、物理占用 40 MB。**锁定判定两个方向都验过**：解锁机 `session_locked=0` → CONTINUE（不会把整台机器锁死成永远 SKIP）。 |
- `verify_macos_acceptance.sh --dmg` → 退出 2（含跳过，**不是失败**）：首启建库 `quick_check=ok`/`user_version=1` 通过、单实例含屏幕窗口通过；跳过「胶囊窗口可创建性（菜单无入口）」与「⌥Space 唤起（会话不接收注入快捷键）」；
- `--reinstall-only` → 退出 0：重装前后笔记、卡片与数据库哈希一致、`integrity_check=ok`；
- `verify_no_network_on_start.py` → 退出 0：先做对照证明观测有分辨力，再 12 次采样零非回环连接；
- `verify_release_baseline.py` → 退出 0：DMG 13.4 MB、物理占用 37 MB 均在阈值内。
仍属真人或外部条件：通知横幅、Finder 拖放、VoiceOver 朗读、标点挤压、业务闭环五步。 |
| `70b2957a`（2026-12-10） | [48542962181](https://github.com/bitterSmilezzz/knowflick/actions/runs/48542962181) | 第一百二十六轮四项全绿：WebDAV 前缀验收的断言原是自证（改前缀仍 PASS），改为比对写死常量并加每次真验一次的自检；三个同步后端脚本首次实跑均通过。 |
| `96d1a1c5`（2026-12-10） | [48536198644](https://github.com/bitterSmilezzz/knowflick/actions/runs/48536198644) | 第一百二十五轮四项全绿：用带真实 WAL 的隔离库复跑回滚与撤回步骤，故障注入证明整组移走必要；并把只拷主库必然失败收回为可能。 |
| `38fb3857`（2026-12-10） | [48530718672](https://github.com/bitterSmilezzz/knowflick/actions/runs/48530718672) | 第一百二十四轮**四项全绿**：把「只换主库会被 WAL 覆盖」这条回滚前提固化成可复跑探针（含真对照组：WAL 覆盖期读 new、无 WAL 读 old），并改正安装指南里「可能」为实测的「必然」。 |
| `7fb7d9c8`（2026-12-10） | [48526530509](https://github.com/bitterSmilezzz/knowflick/actions/runs/48526530509) | 第一百二十三轮**四项全绿**：证据守卫补上 conclusion 校验（此前只比对祖先关系，答不了「那一轮是否通过」）；新增结论判据自检覆盖 failure/cancelled 与四类如实失败记录不误报。 |
| `059b9e15`（2026-12-10） | [48520611100](https://github.com/bitterSmilezzz/knowflick/actions/runs/48520611100) | 第一百二十二轮**四项全绿**：体积/内存基线的阈值收紧（120 → 48 MB，实测 36.8–38）并把误名的 --max-rss-mb 改为 --max-footprint-mb（旧名兼容）；新增阈值自检。 |
| `870782c6`（2026-12-10） | [48517116453](https://github.com/bitterSmilezzz/knowflick/actions/runs/48517116453) | 第一百二十一轮**四项全绿**：新增懒加载产物守卫（9 个组件全部落地，两个变异自检）；并修掉 check_gate_scopes 的嵌套 fi 截断——它此前把 go 分片 210–248 行的守卫全排除在外。 |
| `ce788ffb`（2026-12-10） | [48504975949](https://github.com/bitterSmilezzz/knowflick/actions/runs/48504975949) | 第一百二十轮**四项全绿**：守卫改动累积后复核构建链——实跑打包得 14,001,025 字节 / arm64 / hdiutil verify 通过，并用该新包复跑基线、启动期网络观测、完整验收（EXIT=2）、隔离重装（EXIT=0），全程零残留。 |
| `c065b11b`（2026-12-10） | [48499194829](https://github.com/bitterSmilezzz/knowflick/actions/runs/48499194829) | 第一百一十九轮**四项全绿**：本机实跑 :app:testDebugUnitTest（25 文件 98 用例 0 失败）与共享四模块 467 项，合计 565 项；更正 WINDOWS_ONBOARDING 的 SDK 版本（Platform 35 → 36，照着旧文档装会构建失败）。 |
| `7aa4be00`（2026-12-10） | [48490723587](https://github.com/bitterSmilezzz/knowflick/actions/runs/48490723587) | 第一百一十八轮**四项全绿**：实测出五个守卫在扫描根失效时仍报通过（扫 0 个文件却 exit 0），各加扫描下限后全部转为 exit 1；空扫描自检名单 4 → 9 个。同轮实测门禁耗时（最慢 check_evidence_runs 6.77s），确认无过度开销。 |
| `d295baf9`（2026-12-10） | [48484775549](https://github.com/bitterSmilezzz/knowflick/actions/runs/48484775549) | 第一百一十七轮**四项全绿**：新增 check_acceptance_tools_runnable（验收索引里的工具必须结构上可运行，不只文件存在），三个变异自检（语法错 / 丢可执行位 / 索引指向不存在工具）全过；同轮亲手实跑四个无外部条件的验收工具取证。 |
| `81980fa7`（2026-12-10） | [48479806568](https://github.com/bitterSmilezzz/knowflick/actions/runs/48479806568) | 第一百一十六轮**四项全绿**：补上网页快照的抓取端到端用例（httptest 回环 → 真实 httpx.FetchClip → SaveSnapshot → 原页改版 → 按时间点读回当时那份），本机 -race 连跑 3 次稳定。 |
| `a06b56e0`（2026-12-10） | [48476004079](https://github.com/bitterSmilezzz/knowflick/actions/runs/48476004079) | 第一百一十五轮**四项全绿**：共享 Kotlin 模块用例数两处「201 项」改为实测 467 项，新增 check_shared_test_count。同一轮首次实跑四模块 jvmTest 取证（domain 266 / shared-data 164 / shared-ui 17 / desktop 20，0 失败）。 |
| `656964a1`（2026-12-10） | [48470950511](https://github.com/bitterSmilezzz/knowflick/actions/runs/48470950511) | **Go 单测真实红灯**：新守卫 check_spec_status_claims 读 Go 源码却没登记分片归属，go 分片的 check_go_guard_coverage 报「读 Go 但既不在 GO_SCOPE_GUARDS 也不在 NOT_GO_SCOPE」。根因是我只跑了 web 分片就提交——那道归属守卫本身在 go 分片里跑。其余三项 success。 |
| `693e0929`（2026-12-10） | [48472036033](https://github.com/bitterSmilezzz/knowflick/actions/runs/48472036033) | 第一百一十四轮**四项全绿**：登记分片归属后 Go 单测转绿（本地也先复现了 GO=1、修好后 GO=0）。 |
| `8418736f`（2026-12-10） | [48467344399](https://github.com/bitterSmilezzz/knowflick/actions/runs/48467344399) | 新增 check_adr_status_claims（文档对 ADR 状态的转述必须与 ADR 自身一致）并更正 P3-3 过期口径后四项全绿。 |
| `e81ecaa5`（2026-12-10） | [48468470795](https://github.com/bitterSmilezzz/knowflick/actions/runs/48468470795) | 第一百一十三轮**四项全绿**：P3-3 同步加密的状态改准（规格原写「尚未开工」，实际早已落地并本机端到端验过）。 |
| `a4f6844c`（2026-12-10） | [48461441229](https://github.com/bitterSmilezzz/knowflick/actions/runs/48461441229) | 入口指路守卫改从 Go 源码解析菜单（不再手写清单）后四项全绿；同提交又被推分支自动触发 [48462677529](https://github.com/bitterSmilezzz/knowflick/actions/runs/48462677529)，同样四项全绿。 |
| `51b200e5`（2026-12-10） | [48463591506](https://github.com/bitterSmilezzz/knowflick/actions/runs/48463591506) | 第一百一十二轮**四项全绿**：菜单解析补全 AddRole 系统项与链式子菜单（解析结果 5 菜单 13 项 → 6 菜单 29 项，与实际菜单一致）。 |
| `9548019d`（2026-12-10） | [48455672890](https://github.com/bitterSmilezzz/knowflick/actions/runs/48455672890) | 四个不可逆入口加二次确认之后的第一轮：**浏览器冒烟真实红灯**——workspace_ui_smoke 的「清空」点击被原生 confirm 挡住（`A JavaScript confirm dialog is blocking the page: 清空最近搜索记录？清空后无法恢复。`），当轮 tools/workspace_ui_smoke.mjs 还是旧版没注入存根。其余三项 success。这不是环境问题，是我漏改一处。 |
| `709abddb`（2026-12-10） | [48457732512](https://github.com/bitterSmilezzz/knowflick/actions/runs/48457732512) | 第一百一十一轮**四项全绿**：workspace 冒烟改在同一次 eval 内装存根再点击后，浏览器冒烟转绿；前端守卫（含新 check_ui_entry_pointers 与不可逆守卫的 14 个用例）、Go 单测、Go 竞态全部通过。同轮含 421e879a 的差距表更新。 |
| `a2e98db9`（2026-12-10） | [48448400440](https://github.com/bitterSmilezzz/knowflick/actions/runs/48448400440) | 第一百一十轮**四项全绿**。这一轮验的是 AX 取证三处失效判据的修复：窗口判据改 CG onScreenOnly、ax_press 用退出码区分原因、验收脚本不再按不存在的菜单项、三处入口指路改准、新增 check_ui_entry_pointers（含三个注入变异）；云端守卫把新守卫也跑了。同轮前序 48442386764 / 48447344460 见下一行。 |
| `82d4ec96`（2026-12-10） | [48442386764](https://github.com/bitterSmilezzz/knowflick/actions/runs/48442386764) | 「清空最近搜索」登记之后同提交的两轮：48442386764 与推分支触发的 48447344460，均四项全绿，不另算轮次。 |
| `d674be2e`（2026-12-10） | [48439545466](https://github.com/bitterSmilezzz/knowflick/actions/runs/48439545466) | 第一百零九轮**四项全绿**（恢复纳入不可撤销守卫、发现第三个无确认入口之后）。 |
| `8b8acf3b`（2026-12-10） | [48438511615](https://github.com/bitterSmilezzz/knowflick/actions/runs/48438511615) | 第一百零八轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `1134e538`（2026-12-10） | [48433427989](https://github.com/bitterSmilezzz/knowflick/actions/runs/48433427989) | 第一百零六轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `830d906c`（2026-12-10） | [48421445471](https://github.com/bitterSmilezzz/knowflick/actions/runs/48421445471) | 第一百零二轮之后同提交的又一轮（推分支自动触发），四项全绿；该轮 Go 单测耗时约 24 分钟，不另算轮次。 |
| `2047a828`（2026-12-10） | [48402438252](https://github.com/bitterSmilezzz/knowflick/actions/runs/48402438252) | 第一百轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `16e1d24c`（2026-12-10） | [48399052335](https://github.com/bitterSmilezzz/knowflick/actions/runs/48399052335) | 第九十九轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `44175227`（2026-12-10） | [48394585895](https://github.com/bitterSmilezzz/knowflick/actions/runs/48394585895) | **失败（真实红灯）**：前端守卫报 `MACOS_RELEASE_GAP_2026-12-09.md:171 写 21 个工具，实际 22 个`。根因是**我改了工作树却没把它加进那次提交**——脚本把差距表 21 改 22，`git add` 只列了索引/守卫/测试三个文件。本地门禁读工作树（22，绿），云端读提交（21，红）。这轮其余三项 success（浏览器冒烟、Go 单测、Go 竞态均通过）。修正提交 `01780187`。 |
| `06b7cadd`（2026-12-10） | [48393320837](https://github.com/bitterSmilezzz/knowflick/actions/runs/48393320837) | 第九十七轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `3c08174a`（2026-12-10） | [48389841659](https://github.com/bitterSmilezzz/knowflick/actions/runs/48389841659) | 第九十六轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `f93c4e7f`（2026-12-10） | [48385424603](https://github.com/bitterSmilezzz/knowflick/actions/runs/48385424603) | **失败（真实红灯）**：Go 单测报 `check_background_assets.py 读 Go 代码，但既不在 GO_SCOPE_GUARDS 也不在 NOT_GO_SCOPE`——我给底图守卫加了产物侧判据，却没同步分片归属清单。其余三项 success。同提交另有一轮 [48386741743](https://github.com/bitterSmilezzz/knowflick/actions/runs/48386741743) 同样红，属预期复现。修正提交 `7d1be0ab`。 |
| `56e70f6f`（2026-12-10） | [48379055070](https://github.com/bitterSmilezzz/knowflick/actions/runs/48379055070) | 第九十三轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `b6e7b1af`（2026-12-10） | [48374249276](https://github.com/bitterSmilezzz/knowflick/actions/runs/48374249276) | 第九十二轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `dd32e401`（2026-12-10） | [48366005244](https://github.com/bitterSmilezzz/knowflick/actions/runs/48366005244) | 第九十一轮之后同提交的又一轮（推分支自动触发），四项全绿，不另算轮次。 |
| `1d49ea4c`（2026-12-10） | [48357423387](https://github.com/bitterSmilezzz/knowflick/actions/runs/48357423387) | 第九十一轮**四项全绿**（合并 EXIT trap——后设的 swift 临时目录 trap 曾覆盖 cleanup，完整验收每跑一次就留一个孤儿）。 |
| `9c04055a`（2026-12-09） | [48348929033](https://github.com/bitterSmilezzz/knowflick/actions/runs/48348929033) | 第九十轮**四项全绿**（验收脚本孤儿清理 + 门禁覆盖守卫补 test_verify 盲区 + paths 登记之后）。 |
| `55b17c99`（2026-12-09） | [48346259130](https://github.com/bitterSmilezzz/knowflick/actions/runs/48346259130) | 第八十九轮之后同提交的又一轮（推分支时自动触发），四项全绿，不另算轮次。 |
| `29333883`（2026-12-09） | [48327892028](https://github.com/bitterSmilezzz/knowflick/actions/runs/48327892028) | 第八十九轮**四项全绿**（来源核验的可传播失败重试与四个假 gh 用例之后）。 |
| `6bfdec11`（2026-12-09） | [48320717428](https://github.com/bitterSmilezzz/knowflick/actions/runs/48320717428) | 第八十八轮**四项全绿**（剪藏放行第 5 跳、升级前快照要求 WAL 检查点完成、发布入口强制正式说明、升级验收工具改用二进制只读回读之后）。 |
| `1a51c062`（2026-12-09） | [48326353304](https://github.com/bitterSmilezzz/knowflick/actions/runs/48326353304) | 第八十八轮之后同提交的又一轮（重复派发），四项全绿，不另算轮次。 |
| `3c10c124`（2026-12-09） | [48303016244](https://github.com/bitterSmilezzz/knowflick/actions/runs/48303016244) | 第八十七轮四项通过（已发布版本升级验收的记录更新）。 |
| `6156b344`（2026-12-09） | [48299610744](https://github.com/bitterSmilezzz/knowflick/actions/runs/48299610744) | 第八十六轮**四项全绿**（attestation 无输出说明之后）。 |
| `e3f94e51`（2026-12-09） | [48294913536](https://github.com/bitterSmilezzz/knowflick/actions/runs/48294913536) | 第八十五轮**四项全绿**（发布链路核对之后）。 |
| `96e646b6`（2026-12-09） | [48291894089](https://github.com/bitterSmilezzz/knowflick/actions/runs/48291894089) | 第八十四轮**四项全绿**（导言区边界测试之后）。 |
| `b36273ea`（2026-12-09） | [48287686142](https://github.com/bitterSmilezzz/knowflick/actions/runs/48287686142) | 第八十三轮**四项全绿**（三段空档补齐之后）。 |
| `c99c53c3`（2026-12-09） | [48284459293](https://github.com/bitterSmilezzz/knowflick/actions/runs/48284459293) | 第八十二轮**四项全绿**（草稿发布守卫之后）。 |
| `af04e9c1`（2026-12-09） | [48281218568](https://github.com/bitterSmilezzz/knowflick/actions/runs/48281218568) | 第八十一轮**四项全绿**（索引工具核对之后）。 |
| `7631f5c7`（2026-12-09） | [48279096590](https://github.com/bitterSmilezzz/knowflick/actions/runs/48279096590) | 第八十轮**四项全绿**（deb 依赖说明之后）。 |
| `1a25df2c`（2026-12-09） | [48276807200](https://github.com/bitterSmilezzz/knowflick/actions/runs/48276807200) | 第七十九轮**四项全绿**（更新放行说明之后）。 |
| `4bd96bee`（2026-12-09） | [48274629512](https://github.com/bitterSmilezzz/knowflick/actions/runs/48274629512) | 第七十八轮**四项全绿**（校验命令按「只下载一档」改写之后）。 |
| `9bde4bbe`（2026-12-09） | [48271994199](https://github.com/bitterSmilezzz/knowflick/actions/runs/48271994199) | 第七十七轮**四项全绿**（第七十六轮归档之后）。 |
| `5f3887a4`（2026-12-09） | [48268693638](https://github.com/bitterSmilezzz/knowflick/actions/runs/48268693638) | 第七十六轮**四项全绿**（回滚步骤改为可逆顺序之后）。 |
| `714a8e3d`（2026-12-09） | [48264536002](https://github.com/bitterSmilezzz/knowflick/actions/runs/48264536002) | 第七十五轮**四项全绿**（历史说明缺口记录之后）。 |
| `3e9351b1`（2026-12-09） | [48262046802](https://github.com/bitterSmilezzz/knowflick/actions/runs/48262046802) | 第七十四轮**四项全绿**（错误回滚承诺修正之后）。 |
| `e83d0037`（2026-12-09） | [48259144062](https://github.com/bitterSmilezzz/knowflick/actions/runs/48259144062) | 第七十三轮**四项全绿**（第七十二轮归档之后）。 |
| `2aa57e70`（2026-12-09） | [48255917721](https://github.com/bitterSmilezzz/knowflick/actions/runs/48255917721) | 第七十二轮**四项全绿**（安装指南标注验证状态之后）。 |
| `fb1bf9de`（2026-12-09） | [48254081070](https://github.com/bitterSmilezzz/knowflick/actions/runs/48254081070) | 第七十一轮**四项全绿**（第七十轮归档之后）。 |
| `4905253e`（2026-12-09） | [48251992803](https://github.com/bitterSmilezzz/knowflick/actions/runs/48251992803) | 第七十轮**四项全绿**（swiftc 环境修复 + 空转豁免校验之后）。 |
| `831b9700`（2026-12-09） | [48246156291](https://github.com/bitterSmilezzz/knowflick/actions/runs/48246156291) | 第六十九轮**四项全绿**（rc3 演练加固归档之后）。 |
| `9a215c5d`（2026-12-09） | [48243440859](https://github.com/bitterSmilezzz/knowflick/actions/runs/48243440859) | 第六十八轮**四项全绿**（rc3 演练加固 + 本机构建证据归档之后）。 |
| `de369adc`（2026-12-09） | [48237996341](https://github.com/bitterSmilezzz/knowflick/actions/runs/48237996341) | 第六十七轮四项通过（前端、Go 单测、Go 竞态、浏览器冒烟）。 |
| `f28fbe88`（2026-12-09） | [48235518513](https://github.com/bitterSmilezzz/knowflick/actions/runs/48235518513) | 第六十六轮**四项全绿**（干净复跑证据 + 自造假红记录 + 过期注释修正之后）。 |
| `01441acd`（2026-12-09） | [48229125191](https://github.com/bitterSmilezzz/knowflick/actions/runs/48229125191) | 第六十五轮**四项全绿**（静默少跑守卫扩到全目录 + Vite 缓存根因记录之后）。 |
| `3a0530f8`（2026-12-09） | [48215881636](https://github.com/bitterSmilezzz/knowflick/actions/runs/48215881636) | 第六十三轮**四项全绿**（第六十二轮归档之后；同提交另有一轮 `48222653365` 也全绿，属重复派发，不另算轮次）。 |
| `1348feb3`（2026-12-09） | [48223577050](https://github.com/bitterSmilezzz/knowflick/actions/runs/48223577050) | 第六十四轮**四项全绿**（全量冒烟静默少跑修复之后）。 |
| `3810b795`（2026-12-09） | [48208948547](https://github.com/bitterSmilezzz/knowflick/actions/runs/48208948547) | 第六十轮**浏览器冒烟失败**（真实红灯，不是取消也不是通过）：`review_reminder_smoke` 的「安静时段内的到期状态单独说明」失败，现场看不到 `data-due-quiet`。根因候选（**代码路径成立、本机未能复现**）：结束下拉框在 `quietHours` 为空时是 disabled，而冒烟的 `selectOption` 不检查 disabled——先设开始、紧接着设结束时若 React 尚未重渲染，赋值会被受控值重置回 -1，于是 `start === end`、`inQuietHours` 恒 false。修法 `5dd791bf`：设完开始先等 500ms，并显式断言「结束真的写进去」。同轮 Go 单测卡在 Linux GTK/WebKitGTK 安装（重试 3 次失败），属 runner 侧问题。修复后连续两轮复跑都全绿：第六十一轮 [48212695690](https://github.com/bitterSmilezzz/knowflick/actions/runs/48212695690)、第六十二轮 [48213954879](https://github.com/bitterSmilezzz/knowflick/actions/runs/48213954879)；两轮的云端日志里那条断言都是 **PASS**，主动回顾 smoke 各 22 项全过。**口径**：连续两轮通过把「偶发」的可能性压低，但仍**不足以证明根因**——原失败只出现过一次，且本机无法复现；新增的显式检查（「结束是否真的写进去」）才是以后同类型失败能被立刻定位的保证。 |
| `1783c4b5`（2026-12-09） | [48206435023](https://github.com/bitterSmilezzz/knowflick/actions/runs/48206435023) | 第五十九轮**四项全绿**（第五十八轮归档之后）。 |
| `44bacb5c`（2026-12-09） | [48204663555](https://github.com/bitterSmilezzz/knowflick/actions/runs/48204663555) | 第五十八轮**四项全绿**（轮次计数改写 + 版本校验实测之后）。 |
| `f58d50b9`（2026-12-09） | [48203112899](https://github.com/bitterSmilezzz/knowflick/actions/runs/48203112899) | 第五十七轮**四项全绿**（第五十五、五十六轮归档之后）。 |
| `66873bf7`（2026-12-09） | [48201366564](https://github.com/bitterSmilezzz/knowflick/actions/runs/48201366564) | 第五十六轮**四项全绿**（修掉守卫自己的子串假绿之后）。 |
| `a628291a`（2026-12-09） | [48197997590](https://github.com/bitterSmilezzz/knowflick/actions/runs/48197997590) | 第五十四轮**四项全绿**（数据安全两条验收接进 go 分片之后）。 |
| `c8c61723`（2026-12-09） | [48196012064](https://github.com/bitterSmilezzz/knowflick/actions/runs/48196012064) | 第五十三轮**四项全绿**（第五十一轮归档 + 新启动 run 的时序说明之后）。 |
| `21f6cc40`（2026-12-09） | [48192958265](https://github.com/bitterSmilezzz/knowflick/actions/runs/48192958265) | 第五十一轮**四项全绿**（首启五步进 go 分片 + 「-run 写错静默通过」补断言之后）。 |
| `b3197583`（2026-12-09） | [48194268260](https://github.com/bitterSmilezzz/knowflick/actions/runs/48194268260) | 第五十二轮**四项全绿**（枚举判据从前缀白名单改成全量之后）。 |
| `0dc8683c`（2026-12-09） | [48190696441](https://github.com/bitterSmilezzz/knowflick/actions/runs/48190696441) | 第五十轮（双向对账 + 模型端点超时修复 + 门禁 bash -n 之后）。 |
| `f3548012`（2026-12-09） | [48187180610](https://github.com/bitterSmilezzz/knowflick/actions/runs/48187180610) | 第四十八轮**四项全绿**（证据表轮次守卫 + 分片判据收紧之后）。该轮顶端 `f3548012`，覆盖上文 `eaaa36e8`、`9adf7e62`、`80bf8e62` 与本次两处修正。 |
| `eaaa36e8`（2026-12-09） | [48181887564](https://github.com/bitterSmilezzz/knowflick/actions/runs/48181887564) | 第四十七轮**四项全绿**（过时 Rust 注释修正、注释引用守卫、方法名抽查之后）。该轮顶端 `80bf8e62`，覆盖 `93eb035a`、`2de55575`、`eaaa36e8`、`9adf7e62`、`80bf8e62`。**原先写在 `48180820313` 是错的**——那一轮的顶端是 `cbadfc51`，历史里没有 `eaaa36e8`。 |
| `f7f4ab48`（2026-12-09） | [48179236445](https://github.com/bitterSmilezzz/knowflick/actions/runs/48179236445) | 第四十六轮**四项全绿**（web 门禁 414 行记录 + 版本号交叉引用之后）。 |
| `7f55cf5f`（2026-12-09） | [48177575814](https://github.com/bitterSmilezzz/knowflick/actions/runs/48177575814) | 第四十五轮**四项全绿**（旧日志误判更正 + 覆盖策略记录之后）。 |
| `d4cdbc57`（2026-12-09） | [48175507400](https://github.com/bitterSmilezzz/knowflick/actions/runs/48175507400) | 第四十四轮**四项全绿**（真人单覆盖守卫 + 差距表 4b 修正之后）。 |
| `8c281e47`（2026-12-09） | [48174054125](https://github.com/bitterSmilezzz/knowflick/actions/runs/48174054125) | 第四十三轮**四项全绿**（许可内容核实 + 守卫开销实测之后）。 |
| `fa5f8b43`（2026-12-09） | [48172246502](https://github.com/bitterSmilezzz/knowflick/actions/runs/48172246502) | 第四十二轮**四项全绿**（跨端守卫进 go 分片 + 门禁全绿记录之后）。 |
| `f9661fc1`（2026-12-09） | [48170855973](https://github.com/bitterSmilezzz/knowflick/actions/runs/48170855973) | 第四十一轮**四项全绿**（33 道守卫补全测试之后）。 |
| `f359a30b`（2026-12-09） | [48169702647](https://github.com/bitterSmilezzz/knowflick/actions/runs/48169702647) | 第四十轮**四项全绿**（分片归属守卫两次失效修正 + 补测试 + 测验三节分工之后）。 |
| `be3322f2`（2026-12-09） | [48169702647](https://github.com/bitterSmilezzz/knowflick/actions/runs/48169702647) | 第三十九轮**四项全绿**（剪藏 Cookie 守卫 + 隐私逐条核对之后）。该轮顶端 `f359a30b`，覆盖 `be3322f2`、`40e885de`、`1fb433d7`、`0a24d3a4`、`f359a30b`。**原先写在 `48168438002` 是错的**——那一轮的顶端是 `1e1306b3`，历史里没有 `be3322f2`。 |
| `866e3a8c`（2026-12-09） | [48166796844](https://github.com/bitterSmilezzz/knowflick/actions/runs/48166796844) | 第三十八轮**四项全绿**（说明缺失守卫 + 边界文档之后）。 |
| `1b8eb0e5`（2026-12-09） | [48165516948](https://github.com/bitterSmilezzz/knowflick/actions/runs/48165516948) | 第三十七轮**四项全绿**（备份结构守卫 + 索引登记之后）。该轮覆盖 `51845b60`、`1b8eb0e5`。 |
| `e0ce16dd`（2026-12-09） | [48163080406](https://github.com/bitterSmilezzz/knowflick/actions/runs/48163080406) | 第三十六轮**四项全绿**（E2 引用判据补足 token 预算之后）。 |
| `3cd139df`（2026-12-09） | [48161416839](https://github.com/bitterSmilezzz/knowflick/actions/runs/48161416839) | 第三十五轮**四项全绿**（护栏修正 + 退出码语义 + 发布核验风险说明之后）。该轮覆盖 `e9791548`、`1365ebc8`、`d265611e`、`3cd139df`、`9ccf6d87`。 |
| `c47568e1`（2026-12-09） | [48160063894](https://github.com/bitterSmilezzz/knowflick/actions/runs/48160063894) | 第三十四轮**四项全绿**（E1 三条真实链路实跑记录之后）。该轮覆盖 `bc12c2f6`（工具边界）、`4d99be53`（S3 更正）、`c47568e1`（E1 实跑）三个提交。 |
| `85031467`（2026-12-09） | [48158873951](https://github.com/bitterSmilezzz/knowflick/actions/runs/48158873951) | 第三十三轮**四项全绿**（备份验收补六类内容之后）。 |
| `a0cb362b`（2026-12-09） | [48157495670](https://github.com/bitterSmilezzz/knowflick/actions/runs/48157495670) | 第三十二轮**四项全绿**（无遥测守卫 + 差距表之后）。该轮覆盖 `e60ba599`（护栏修复）、`a0cb362b`（遥测守卫）、`abcdd782`（差距表）。 |
| `f18e184e`（2026-12-09） | [48155960144](https://github.com/bitterSmilezzz/knowflick/actions/runs/48155960144) | 第三十一轮**四项全绿**（内存口径核对 + 退路归档之后）。 |
| `8bab74ef`（2026-12-09） | [48154732327](https://github.com/bitterSmilezzz/knowflick/actions/runs/48154732327) | 第三十轮**四项全绿**（升级退路验证 + 回滚承诺修正之后）。 |
| `c3cc217c`（2026-12-09） | [48153102450](https://github.com/bitterSmilezzz/knowflick/actions/runs/48153102450) | 第二十九轮**四项全绿**（无签名安装指南可自动化那条之后）。该轮 Go 单测用了约 8 分钟——`library` 包本机单跑就要 54 秒，不是异常。 |
| `813560d8`（2026-12-09） | [48152145720](https://github.com/bitterSmilezzz/knowflick/actions/runs/48152145720) | **被取消（`cancelled`），不是通过也不是失败**：前端与竞态 success，Go 单测与浏览器冒烟在跑时，我为了验下一个提交又 dispatch 了一轮，按 `cancel-in-progress` 把它取消。`813560d8` 的内容随后由 `c3cc217c` 那轮覆盖验证。同一条坑第二次踩，见下。 |

**同一分支连开两轮会互相取消**（2026-12-09 实测）：`workbench.yml` 的 `concurrency.cancel-in-progress: true`
按 `workflow-ref` 分组，后一轮启动时会取消前一轮正在跑的 job。本轮 `48138631655` 的 Go 单测
就停在 `go vet + go test` 那一步被**取消**（不是失败）。两次都退了 run，但只有后一次有完整结论。
所以：**每推一个提交只 dispatch 一轮**，并且看到 `conclusion=cancelled` 时不能记成失败或通过。

**比 `cancelled` 更隐蔽的一类：提交号不在那一轮的历史里**（2026-12-09 查出两处）。
**第三处是它自己抓出来的**：我给 `6bc2b82f` 补轮次行时，守卫立刻报「那一轮顶端是 `0dc8683c`，
历史里没有 `6bc2b82f`」——因为我在提交后用 `git commit --amend` 改了提交信息（去掉一处笔误），
**amend 会重写 SHA**，而我记的是 amend 之前的号。同一份代码两个哈希，写错的那个在历史里再也找不到。
教训：`--amend` 之后必须重新取 `git log -1`，不能沿用之前的号。
证据表每一行都写着「某提交四项全绿」，但 run 的 `headSha` 只是那一轮的分支顶端——
我把「写这一行时手上的最新提交」当成了「那一轮验过的提交」：

- `eaaa36e8` 被写进 run `48180820313`，而那一轮的顶端是 `cbadfc51`（`eaaa36e8` 在它之后才提交）；
- `be3322f2` 被写进 run `48168438002`，而那一轮的顶端是 `1e1306b3`（同理）。

两轮的 `conclusion` 都是 `success`，所以**从「run 绿不绿」根本看不出来**——
这跟 `cancelled` 那类不一样：`cancelled` 至少结论本身可疑，这两轮是真的跑绿了，
只是它验的不是我写的那个人。已改写到真正覆盖它们的 `48181887564`（顶端 `80bf8e62`）
与 `48169702647`（顶端 `f359a30b`）。

判据交给 `tools/check_evidence_runs.py`：行里声称的提交必须是该 run 的 `headSha` **本身或它的祖先**，
并顺带核对「链接文字里的 run id」与「URL 里的 run id」是否一致——
我做反向验证时只改了链接文字，第一版守卫只读 URL，**差点没抓住**（已补进判据与 16 条测试）。
它要 `gh` 与网络，**只在基准机跑、不进 CI**；只能证明「那一轮历史包含该提交」，
**不能**证明「那一轮的结论适用于它」（某轮可能在该提交之后才失败，那要读失败点）。

它们不是为了「让本机脚本也云端跑」（它们默认 skip、也不需要跑），而是为了证明
**新增代码没有把既有云端门禁弄红**。`3c98065d` 那一轮确实逮到过一次：

- `tools/verify_model_endpoint_e2e.py` 原先用裸 `print` 输出中文，
  门禁的 `test_windows_console.py` 在 cp1252 控制台下报红（Windows 上会真的崩）。
  已改用共享的 `windows_console.emit`，之后该套 5 项全绿。


**这道守卫抓到了两次同一类缺陷**（都真实存在）：

- `3c98065d` 那轮：`verify_model_endpoint_e2e.py` 裸 print 中文 → 前端守卫在 cp1252 控制台上红；
- `9fdd9c41` 那轮：`presign_s3_url.py` 同样裸 print 中文（打印的是 ASCII 的签名 URL，
  但 `argparse` 的 description 里有中文）→ 同样的红。

两次都是**云端先红、本地修好、再验一轮确认**。这也说明这条守卫值得留着：
它拦的不是「格式问题」，而是 Windows 上会真的崩的写法。
本地对应的完整性证据：第六轮 `KF_BROWSER_MIN_FREE_MB=64 ./tools/verify_workbench.sh`
**19 套浏览器冒烟全绿、0 失败行**，唯一 SKIP 是需要显式授权的 `desktop_external_write_smoke`。

#### 验收索引里的工具都能启动（2026-12-09 程序化核对）

把 `docs/MACOS_ACCEPTANCE_INDEX.md` 里出现的 18 个 `tools/verify_*` 逐个探测：
`.py` 跑 `--help`、`.sh` 跑 `bash -n`，结果 **18/18 可用、0 个失败**。

这条核对本身出过两次错，记下来免得再犯：
  · 第一次用并列正则抓工具名，把「同一格列两个命令」的行截断，报了 8 个「缺失」；
  · 第二次抓对了名字，却拿文件名当仓库相对路径去判断（少了 `tools/` 前缀），
    于是 18 个全报「缺失」。
**两次都是判据的锅，不是工具的锅**——「检查脚本报红」也要先怀疑检查本身。
#### 「19 套全绿」这句话曾经可能一套都没跑（2026-12-09 修）

`tools/run_all_smokes.sh` 原先有三处会**静默少跑**，而退出码都是 0：

| 处 | 原行为 | 后果 |
| --- | --- | --- |
| 缺 `agent-browser` | 打印一行 SKIP，`exit 0` | 门禁显示绿 |
| 缺运行中的 Vite | 打印一行 SKIP，`exit 0` | **一套都没跑也算通过** |
| `SUITES` 里的脚本不存在 | `continue`，不影响退出码 | 少跑几套而套数不核对 |

三处都已收紧：缺环境改为 `exit 1` 并报 `::error::`（确需跳过要显式设 `KF_ALLOW_SMOKE_SKIP=1`，
且仍打印 SKIP 留痕）；缺脚本记失败；结尾核对「清单套数 = 实际跑过套数」。

还有一处**我自己刚写出来的假绿**：真机专有的两套（`desktop_external_write_smoke`、
`project_memory_smoke`）常在条件不满足时自己 SKIP（后者只跑「浏览器模式 1 项」），
第一版收尾把它们算进了「21 套全部通过」。现在分开计数，如实写成
「19 套通过 + 2 套跳过」。**同一类错误（把跳过说成通过）在两个地方各犯了一次。**
#### 起 Vite 后立刻跑冒烟会批量假红（2026-12-09 实测）

我启动 Vite 后只等 10 秒就开跑，19 套里有 4 套失败，日志都是：

```
✗ Evaluation error: TypeError: Failed to fetch dynamically imported module:
  http://localhost:1420/node_modules/.vite/deps/react.js
```

同一份代码，前两次（等了更久）运行时这个错误出现 **0 次**，全部通过。
所以这是**依赖预构建还没完成**，不是产品缺陷——`curl` 拿到 200 只说明服务在听端口，
不代表 `deps/` 已经就绪。

判定方法：在批量失败里搜 `Failed to fetch dynamically imported module`（那是依赖未就绪）；
再搜 `流程图渲染失败` 这类局部渲染错误——**两者都可能只是 `.vite` 缓存陈旧**。

2026-12-09 第二次实测：清掉 `apps/workbench/node_modules/.vite` 并重启 Vite 后，同一份代码的 `formula_diagram_smoke` 从 FAIL（mermaid 渲染失败）变成 **14 项全过**。而云端同一提交（第六十四轮 `48223577050`）里这套是 `PASS 流程图真实渲染成 SVG`——**所以本机那次 formula_diagram 失败是缓存问题，不是产品缺陷**；反过来说，本机报红先清缓存再下结论。

**注意这句话的适用范围（2026-12-09 自查收紧）**：清缓存后我只**单独**复验了 `formula_diagram_smoke`（14 项全过），
另外三套（`notes_editor` / `goal_scope` / `settings_plugins`）报的是 `Failed to fetch dynamically imported module`，
**我没有在干净环境里把整轮 19 套重跑一遍**，所以「四套全是缓存问题」当时只是推断。

补充（同日晚些时候的干净复跑）：起 Vite 后等 35 秒（`deps/_metadata.json` 已生成）、全程不干预，
再跑一次全量，结果是 **19 套浏览器级全部通过、0 处失败、EXIT=0**；收尾文案如实写成
「真机专有 2 套中实跑 0、跳过 2（跳过的没验过，不算通过）」。这条推断到此才算有证据。

**另记一次自己制造的假红**：复跑前我为了验证「无 Vite 时 all 分片的行为」执行了 `pkill -f vite`——
而那正好杀了正在跑全量的那个服务，于是那一轮 19 套大面积报 `net::ERR_CONNECTION_REFUSED`。
那次的红**完全是我自己造成的，不是证据**。教训：跑长任务时不要去动它依赖的共享服务。
**同一天我还犯了一个更基础的错误**：判断这次失败是否与预热有关时，
我用 `grep -c "Failed to fetch" /tmp/all4.log` 得到 **0**，据此说「这次与预热无关」——
其实那一刻**日志还没写完**（后台任务仍在跑）。它的结论是反的：实际有 3 套就是那条错误。

教训：**不要拿还在写入的日志下「没有某样东西」的结论**。
`grep -c` 返回 0 只说明「当前写进去的部分里没有」，不说明「整份日志里没有」。
要判断「有没有」，得等进程结束（或看文件的最后一行是不是收尾行）。

正确顺序：`pkill -f vite` → `rm -rf node_modules/.vite` → 重起 Vite → 等 20 秒以上 → 再跑。
别去改代码。（这也说明「一次失败」不足以定罪：同一提交前后两次的差异只在等待时长。）

### 为什么「通知横幅」这一项没法自动化（2026-12-06 复查）

试过从数据侧卡住它，结论是**做不到**，理由记在这里避免重复试：

- `PreviewService.SendSystemNotification` 的失败模式是可判定的（返回 nil 或中文错误），
  但它依赖 `notifier` 这个接缝，而生产里的实现是 `notifications.New()`（Wails 的通知服务）——
  它要挂在 `application.New` 之后才有意义，**在测试进程里构造不出来**。
- 给它塞一个替身只能验替身的行为，得不到「原生链路是否通」的任何信息。
  本仓的规矩是「不 mock 适配器、只 mock 传输」，而这里连传输都没有可替换的边界。
- 所以这一项维持「必须真人」：在已安装的 `.app` 上发一条，看屏幕/通知中心。
  能提前排掉的干扰项（无权限、分类登记被拒、bundle identifier 缺失）属于 `CheckSystemNotificationPermission`
  与 `RegisterNotificationCategory` 的返回值，真跑一次时如果它们非 nil，会直接出现在错误里。

## 真机验收必须隔离用户真实数据目录（2026-12-06 复查）

这台机器上 `~/Library/Application Support/KnowFlick/store/knowflick.db` **是存在的**
（创建于 10-19，`quick_check=ok`）。**2026-12-09 复查更正**：它不再是空库——
`user_version=0`、49 张表、`notes=0` 但 **`materials=3`、`cards=2`**，已经有真实内容
（剪藏素材与卡片，只是没建笔记）。此前那句「空库，不是真实内容」已经不成立，
护栏的含义也随之变了：现在这台机器**就是**"用户有数据的机器"，跑验收必须真隔离。

验收脚本一律用 `KNOWFLICK_DEBUG_DATA_ROOT` 指向临时目录；已核对 `verify_macos_acceptance.sh`
与 `verify_single_instance_macos.sh` 都显式传了这个环境变量。

**仍然出过一次**：早先某次 `open -n` 没带隔离参数，在用户数据目录里留下了一个 0 字节的
`logs/knowflick-2026-12-06.log`（已确认库没被写入，该日志已清掉）。
现在 `verify_macos_acceptance.sh` 里加了一道护栏：**发现用户库有真实笔记（`notes != 0`）就拒绝继续**，
避免「在别人有数据的机器上跑验收」。

**这道护栏有盲区**（2026-12-09 发现）：它只看 `notes`。本机 `notes=0` 但有
`materials=3`、`cards=2`——按现在这条判据，"有真实内容的机器"会被判成"空库"而放行。
`verify_library_upgrade.py` 这类只读拷贝的工具不受影响（它对源库只读、末尾用 SHA-256 证明未改，
2026-12-09 对真实库实测：前 `65e133d3…`、后 `65e133d3…` 完全一致），
但**任何会启动应用或写库的验收，不能靠这条只认 `notes` 的护栏来判断安全**。

## 通知横幅为什么必须真人看（也说清它刻意不弹的情况）

`shouldSendSystemReviewNotification` 要同时满足：系统通知已开、有到期要回顾的项、
频率不为 off、未暂停、不在安静时段、本周期内没弹过、**窗口在后台**。
少了任何一条都不弹——这不是缺陷，是设计（免得打扰）。所以真人验收单把顺序写成了四步，
免得「按了没反应」被误判成坏了。

实测现状：系统通知偏好里**还没有本应用**的条目，说明它从没请求过权限；
授权框只会由设置页那一步触发。

## 内存口径：发布记录 73 MB 与复测 118 MB 的差（2026-12-09）

WP10 的基线数字写在已发布说明里（`0.9.0-rc2`：DMG 13.1 MB、`ps -o rss` 73 MB）。
复测**同一份产物**（SHA-256 与 Release 记录一致，二进制 17,154,128 字节）：

| 口径 | 实测 | 采样 |
| --- | --- | --- |
| `ps -o rss` | **118 MB** | 2 / 4 / 6 / 10 / 15 / 20 s 全部 118 MB，不随时间增长 |
| `vmmap` physical footprint | **36.7–36.8 MB** | 10–20 s |
| DMG | 13.4 MB | `tools/verify_release_baseline.py`，在基线内 |

差 45 MB 不是"后来涨上去的"，也不是构建差异——本地候选包（二进制 25.1 MB、SHA-256 不同）
与已发布 rc2 分别测，RSS 都是 118–119 MB。**同一个构建、同一台机器、连续采样，就是 118 MB。**

这意味着一件事：发布记录里那 73 MB 用当前方法复现不出来。它可能是当时环境（macOS 版本、
WebKit 行为）不同，也可能是测法略有出入——**我没法从现有证据判断是哪一种**，所以不臆断。

处理方式按仓库规则：已发布说明是历史，**不改写**；偏差记在待发布草稿的
「性能与包体基线（2026-12-09 复测）」一节，并在那里写明两个口径不要混用——
拿 RSS 做验收会得出"内存涨了 45 MB"的结论，而物理占用一直是 37 MB 左右。

## 仍未验证（不与上面几条混为一谈）

- E1：Nextcloud / S3 异构对端、跨物理设备全流程、外部密码学评审。
- E2：IMAP 等其他端点；Open Design 官方直连的钱包与配额（经中转那条已验）。
- E3：通知横幅、⌥Space 跨应用唤起、Finder 拖放、VoiceOver、标点排印、安装版测验与重装后的界面读回。
- **图片文字识别（OCR）**：引擎已验证可用（本机 swift + Vision，见上面「OCR」一节），
  但**真实扫描件/文档照片的识别质量未验**，也没有验「识别结果并入笔记与检索」的落库链路
  （那一段只被单元测试覆盖）。要验需真人拿一份实际扫描件走一遍导入——它不属于上面的 E1/E2/E3
  三类里的任何一类，所以单列在这里。
- 发布 workflow：只在 `workbench-v*` tag 或带 `tag` 输入的手动 dispatch 下跑，本轮未触发。
