# macOS 验收工具索引（2026-12-09）

> 目的：让接手的人一眼看到**哪些验收能自己跑、哪些要外部条件**，而不是翻十几份证据文档去拼。
> 每条都写清「跑什么、要什么前提、证明到什么程度、不能证明什么」。

## 当前交付快照（2026-12-15）

| 项 | 值 |
| --- | --- |
| **已发布资产（主）** | GitHub Release [KnowFlick Workbench 0.9.0-rc3](https://github.com/bitterSmilezzz/knowflick/releases/tag/workbench-v0.9.0-rc3)（prerelease）· `KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg` · 本地副本 `.scratch/released-rc3/` |
| SHA-256 | `597d9138733bd7c4845dacf3b7fe5c8a52dabca90b6154da6333b489be64e905` · 13,989,662 B · CFBundleVersion **1843** |
| 对应 tag/提交 | `workbench-v0.9.0-rc3` → `ddfaa831` · [49438340768](https://github.com/bitterSmilezzz/knowflick/actions/runs/49438340768) success · provenance 可验证 |
| CI 候选包 | `.scratch/ci-release-257/` · `d6166322…` · CFBundleVersion 1837（已被发布附件取代） |
| 本地备选 | `.scratch/rc3-head-234/` · `3753e243…` · CFBundleVersion 1814（`047abcf0`） |
| 窗口验收 | **2026-12-15 解锁态通过**：窗口数 1（EXIT=2 仅剩 ⌥Space / 胶囊 SKIP，见证据 257–258） |
| 发布状态 | **2026-12-15 已发布（prerelease）**；Release 附件 SHA 为正式引用 |

通用命令示例：`./tools/verify_macos_acceptance.sh --dmg .scratch/released-rc3/KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg`

## 一、无需外部条件（本机直接跑）

| 工具 | 命令 | 证明什么 | 不能证明什么 |
| --- | --- | --- | --- |
| 安装/首启/单实例/品牌/许可 | `./tools/verify_macos_acceptance.sh --dmg <安装包>` | DMG 能装、签名有效、隔离首启建库（`quick_check=ok`、`user_version=1`）、单实例含窗口、app 名与许可随包 | ⌥Space 真键盘、Finder 拖放、VoiceOver 朗读质量、标点排印（这四项需真人；窗口存在性已改走 CG，AX 暴露另有可复跑判据） |
| 同上：**退出码怎么读** | 同上 | `0`=全通过、`1`=有失败、**`2`=通过但含跳过**（不是失败，也不是全通过） | 只看 `EXIT≠0` 会记成失败；只看 `PASS` 会把两个 SKIP 当成验过了 |
| **无签名安装指南（可自动化那条）** | `python3 tools/verify_unsigned_install.py --dmg <安装包>` | 打上浏览器下载的隔离属性后 `spctl` 判 rejected；`xattr -dr com.apple.quarantine` 之后应用**能启动并建库** | 右键「打开」与「系统设置 → 仍要打开」两条 GUI 路径（需真人点系统弹窗）；`spctl` 清掉隔离属性后仍 rejected 属正常，不代表装不上 |
| 单实例（独立入口） | `./tools/verify_single_instance_macos.sh` | 组装最小 `.app`，断言第二实例快速退出且只剩一个进程（与被测对象一致） | 窗口是否被前置（macOS 14+ 弃用了强制激活，自动化里 frontmost 不保证切换） |
| 隔离重装 | `./tools/verify_macos_acceptance.sh --reinstall-only --dmg <安装包>` | 移走包再装回后，同一库的笔记/卡片读取一致、SHA-256 一致、`integrity_check=ok` | 经 Finder 安装、重装后由界面打开原库 |
| 首启业务闭环 | `./tools/verify_firstrun_five_steps.sh` | 导入 → 转卡 → 牌堆 → 评分幂等 → 导出可读备份（走真实服务层） | 界面上的测验页与真人交互 |
| 备份 → 恢复 | `python3 tools/verify_backup_restore.py` | 导出到新目录的 `.kfbackup`，恢复到**另一个库**后逐表行数一致、标题与正文逐字一致、笔记分块索引已重建 | 合并冲突策略（同 id 跳过计数的语义）、跨设备恢复 |
| 老库升级 | `python3 tools/verify_library_upgrade.py --library <老库> --binary <产物二进制>` | 用当前源码的可写入口迁移旧库副本，比较行数与用户可见字段、验证 `quick_check=ok` 和源库哈希，并用指定二进制的只读 CLI 核对笔记数 | 当前二进制的可写迁移与安装版首启、失败回滚 |
| **升级后的退路** | `python3 tools/verify_upgrade_rollback.py --old-library <老库> --binary <产物二进制>` | 当前源码写出 `store/backups/pre-upgrade-*.db`；用该快照重开后，可见笔记数与迁移前一致，指定二进制的只读 CLI 能读回 | 旧版应用是否能打开迁移后的库，以及当前安装包的界面恢复流程 |
| **从已发布版本升级** | `python3 tools/verify_published_upgrade.py --from-tag workbench-v0.1.0 --new-binary <产物二进制>` | 下载 Release 里已发布的 DMG（默认 `workbench-v0.1.0`）→ 用**那个版本自己的二进制**建库（表结构由它决定，不是照文档仿的）→ 按该版本表结构写入内容 → 用当前源码迁移 → 校对用户可见字段并用当前二进制的只读 CLI 回读。**2026-12-09 实测**：缓存已有时 2.1 秒；首次要下载 10 MB 产物，**3 分 43 秒** | 只验 `--from-tag` 指定的那一版（不是所有历史版本）；不经过 GUI 点击；升级失败后的回退靠升级前字节快照。**不进每次门禁**：首次下载太久且依赖网络，只在改动库结构/迁移逻辑或发版前跑 |
| **重装后从界面读回原库** | `python3 tools/verify_reinstall_ui_macos.py --app <解出的 .app>` | 覆盖式重装后在**界面**确认读到了原库：侧栏徽标显示 1 条笔记、笔记列表能读出标题与正文、选中后编辑器暴露「笔记标题」输入框，且重装前后库哈希一致、`quick_check=ok` | 覆盖「界面读到了库」与「界面读得出内容」两层；**不能替代**用 Finder 真的拖一次 .app 到废纸篓、再装一次的物理流程，也不证明 VoiceOver 朗读质量。取样时不要只看空态：`AXGroup title=笔记编辑器` 在未选中笔记时本来就没有文本节点 |
| **标点挤压：该属性能否改变排印** | `node tools/check_text_spacing_trim.mjs`（需 `agent-browser`） | 量同一段全角标点文本设 `text-spacing-trim` 前后的**渲染宽度**：2026-12-11 复跑为 1072.00 → 1072.00 px（差 0.00），与 2026-12-03 的 208→208 结论一致 | **只说明「有没有变化」，不说明「好不好看」**——字距是否悦目只能人眼判（验收单第 5 项）；也不覆盖安装版 WebView 与浏览器的排印差异 |
| 写入中强杀 / 双开 | `python3 tools/verify_wal_crash.py --binary <产物二进制>` | SIGKILL 后库可只读打开且完整；两进程同写最终值属于某一方 | 真实磁盘写满、断电、跨机器双开 |
| 产物体积与内存 | `python3 tools/verify_release_baseline.py --dmg <安装包> --app <解出的 .app>` | DMG 体积与 physical footprint 在基线内（同时报 RSS 口径并说明差异） | 启动耗时：**由 `python3 tools/measure_startup_macos.py --app <.app>` 单独测**，不要再写在这张表里。三个检查点（窗口 / `AXWebArea` / 内容节点数）不许互相替代；锁屏时会话不渲染，内容两项只能记「未测到」，不是「慢」。同一支工具读窗口走子进程探针（偏大，实测 312–655 ms），进程内直读 CG 是 189–195 ms |
| **发布来源与完整性** | `python3 tools/verify_release_provenance.py --require <刚发布的 tag>`（`--all` 审计全部） | 已发布产物的 SHA-256 与 Release 记录的 digest 一致，且 `gh attestation verify` 通过——**两件事分开判** | 只覆盖 `workbench-v*` 的 macOS arm64 DMG；历史版本的 provenance 追溯不了（`0.1.0` 实测不可验证） |
| Go 后端门禁 | `./tools/verify_workbench.sh go` | 单测、竞态、构建入口、桥接类型检查 | 真实 IMAP / WebDAV / S3 对端 |
| 备份不打包凭据（结构） | `python3 tools/check_backup_no_walk.py` | 备份实现里没有「目录遍历 + 凭据目录」的组合 | 不证明备份内容正确（那是 `tools/verify_backup_restore.py`）；不覆盖变量间接拼出的路径 |
| 无遥测（结构） | `python3 tools/check_no_telemetry.py` | 生产代码里没有硬编码的名单外上报端点 | 本仓请求目标都是变量，它**看不到**——跑绿时会明说「本次没有可比对的字面量」 |
| **无遥测（运行时）** | `python3 tools/verify_no_network_on_start.py --app <解出的 .app>` | 用隔离数据根启动安装包，每秒采样进程实际建立的连接；**实测 20 次采样、零条非回环连接**。先做对照：对已知在监听的进程跑同一命令，测不到就判「观测方法失效」而不是「应用很干净」 | 用户配置模型 / IMAP / WebDAV 之后的连接（那时联网是预期行为）、依赖库内部短连接、流量层面。与上一条是**两种不同证据** |
| **隐私承诺（结构与自动更新）** | `python3 tools/check_no_auto_update.py` | 打包配置与生产代码里没有更新 feed 键、自动更新依赖（Sparkle / autoUpdater）或广告 SDK；实测扫 835 个文件零命中 | 运行时动态引入、依赖库内部行为、流量层面 |
| **可访问性：界面是否对 AX 暴露** | `python3 tools/check_ax_content_exposure.py --app <解出的 .app>` | **锁屏机器上这一项必然失败**（窗口会创建但 WebView 不渲染，AX 只有菜单栏）——先解锁再跑。
先读对照应用（Finder）证明探针有分辨力且观测完整，再读被测应用：**2026-12-10 复测确认界面内容已暴露**（非菜单节点 58–59 个）；**2026-12-14 在 0.9.0-rc3 上复测为 `nonMenuNodes=78`**（`AXStaticText=17`、`AXButton=16`、`AXCheckBox=5`、`AXGroup=26`），含 `AXWindow`/`AXWebArea`/`AXButton`/`AXStaticText`；界面文案可读出多条。节点数随版本增加（新增同步/设置等元素），**判据是「有没有内容节点」而不是具体数字**。`--app` 必填、只观察自己启动的隔离实例；探针也可单独跑：`tools/ax_probe_macos.swift pid:<PID> axtree`（另有 `selftest`/`hit`/`attrs`/`labels`） | 不证明 VoiceOver 念得顺、也不证明键盘可达性（那两项需真人走查）；对照失效 / 窗口没出现 / 观测被截断一律记 SKIP 而不是通过；节点计数是定性证据，不同版本的绝对值会变 |

## 二、需要外部条件（有前提才跑）

| 工具 | 前提 | 证明什么 |
| --- | --- | --- |
| `tools/verify_model_endpoint_e2e.py` | 本机回环模型端点（默认 `127.0.0.1:3425`）；`KF_MODEL_E2E_MODEL` 可指定只验某一家 | 出卡、问答、原文引用三条判据；路由日志核对 `provider=… status=200` |
| `tools/verify_sync_encryption_e2e.sh` | rclone（`serve webdav`）与可选的 wsgidav | 密文上行、服务端不见正文、另一库解密、错口令明确失败 |
| `tools/verify_s3_presigned.sh` | rclone（`serve s3`） | 预签名 GET/PUT 的真实锚点（rclone 真校验 SigV4） |
| `tools/verify_webdav_prefix_e2e.sh` | rclone（`--baseurl`） | Nextcloud 风格的 `/remote.php/dav/files/...` 前缀下的上传/列举/读回 |
| `tools/verify_rclone_webdav.sh` | rclone | WebDAV 备份主对象 + `.sha256` 校验文件的两个 PUT |
| `tools/verify_sync_encryption_crossproc.sh` | rclone + 两个独立进程 | 推送端与拉取端分离：接收端现建空库、从磁盘读口令再解密拉取（更接近「另一台设备」） |
| 真实 IMAP（`apps/workbench-go/internal/mailrunner/real_imap_e2e_test.go`） | 专用测试邮箱文件夹 + `KF_IMAP_E2E=1` 与 `KF_IMAP_HOST/USER/FOLDER/PASSWORD` | 真实 TLS 登录、导入落库、元数据（from/date/mailAccountId/uid）齐全、重复同步不新增、密码不进库 |
| 同上：回环 TLS 夹具（`TestIMAPAcceptanceWithTLSFixture`） | 无 | **同一套判据**在自签 TLS 服务器上跑通——它证明判据本身执行过，不证明真实服务商可用 |

## 三、必须真人（自动化取不到证据）

见 [MAC_ARM64_HUMAN_ACCEPTANCE](MAC_ARM64_HUMAN_ACCEPTANCE.md)。**真正只剩五项**：
通知横幅、⌥Space 跨应用唤起、Finder 物理拖拽、VoiceOver 朗读、标点排印（眼判）。

> **2026-12-14 更正**：原文把「安装版测验」「重装后由界面打开原库」也列在这里，
> **但那两项已自动取证**——`ax_click_macos.swift` 在安装包上走完「揭示答案 → 四档评分」
> 并对照确认知识测验不写复习安排；`verify_reinstall_ui_macos.py` 覆盖式重装后从界面确认
> 徽标 1 条笔记、列表项读出标题与正文、库哈希一致。这两项**只剩装机手感与换机**要真人。
> 另外「首启五步业务闭环」也不在这里——`verify_firstrun_five_steps.sh` 能自动验（实测 PASS）。

## 四、这里的「工具」与门禁里的「守卫」不是一回事

本索引列的是**验收**：能自己去跑、产出对发布门槛有意义结论的入口。
门禁里那三十多道 `check_*.py` 大多是**结构守卫**（分片归属、文档一致、源码污染等），
它们的结论是"门禁自己没坏"，不是"产品达标"，所以不逐个列在这里。

只有**三类** `check_` 会出现在本索引，因为它们守的是**对用户的承诺**（原来写「两类」，
加第三类时这句没跟着改——那种过期声明比没有更糟，读的人会以为只有两条）：

| 已列入的 `check_` | 为什么算验收 |
| --- | --- |
| `tools/check_backup_no_walk.py` | 备份不打包凭据——泄露是静默的，用户把包发给别人时会中招 |
| `tools/check_no_telemetry.py` | 无硬编码上报端点——`PRIVACY.md` 对用户的直接承诺 |
| `tools/check_no_auto_update.py` | 没有自动更新器与广告 SDK——`PRIVACY.md` 同一条承诺的另一半，`tools/check_no_telemetry.py` 覆盖不到 |

`tools/check_background_assets.py`（主题资源 ↔ 嵌入目录）**不算**这一类：它守的是产品内部一致，
不是对用户的承诺，所以只作为门禁守卫存在。

其余（如 `check_gate_scopes`、`check_go_guard_coverage`、`check_release_notes_present`）
属于门禁结构，跑它们证明的是"检查体系本身有效"，写在这里只会稀释索引的用途。

**`tools/check_evidence_runs.py` 也属于这一类，但它守的是另一种伪证据**：证据表里每一轮都写着
"某提交四项全绿"，而 run 的 `headSha` 只是那一轮的分支顶端——把"写这一行时手上的最新提交"
当成"那一轮验过的提交"，run 照样是绿的，肉眼看不出来（2026-12-09 真出现两处）。
它要 `gh` 与网络，所以**只在基准机跑**，不进 CI 门禁；纯判据逻辑由
`tools/test_check_evidence_runs.py`（与守卫同目录）守（13 条，其中一条就钉住实测的那两处错配）。
它只能证明"那一轮的历史包含该提交"，**不能**证明"那一轮的结论适用于它"。

## 五、为什么有的项写「不能证明什么」

本仓的证据口径是**代码闭环 ≠ 已验收**。一条命令跑绿只说明它覆盖的那一段成立；
把「装了能起」写成「首启验收通过」，就等于用窄证据支撑宽结论。每条工具末尾都写明边界，
是为了让后来人补证据时知道该往哪补，而不是误以为已经验完了。
