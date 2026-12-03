# mac 端尽善尽美：优化计划

> 范围：macOS 上的 KnowFlick Workbench（`apps/workbench-go` + `apps/workbench`）。
> 基线：0.9.0-rc2（2026-11-24 发布，四档安装包 + provenance 校验通过）。
> 口径：每条都写清**现状证据**与**验收方式**；不能自动化的标「需真机」，不假装已通过。

## 0. 为什么先列计划

rc2 已经在真机上跑通核心闭环，但 macOS 端仍有若干**「在别的平台看不出来、只有 mac 用户天天遇到」**的缺口：
原生菜单栏没有应用自己的命令、拖文件进窗口不生效、窗口位置尺寸不记忆、首次启动是「只读 + 手动开库」两步、
快捷键只在 WebView 内有效而系统菜单里没有、通知走 `osascript` 而非原生通知中心。

本计划按**「用户可感知的原生感 → 数据安全 → 可运维」**三档推进，每档都有可验证的完成条件。

---

## 1. 现状盘点（已核对代码与真机）

> **这张表是 rc2 基线（2026-11-24）**，不是当前状态。其中「原生菜单」「拖放文件」「拖放视觉反馈」
> 三项已在该轮之后落地（`main.go` 现调用 `app.Menu.Set(buildMacMenu(...))`、开 `EnableFileDrop: true`、
> 注册 `WindowFilesDropped` 钩子），§2 的 ✅ 标记才是当前进度。读这张表时以 §2 为准。

| 维度 | rc2 基线（2026-11-24） | 证据（当时） |
| --- | --- | --- |
| 原生菜单 | 只有 Wails 默认菜单：KnowFlick / File / Edit / View / Window / Help | 真机 AX 树读到的菜单栏项；`Help` 项是 "Learn More → wails.io" |
| 应用命令入口 | 当时无原生菜单项（**现已实现**：`buildMacMenu` + 菜单事件驱动前端） | 当时 `main.go` 未调用 `app.Menu.Set` |
| 快捷键 | ⌘K 搜索、⌘N 记录等只在 WebView 的 keydown 里生效 | `Workspace.tsx:698-766` |
| 拖放文件 | 当时原生层未开 `EnableFileDrop`（**现已开启**，并注册了 `WindowFilesDropped` 钩子） | 当时 `main.go` 未设该选项 |
| 拖放视觉反馈 | 当时无 `data-file-drop-target` 标记（**现已实现**） | 前端当时无该属性 |
| 窗口位置/尺寸 | 每次启动固定 1080×720，不记忆上次位置 | `main.go:72` 无保存逻辑 |
| 首次启动 | 只读打开，用户需手动点「启用编辑」 | `OpenInitialLibrary` → `open(..., false)` |
| 通知 | 走 `osascript display notification`，非原生通知中心，无法带图标/分类/点击动作 | `notification_service.go` |
| 单实例 | 当时未开；双击两次会起两个进程各开一个库（**现已实现**：Wails 内置 `SingleInstance`，2026-12-02） | 当时 `application.Options` 未设 `SingleInstance` |
| 菜单语言 | 默认菜单是英文（File/Edit/View…），应用内是中文 | 同上 AX 树 |
| 日志 | 只进 stderr，没有可查看的日志文件 | 无 `log.SetOutput` |
| 硬件加速/暗色 | 依赖 WebKit 默认；窗口背景未设主题跟随 | 无 `Mac.Appearance` 配置 |

---

## 2. 优化清单（按优先级）

> 进度标注：**✅ 已完成并验证** / ⬜ 未开始。每条「已完成」都附真机或自动化证据。

### P0 —— 原生感（mac 用户第一眼就能看出差别）

**P0-1 应用原生菜单栏** ✅
给 macOS 装一套**中文**应用菜单：关于 KnowFlick / 设置(⌘,) / 导入文件(⌘O) / 导出备份(⌘⇧E) /
查找(⌘F) / 搜索(⌘K) / 收件箱(⌘1) / 全部知识(⌘2) / 知识测验(⌘3) / 显示侧栏(⌘⇧S)，
加上标准的编辑、窗口、帮助组。菜单项通过 `knowflick:menu` 事件驱动前端，不在 Go 里复刻业务逻辑。
- 实现：`apps/workbench-go/menu_service.go` 构建菜单，`apps/workbench-go/main.go` 安装；
  前端在 `go-preview/main.tsx` 把 Wails 事件转成 DOM 事件，`Workspace.tsx` 处理动作。
