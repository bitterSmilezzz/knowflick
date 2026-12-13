# 0.9 发布门槛差距表（2026-12-09）

> 目的：七条硬门槛逐条对照**当前证据**，标明「已验 / 部分验 / 未验 / 需用户」。
> 不写「基本完成」这类含糊话——每条都指明证据在哪、缺什么、卡在谁。
> 门槛原文见 [GA_PLAN](product/GA_PLAN.md) §0。

## 总览

| # | 硬门槛 | 状态 | 卡在 |
| --- | --- | --- | --- |
| 1 | 品牌一致 | **已验** | — |
| 2 | 平台覆盖（macOS arm64 单档） | **已验** | — |
| 3 | 来源可验证 | **已验**（0.1.0 的历史缺口已查明） | — |
| 4 | 首启验收（安装→首启→导入→刷卡→测验→导出→重装） | **部分验**：服务层与安装层已验。**真人项由 7 项收窄为 5 项**（2026-12-13 订正：此格原写「E3 真人 7 项全部未验」，其中**测验页**与**重装后界面读回**自 2026-12-11 起已自动取证，见 4b）——剩下的 5 项是通知横幅、⌥Space、Finder 拖放、VoiceOver、标点挤压 | 用户 |
| 5 | 数据安全（升级/备份/强杀/双开） | **已验**（四项都有可复跑入口） | — |
| 6 | 真实依赖（模型 / IMAP / 麦克风） | **2/3 已验**：模型已验（三条判据有 Go 侧用例）、麦克风已验、**IMAP 未验** | 用户（账号） |
| 7 | 发布工程（版本/说明/校验/回滚/tag 全绿） | **部分验**：本地全链路可跑，**tag 触发的真发布未跑过** | 需用户授权打 tag |

## 逐条证据

### 1. 品牌一致 —— 已验

`tools/verify_macos_acceptance.sh` 断言：app 名 `KnowFlick.app`、二进制 `KnowFlick`、
`CFBundleName` 一致、`Resources/KnowFlick-Licenses.txt` 非空、**二进制里没有
`KnowFlick preview` / `预览版` / `Go 版` 字样**（`strings` + grep，脚本 :125）。

### 2. 平台覆盖 —— 已验

发布矩阵、组装脚本、待发布说明三处一致，由 `tools/check_release_matrix.py` 守着（含反向测试）。
产物名随 `package.json` 版本，`SHA256SUMS.txt` 由 `tools/assemble_workbench_release.sh` 生成。

### 3. 来源可验证 —— 已验

`tools/verify_release_provenance.py` 把「产物完整」与「来源可验证」分开判：

| Release | 完整性 | 来源 |
| --- | --- | --- |
| `workbench-v0.1.0` | 一致 | **不可验证**（HTTP 404，当时没产生 provenance） |
| `workbench-v0.9.0-rc1` | 一致 | 可验证 |
| `workbench-v0.9.0-rc2` | 一致 | 可验证 |

发布 workflow 末尾已加一步，对刚发的 tag 真跑一次核对（`--require`），
因此**下一次真发布**会自动验到这条。无签名安装指南的三条放行路径中，
自动化可覆盖的那条（`xattr -dr` 之后能启动并建库）已由 `tools/verify_unsigned_install.py` 验过。

### 4. 首启验收 —— 部分验

