# KnowFlick Workbench 0.9.0-rc3（草稿，未发布）

> **Status: not released.** 当前候选版在 `workbench/p3-multidevice` 分支验收。
> 云端验收结果按提交记录在 [验收证据](EVIDENCE_E1_E2_LOCAL_2026-12-05.md#云端交叉验证2026-12-06)。
> `apps/workbench/package.json` 目前为 `0.9.0-rc2`，准备 rc3 时再同步版本号与安装包名。
> 发布时才建 tag 并把标题改成正式版本号。
>
> **切版前先把这份草稿改成正式文件名**：`tools/assemble_workbench_release.sh` 现在在
> **缺发布说明时直接失败**（2026-12-12 收紧，早先只发 warning 并退出 0）。
> 演练阶段可以保留 `-DRAFT` 后缀通过本地组装；`--publish` 会拒绝草稿名并要求正式说明。
>
> **切版本号要一起改的位置**（`python3 tools/check_version_sync.py` 会逐条核对）：
> `apps/workbench/package.json` 的 `version`；`apps/workbench/package-lock.json` 的根 `version`
> 与 `packages[""].version`。
> **只改 package.json 不会立刻报错**：`npm ci` 会因 lock 与 manifest 不一致而失败，
> 或产物元数据与源码版本错位；旧守卫要到**打 tag** 才发现（`assemble_workbench_release.sh`
> 实测退出 1：tag 是 rc3、package.json 还是 rc2）。新守卫让漏改在改的当场就停下。

> **未签名说明**：本版是 ad-hoc 签名的公开测试版，未经 Apple 公证；首次打开需手动放行，步骤见
> [安装和校验指南](INSTALL_UNSIGNED.md)。
>
> **校验方法**：下载后核对 Release 附带的 `SHA256SUMS.txt`（`shasum -a 256 -c SHA256SUMS.txt`），
> 2026-12-09 拿本机构建的 rc3 附件实测过：照抄这条命令输出 `…dmg: OK`；
> 把 DMG 追加一个字节后重跑变成 `FAILED`、退出码 1——**这条校验真的有区分度**，不是恒打印 OK。
> 可用 `gh attestation verify <产物> --repo bitterSmilezzz/knowflick` 核对它确实由本仓 CI 构建。
>
> **回滚**：旧版应用若遇到高于它支持范围的资料库结构版本，可能会拒绝打开。
> 升级会自动保留 `store/backups/pre-upgrade-<时间戳>.db` 快照，最多 5 份。
> 恢复前先完全退出 KnowFlick 和其他正在使用资料库的进程，将当前库文件与对应的 SQLite 日志整组留底，再复制快照。
> 完整步骤见[安装指南的回滚一节](INSTALL_UNSIGNED.md#回滚)。
> 已发布版本的说明在 `docs/workbench_RELEASE_<版本>.md`，**不要事后改写它们**——
> 那是用户当初拿到的文案，改一个字都等于伪造历史（`tools/check_release_matrix.py` 只管待发布的那一份）。

## 相对 0.9.0-rc2 的变化

- **发布范围收窄到 macOS arm64 单档**（[ADR-0044](adr/0044-macos-only-for-now.md)）：
  Intel DMG、Windows EXE、Linux DEB 三档不再产出。发布矩阵、组装脚本与这份说明的一致性由
  `tools/check_release_matrix.py` 守着（含 5 条反向测试）。
  注意：rc2 当时**确实**提供了那三档，不受影响；此后版本才收窄。
- **同步通道加密的迁移改为「远端就地加密」**（`RepushRemote`）：列举远端 → 按分片命名规则过滤 →
  对还不是密文的对象同名加密上传，跨设备与历史修订一次全覆盖，名字不合规的文件（如备份包）原样不碰。
  此前「本机重新生成分片再覆盖」只能覆盖本机推过的那一个。
- 回执计数拆开（`objects / shardObjects / sealed / alreadySealed / notShards / failed`），
  界面文案只用 `shardObjects` 说「共 N 个分片」，非分片文件单列。
- **关系字段的取值形状收紧了（会影响在 rc2 里保存过的关联）**：rc2 把关系值存成裸 id 数组
  （`["note-1"]`），而读取侧按 `[{kind,id}]` 解析，结果**关联目标会静默消失**——界面照常显示「有内容」，
  但读出来一个目标都没有。本版三处一起改：
  - 保存：服务端逐条校验 `kind` 与 `id` 都非空，形状不对**当场拒绝**并给中文原因（不再「是数组就收」）；
    前端往返也保住 `kind`，不会再把 `{kind,id}` 拍成裸 id。
  - 读取：认得 rc2 留下的旧形状（按 `kind=note` 解释），**不迁移、不改写**用户的数据。
  - 恢复：旧备份里的裸 id 在导入时规范成 `{kind,id}`，否则会整包判成「取值无效」。
  **升级不会自动修好 rc2 里已经丢掉的关联**——那些关系在 rc2 保存时就已经变成空值，
  本版只能保证「以后不再丢」以及「读得出还没被改写过的旧形状」。

## 安装包

- 只有一档：`KnowFlick-Workbench-<版本>-macos-arm64.dmg`（Apple Silicon / arm64）。
  Intel Mac 装不上，属已接受的范围收窄；Windows 与 Linux 暂缓，没有对应产物。
- 下载后先核对 `SHA256SUMS.txt`，可用 `gh attestation verify <安装包> --repo bitterSmilezzz/knowflick` 验证构建来源。
- 安装与校验步骤见[安装和校验指南](INSTALL_UNSIGNED.md)。

## 已知限制（本版仍未解决）

1. **未签名、未公证**：macOS 首次打开需手动放行。
2. **Intel / Windows / Linux 暂缓**：不产出安装包、不进验收门槛。恢复时须连同安装冒烟一起补回——
   只加矩阵不加冒烟，等于发布一个从没验过的安装包。
3. **同步仍是实验功能**：分片可加密上行，且能把远端已有明文就地加密一次覆盖；
   但**没有真实 Nextcloud / S3 端点**，未在真机跑过「设口令 → 加密远端 → 另一台设备解密读取」全程，
   也**没有外部密码学评审**。在验完之前不要把它当保密通道。
4. **库锁与单篇加密未提供**（排到 1.0）：本机资料库没有整体加密，也没有单篇锁定。
5. **VoiceOver 的实际朗读效果未验（不是「界面没暴露」）**：2026-12-10 复测更正了此前那版结论。
   **界面内容确实暴露给 macOS 辅助功能（AX）**：在隔离实例上（`pid:` 定位、独立数据根、窗口就绪后取样）读到的
   非菜单节点 58–59 个，其中有 `AXWindow`、`AXWebArea`、`AXButton`、`AXStaticText`、`AXDisclosureTriangle`；
   5 个窗口内采样点的祖先链全部落在 `AXWebArea` 内；界面文案可读出 ≥25 条（如「共享工作台」「记录」「导出备份」
   「全部笔记」「收件箱」「邮箱」「订阅源」「导入文件」「知识库导航」「版本与隐私」）。
   同一探针读 Finder 作对照，证明探针本身有分辨力。
   **仍未验的是**：VoiceOver 真人走查的朗读质量（念得顺不顺、分组能否读出名字与数量）。
   这一条按 GA_PLAN 建议门槛记为「明确列为已知限制」——限制在朗读体验，不在 AX 暴露。
   > 更正说明：此前这一条写「应用窗口不向 AX 暴露内容、根因在 Wails v3.1.0 壳没提供可访问性开关」。
   > 那个结论不成立，原因有两条，都已修：① 旧探针没有元素身份去重，沿「应用→菜单栏→菜单项→菜单」的环下钻，
   > 5000 节点上限一到就截断，却仍然退出 0，于是「预算在菜单子树里烧尽」被读成「整棵树没有内容节点」；
   > ② 判定脚本固定等 6 秒就取样，而**内容就绪**要晚得多，采到的是「只有菜单栏」那一刻（**2026-12-11 晚更正**：那句「窗口取约 12 秒」已被实测推翻——CG 层窗口 189–195 ms 就出现；12 秒那个量其实是**内容就绪**）。
   > 「Wails 壳缺陷」也一并收回：仓库没找到公开的可访问性开关，只能说明那几个字段里没有，不构成因果证据。
6. **真实模型端点：已验商用上游（2026-12-08）**：经本机 Magpie 的 Open Design / DeepSeek V4.1 Flash 跑通出卡、问答、
   原文引用三条判据，路由日志 `provider=opendesign status=200`。**仍缺**：官方直连（钱包余额与配额未验）、内容质量的人工对比。
7. **素材来源待确认**：**应用图标**美术在仓库里没有来源与授权记录，详见 [第三方组件与许可](../THIRD_PARTY_NOTICES.md)。
   42 张底图**不随本包分发**（实测安装包内 webp 数为 0：打包配置 `publicDir: false`，且 `themeImageUrl()` 无调用点，
   界面用渐变），因此它暂不构成发布阻塞；若将来接进界面，授权立刻变成阻塞。
8. **真实 IMAP 未验**：没有可用邮箱账号，只验了界面、校验与错误文案。

## 性能与包体基线（2026-12-09 复测）

| 项 | 实测 | 说明 |
| --- | --- | --- |
| DMG 体积 | **13.4 MB** | `tools/verify_release_baseline.py`，在基线内 |
| 物理占用（`vmmap` physical footprint） | **39–40 MB**（2026-12-11 四次实测：39 / 40 / 39，旧包同为 40） | 同一数据目录启动 10–20 s 稳定，不随时间增长。**门禁上限 48 MB**（2026-12-10 从 120 MB 收紧）。<br>**区间已按实测更新**：原文写 36.7–37.2 MB，那是另一时点的读数；今天在 HEAD 与 rc2 基点两个包上各测都落在 39–40，**新包没有比旧包多占**，所以这是测量条件变化、不是回归。留 8 MB 余量（约 20%）仍能抓住数量级退化。 |
| `ps -o rss` 口径 | **118 MB** | WebKit 预留的 JS VM 地址空间会被计入 RSS |

> **2026-12-12 复测（含本轮修复的候选包，SHA-256 `62dcbefb…`）**：
> DMG 13.4 MB、物理占用 40 MB、`ps -o rss` 128 MB，均与上表同一量级、在基线内。
> 这一行的作用是标明「上表数字在改动之后仍然成立」，不是新基线。

**一处必须说清的偏差**：已发布 `0.9.0-rc2` 的说明写「常驻内存 73 MB（`ps -o rss` 口径）」，
而 2026-12-09 在**同一份产物**（SHA-256 与 Release 记录一致）上复测，`ps -o rss` 稳定是 **118 MB**，
2 s 到 20 s 连续采样都不变。那 73 MB 用当前方法复现不出来，原因（环境差异还是测法出入）现有证据判不出，
所以不臆断。已发布说明按规则不改写，取证细节见[验收证据的「内存口径」一节](docs/EVIDENCE_E1_E2_LOCAL_2026-12-05.md#内存口径发布记录-73-mb-与复测-118-mb-的差2026-12-09)。
用 RSS 做验收会得出"内存涨了"的结论，而物理占用一直是 37 MB 左右——**两个口径不要混用**。
冷启动到「窗口出现」**本版不测**（不是测不了）：本工具没有做这一段，且历史上也没有可复跑的口径。

> **2026-12-11 更正**：这里原写「需 AX，本会话拿不到」——那句是错的。`-1719` 只覆盖 System Events
> 一条路径；换成纯 CF API 后 Finder 的窗口读得到，被测应用在窗口就绪后也读得到
> （证据见[真人验收单第 4 节](MAC_ARM64_HUMAN_ACCEPTANCE.md)与 AX 复测记录）。
> 同时也不要再把 775 ms 当当前值：那是 2026-12-02 的窗口级 AX 记录，其判据（`AXWindows` 项）
> 对本应用没有分辨力。要下结论得先统一「窗口出现」的定义，否则两个数字不可比。
>
> **2026-12-11 晚补测把这件事定下来了**（锁屏会话，进程内单调查 CG）：直接 exec 10 次
> 「发出启动 → CG 层出现窗口」= **189–195 ms**；`open -n` 10 次 = **293–331 ms**。
> 所以「窗口出现」不慢，历史那个 12 秒不是这件事。它和本次锁屏观测一样，指向**内容就绪**：
> 锁屏时 WebView 不渲染，AX 到 20 秒只有菜单栏（`nonMenuNodes=1`）。
> 结论：本稿里凡写「冷启动约 12 秒」的地方都要按检查点拆开重写；
> 引用这三个数必须同时写清「窗口 / WebArea / 内容」中的哪一个。

## 发 rc3 之前必须先改版本号（2026-12-09 核对）

`apps/workbench/package.json` 当前是 `0.9.0-rc2`，而 `docs/workbench_RELEASE_0.9.0-rc3-DRAFT.md`
已经写好了。组装脚本第 45 行会硬性检查「tag 里的版本 == package.json 的版本」：

```
::error::tag 里的版本 $VERSION 与 apps/workbench/package.json 的 $PKG_VERSION 不一致
```

所以**直接打 `workbench-v0.9.0-rc3` 会在组装阶段失败**，原因不是代码，而是版本号没同步。

**2026-12-09 实测（不是推断）**：空跑组装脚本，两条对照——

```
$ bash tools/assemble_workbench_release.sh --tag workbench-v0.9.0-rc3   # → 退出码 1
::error::tag 里的版本 0.9.0-rc3 与 apps/workbench/package.json 的 0.9.0-rc2 不一致

$ bash tools/assemble_workbench_release.sh --tag workbench-v0.9.0-rc2   # → 退出码 1，但卡在下一步
✓ tag workbench-v0.9.0-rc2 与 package.json 的版本一致：0.9.0-rc2
::error::缺少安装包或文件为空：artifacts/workbench-dmg/...-0.9.0-rc2-macos-arm64.dmg
```

两条都是退出码 1，但**原因完全不同**：前者是版本没同步（改一行就好），后者是本机没有安装包
（要先跑 `./tools/package_workbench_go.sh`）。写清楚这一点，免得看到「都是红」以为是同一个问题。
顺带记一个踩过的坑：这两条最初我用 `| head -6` 看输出，`$?` 拿到的是 `head` 的退出码（恒为 0），
差点把「失败」记成「通过」——测退出码时不能让管道截断它。
`tools/prepare_rc3_rehearsal.sh` 在新建的隔离目录演练版本对齐和草稿转正式。
脚本通过 `--print-notes` 核对选中的说明，再按新建 Release 的规则检查导言区。第二个参数必须是尚不存在的路径。

1. 改 `apps/workbench/package.json` 的 version 为 `0.9.0-rc3`；
2. 把 `docs/workbench_RELEASE_0.9.0-rc3-DRAFT.md` 改名为 `workbench_RELEASE_0.9.0-rc3.md`，并移除开头的草稿标记；
3. 跑 `python3 tools/check_release_note_is_final.py --tag workbench-v0.9.0-rc3 --require-sections`，确认选中的正式说明在导言区包含未签名提示、校验方法和回滚步骤；
4. 所有者授权后再打 tag。

> **演练（`workflow_dispatch` 填 tag）只能填与 `package.json` 一致的 tag**：产物按当前
> manifest 版本构建，组装那一步会用 `--tag "$TAG"` 校验产物名。填 rc2 退出 0；填 rc1 会被
> 「tag 里的版本 0.9.0-rc1 与 apps/workbench/package.json 的 0.9.0-rc2 不一致」拦下。
> 所以**切版本号要排在演练之前**——切完再拿 `workbench-v0.9.0-rc3` 跑演练才有意义。
>
> **这四步要按顺序做**：跳过第 2 步直接跑第 3 步会红——守卫会指名
> 「会被发布的说明是草稿文件名」并返回 1。那不是缺陷，是它在拦草稿被当正式版发出去
> （2026-12-12 实测：命令真实退出码 1，注意别用 `| tail` 看，管道会把 1 吞成 0）。

组装演练允许选用草稿。真实上传要求正式说明，缺失时中止发布。

### 发布流程里「演练得到」与「只能真发才知」的分界（2026-12-09）

`--publish` 分支的代码是从上到下读过的（不是推演）：

```
if gh release view "$TAG" 成功 → gh release upload --clobber
否则 → 强制校验导言区三段 → gh release create --verify-tag --title ... [--prerelease] --notes-file <正式说明>
发布前还会 cd 到 out 目录跑 sha256 -c SHA256SUMS.txt 自校验
```

| 环节 | 演练能不能覆盖 |
| --- | --- |
| 说明文件选择 | **能**。`--print-notes` 核对演练选择，本地 `gh` 替身验证实际上传入口会拒绝草稿，并把正式说明传给 `--notes-file`。 |
| SHA256SUMS 生成与自校验 | **能**（本地 `check_release_assembly.py` + 演练里都过了） |
| provenance 生成（`actions/attest`） | **能**（演练里该步骤 success） |
| 核验脚本本身（权限 / `--require` 语义） | **能**（run 48164401609 已验） |
| **`gh release create` / `upload --clobber` 真的成功** | **不能**——必须真发 |
| **刚发布那一刻 attestation 是否已就绪** | **不能**——可能存在传播延迟 |

本地替身可以核对 `--notes-file` 等调用参数。GitHub 实际创建 Release、上传后的来源证明可用性与页面内容，需在授权发布后核对。

### 发布说明检查

| 守卫 | 管什么 |
| --- | --- |
| `check_release_notes_present.py` | 按 package.json 版本号查找说明，接受演练草稿。 |
| `check_release_notes_sections.py` | 检查待发布草稿的导言区。 |
| `check_release_note_is_final.py` | 上传入口拒绝缺失或带草稿标记的说明。新建 Release 前强制检查导言区三段。 |
| `check_release_matrix.py` | 平台档位在三处一致（ADR-0044 只发 macOS arm64） |

## 发布前还要做的事

- 跑完整门禁（本机需 `KF_BROWSER_MIN_FREE_MB=64`，这是环境妥协，交付时必须写明）。
- 按 [macOS 真人验收单](MAC_ARM64_HUMAN_ACCEPTANCE.md) 完成通知横幅、⌥Space 唤起、Finder 拖放、VoiceOver 朗读与标点排印。
- ~~真机补验测验及重装后的界面读回~~ **2026-12-11 起已自动取证**：
  - 测验：AX 驱动在安装包上走完「揭示答案 → 四档评分」，
    并对照确认知识测验**不写**复习安排、温故复习写入三天间隔与一条 `good/fsrs`（`e8fa72e7`）；
  - 重装读回：`tools/verify_reinstall_ui_macos.py` 覆盖式重装后从界面确认徽标 1 条笔记、
    列表项可读出标题与正文、库哈希一致、`quick_check=ok`（`fcb5684a`）。
  - **仍需真人**的只剩「鼠标点一次的手感」与「换一台机器装一次」两项。
- 用真实 IMAP 测试账号验收收信。
- 最后才建 tag：`python3 tools/check_release_matrix.py` 必须绿，它会在打 tag 前拦住三处档位不一致。