- 验收证据：真机 AX 树读到菜单栏为「KnowFlick / 文件 / 编辑 / 视图 / 窗口 / 帮助」；
  逐项点击验证：**知识测验** → 页面标题变「知识测验」；**设置…** → 出现「工作台设置」；
  **关于 KnowFlick** → 「版本与隐私」折叠区展开；**收件箱** → 页面标题变「收件箱」。
- 单元测试：`apps/workbench/src/ui/workspace/menuActions.test.ts` 固定动作与页面的对应。

**P0-2 拖文件进窗口** ✅（最后一步「从 Finder 真拖」待人工）
开启 `EnableFileDrop: true`，给工作台根元素加 `data-file-drop-target` 标记，
并让原生拖放路径走 Go 的「按路径读文件」接口（浏览器 File 对象在 WebView 里拿不到真实路径）。
- 实现：`apps/workbench-go/dropped_file_service.go` 读文件（文本给 UTF-8、二进制给 base64、
  MIME 按扩展名推断），事件 `knowflick:dropped-files` 送到前端，
  前端转成 `File` 后走**与「导入文件」完全相同**的导入/恢复流程。
- 验收证据：Go 侧单测覆盖文本/二进制读取、非法路径拒绝、批量里坏文件不拖掉整批；
  事件胶水的映射有前端单测。**未验证**：从 Finder 真拖一次（物理手势无法脚本化）→ 需人工。

**P0-3 记忆窗口位置与尺寸** ✅
把窗口位置/尺寸/是否最大化写进 `settings.json`（不进库），下次启动恢复；位置需校验仍在可见屏幕内。
- 实现：`apps/workbench-go/window_geometry.go`。写盘只替换 `settings.json` 的 `window` 一节，其余键原样保留；
  文件存在却解析不出来时**放弃写入**（整份重写会抹掉用户其余设置）。
  恢复用纯函数 `resolveWindowBounds`：尺寸夹到 [最小尺寸, 最大屏]；与所有工作区可见重叠不足
  120×60 就回主屏居中。最大化时保留上次的普通尺寸，不把屏幕尺寸当成普通尺寸存回去。
- 时机：Wails 在 `ApplicationDidFinishLaunching` 才缓存屏幕信息，窗口创建时 `GetAll()` 是空的且
  `SetBounds` 落不到窗口上，所以恢复会短轮询重试（最多约 4 秒），成功即停。
- 回归：`apps/workbench-go/window_geometry_test.go`（7 个恢复分支 + 保留其它键 + 拒绝改写坏文件）。
- 真机证据（2026-12-02，macOS 27.2 arm64）：预置 `{x:150,y:120,width:900,height:600}` 启动，
  AX 读到窗口 `150,120` / `900,600`；预置屏幕外的 `{x:5000,y:300,width:760,height:520}` 启动，
  AX 读到 `355,180` / `760,520`（主屏工作区 1470×956 居中）。

### P1 —— 流程与数据安全

**P1-1 首次启动直接可写** ✅
新装时库已由应用创建，却还要用户点一次「启用编辑」——这是**多余的一步且容易让人以为应用坏了**。
改为：首次启动若库由本应用创建，直接以可写打开；打开「别人的库」仍保持只读（ADR-0009 边界不变）。
- 实现：`PreviewService.initialWritable` 由 `main.go` 的 `defaultLibrary`（是否未指定 `-library`）决定；
  `OpenInitialLibrary` 据此在 `OpenForWrite` 与 `Open` 之间选择。`-library` 与「选择资料库」打开的外部库仍只读。
- 验收：新库首启即可写入；外部库仍显示「只读」。
- 回归：`apps/workbench-go/initial_library_test.go` 两个方向都断言（可写库真能存、只读库真被拒）；
  把 `OpenInitialLibrary` 改回固定只读后该用例会红（已实测）。

**P1-2 单实例** ✅（单实例已验；窗口前置待真机确认）
开启 `SingleInstance`，第二次启动时聚焦已有窗口而不是再开一个进程。
- 实现：`main.go` 设 `SingleInstance: &application.SingleInstanceOptions{UniqueID: "com.knowflick.workbench"}`，
  回调里 `window.Restore()` + `window.Focus()`；首次建库挪到 `application.New` 之后，
  两个实例同时首启时只有拿到锁的那个会建库。