| 环节 | 状态 |
| --- | --- |
| 安装（DMG → .app → 签名有效） | 已验 |
| 隔离首启建库（`quick_check=ok`、`user_version=1`） | 已验 |
| 导入 → 转卡 → 牌堆 → 评分幂等 → 导出可读备份（服务层） | 已验（`verify_firstrun_five_steps.sh`） |
| 单实例含窗口 | **已验，判据已换（2026-12-10）**：原先用「AX 树 AXWindows 数量 ≥ 1」，实测该判据**恒为真**——本应用的 AXWindows 返回 1 项，而那一项满足 CFEqual(app, win) == true（就是应用元素本身，role AXApplication，AXPosition/AXSize 都是 kAXErrorNoValue）。现改用 **CG 层 onScreenOnly**：窗口可见时 cgcount=1；按「Hide KnowFlick」隐藏后（进程仍在）cgcount=0；未开窗的 TextEdit 恒为 0。对照证明探针有分辨力（Finder 的 AXWindows 是 CFEqual == false 的真窗口） |
| 验收脚本收尾（不留孤儿实例） | **已验（并实测判据）**。真正根因是 bash 的 EXIT trap **只有最后一个生效**：脚本后段又设了一个 swift 临时目录的 trap，把 `cleanup` 整个覆盖掉。① 另一半是 `end_instance` 只发 TERM 不等待（已补超时 KILL）。两处都修后复跑完整验收：**无进程残留、无临时目录**；修复前同一条命令会留下 PID 33989。用例 11 项，把第二个 trap 加回去即报红 |
| 卸载/重装后库哈希与笔记卡片一致 | 已验（`--reinstall-only`） |
| **安装版里的测验页** | **本机隔离包已取证**。知识测验评为「良好」后显示本轮完成，复习状态和事件数重启前后均一致。同一张卡随后在「温故复习」获得三天间隔与一条 `good/fsrs` 事件，重启可读回。[操作与证据](MAC_ARM64_HUMAN_ACCEPTANCE.md#6-安装版的知识测验与温故复习) |
| **重装后由界面打开原库** | **未验（需真人）** |

### 4b. E3 真人 7 项逐项（[真人验收单](MAC_ARM64_HUMAN_ACCEPTANCE.md) 第 1–7 节）

> **2026-12-13 订正**：原文写「七节全部未验、全部不能自动化」——**后半句已不成立**。
> 第 6 节（安装版测验与温故复习）与第 7 节（重装后从界面读回原库）自 2026-12-11 起
> 已有自动取证：AX 驱动在真实安装包上走完「揭示答案 → 四档评分」，并对照确认知识测验
> **不写**复习安排、温故复习写入三天间隔与一条 `good/fsrs`；重装后由界面读到徽标 1 条笔记、
> 列表项标题正文、库哈希一致、`quick_check=ok`。这两节**只剩装机手感与换机**要真人，
> 不必再按「整项未验」安排。
> 下面列的第 1–5 节仍然只能真人做：

| 项 | 为什么自动化做不到 |
| --- | --- |
| 通知横幅 | 系统通知偏好里还没有本应用条目——授权框只会由设置页那一步触发；且横幅只在"窗口在后台 + 满足七个条件"时弹 |
| ⌥Space 跨应用唤起 | 本会话不接收注入的全局快捷键（`cmd+space` 唤不出 Spotlight，是环境限制不是缺陷） |
| Finder 物理拖拽 | 需要真实鼠标拖放，自动化只能模拟点击 |
| VoiceOver 朗读 | 朗读质量只能人耳判断；AX 暴露本身已有可复跑判据（2026-12-10 复测：界面内容确实暴露） |
| 中文标点挤压 | 眼判——要人看排版 |

这五项加上前面的测验页与重装界面，就是 **E3 真人 7 项**的全部。

### 4c. 本次查出的三处「让用户去点不存在入口」（2026-12-10）

都不是排版问题：用户照着做只会找不到入口，进而认为应用坏了。

| 位置 | 原文 | 实际 |
| --- | --- | --- |
| 设置页「快速记录」提示 | 「关闭主窗口后仍可从**系统托盘**呼出胶囊」 | Go 壳没有任何托盘实现（`grep -in tray apps/workbench-go --include='*.go'` 零命中）；且主窗口选项是 `ApplicationShouldTerminateAfterLastWindowClosed: true`，关窗即退出应用 |
| 同一条提示 | 「请从**文件菜单或系统托盘**打开胶囊」 | 真实菜单是 Apple / KnowFlick / 文件 / 编辑 / 视图 / 窗口 / 帮助；文件下只有 记录 / 导入文件… / 导出备份…，没有胶囊项 |
| `GetShortcutStatus` 报错文案 | 「请从**应用菜单**打开胶囊」 | 同上，菜单里没有这一项 |

胶囊的真实入口只有两条：⌥Space 全局快捷键、设置页「打开闪念胶囊」按钮。这三处文案已改成指向真实入口，并由 `tools/check_ui_entry_pointers.py` 守着（三个注入变异全部报红：不存在的菜单项、未实现的托盘、不存在的应用菜单项）。

**验收脚本因此也改了**：它原来按的是菜单项「快速捕捉」——那个项不存在；而 `ax_press_macos.swift` 把单个 `AXMenuBar` 元素（typeID 77）强转成数组，永远失败，于是「工具缺陷」与「菜单项不存在」都被记成「AX 授权未覆盖 → SKIP」。现在该工具用退出码区分四种原因，脚本按存在性判定，菜单无入口时明确写成缺口而不是 SKIP。

**未做的产品决定**：要不要真的加托盘、要不要在菜单里补一个胶囊项——这是产品范围问题，本轮只改掉不可验证的说法，不新增功能。


### 5. 数据安全 —— 已验（四项齐全）

其中备份恢复与强杀两条**原先只写在文档里，门禁并不执行它们**（2026-12-09 补进门禁）。
零外部依赖：「有可复跑入口」与「每次发布前真的跑过」是两件事，只有前者不构成证据。


| 项 | 入口 |
| --- | --- |
| 0.1.0 → 当前版升级不丢库 | `tools/verify_published_upgrade.py`（用老版本自己的二进制建库，逐字比对） |
| 备份到新目录可恢复 | `tools/verify_backup_restore.py`（含 `note_chunks` 非空）。**已进门禁**（go 分片） |
| 写入中强杀后库可打开 | `tools/verify_wal_crash.py`（含双开最终值属于某一方）。**已进门禁**（go 分片，用构建入口刚产出的 `bin/knowflick`） |
| 升级后的退路 | `tools/verify_upgrade_rollback.py` 验证独立快照可重开。本机 SQLite 夹具另验证了有残留 WAL 时的恢复方式，以及检查点未完成会阻止生成快照。 |

**注意**：`verify_macos_acceptance.sh` 的"有真实数据就拒绝"护栏原先只看 `notes`，
本机 `notes=0` 但有 `materials=3`、`cards=2`，会被误判成空库放行——**已修为数三张表**。

**2026-12-10 在当前代码上把这五项全跑了一遍**（此前多数结论来自更早的提交或旧候选包）：

| 项 | 本轮实测结果 | 退出码 |
| --- | --- | --- |
| 首启五步（导入→转卡→牌堆→评分幂等→导出可备份，走真实服务层） | `TestFirstRunFiveSteps` PASS（0.03 秒） | 0 |
| 备份 → 恢复到另一个库 | 逐表行数一致（notes=2、note_revisions=2、materials=1、cards=1、artifacts=1、note_chunks=2），标题与正文逐字一致 | 0 |

**已知风险（2026-12-10 核代码，未改产品行为）**：**恢复没有二次确认**。两条入口——
设置页「从备份包恢复…」与把 `.kfbackup` **拖进窗口**——都是点/放下就执行
（`Workspace.tsx` 的 `restoreFromBackup` 里 `confirm` 出现 0 次，设置页按钮附近也没有）。
它不是清库重写：UI 文案与 `FEATURE_COMPLETION_TRACKER` 都记为**按 id 合并且报告冲突**。
但恢复会替换设置、写库，属不可逆动作，而现有守卫 `check_destructive_confirm.py` **只覆盖删除**
（删除知识卡/产物/订阅等），不覆盖恢复。

本轮把恢复纳入守卫识别范围后，**又发现第三个无确认入口**：设置页的**「回退到此快照」**
（`onClick={() => void restoreMergeSnapshot(p)}`）——它此前不在任何守卫里。
三个入口（`restoreFromBackup` 拖放/文件选择、`onRestoreKfBackup` 设置页按钮、
`restoreMergeSnapshot` 回退快照）都已登记进 `KNOWN_UNCONFIRMED` 并写明理由；
**新增的无确认恢复入口会被守卫点名**，不再是盲区。

**2026-12-10 已全部加上二次确认**——注意：这是**按问卷超时后的自动选项实现的，不是所有者答复**。自动选中不等于拍板，代码可回退；如所有者要改（例如只给恢复加、不给清空加），按新决定调整即可。落地内容：
① `restoreFromBackup`（拖放 .kfbackup / 文件选择）在处理器入口确认，带文件名；
② `onRestoreKfBackup`（设置页「从备份包恢复…」）按钮先确认再选文件；
③ `restoreMergeSnapshot`（「回退到此快照」）**本来就有** `window.confirm`——上一轮登记「无确认」是误记，
   因为判据只看 onClick 外层接线、没进处理器体内；判据已改为「处理器内联 / 被调函数体内」都认；
④ `onClearSearchHistory`（「最近搜索」清空）轻确认，写明不可恢复。

因此 `KNOWN_UNCONFIRMED` 已清空：以后新增的无确认恢复/清空入口会直接被点名报红。
浏览器冒烟相应适配（同一次 eval 内注入 confirm 存根并点击，断言存根真被调用且文案含「不可撤销」）。

同类还查出**第四处**：「最近搜索」的**清空**按钮（`onClearSearchHistory`）——
实现 `useSearchHistory.clear` 直接 `persist([])`，无确认、无撤销。原守卫的识别名单
只有 `clearList`/`clearAll` 那种通用名，漏了这种具体的 `clear*History`。已一并纳入
`PURGE` 识别并登记。**四个无确认的不可逆入口**（3 个恢复 + 1 个清空）现都在守卫视野内；同日已全部补上二次确认，见上一段。
| 写入中强杀 / 双开 | 强杀后 `quick_check=ok` 且能读回；双开同时写最终值属于某方、库未损坏 | 0 |
| **从已发布 0.1.0 升级** | `user_version` 0 → 1、45 → 75 张表、5 张用户表**逐字一致**、源库 SHA-256 未变、当前二进制只读 CLI 读到 2 篇 | 0 |
| 升级后的退路 | 升级前快照放回后能打开，可见笔记 2 条与升级前一致，二进制只读 CLI 也读到 2 条 | 0 |

全程无进程残留；`/tmp` 里没有本轮新造的目录（验收工具自己清理）。
仍不覆盖：迁移中途写坏数据、跨机器双开、真实磁盘写满/断电。

### 6. 真实依赖 —— 模型与录音已验，IMAP 待验

| 依赖 | 状态 | 说明 |
| --- | --- | --- |
| 真实模型端点 | **已验且可复跑** | 经本机 Magpie 中转的 Open Design / DeepSeek V4.1 Flash。三条判据在 Go 侧 `TestRealModelEndpointEndToEnd`（出卡 ≥1 张且 `details`≥80 字、问答须含两类细胞名、引用须逐字落在原文），由 `tools/verify_model_endpoint_e2e.py` 调起；路由日志 `provider=opendesign status=200`。官方直连钱包不足（402），两者分开记录 |
| 真实麦克风 | **已验** | 0.9.0-rc1 真机（MacBook Air 内置麦克风，macOS 27.2）录制→保存→重启→回放，`ffprobe` 可解码 |
| **真实 IMAP** | **未验** | 缺账号。夹具（自签 TLS）能跑同一套判据，但那只证明判据执行过，**不证明真实服务商可用** |

IMAP 所需（用户给条件即可）：`KF_IMAP_E2E=1` + `KF_IMAP_HOST/USER/FOLDER/PASSWORD`，
专用测试文件夹、至少一封普通邮件、期间内容不变。

### 7. 发布工程 —— 部分验

| 项 | 状态 |
| --- | --- |
| 版本号随 `package.json` | 分支版本为 `0.9.0-rc2`，传入 rc3 tag 名时已实测被版本校验拒绝。隔离副本改为 rc3 后通过校验并选中正式名称的说明文件。见 [rc3 草稿](workbench_RELEASE_0.9.0-rc3-DRAFT.md)。 |
| 待发布说明三段（未签名 / 校验 / 回滚） | 已验（`check_release_notes_sections.py`，4 条反向测试）。**该守卫只看「发布时会选中的那一份」**——2026-12-09 复查发现已发布的 rc1 与 rc2 说明**没有回滚段**（只有未签名与校验），当时没有守卫能发现；已发布文案按规则不许改写，故只记录不改 |
| SHA256SUMS 生成与校验 | 已验（`check_release_assembly.py`） |
| 回滚说明 | **已按实测改写**：装回旧版打不开新库，真正可用的是升级前快照 |
| **tag 触发的真发布全绿** | **未验**：只在真 tag 上跑，本轮未触发 |
| **发布后核验那一步** | **已演练通过**（run 48164401609，详见下） |
| 打 tag | **需用户授权**（会创建公开 Release 与来源证明） |

2026-12-09 从 `de369adc` 提取隔离副本并对齐 rc3 版本后，实际构建和组装了
`KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg`（14,000,033 字节）。
`hdiutil verify`、arm64 架构、自签名校验与 `SHA256SUMS.txt` 校验均通过。SHA-256 为
`f10350da999eb7c8915792498f521593fb0ccc8757b6e820f3ed89ad70eb2a14`。
候选包的隔离重装保留了测试笔记、卡片与数据库哈希，`integrity_check=ok`。
这批结果适用于该本机构建，发布工作流生成的产物与来源证明仍待验证。

**2026-12-10 追加：当前 HEAD 仍能产出安装包**（此前 rc3 候选包是 20 多个提交之前的构建，
一直没人验证过大量守卫改动之后构建链是否还好）。以 `ee220be1` 实跑
`tools/package_workbench_go.sh`：产出 `KnowFlick-Workbench-0.9.0-rc2-macos-arm64.dmg`
（14,000,729 字节，版本仍取 package.json 的 rc2），`hdiutil verify` 通过、arm64、
SHA-256 `8104a69fe9cd8cd58db32a6387927def2b12675b75763a6a8c0a85379c3fefb5`。
用这个新包（不是旧候选包）重跑了三项：**产物体积与内存基线** 13.4 MB / physical 37 MB /
RSS 119 MB 均在基线内；**启动期网络观测** 12 次采样零条非回环连接（方法先做分辨力对照）；
**包内 webp 数为 0**，与「底图不随包分发」的更正一致。全程无进程与临时目录残留。
随后又对新包跑了**隔离重装**（`--reinstall-only`）：移走包再装回后，同一库的笔记、卡片
与数据库 SHA-256 一致、`integrity_check=ok`，退出码 0；跑完无孤儿进程与
`kf-mac-accept.*` 残留——这也顺带验证了本轮对 `EXIT trap` 与实例清理的修复。
>
> **2026-12-10 又复核一次（守卫改动之后的当前 HEAD）**：实跑 `tools/package_workbench_go.sh`
> 得 **14,001,025 字节**（比上一轮多 296 字节，与这几轮的守卫/文档改动规模一致），
> SHA-256 `a4ea04a325a54bd9ec0aa304005a542a06424b219b33c530ac3239cae0d6e1ed`，
> arm64、`hdiutil verify` 通过、包内 webp 数为 **0**。用这个新包复跑四项：
> 体积与内存基线 13.4 MB / physical **38 MB** / RSS 120 MB 均在基线内；启动期网络观测
> 12 次采样零条非回环连接（先做分辨力对照）；完整验收 `EXIT=2`（两项自动项通过、
> 两项跳过）；隔离重装 `EXIT=0`（哈希一致、`integrity_check=ok`）。全程零残留。
>
> **仍需真人**：经 Finder 安装、重装后由界面打开原库。

**关于"手动 dispatch 能不能演练上传与核验"——上传不能，核验现在能了**（2026-12-09 更新）：

`release` job 的条件是 `refs/tags/workbench-v* || inputs.tag != ''`，所以填 `tag` 能跑"组装"。
但**上传到 Release** 那一步带 `if: startsWith(github.ref, 'refs/tags/workbench-v')`，
在手动 dispatch 下会被跳过（这是对的，不能演练发布）。

**核验那一步原来也演练不到，现在加了独立入口并已实测通过**：新增的
`演练：核对既有 tag 的来源（不发布任何东西）` 会在手动 dispatch 填 tag 时执行。

实测（run [48164401609](https://github.com/bitterSmilezzz/knowflick/actions/runs/48164401609)，
`--require workbench-v0.9.0-rc2`）：

```
上传到 Release                          → skipped（正确）
核对已发布产物的完整性与来源            → skipped（只在真 tag 上跑）
演练：核对既有 tag 的来源（不发布）      → success
  workbench-v0.9.0-rc2：完整性=一致，来源=可验证
  核对完成：1 个版本的产物完整性一致；其中 1 个来源可验证
```

这消除了两个最大的不确定性：**`GH_TOKEN` 权限足够**、**`--require` 对既有 tag 的语义正确**。

**离线可验的部分已核过（2026-12-09）**，三条都不是新写的代码，而是此前没人核对过的既定行为：

| 项 | 核对结果 |
| --- | --- |
| 发布 job 权限 | 顶层只 `contents: read`；发布 job 单独声明 `contents` / `id-token` / `attestations` 均为 write——attestation 需要的权限都在 |
| provenance 与上传的顺序 | 组装 → `actions/attest` 生成 provenance → 上传 → 立刻 `verify_release_provenance --require`。正是 0.1.0 那次「上传了但没人验」的反面 |
| `subject-path: out/*` 覆盖范围 | `out/` 里只有 DMG 与 `SHA256SUMS.txt` 两个文件，与上传列表完全相同——不会出现「传上去但没被 attest」的附件 |

**仍然未验的那一小段**：真发布那一刻 attestation 是否**已经就绪**。这次核的是一个发了两周的
老 tag，attestation 早就写完了；刚发布的产物可能存在传播延迟，导致这一步在上传后立刻跑时查不到。

能做的只有不让它被误读：`verify_release_provenance.py` 现在对「no attestation found / 404」
这类**可传播**的失败有上限地重试（默认 3 次、退避 5 秒），权限与网络失败立刻判红。
四个假 `gh` 用例钉住这条边界，两种变异（全重试 / 全不重试）实测都会报红。
重试**不消除**那段未知——它只是把「还没传播完」与「产物真有问题」分开写进结论，而不是让步骤
安静地红在发布之后。真发布时若重试耗尽，结论会写明「共试 N 次」，不会被概括成通过。
这一段仍只能靠真发布（建议先用预发布 tag）暴露，需要所有者授权打 tag。

## 建议门槛（不阻塞，但要记录结论）

- 基线数字：DMG 13.4 MB、physical footprint 37 MB 已知；**`ps -o rss` 73 MB 复现不出来**
  （同一产物实测 118 MB），已记入待发布草稿并说明两个口径不要混用。
- WebView 可访问性：**结论已翻转（2026-12-10 复测）**——界面内容确实对 AX 暴露：
  窗口就绪后读到 `AXWindow`/`AXWebArea`/`AXButton`/`AXStaticText` 等非菜单节点 58–59 个，
  5 个窗口内采样点的祖先链都落在 `AXWebArea` 内，界面文案可读出 ≥25 条；对照 Finder 证明探针有分辨力。
  判据：`python3 tools/check_ax_content_exposure.py --app <解出的 .app>`（`--app` 必填，只观察自己启动的隔离实例）。
  此前那版「AX 树只暴露 `AXApplication`、读不到 `AXWindow`/`AXWebArea`」错在两处：旧探针无元素身份去重、
  撞 5000 节点上限后仍退出 0（把「没读完」当成「读完了是空的」）；判定脚本固定等 6 秒就取样——在「内容就绪」还远未到达时取样（**2026-12-11 晚更正**：那句「窗口取约 12 秒」已被实测推翻——CG 层窗口 189–195 ms 就出现；12 秒那个量其实是**内容就绪**）。
  「Wails 壳缺可访问性开关」的归因也收回：只说明相关的几个字段里没有，不构成因果证据。
  **仍未验**的是 VoiceOver 真人朗读质量——限制在朗读体验，不在 AX 暴露。
- 冷启动到「窗口出现」：**三个检查点必须分开**——原记录 775 ms 用的是窗口级 AX 判据
  （对 Wails 本应用没有分辨力：`AXWindows` 那一项就是应用自身），
  本次「进程启动 → CG 出现窗口」实测在 **189–195 ms**（直接 exec 10 次）/
  **293–331 ms**（`open -n` 10 次），轮询为进程内 CG 调用（单次 6–12 ms）。
  早先记的「约 12 秒」测的不是窗口，而是**内容就绪**：锁屏时 WebView 不渲染，
  AX 到 20 秒仍只有菜单栏（`nonMenuNodes=1`，`truncated=0`、`readErrors=0`）。
  三者不要互相替代，也别据此宣称性能回归；`t_webarea` / `t_content` 的解锁会话读数仍未取到。

## 结论

可复跑的验收入口见 [macOS 验收工具索引](MACOS_ACCEPTANCE_INDEX.md)（**30 个工具**；2026-12-13 按 `check_acceptance_index` 实测订正，原文写 27）。
发布前仍需完成第 4 节的 7 项真人验收、真实 IMAP、真实扫描件 OCR、真实 Nextcloud/S3 对端验证与外部密码学评审，
并确认**应用图标**的再分发授权。打 tag 发布与合并开发分支到 `main` 均需所有者授权。

> **底图的授权问题已更正（2026-12-10）**：此前把「42 张底图」也列为发布阻塞，那是基于错误前提。
> 实测安装包内 webp 数为 `0`——`go-preview/vite.config.mts` 写的是 `publicDir: false`，
> 且 `themeImageUrl()` **没有调用点**，界面卡片背景一直用 `themeFallbackBackground()` 的渐变（42 个 key 全覆盖）。
> 也就是说这 42 张图**不随应用分发**，暂不构成发布阻塞。若将来把底图接进界面，授权立刻变成阻塞，
> 那时必须先登记来源。这条由 `tools/check_background_assets.py` 双向守着（产物侧两向各有反向用例）。
