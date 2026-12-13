# Workbench 正式版（1.0）实现计划

日期：2026-11-24。起点：`workbench-v0.1.0` 已发布（可安装，但仍是**预览级**：未签名、只有 arm64、Windows/Linux 未首启验收）。
本文只回答「还差什么、按什么顺序做、什么算做完」；产品功能范围仍以 [DELIVERY_ROADMAP](DELIVERY_ROADMAP.md) 的 R0–R5 为准。

> **证书约束（2026-11-24，所有者决定）**：付费证书暂不申请——要等产品能跑、具备商用可行性后再办。
> 因此本文把两条线分开：**公开测试版 0.9.x（无证书，可分发）** 与 **商用正式版 1.0（有证书）**。
> 证书不是 0.9 的阻塞项，而是 1.0 的前置条件。

> **范围收窄（2026-12-02，所有者决定，见 [ADR-0044](../adr/0044-macos-only-for-now.md)）**：
> 当前阶段**只做 macOS，且只做 Apple Silicon（arm64）**。
> Intel(x64)、Windows、Linux、Android 一律**暂缓**：相关产物与验收标为「暂缓」，
> **不再计入「缺一不发布」**。架构仍按多平台标准写（不焊死平台接缝），
> 待 macOS 版打磨至完善后再启动其他平台。下文凡提到「三平台/四档」的条款，一律按此收窄。

## 0. 判定标准（两条线）

### 0.9 公开测试版（无证书，可对外分发）

**硬门槛（缺一不发布）**

1. **品牌一致**：窗口标题、首屏、关于页、安装包、二进制名里不再出现「预览 / preview / Go 版」；对用户只剩 KnowFlick。
2. **平台覆盖**：**macOS arm64 单档**可安装产物；产物命名与 SHA256SUMS 一致。
   ~~macOS x64、Windows x64、Linux amd64~~ 暂缓（ADR-0044）。x64 仍可由本机交叉编译产出，
   但不进门槛、不作验收证据。
3. **来源可验证**：Release 附 `SHA256SUMS.txt` + GitHub 构建 provenance（attestation），并配一页「无签名安装指南」
   （**当前只涉 macOS Gatekeeper**：`~~Windows SmartScreen~~` 随 ADR-0044 暂缓，指南里那一节已标
   「0.9.0-rc2 及更早版本；其后暂缓」）。不假装「已签名」。
4. **macOS arm64 首启验收**：走完「安装 → 首启 → 导入 → 刷卡 → 测验 → 导出 → 卸载/重装」。
   ~~Windows / Linux 档~~ 暂缓（ADR-0044），不再计入「缺一不发布」。
5. **数据安全**：0.1.0 → 0.9 升级不丢库；备份到新目录可恢复；写入中强杀进程后库可打开；双开不互相破坏。
6. **真实依赖证据**：真实模型端点、真实 IMAP、真实麦克风至少各一项通过；验收表等级随之更新，未验的仍标待验。
7. **发布工程**：版本号、Release notes、SHA256SUMS、回滚说明齐全；tag 触发的构建与上传全绿。

**建议门槛（不阻塞发版，但应记录结论）**

- R1 的「新手能独立续写并找回」做 3–5 人任务式走查；
- 冷启动、常驻内存、安装包体积有基线数字；
- WebView 内容是否对 AX 暴露：**结论已翻转（2026-12-10 复测）**——界面内容**确实暴露**给 macOS 辅助功能：
  窗口就绪后读到 `AXWindow`/`AXWebArea`/`AXButton`/`AXStaticText` 等非菜单节点 58–59 个，
  5 个窗口内采样点的祖先链都落在 `AXWebArea` 内，界面文案可读出 ≥25 条。
  判据可复跑：`python3 tools/check_ax_content_exposure.py --app <解出的 .app>`（`--app` 必填，只观察它自己启动的隔离实例；对照失效 / 窗口没出现 / 观测被截断一律 SKIP，不记通过）。
  **仍未验**的是 VoiceOver 真人朗读质量——限制在朗读体验，不在 AX 暴露。
  此前那版结论（「AX 树只暴露菜单栏、根因在 Wails 壳」）错在两处：旧探针没有元素身份去重，
  沿「应用→菜单栏→菜单项→菜单」的环下钻，撞 5000 节点上限后**仍然退出 0**，于是「没读完」被当成「读完了是空的」；
  判定脚本又固定等 6 秒就取样，而**内容就绪**要晚得多。
  （**2026-12-11 晚更正**：那句「窗口取约 12 秒」已被实测推翻——CG 层窗口 189–195 ms 就出现；
  12 秒那个量其实是**内容就绪**，两者不是同一段。）
  归因也一并收回：仓库没找到可访问性开关，只能说明那几个字段里没有，不构成「壳缺陷」的因果证据。
  该结论同时写进 [rc3 草稿的已知限制第 5 条](../workbench_RELEASE_0.9.0-rc3-DRAFT.md)。