- 验收：连点两次图标 → 只有一个进程、窗口被前置。
- 可复跑：`./tools/verify_single_instance_macos.sh`（组装临时 `.app`，断言第二个实例退出码 0 且只剩一个进程；
  去掉 `SingleInstance` 选项后该脚本会红，已实测）。
- 证据（2026-12-02，macOS 27.2 arm64，手工组装的 `.app`）：第二个实例退出码 0，
  `pgrep -x KnowFlick` 计数保持 1，第一个实例日志出现「第二个实例已启动，已请求前置已有窗口」。
- **未完全验证**：自动化环境里 `frontmost` 仍停在别的应用。回调确实执行了 `Restore`/`Focus`，
  但 macOS 14+ 已弃用 `activateIgnoringOtherApps:`，是否真把窗口提到最前，需在安装后的 `.app` 上人工确认一次。
  正常「连点图标」由 LaunchServices 直接激活已有实例，不依赖这段代码。
- **锁的范围**：Wails 把锁放在 `NSTemporaryDirectory()/com.knowflick.workbench.lock`，按 `UniqueID` 全局生效，
  **不按数据根目录隔离**——同一用户下开发用的二进制与安装版会互相排斥，`KNOWFLICK_DEBUG_DATA_ROOT` 也挡不住。
  验证脚本因此组装独立 `.app`，并显式给 `open` 传 `--env` 指向临时数据目录。

**P1-3 快捷键全链路** ✅（全局唤起单独待真机）
在原生菜单上声明 ⌘N/⌘K/⌘, 等应用内快捷键，让菜单栏显示真实绑定并统一触发入口；
跨应用唤起捕捉窗另走 `GlobalShortcut` 的 ⌥Space 注册，不把菜单加速器误当成全局快捷键。
同时把快捷键清单集中到一处，界面帮助与菜单共用同一份定义，避免文案漂移。
- 修的正是真漂移：界面工具栏一直写着「记录（⌘N）」，但菜单里**没有 ⌘N 这一项**——
  用户按 ⌘N 找不到对应菜单项，只会以为快捷键没生效。现已补上「文件 → 记录 ⌘N」。
- 实现：菜单**由表生成**（`apps/workbench-go/shortcut_table.go`），menu_service.go 里不再有加速器字面量；
  界面提示走 `apps/workbench/src/domain/shortcuts.ts`，两边用**同一套 ID**，写法逐条一致。
- 守卫：`tools/check_shortcut_parity.py`（已进 `verify_workbench.sh` 与 CI）核对三件事——
  菜单里不许出现加速器字面量、Go 表自身 ID/加速器不重复、两表按 ID 逐条写法相同。
  改动前端写法为 ⌘X 时该守卫会红（已实测）。
- 回归：Go 侧 `shortcut_table_test.go`（表自洽、⌘N 存在、按 Order 排序）；前端 `shortcuts.test.ts`。
- 真机证据（2026-12-02，macOS 27.2 arm64，AX 读菜单栏）：菜单栏为「Apple / KnowFlick / 文件 / 编辑 / 视图 / 窗口 / 帮助」；
  文件菜单为「记录 / 导入文件… / 导出备份…」，其中「记录」的 `AXMenuItemCmdChar` 为 `N`（即 ⌘N）；
  视图菜单为「搜索… / 收件箱 / 全部知识 / 知识测验 / 显示/隐藏侧栏」。
- **仍需真机**：全局 ⌥Space 在应用未聚焦时唤起捕捉窗（已有注册与状态查询，跨应用唤起要真人试）。

**P1-4 通知改用原生通知中心** ✅（代码与测试已提交；横幅是否出现仍需真人）
用 `UNUserNotificationCenter`（或 Wails 的通知封装）替代 `osascript`，支持图标、分类与点击回调。
- 现状（2026-12-03）：实现已提交（`94f31779`）。
  `apps/workbench-go/notification_service.go` 里 `osascript` 已**彻底移除**，改用
  `github.com/wailsapp/wails/v3/pkg/services/notifications`；分类 `knowflick.review-reminder` +
  动作「打开复盘」(`knowflick.open-review`) 注册齐全；点击判定 `shouldOpenReviewNotification`
  把「默认点击」与「打开复盘」都映射到复盘页，其它通知与划掉不导航。
- `optionalNotificationService` 包装：开发二进制没有 bundle identifier 时原生通知服务会拒绝启动，
  这是「通知不可用」不是「应用不可用」，不能连带阻断主程序。
- 前端 `src/shell/bridge/notifications.ts` 在壳内走原生、不再「原生失败就退化成浏览器通知冒充成功」；
  浏览器分支补了 `onclick` 派发 `knowflick:notification-action`。
- 自动化证据：Go 侧 5 组用例全过——空标题拒绝、原生分类与动作、原生失败透传、权限委托给原生中心、
  点击判定四种情形（默认点击/打开复盘/其它通知/划掉）。
- 验收：主动回顾提醒出现在 macOS 通知中心（含应用图标）；点击可跳到复盘页。**两项都仍需真机**。
- **2026-12-03 真机初始化复核**（部分覆盖）：用带 `Info.plist` 的真实 `.app` bundle 启动，
  应用正常存活、库正常建好、日志里**没有**致命错误，也**没有**「原生通知中心不可用」的告警——
  说明通知服务在真实 bundle identifier 下初始化成功（`optionalNotificationService` 的兜底未被触发）。
  单元测试用的是假中心，这条是真实路径的补充证据。
- **2026-12-03 前端跳转链路实测**（覆盖「点击可跳到复盘页」的前端部分）：在真实浏览器里派发
  `knowflick:notification-action` 事件，页面首行从「记录」（收件箱）变为「温故复习」；
  再派发 `dismiss`，页面**保持**在「温故复习」不变——符合「只有明确的复盘动作才跳页，关闭或未知动作不导航」。
  前端桥接另有 6 个用例全过，其中「桌面发送失败不降级成浏览器通知」正是不再假成功的那条。
- **仍未被覆盖**：通知横幅是否真的出现在 macOS 通知中心（需真人看屏幕）。
- **提交**：2026-12-03 经所有者授权后代提交，`94f31779`；工作树已清空。
- **待办**：只剩真机确认横幅真的出现在 macOS 通知中心（含应用图标）。

### P2 —— 打磨与可运维

**P2-1 日志文件** ✅
日志写 `<data_root>/logs/knowflick.log`（滚动保留 7 天），并在设置页给一个「打开日志目录」入口；
用户报障时可直接取证，不必让对方开终端。
- 实现：`apps/workbench-go/logging.go`。按天切文件 `knowflick-YYYY-MM-DD.log`（比单文件滚大小更好查：
  用户会说「昨天下午」）；同时写 stderr 与文件，任一端失败不影响另一端。保留 7 天 = 今天 + 前 6 天，
  按日期截断再比，避免同一日里的时分秒把边界日误判成超期；只删本应用命名的文件，宁可漏删不误删。
- 入口：设置页「打开日志目录」按钮，走 `/usr/bin/open <dir>`（用户要的是看到目录内容，不是选目录），
  下方显示最近一条日志，便于确认「日志确实在写」。
- 回归：`logging_test.go`（保留期边界与误删防护、当天文件真被写进去）。
- 真机证据（2026-12-02，macOS 27.2 arm64，隔离数据根目录）：启动后 `logs/` 为 `drwx------`、
  `knowflick-2026-12-02.log` 为 `-rw-------`，内容含「已创建资料库：…」。

**P2-2 窗口细节**（首启居中已做；其余未做）
启动窗口居中、最小尺寸合理、⌘W 关闭后应用不退出（改为隐藏到 Dock，符合 mac 习惯）或明确退出语义；
暗色模式下标题栏跟随系统。
- 首启居中（已做）：`window_geometry.go` 的 `centeredBounds` 在主屏工作区里居中。
  新装（没有保存过几何）时 `x=(1470−1080)/2=195`，实测首启落盘几何 `{x:195,y:80,width:1080,height:720}`
  （主屏工作区宽 1470，x 精确居中）；老用户仍按保存的几何恢复，屏幕外的值仍拉回主屏居中。
  `TestCenteredBounds` 覆盖居中与屏幕未知时退回原点。
- ⌘W 语义：当前是 `ApplicationShouldTerminateAfterLastWindowClosed: true`（关窗即退出），
  属于「明确退出语义」那一档；改成隐藏到 Dock 是行为变更，未做。
- 暗色标题栏：Wails v3.1.0 的 `MacOptions` 只有 `ActivationPolicy` 与
  `ApplicationShouldTerminateAfterLastWindowClosed`，没有 Appearance 字段，未做。
- 验收：暗色系统下标题栏与窗口底色一致，不出现「白底黑字」的割裂。**未验证**。

**P2-3 性能与体积**
首启时间（1.27s）与内存（~120MiB）已达标；进一步做窗口复用、隐藏时暂停轮询、附件目录惰性扫描。
- 验收：给出改动前后的首启耗时与常驻内存对比。