### 1.0 商用正式版（0.9 全部 + 证书）

在 0.9 全部门槛之上，再加四条：

1. **macOS 签名与公证**：Developer ID Application + hardened runtime + notarytool + staple，`spctl -a` 通过；
2. **Windows 签名**：Authenticode 签名，`signtool verify /pa` 通过；
3. **安装体验**：干净机器上双击安装不再被 Gatekeeper 硬拦（SmartScreen 声誉提示允许存在，但发布者身份正确）；
4. **商用可行性评审**：由所有者按真实用户、留存与付费意愿判定——证书申请的前置条件，不是工程能替代的。

## 1. 现状差距

| 项 | 现状（0.1.0） | 到 1.0 要做什么 |
| --- | --- | --- |
| 品牌 | **已完成**：窗口标题 `KnowFlick`，二进制 `knowflick`；用户可见面已无 preview 字样（源码里只剩一处内部注释提到「只读预览」） | 无 |
| macOS 签名 | ad-hoc（`codesign -dv` 显示 `Signature=adhoc`）；所有者决定暂不申请付费证书 | 0.9 保持 ad-hoc + 安装指南；1.0 前接 Developer ID + notarytool + stapler |
| macOS 架构 | arm64 单档（ADR-0044：Intel 暂缓，x64 仍可由本机交叉编译产出但不进门槛） | **暂缓**，不再排期 |
| Windows 签名 | 无，SmartScreen 会拦 | 0.9 用 [安装指南](../INSTALL_UNSIGNED.md) + SHA256 + provenance；1.0 前接 Authenticode + `signtool` |
| Windows/Linux 首启 | **暂缓，CI 不再覆盖该档**：2026-12-03 起 `workbench-release.yml` 只出 macOS arm64，Windows/Linux 的安装与首启 job 已移除（ADR-0044）。0.1.0/rc2 当时确实做过 | **暂缓**，不再计入「缺一不发布」；恢复时须连同安装冒烟一起补回 |
| 数据升级 | **老库升级已验证**（2026-12-09 用真实的旧库副本跑通，见 §1.1）；**备份/恢复**有可复跑命令；**强杀恢复与双开**有可复跑命令；**升级中途失败会整体回退**（2026-12-09：整段迁移包进一个事务，失败即回滚，有回归用例）；**升级前自动快照**已落地（2026-12-09：迁移前按字节拷一份到 `<库目录>/backups/pre-upgrade-<时间戳>.db`，失败提示里带出该路径，两条回归用例 + 两次退化验证）；**从已发布版本升级的回归已跑通**（2026-12-11：`verify_published_upgrade.py --from-tag workbench-v0.9.0-rc2` 下载真实 rc2 发布产物、用它自己的二进制建库、再用当前源码迁移：`user_version` 0→1、表 45→75、5 张用户可见表逐字一致、`quick_check=ok`、无外键违例、源库 SHA-256 未变） | 已补齐；仍建议每版发布前重跑一次 |