**P2-4 无障碍与中文排版** ✅（键盘链路与对比度已自动化；中文标点挤压未做）
补 `aria-label`、键盘焦点顺序、对比度检查；中文长标题换行与标点挤压。
- 修的真缺陷：工作台的全局 Enter 处理把 `<summary>` 也算进「非交互元素」，
  `preventDefault()` 掉了浏览器默认的展开行为——侧栏的「应用」「筛选」「记录方式」分组因此**永远打不开**，
  组内的「知识测验」「统计」「复盘」等入口键盘用户根本 Tab 不到。
  P2-4 要求的「键盘可完成导入→测验→导出」在测验这一步是断的。修法：把 `summary` 排除在 Enter 劫持之外。
- 验收自动化（`tools/usability_journey_smoke.mjs` 从 13 项扩到 17 项，P1-4 再加 1 项到 18 项）：
  Tab 能到达「导入文件」「导出备份」「搜索框」与侧栏分组开关；每个**可见**按钮都有可访问名
  （实测 35/35，VoiceOver 不会只念「按钮」）；键盘能完整走到知识测验（展开分组 → Tab → Enter）。
- 退化验证：去掉那处修复后新检查会红（已在「在分组标题上按 Enter 应能展开「应用」分组」处红），已实测。
- 对比度（第 16 项）：**走真实主题切换**——设置页选 DARK → 保存 → 重载 → 量计算样式，
  正文按 WCAG AA 4.5:1、大字 3:1 判定，实测深色主题 0 处违规。
  **不能人工改 DOM 的 `data-appearance` 来测**：那样 CSS 变量不会跟着切，量出的「白底浅字」是假象
  （人工注入量出 5 处，真路径 0 处——这个坑已记进交接）。把门槛调严后该断言会红（已实测）。
- **仍未做**：中文标点挤压仍需真人眼判。
- **实测结论（2026-12-03）**：`CSS.supports("text-spacing-trim","space-first")` 在本机浏览器返回 true，
  但对「「测试」，（标点）——结尾。」这类全角标点文本，设 `text-spacing-trim: space-first` 前后宽度
  **完全无变化（delta = 0）**——在当前字体栈（-apple-system / PingFang）下该属性没有可见效果。
  所以**不新增这个 CSS 属性**：加了也不会改善，只会给人「已经做了标点挤压」的错觉。
  这一项保持「需真人眼判」，不靠套属性收口。
- **已核查并确认无缺陷**（2026-12-03，浏览器实测）：中文长标题的换行与截断本来就是对的——
  列表行 `.ws-entry-title` / `.ws-entry-summary` 是 `white-space: nowrap` + `overflow: hidden` +
  `text-overflow: ellipsis`，长标题正确显示省略号且右边界不超出父容器（实测 right 461/503 vs parent 503）；
  阅读区 `.ws-reader h1` 是 `white-space: normal`，正常换行。
  **判据提醒**：`scrollWidth > clientWidth` **不是**溢出缺陷——那正是省略号生效的前提；
  判缺陷要看元素右边界是否超出父容器。

---

## 3. 执行顺序与依赖

1. **P0-1 菜单栏** 先行——它同时是 P1-3 快捷键的落点，也是 P2-2 窗口语义的入口。
2. **P0-2 拖放** 与 **P0-3 窗口记忆** 相互独立，可并行。
3. **P1-1 首启可写** 依赖 P1-2 单实例（否则两个进程会同时写同一个新库）。
4. **P1-4 通知** 需要 Go↔前端事件桥，与 P0-1 共用同一套桥接。
5. **P2** 全部在 P0/P1 稳定后再做。

## 4. 验收与发布

- 每条改动都要有：Go 单测或前端单测（能自动化的）+ 真机操作记录（AX 树/数据库/文件系统三类证据之一）。
- 完成后打 `workbench-v0.9.1-rc1` 预发布，沿用现有四平台流水线与 provenance 校验。
- macOS 侧新增的安装后首启检查扩展为：启动 → 菜单栏出现应用菜单 → 建库成功。

## 5. 明确不做（本轮）

- **不做付费代码签名与公证**：按所有者决定，证书等商用可行性后再申请（见 `docs/product/GA_PLAN.md` WP3）。
- **不做窗口分屏/多窗口**：产品主线是单窗口工作台，多窗口会稀释「一屏串通」的设计。
- **不做 iOS**：仍按 ADR-0002，iOS 先不做。