> **2026-12-09 查证（同日已修）：此前无法给「回退」的承诺**——产品没有升级前自动备份，用户侧回滚只有
> 「装回上一版安装包」，而库已被新版本迁移过（`user_version` 更高），装回旧版会被
> 「资料库由更新版本的应用创建…请升级后再打开」直接拒绝。所以当前唯一的正确指引就是这句「请升级」。
> **已落地（2026-12-09）**：可写打开且确实会跑迁移时，先 `PRAGMA wal_checkpoint(TRUNCATE)` 再按字节拷贝
> 到 `<库目录>/backups/pre-upgrade-<时间戳>.db`（0600、O_EXCL 不覆盖），迁移失败时错误文案带出该路径。
> **为什么按字节而不是写 .kfbackup**：此刻库正是待迁移的老结构，用产品自己的导出器去读它，
> 等于让可能还不认识新列的代码做逻辑导出；拷字节与「当前代码是否正确」无关。
> 判据是**打开之前**库是否已存在且有内容——否则新建库也会被拷一份（实测踩到：同一次测试出现 2 份副本）。
| 同步完整性（**2026-12-14 独立审查新发现**） | **有高危缺口，未修**：\`Upsert\` 只在 title/body 变化时才推进 \`sync_state\`（\`write.go\` 的 \`contentChanged\` 分支里藏着 \`touchSyncStateTx\`），所以**只改置顶/收藏/归档/标签/笔记本字段时改动永远不会被推送**；\`SetNoteTags\` 写完标签直接 Commit、也不推进；素材的 \`UpsertMaterial\`/\`DeleteMaterial\`/\`UndeleteMaterial\` 三个写路径**既不推进同步、也不写墓碑**（笔记的 \`Delete\` 是写墓碑的）。界面上会显示「同步成功」，另一台机器收不到——属「报成功但其实失败」。\`sync_state.go:99\` 的注释本就写着「各写入路径（Upsert / Delete / SetNoteTags）在同一事务里调它」，**注释描述了意图、实现没做到**。修法需要动分片命名语义（\`SyncShardName\` 含 revision，推进即换名），与 \`RepushAll\` 的同名覆盖要求冲突，**不能只改一行** | 需要设计：把「内容修订」与「同步版本」分开，或让分片名不随非内容改动变化；改完要用真实对端验证 |
| 真实依赖 | **模型已通过**（Open Design 经 Magpie，2026-12-08）；**麦克风已通过**（0.9.0-rc1 真机内置麦克风，见 [FIRST_VERSION_ACCEPTANCE]）；**IMAP 仍待验** | IMAP 需真账号；模型质量需人读 |
| 法务/隐私 | **已补齐**（2026-12-12 核对）：`THIRD_PARTY_NOTICES.md`（123 行，按类别登记代码/图标/底图/字体，含「图标再分发授权无书面依据」这一条阻塞）、`docs/PRIVACY.md`（105 行，按 0.9.0-rc1 实现写，每类数据给出默认与实际位置）、`docs/DATA_EGRESS.md`（68 行，逐条列会联网的场景）。此前这里写「只有 MIT LICENSE」已过期 | 补上图标美术的来源与授权（母版不在仓库内、派生图标已在分发包里）；底图当前不随包分发，接入界面后同样需要授权 |
| 可靠性 | **单实例已开**（2026-12-02，Wails 内置）。**崩溃处理已落地**（2026-12-12 核对，此前这里写「仍未做」已过期）：Go 侧 `crash_report.go`（前端异常进按天日志、服务边界兜住 panic）、前端 `shell/crashReporter.ts`（未捕获异常回传）、启动时 `quick_check` 写入日志、`app.Run` 顶层兜底、写路径 panic 兜底，并有 `crash_report_test.go` + `check_shell_marker.py` 守着接线顺序 | 仍缺：异常退出时面向**用户**的提示（当前只进日志，用户看不到发生了什么） |
| 可访问性 | **界面内容已对 AX 暴露**（2026-12-10 复测；此前「内容不在 AX 树」的结论已收回）；VoiceOver 朗读质量未验 | 真人 VoiceOver 走查，或把朗读体验写明为限制 |
| 性能 | **基线已录，但摘要数字要看口径**（2026-12-12 订正：此行原写「775 ms / 73 MB / 13.1 MB」，三个数都已被下文推翻）：
DMG **13.4 MB**、物理占用 **39–40 MB**（`vmmap`）、`ps -o rss` 119–128 MB（WebView 在进程内，RSS 计入 WebKit 预留地址空间，**拿 RSS 当验收会误判「涨了 47 MB」**）。
窗口出现 775 ms 是 2026-12-02 的 AX 口径、判据（`AXWindows` 项）对本应用没有分辨力，**不可比、不要再当当前值**；CG 层 2026-12-11 实测为 189–195 ms。
可复跑：`tools/verify_release_baseline.py --dmg … --app …`，超上限即红 | 拆包经评估**不做**（桌面本地加载回环 1–5 ms，收益接近零） |

## 2. 工作包（WP）

### WP1 品牌收口（0.5–1 天，无外部依赖）

- `apps/workbench-go/main.go` 的 `Title` 改为 `KnowFlick`；
- `apps/workbench/go-preview/main.tsx` 首屏 `Go 版预览` 小标题去掉，只留产品名与「只读/编辑」状态；
- `tools/build_workbench_go.sh` 输出改 `bin/knowflick`，`tools/package_workbench_go.sh` 的 `BIN` 同步；
- 检查 smoke/scripts/docs 里对旧二进制名的引用；`grep -rn 'Go 版预览|只读预览|knowflick-go-preview'` 归零（用户可见面）。
- **验收**：装出来的 app 窗口标题、首屏、二进制名都不含 preview；DMG 里 app 名仍是 `KnowFlick.app`。

### WP2 版本与发布工程（0.5 天）

- 版本策略建议：先出 `workbench-v0.9.0-rc1`（预发布）给验收，全部硬门槛过后再 `1.0.0`；不要直接把 0.1.0 改 1.0.0。
- 更新 `apps/workbench/package.json`、Release 记录模板、CHANGELOG 分节；预发布用 `gh release create --prerelease`。
- **验收**：tag → 三平台矩阵 → 组装 → Release 全绿；SHA256SUMS 与本地产物逐项一致。

### WP3 macOS 签名与公证（Phase B：商用前，**不阻塞 0.9**，外部 1–3 天 + 代码 0.5 天）

- 需要：Apple Developer Program 账号（付费）、Developer ID Application 证书、Team ID、notarytool 凭据（存 CI secret）。
  证书到位前保持 ad-hoc 签名，并在安装指南里如实说明。
- 打包脚本：`codesign --force --options runtime --timestamp --entitlements …`（麦克风/网络按实际能力最小化）；
  `xcrun notarytool submit … --wait`；`xcrun stapler staple`；`spctl -a -vv` 验收。
- **验收**：干净机器（或新用户）双击安装包不再被 Gatekeeper 拦；`codesign --verify --deep --strict` 通过。

### WP4 Windows 代码签名（Phase B：商用前，**不阻塞 0.9**，外部 1–3 天 + 代码 0.5 天）

- 需要：Authenticode 证书（OV 或 EV；EV 对 SmartScreen 更快）、CI secret、`signtool` 步骤。
  可评估 [SignPath Foundation](https://signpath.org/) 对开源项目的免费签名；申请结果未定前不写「已签名」。
- **验收**：`signtool verify /pa` 通过；安装器属性里发布者正确；SmartScreen 行为记录（声誉积累不是代码能解决的）。

### WP5 平台矩阵补全（**暂缓**，ADR-0044）

- ~~macOS x64：加 `macos-15-intel`出 `macos-x64` DMG~~ —— 当前阶段不做；
  本机交叉编译仍能出 x64（`tools/package_workbench_macos_both.sh`），但不进门槛、不作验收证据。
- ~~Linux / Windows 档~~ —— 暂缓。
- **验收（收窄后）**：只有一档 —— **macOS arm64 产物能装、能启动**。

### WP6 首启验收（**收窄为 macOS arm64 单档**，ADR-0044）

- macOS arm64：安装 → 首启 → 导入 → 刷卡 → 测验 → 导出 → 卸载（保留用户库）→ 重装。
- ~~Windows NSIS / Linux DEB 档~~ —— 暂缓，需要机器与 VM，当前阶段不排。
- **验收**：一份证据（截图仅辅助，以 AX/文件/数据库为准）；结果回填 [FIRST_VERSION_ACCEPTANCE](../FIRST_VERSION_ACCEPTANCE.md)。

## 1.1 老库升级：本机已验的那一半（2026-12-09 补记）

`tools/verify_library_upgrade.py` 在**只读副本**上跑一次真实升级：拷贝库 → 用产品的可写入口打开
（`library.OpenForWrite`，与主程序首启同一条迁移路径）→ 逐表比行数 → `quick_check` / 外键 →
证明源库 SHA-256 未变。

实测（本机用户的旧库：`user_version=0`、49 张表、`materials=3` / `cards=2`）：升级后 `user_version=1`、
79 张表、用户数据表逐表行数一致、`quick_check=ok`、无外键违例。退化验证：在升级后删掉一行卡片，
工具立刻报 `cards 行数 2 → 1` 并退出 1。

**必须走可写入口**：CLI 的 `notes` 是只读命令，只读打开既不迁移也不盖章，用它验「升级」
会得到「什么都没变」的假绿（本轮实测踩到，`user_version` 一直是 0）。

### WP7 数据安全与可靠性（1–2 天）

- 用 0.1.0 产出的库做升级样本：启动 1.0 → 数据、附件、复习进度一致；失败时给出可回滚提示。
- 备份到新目录 → 恢复 → 校验；写入中 `kill -9` → 重开 → `PRAGMA integrity_check`；双开行为。
  **备份→恢复已有可复跑命令**（2026-12-09）：`python3 tools/verify_backup_restore.py`——两个隔离库，
  源库经 `WriteSystemBackupV4` 导出到新目录，目标库经 `ReadSystemBackup` 校验后 `RestoreCoreBackup` 恢复；
  比对逐表行数、标题与正文逐字一致，并**专门检查恢复后 `note_chunks` 非空**：漏建不会报错，
  只会让「按片段召回」静默落空（正文仍能被 LIKE 兜底搜到）。
  实测：备份 4,584 字节、`notes=1`、`note_chunks=1`。退化验证：恢复后清空 `note_chunks`，工具立刻报
  「按片段召回会静默落空」并退出 1。**不覆盖**：合并冲突策略、跨设备恢复。
  **强杀与双开现在有可复跑命令**（2026-12-09）：`tools/verify_wal_crash.py` 在隔离库里起一个持续提交的写进程，
  写入中途 SIGKILL，再要求库能只读打开且 `quick_check=ok`；随后两个进程同时改同一行，
  要求都不崩、最终值属于某一方（A 或 B，不是混合态）、`quick_check=ok` 且无外键违例。
  实测：强杀后标题停在 `wal-51`（提交边界完好）、双开结果 `['ok','ok']` 最终值 `B`。
  退化验证：把首页数据页的页类型字节改坏，工具立刻报 `btreeInitPage() returns error code 11` 并退出 1。
  **判据是「不坏」不是「谁赢」**：两个写者同时改同一行时数据库允许任一方胜出，要求确定性赢家会把正确实现判成失败。
  **它不覆盖**：真实磁盘写满、断电、跨机器双开。
- WebDAV 凭据文件与 mail 凭据的权限（目录 0700 / 文件 0600）；备份包必须排除凭据（已有实现，补回归）。
- **验收**：以上每项有命令与结果；不通过就修，不能只写「已知问题」。

> 0.9.0-rc1 已完成并留证：0.1.0 建的库升级后笔记/卡片/复习/订阅/全文索引一致
> （`PRAGMA integrity_check` ok、无外键违例）；备份包往返内容一致且不含 `credentials/`；
> 两个写者并发时第二个被修订号拒绝；提交前 `kill -9` 后库完整、正文保持已提交版本。
> **已修**：整库恢复入口（旧版外壳「恢复备份」）此前不重建笔记索引，分块检索会落空到全文检索；
> 本轮已补上重建（`restore_core.go` 恢复笔记时同步 `fts_notes` 与 `note_chunks`/ `fts_note_chunks`），
> 并加了回归测试。逐条恢复入口原本就会重建，两条入口现在行为一致。

### WP8 真实依赖验收（1–2 天，需账号/设备）

- 真实模型：一个 OpenAI 兼容端点或本地 Ollama/vLLM，验出卡、问答、引用。

> 0.9.0-rc1 已用本地 llama.cpp（Qwen2.5-1.5B-Instruct）跑通出卡与问答。
> **2026-12-08 补充**：真实商用上游已通过本机 Magpie 验通（Open Design / DeepSeek V4.1 Flash，
> 出卡、问答、原文引用三条判据全过，路由日志 `provider=opendesign status=200`）。
> **仍待补**：内容质量的人工对比（机器只能判「合格」，判不了「好不好」）；直连商用端点的钱包与配额。
- 真实 IMAP：QQ（授权码+TLS）、163；Gmail/Microsoft 若 LOGIN 不适用标 OAuth 待接。
- 物理麦克风：桌面录音 → 保存 → 重启 → 回放 → 导出。**已通过**：0.9.0-rc1 真机（MacBook Air 内置麦克风，macOS 27.2）
  录音 → 保存 → 重启后附件仍在，opus/48 kHz，`ffprobe` 可解码；见 [FIRST_VERSION_ACCEPTANCE](../FIRST_VERSION_ACCEPTANCE.md)「真实麦克风」条。
  本轮 macOS 自动取证另确认：当前分支的 DMG 可装、隔离首启建库（`quick_check=ok`、`user_version=1`）、单实例含窗口存在。
- **验收**：每条都有等级（可用/有限可用/待验/失败）与证据链接，不回填「支持」二字。

### WP9 法务、隐私与可访问性（0.5–1 天）

- `THIRD_PARTY_NOTICES.md`：Wails、React、字体与图标来源的许可清单；`PRIVACY.md`：本地数据位置、联网场景
  （模型、IMAP、WebDAV、更新检查）与关闭方式；确认无遥测。
- 可访问性：评估 WebView AX 暴露；至少保证键盘可达主要流程；结论写进发布记录。
- **验收**：文档进仓库；应用内「关于/隐私」入口可打开对应说明。
  **入口已有静态守卫**（2026-12-09）：`tools/check_about_entry.py` 要求宿主里存在「版本与隐私」折叠区，
  且其中每个文档链接对应的仓库文件真实存在——把链接改到不存在的文件会让用户点开即 404，
  而界面看起来一切正常；这条此前零覆盖（入口在宿主里，浏览器冒烟看不到）。
  它**不证明折叠区的视觉与交互**，那仍归真人验收。

> 0.9.0-rc1 已完成前两项：许可正文随三平台安装包分发（macOS `Contents/Resources`、
> Linux `/usr/share/doc/knowflick/copyright`、Windows 安装目录），
> 「版本与隐私」入口在共享工作台与应用内可访问。
> **素材来源是 1.0 的阻塞项**：图标美术母版与 42 张底图在仓库里没有来源/授权记录，
> 在项目所有者确认前不按 MIT 再许可——若属第三方作品必须替换或补授权。

### WP10 性能与包体基线（0.5 天）

- 记录冷启动（秒）、常驻内存（MB）、DMG 体积。**已完成（2026-12-02）**：
  见 [0.9.0-rc2 发布记录](../workbench_RELEASE_0.9.0-rc2.md)「性能与包体基线」一节：
  窗口出现 775 ms、进入稳定态 58 ms、常驻内存 73 MB、DMG arm64 13.1 MB。
- ~~前端 786 kB chunk 按路由拆一次~~ —— **评估后不做**（2026-12-02，理由留档）：
  桌面壳把前端资源**随二进制一起打包**、从本地加载，实测 1.1 MB 主 chunk 回环拉取只需 **1–5 ms**；
  拆包是「浏览器 / 远程部署」才需要的优化，对本地应用收益接近零，却会动到全部路由的加载路径
  （白屏与加载失败的风险实在，收益约等于零）。
  以桌面本地应用为前提时，**收益不足以支持这次改动**；若将来做网页部署或远程加载，再重估。
- **验收**：基线数字进发布记录（已完成）。**2026-12-09 补了可复跑命令**：
  `tools/verify_release_baseline.py --dmg <产物> --app <解出的 .app>`，超上限即红。
  当前实测 DMG 13.4 MB、物理占用 **39–40 MB**（2026-12-11 四次实测，且 rc2 基点包同为 40 —— **新包没比旧包多占**，这是测量条件变化不是回归）；原写的 37 MB 是另一时点读数。
  **一处口径更正**：发布记录里的「常驻内存 73 MB」是 `ps -o rss` 口径，而这个构建的 WebView 在进程内，
  RSS 会把 WebKit 预留的 JS VM 地址空间计入（实测 RSS 119–128 MB 而 `vmmap` 的 physical footprint 只有 39–40 MB）。
  脚本同时报两个数并把口径差异写进输出——拿 RSS 做验收会得出「内存涨了 47 MB」的错误结论。
  冷启动到「窗口出现」**本工具不测**（不是测不了）：这一段没有实现，也没有可复跑的口径。
  **2026-12-11 更正**：原文写「需要 AX，本会话拿不到」，那句是错的——`-1719` 只覆盖 System Events
  一条路径，换成纯 CF API 后 Finder 与被测应用（窗口就绪后）的窗口都读得到。
  也别再把 775 ms 当当前值：那是 2026-12-02 的窗口级 AX 记录，其判据（`AXWindows` 项）
  对本应用没有分辨力，与 CG 层读数不可比。

  **2026-12-11 晚补测（锁屏会话，进程内单调查 CG）**：同一候选包（`a46ff302` 的 rc2 本地构建）
  直接 exec 二进制 10 次，`发出启动 → CG onScreenOnly 出现该 PID 窗口` 全部落在 **189–195 ms**
  （另一次 5 次样本 191–226 ms）；经 `open -n` 走 LaunchServices 10 次落在 **293–331 ms**。
  轮询用进程内 CG 调用，单次 CG 调用耗时 6–12 ms，故分辨率约 10–20 ms。
  也就是说「窗口出现」这件事**并不慢**，历史上的「约 12 秒」与本次锁屏观测都指向另一个量：
  **不是窗口出现，而是内容就绪**。锁屏时会话不渲染被遮挡的 WebView，AX 树到 20 秒仍
  `nonMenuNodes=1`（只有菜单栏），所以任何「等窗口」的等待都会在那个状态下白等到超时。
  三个检查点必须分开写：窗口（本组读数）、`AXWebArea` 出现、界面内容节点数到达阈值。
  内容两项在解锁会话下的读数本轮**没有取到**（会话锁着，见下）。

### WP11 无证书分发与信任建设（0.5–1 天，0.9 必需）

- CI 加构建 provenance（`actions/attest`）：用户可用
  `gh attestation verify <产物> --repo bitterSmilezzz/knowflick` 核对该文件确实由本仓 CI 构建；
- 新增 `docs/INSTALL_UNSIGNED.md`：macOS 右键打开 / `xattr -dr com.apple.quarantine`、
  Windows SmartScreen「更多信息 → 仍要运行」、三平台 `shasum -a 256` 校验命令；
- Release notes 顶部固定「未签名说明 + 校验方法 + 回滚」三段；**已有守卫**：
  `tools/check_release_notes_sections.py` 只查**待发布**的说明，缺任一段即报红，
  反向测试 4 条（含「把三段搬到正文之后」）已接入本机门禁（2026-12-09）。
- 可选：评估 [SignPath Foundation](https://signpath.org/) 等对开源项目的免费 Windows 签名；
  Apple 公证没有免费路径，不评估。申请结果未定前，文案不写「已签名」。
- **验收**：新用户照指南三步内装好；attestation 验证命令成功；Release 说明与实际签名状态一致。

## 3. 里程碑与顺序

| 里程碑 | 内容 | 依赖 | 建议节奏 |
| --- | --- | --- | --- |
| M0 可测试 RC | WP1 + WP2 + WP5，发 `0.9.0-rc1` 预发布 | 无 | 第 1 周 |
| M1 公开测试版 | WP6 + WP7 + WP8 + WP9 + WP10 + WP11，发 `0.9.0` | Windows 机、Linux VM、账号、麦克风 | 第 2 周 |
| M2 商用验证 | 真实用户使用、留存与付费意愿评估 | 产品与运营（所有者定标准） | 第 3–6 周 |
| M3 商用正式版 | WP3 + WP4 接上证书，0.9 门槛全绿，发 `1.0.0` | 证书 + M2 通过 | 证书到位后 2–3 天 |

依赖关系：WP1/WP5 先行；WP6 依赖 M0 产物与机器；WP7/WP8 可立即开始；WP9/WP10/WP11 在 0.9 前收口；WP3/WP4 只在 1.0 前接线，不阻塞 0.9。

> **M0 已完成（2026-11-24）**：`workbench-v0.9.0-rc1` 与 `workbench-v0.9.0-rc2` 均已发布为预发布版，
> 各含 macos-arm64.dmg、macos-x64.dmg、linux-amd64.deb、windows-x64.exe 与 `SHA256SUMS.txt`；
> 下载后校验与 `gh attestation verify` 全部通过。
> `rc2` 已修掉真机复验发现的三个缺陷（无搜索历史时备份不可恢复、复习评分不落库、桌面壳导出不落盘），
> 四平台流水线（含 macOS 复制安装首启、Linux/Windows 安装首启卸载）全绿。
> **M1 仍未开始**，阻塞项就是表里的四样：Windows 真机、Linux VM、真实邮箱账号；
> 麦克风一项已在本机 macOS 完成。

## 4. 风险与应对

1. **无证书的安装摩擦（已接受）**：所有者决定等商用可行性再申请证书。0.9 用「安装指南 + SHA256 + GitHub provenance」
   降低风险，并在下载页明示未签名；不承诺「双击即开」。
2. **SmartScreen 声誉**：即使 1.0 签名，仍可能提示，需下载量积累；发布说明如实写，不承诺「零提示」。
3. **证书申请周期（1.0 阶段）**：Developer ID 与 Windows 证书都要审核；证书到位前 1.0 不启动签名接线，避免空等。
4. **Intel Mac runner 可用性**：`macos-15-intel` 队列可能较长。以 Intel runner 实际构建与运行结果为准。
5. **Windows/Linux 机器**：没有机器就只能标「待验」，不能用 CI 构建冒充首启验收。
6. **范围蔓延**：R2/R3 功能（导入向导、WebDAV 同步、OCR）不进 1.0；1.0 只收「可信安装 + 数据安全 + 现有闭环」。

## 5. 需要所有者拍板

1. 版本节奏：`0.9.0-rc1 → 0.9.0` 先公开测试（推荐）；商用可行性通过后再 `1.0.0`。
2. **商用可行性的判定标准**：用户量、留存、付费意愿或其他指标？达到什么条件才申请证书、启动 1.0。
3. Windows 机与 Linux VM 的执行时间（WP6 必需）。
4. 真实模型 / IMAP 账号用哪一个（WP8 必需）。
5. 自动更新：建议 1.0 前不做，手动下载 + 校验和。

## 6. 非目标（1.0 不做）

- R2/R3 的新来源、同步、OCR/ASR 流水线、Android 端同步；
- 插件市场、协作编辑、Web 端；
- 自动更新器（除非所有者另行拍板）；
- Intel Mac 以外的其他架构（Linux arm64 视需要）。

## 7. 发布动作

**0.9 公开测试版（无证书）**

1. 打 `workbench-v0.9.0` 注解 tag；CI 出 **macOS arm64 单档**产物 + `SHA256SUMS.txt` + provenance attestation；
   > **2026-12-12 更正**：原文写「四档产物」——按 ADR-0044 与实际 workflow 矩阵，
   > 现在**只出 macOS arm64 一档**（`workbench-release.yml` 的另外三档已注释掉）。
   > 照「四档」核对 Release 附件会以为缺了三个；恢复其他平台时连同安装冒烟一起加回。
2. 写 `docs/workbench_RELEASE_0.9.0.md`：未签名说明、[INSTALL_UNSIGNED](../INSTALL_UNSIGNED.md) 链接、
   三平台首启证据、已知限制与回滚；
3. CHANGELOG 分节；Release notes 顶部置顶「未签名 / 校验方法 / 回滚」；
4. 保留 0.1.0 作为历史版本，不删除。

**1.0 商用正式版（证书到位后）**

1. WP3/WP4 接上证书与公证，打 `workbench-v1.0.0`；
2. 发布记录写签名指纹（`codesign -dv --verbose=4`、证书序列号）与 `spctl`/`signtool` 验证结果；
3. 三平台首启证据沿用 0.9 结论，补一次「签名后的安装」复验；
4. 保留 0.9.0 与 0.1.0 历史版本。
