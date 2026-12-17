# KnowFlick — Agent 工作手册

> 本文件是**项目级**约定，随仓库分发：任何机器上的任何 agent 在同一份规则下工作。
> 机器/环境相关的事（装什么、怎么起）见 [双机开发环境](docs/WINDOWS_ONBOARDING.md)。
> 领域语言以 [CONTEXT.md](CONTEXT.md) 为准；多端协作规范以 [MULTI_PLATFORM.md](docs/MULTI_PLATFORM.md) 为准。

## 仓库定位

**产品规划更新（2026-10-24）**：新增笔记、知识库、应用、来源接入、个人记忆或前端导航时，先读 [产品重规划](docs/product/README.md)，再按其中链接读取对应能力、界面、数据或路线章节。[ADR-0004](docs/adr/0004-notes-knowledge-applications.md) 记录本次范围扩展：笔记成为一等资产，旧“不做长文编辑”的范围限制已更新；既有功能保留。R0–R5 是新路线，方案不等于已实现。下文 ADR-0002 的平台分工与既有验证规则继续适用。

KnowFlick 是多端学习工作台。**活计划是 [ADR-0002](docs/adr/0002-desktop-web-split-from-android.md)**：Windows / Linux / macOS 与稍后的网页共用一份 Web 界面（Vite + React + TypeScript）加 Go 壳（`apps/workbench-go`，Wails v3 单二进制）；Android 单独留在现有 Kotlin / Compose。iOS 先不做。两套共享 `cards.json` 与 `settings.json` 的结构，不共享界面。

现状里的 Kotlin 共享模块仍然在：`apps/android` 的 `:app`、`:domain`、`:shared-data`、`:shared-ui`，外加已冻住的 `:desktop`（JVM + Skiko）。`:desktop` 不再加功能，第一套闭环跑通之前不删。Swift/SwiftUI 的 `apps/mac` 已删除，不要恢复。`shared/assets` 仍是契约与底图。

[ADR-0001](docs/adr/0001-desktop-tri-platform-shared-kotlin.md) 是「桌面跟安卓共用 Compose」那条旧活计划的记录，新功能不要按它往 `:shared-ui` 里加桌面界面。

> **当前阶段桌面只做 macOS arm64（2026-12-02 所有者决定，见 [ADR-0044](docs/adr/0044-macos-only-for-now.md)）**：
> Intel(x64)、Windows、Linux **一律暂缓**——相关产物与验收标为「暂缓」，
> **不再计入发布门槛**。架构仍按多平台标准写（不焊死平台接缝、不加平台特化 hack），
> 待 macOS 版打磨至完善后再启动其他桌面平台。
> **Android 分阶段恢复（D-01，2026-12-17 所有者批准，见 [ADR-0046](docs/adr/0046-four-scenario-decisions.md)）**：
> 先对齐跨端数据契约与只读/练习，再录音等原生能力；Android 代码保留、按阶段恢复，不改变桌面发布矩阵。
> 遇到 Windows/Linux/Intel 相关的问题，仍按「暂缓」记录而不是修。

**产品**：预置知识库已退役，知识来自用户剪藏与导入。第一套第一版只做学习闭环（剪藏、笔记导入、AI 出卡、刷卡、卡库与详情、收藏与历史、测验、统计、导出）。条目 / wiki 等模型仍搁置，不要写进 [CONTEXT.md](CONTEXT.md)。细节以 ADR-0002 为准。

## 第一原则：一套开发，多处发布

**同一套里一份代码。** 项目所有者已拍板：桌面加网页是一套，安卓是另一套（[ADR-0002](docs/adr/0002-desktop-web-split-from-android.md)）。这是接受的分界，不是再往下拆的许可证。

- **第一套**：macOS、Windows、Linux 一份 Web 界面（**当前只发布 macOS arm64**，见上）。不要为 Windows 再写一套，也不要把这套界面做进 `:shared-ui`。
- **第二套**：安卓的 Kotlin 模块内部仍然一份代码（**当前暂缓推进，代码保留**）。平台边界（分享、通知、文件选择、系统返回）留在宿主。
- **不要恢复** `apps/mac`。**不要**把安卓和 iOS 绑成一个新框架。iOS 按 ADR-0002 先不做。
- **判断口径**：动手前先问「这件事落在哪一套？」同一套里能写一次就写一次。

## 双机协作铁律

**两台开发机（macOS / Windows）通过 GitHub 协作，永不同步工作目录。**

1. **同步中枢只有 GitHub。** 禁止用 iCloud / 网盘 / SMB / 局域网盘同步工作树——两个 agent 同时写同一份 `.git` 必然损坏索引；构建目录（`apps/workbench` 的 `node_modules/`、`apps/workbench-go` 的 `bin/` 与 `assets/dist/`、android 的 `build/`、仓库根的 `dist/`）也完全不该跨机复制。
2. **一个分支同一时刻只在一台机器签出。** 接活前 `git fetch && git log --oneline origin/main -5` 确认起点；开工先推到 origin（哪怕空提交），另一台机器看到的分支就是「已被占」。
3. **改动的端在能验证它的机器上做。** 安装包只能在各系统本地构建（Go/Wails 与 jpackage 都不支持交叉编译）；Android 装配层（`:app`）要 SDK，其余 Kotlin 模块只要 JDK 17。表：

   | 改动 | 在哪台机器做 | 验证命令 |
   | --- | --- | --- |
   | 已删除的 `apps/mac/**` | — | 不要恢复 |
   | `:desktop`（JVM + Skiko） | — | 已冻住：不加功能，闭环跑通前不删。新桌面不在这里加 |
   | `apps/workbench/**` + `apps/workbench-go/**`（第一套桌面，Vite + React 前端 + Go 壳） | 任意机器（Node 22+ 与 Go 1.27+） | `./tools/verify_workbench.sh`（`npm test` + `tsc` + 静态守卫 + `go vet` / `go test` + 回环对拍，同 `workbench.yml`）；发布走 `workbench-v*` tag（[workbench-release.yml](.github/workflows/workbench-release.yml)：**只出 macOS arm64 DMG**，Intel / Windows / Linux 按 ADR-0044 暂缓；档位一致性由 `tools/check_release_matrix.py` 守着） |
   | `apps/android/{domain,shared-data,shared-ui,desktop}/**`（共享逻辑 / 持久化 / 界面 + 桌面宿主） | 任意机器，**只需 JDK 17，不要 SDK** | `cd apps/android && ./gradlew :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test`（483 项） |
   | 其余 `apps/android/**` | 任意机器（JDK 17 + SDK） | `./tools/build_android.sh` |
   | `shared/**` 契约 | 任意机器，但**两端 CI 都要绿** | `python3 tools/check_taxonomy.py` |
   | Windows / Linux / Intel 上的安装与首启 | — | **暂缓**（ADR-0044）。发布矩阵已收窄，不产出这三档；恢复时连同安装冒烟一起补回，别只加矩阵 |

4. **合并前 rebase 到最新 main**（保持线性历史，与仓库既有习惯一致）。
5. **CI 是跨机的裁判。** 共享端与 Android 由 android.yml / desktop.yml 兜底。Swift 的 macos.yml 已随 `apps/mac` 删除。

## 提交与分支

命名、提交信息格式、tag 规则**全部以** [MULTI_PLATFORM.md](docs/MULTI_PLATFORM.md) §分支模型 为准，此处不重复。要点：

- 分支：`<端>/<主题>`（`workbench/…`、`android/…`、`desktop/…`、`chore/…`、`docs/…`），从最新 main 切出，完成即合回并删除。mac 端已删除，不再有 `mac/*` 分支。
- 提交：`<type>(<端>): <描述>`；跨端用 `repo` 或省略。
- **只暂存本任务明确修改的文件**（显式路径 `git add`），不用 `git add -A`；不碰无关改动；不加 `--no-verify`。

## 验证与交付

**改完代码跑对应验证，跑不了就如实说明并指明 CI 兜底。** 常用命令：

```sh
./tools/build_android.sh           # android：单测 + Lint + release + 签名校验
cd apps/android && ./gradlew :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test   # 共享逻辑/持久化/界面 + 桌面宿主（只需 JDK 17，无需 SDK）
cd apps/android && ./gradlew :desktop:packageDmg   # 冻结 JVM 桌面安装包（本系统；三端由 desktop.yml 的 matrix 出）
./tools/verify_workbench.sh        # 第一套桌面：npm test + tsc + 静态守卫 + go vet/go test + 回环对拍
./tools/package_workbench_go.sh    # 第一套桌面安装包：本机按当前系统出对应产物（当前只发布 macOS arm64 DMG；版本只认 package.json）
python3 tools/check_taxonomy.py    # 契约 JSON 与共享端学科表一致
python3 tools/check_clip_parity.py # 剪藏规则表：Kotlin ↔ TypeScript 逐条一致（有序表按序比、集合表按集合比、token 必须全小写）
```

发版流程见 [MULTI_PLATFORM.md](docs/MULTI_PLATFORM.md) §提交与发布；产物不入 Git，Release 附件依赖本地上传（android）或 CI workflow（`workbench-v*` 与 `desktop-v*` tag）。

### 本仓已无 Rust；Rust 清理任务只服务其他仓

第一套桌面的 Rust/Tauri 壳已整体删除（[ADR-0042](docs/adr/0042-remove-tauri-rust.md)），本仓不再有 `Cargo.toml` / `src-tauri/`，
也不再产生 `target/`。本机那个周清理任务（LaunchAgent `local.agents.rust-clean` → `~/.agents/scripts/rust-clean-sweep.sh`）
仍在跑，但它扫的是 `~/workspace` 下**别的**仓库（AgentIsland 等在迁 Go 期间仍需 Rust 工具链）——不要因为本仓迁走就把它删掉。

Go 侧构建产物另有位置：`apps/workbench-go/bin/`（可执行文件）与 `apps/workbench-go/assets/dist/`（嵌入的前端 bundle），
都在 .gitignore 管辖内、跨机不可复制；需要回收空间时删掉重编即可（`./tools/build_workbench_go.sh`）。

## 测试与构建的资源预算

- 界面开发、改造和性能优化时，同一台机器一次只跑一套浏览器测试。避免同时启动多份全量门禁，先跑相关套件，交付时再跑对应门禁。
- 本地与 CI 的冒烟入口已自动应用预算。单跑时用 `node tools/browser_resource_guard.mjs run node tools/<套件>.mjs`。测试槽占用时命令立即退出。
- 每套默认最多 300 秒、16 个受管浏览器进程和 3072 MiB 合计 RSS，启动前至少留 256 MiB 可用内存。可按机器资源调整 `KF_SMOKE_TIMEOUT`、`KF_BROWSER_MAX_PROCS`、`KF_BROWSER_MAX_RSS_MB` 和 `KF_BROWSER_MIN_FREE_MB`。测试进程超限会退出并回收自己的浏览器会话。
- 前端单测默认最多 4 个 worker。Go 门禁默认最多 2 个包并发，每包最多 2 个并行测试，可通过 `KF_GO_PARALLEL` 调整。提交验证结果时说明触发过的资源上限与跳过项。

## 会话工作区与文档纪律

- **临时产物写 `.scratch/<主题>/`**（已 gitignore），不要散落在仓库根目录；不要提交 `.scratch/` 内容。
  **这条同样管 `/tmp`**：验收脚本常把整个仓库副本放到 `/tmp/kf-*`（`git archive` 或 `copytree`），
  一次几十 MB、跑十几次就上 GB（2026-12-10 实测一轮下来 196 MB / 11 个目录）。跑完就删自己造的那些；
  `/tmp` 里认不清归属的**不要动**（可能是别处仍在用的，也可能存着证据）。
- 跨会话的结论要**落到仓库**（`docs/` 或代码注释），只写在 `.scratch/` 的结论另一台机器看不到。
- 发布记录写 `docs/<端>_RELEASE_<版本>.md`；CHANGELOG 顶部对应端的分节登记。**两端的 CHANGELOG 与 docs 是同仓文件——这就是为什么禁止长期分叉分支，也是为什么改动要小步合回。**
- 修改领域语言（新词条、口径变化）→ 同步更新 [CONTEXT.md](CONTEXT.md)；架构决策 → `docs/adr/`。当前活计划是 [ADR-0002](docs/adr/0002-desktop-web-split-from-android.md)；[ADR-0001](docs/adr/0001-desktop-tri-platform-shared-kotlin.md) 已被它替代。

## 已知陷阱

- **「看着绿」有三条路径，逐条查过才叫核过**（2026-12-13 同日踩到三类，每类都真的发生了）：
  ① **恒绿**——`check_doc_ui_phrases` 把源码全移走后取到 0 个标签（正常 587），
  文档里所有「按钮「X」」断言照旧通过、退出 0；「0 个」与「587 个」它都当通过。
  ② **跳过即通过**——`check_shared_test_count` 在 web 分片跑，而 web 分片不跑 Android
  jvmTest，于是每次都走「跳过」分支退出 0：日志看着绿，一个数字都没比；它的自检
  犯同一个错（`measured() is None` 时也 `return 0`），所以没人守得住。
  ③ **判据认不出正确写法**——给 ① 加下限时写 `if not source`，而
  `test_check_empty_scan_guards` 的「必须能看到下限」判据只匹配一组固定模式，
  于是被误判成「看不到下限」、门禁报红。三条都不是逻辑错误，是**判据与现实的缝**。
  **做法**：查恒绿要**把所有扫目录的守卫**都试一遍（`check_empty_scan_guards` 的名单
  只登实测过的，没登不等于没问题——① 就是这么漏掉的）；跳过分支要么改失败，
  要么输出里写明「未核对任何数字」；改守卫写法后先跑它的自检，别只看主逻辑。
- **注释里写脚本全路径会被门禁对账当成「调用了它」**（2026-12-13 实测）：
  `check_gate_paths_coverage` 扫门禁文本，注释也算。在 `verify_workbench.sh` 的说明里
  写「真正的核对要跑 tools/build_android.sh」，它立刻报「该脚本被门禁调用却没进
  workbench.yml 的 paths」。改措辞（写「build_android 脚本」不带路径）即可——
  不要为了消红去动 paths，那条门禁本来就不该由 workbench 触发。
- **改完 `git archive HEAD` 类自检前先提交**（2026-12-13 实测）：那类自检（如
  `check_empty_scan_guards`、`test_check_empty_scan_guards`）在 HEAD 的副本里跑，
  工作树里没提交的修复它看不见——于是刚修好的东西被它判成「还没修」。

- **`shared/assets` 不要在 `apps/*/` 留副本**——现在三处都是直接引用：android 用 Gradle `assets.srcDirs`、第一套桌面用 Vite `publicDir`（进 `dist/`）、`:desktop` 用 classpath 资源。两份副本必然漂移（历史教训见 MULTI_PLATFORM.md）。
- **行尾**：仓库一律 LF（`.gitattributes` 管辖）。Windows 上 clone 后如果 `git status` 出现大范围假修改，先查 `git config core.autocrlf`——应为 `false`（或 `input`），不要设为 `true`。
- **三条 workflow 的路径过滤**：改 `apps/workbench/**` 只触发 workbench 那两条，改 `apps/android/**` 只触发 android / desktop——都是有意设计，各端额度不互相烧。改 `shared/**` 与 `tools/**` 则多条会跑，因为契约与脚本是共用的。
- **Gradle 任务要显式点名 `:domain:jvmTest` / `:shared-data:jvmTest` / `:shared-ui:jvmTest` / `:desktop:test`**：这四个模块都不在 `:app` 的依赖图里，跑 `:app:testDebugUnitTest` 不会带上它们，也不会报错，只是静默少跑。`tools/build_android.sh`、`android.yml`、`desktop.yml` 已同步点名，改验证命令时别漏。
- **跨模块会连续踩两类 Kotlin 限制**（每次搬文件都验一遍）：① **`internal` 按模块算**——类搬进共享模块后，宿主再访问原先 `internal` 的成员直接编译不过（`AppModel.storage`、`CardPersistenceQueue`）；② **跨模块的 public 属性不能 smart cast**——`preview.settingsJson != null` 之后仍要落局部变量才能用（`:domain` 的 `editedAt`、`:shared-data` 的 `settingsJson` 都踩过）。处理原则：该公开的公开并写明理由，不要用转发方法堆间接。
- **宿主的重组契约：卡库与会话都不是 Compose 状态**——`CardStore`/`QuizSession` 是普通类，且评分只改**同一实例**的内部进度。宿主必须「写入后 `version++`」并且**版本驱动的屏幕外面套 `key(version)`**（只订阅会话实例收不到失效通知，会出现「评分后界面不动」这类静默故障）。Android 侧见 `MainActivity` 的 `key(viewModel.version)`，桌面侧见 `:desktop` 的 `DesktopHost`。
- **新增 Gradle 模块必须同时更新四处**：`tools/build_android.sh`、`android.yml` 的测试步骤、workflow 里「汇总测试结果」的 glob 路径、以及 `desktop.yml` matrix 里的任务列表——只改名不加汇总，CI 绿了但覆盖率已经掉了。
- **搬文件进共享模块时不要改包名**：`:domain`（`com.knowflick.app.domain`）、`:shared-data`（`com.knowflick.app.data`）与 `:shared-ui`（`com.knowflick.app.ui`）都保持原包名，调用方 import 零改动。这是上万行代码能分批平移的前提，别为了「模块名好看」制造上千处 import 改动。
- **`java.*` 不要放进 `:domain` 的 `commonMain`**：当前 `androidTarget + jvm` 组合下能编译通过，但那是元数据编译被跳过的副作用，加非 JVM target 即失效；含 `java.time`/`java.util` 的文件放 `jvmAndAndroidMain`（依据见 [KMP 探针结果](docs/windows-route/KMP_PROBE_RESULT.md)）。
- **共享屏的返回语义用接缝，不要外移给宿主**：`PlatformBackHandler(enabled) { … }`
  （Android actual=activity 的 BackHandler，桌面 no-op）。早期把返回外移到每个宿主调用点，结果是
  「一个屏的返回语义拆在两个文件里 + 宿主越写越厚 + 每迁一屏都要记得改宿主」；补上接缝后五处宿主包装全部删除。
- **界面搬进 `:shared-ui` 会遇到几类平台边界**（实测清单见 [UI_EXTRACTION](docs/windows-route/UI_EXTRACTION.md)）：
  系统返回用 `PlatformBackHandler` 接缝（**别外移到宿主**）；多平台 Material 图标停更于 1.7.3（钉 1.7.3）；
  含 `java.*` 的界面文件放 `jvmAndAndroidMain`；**自己开画布用平台绘图 API 量文字的界面搬不了**
  （实测知识图谱屏用 `android.graphics.Paint`，需改写成 `TextMeasurer`/`DrawScope` 才能共享）。
  挑文件别靠印象——`python3 tools/classify_ui_portability.py` 按依赖闭包分档，但**最终以真编译为准**。
- **共享代码不要硬编码 `Dispatchers.Main`**（实测教训）：`:shared-data` 的 `ChatStateHolder` 原先写死
  `withContext(Dispatchers.Main)`，Android 正常，但纯 JVM（桌面宿主/单测）里没有 Main 调度器 →
  `Module with the Main dispatcher had failed to initialize`，症状是「回答已流出、`isStreaming` 永不结束」。
  修法是把调度器做成**构造参数**（默认保持 `Dispatchers.Main`），由宿主注入。同类：`Dispatchers.IO`、系统时钟、默认时区。
- **Gradle 的输入校验先于任何 `doFirst` 执行**：想在「任务输入缺失」时给友好提示，`doFirst` 里守不住
  （实测：图标文件缺失时打包任务在动作执行前就因输入校验失败）。正确做法是**独立校验任务 + `dependsOn`**
  （见 `apps/android/desktop/build.gradle.kts` 的 `verifyAppIcons`）。
- **`paths` 过滤对 tag 推送不生效**（GitHub 官方文档原话："Path filters are not evaluated for pushes of tags"）：
  同一个 `push` 块里同时写 `tags:` 与 `paths:` 是安全的，tag 一定会触发。仓库旧文档曾写反过，别照旧说法去挑提交打 tag。
- **静态资源只经 Vite `publicDir` 进 bundle**：底图随 `publicDir` 进 `dist/`，运行时按 `/bg/<key>.webp` 取。
  Rust 壳时代曾把同一份资源再列一遍 `bundle.resources`，结果落进产物 `_up_/` 前缀目录、DMG 白涨 2.3 MiB——
  迁 Go 后没有 `tauri.conf.json` 可列，但同一条原则仍适用：**不要在别处再复制一份**。
- **第一套桌面的图标是派生物**：源是**唯一一份美术** `shared/icons/AppIcon.iconset/`（派生出的
  `.icns` / `.ico` / `.png` 在 `shared/icons/`）。旧的 `npx tauri icon` 生成流程已随 Rust 壳删除，
  现在 Go 打包直接消费它们（macOS 用 `.icns`、NSIS 用 `.ico`、DEB 用 `.png`）；要改图标得先拿到美术源重跑生成脚本。
  ⚠️ **美术源本身不入 Git**（`.gitignore` 里忽略，理由见那里的注释）——仓库分发的只有派生出的
  `.icns` / `.ico` / `.png`。新 clone 的机器上没有 iconset，**要改图标得先拿到原始美术**，否则 `generate_app_icons.py` 会因找不到母版直接退出。
  `tools/build_icon.swift`（母版 → iconset，末尾自动调 `iconutil`）与 `tools/verify_icon.swift`（逐像素校验 ICNS 各阶是否与母版一致）
  是**同一套美术流程的本机步骤**：没有别的脚本引用它们，CI 也不跑它们——留着是给「拿到原始美术后照着重做」当参照，不是死代码，别顺手删。
- 全仓扫描类工作**严禁 head 截断后下「清零」结论**（PR #45 教训）。
- **「本地绿、CI 红」多半是平台假设**（实测教训，2026-12-10）：CI 的 web 门禁跑在 ubuntu，本机是 darwin。
  一个只在本机跑得通的离线自检是这样红的——它在 `main()` 首行读 `sys.platform` 短路，
  而自检只打桩了别的依赖，没打桩这个条件，于是 Linux 上每条用例都 `return 2`，
  期望 0/1 的用例必然失败，本机永远看不出来。
  **规则**：凡是被被测入口读取的**全局条件**（平台、环境变量、默认路径、时钟），
  自检都要能打桩，并且**至少有一条用例把桩复位**、验「条件不满足时记 SKIP 而不是通过」。
  只在本机验证过的钩子不能算验过——云端那一条 job 才是判据。
- **真机自动化验证的两类坑**（实测教训，media IPC 改 base64 那轮踩的）：
  ① `cliclick` 的鼠标事件**只发给前台应用**——窗口 AXRaise 过不代表它 key，事件全落在了当时前台的别的窗口上；
  需要真实指针（画笔拖动）前先 `osascript activate`，普通按钮直接走 AX 的 `AXPress`（不需要焦点）。
  ② **视觉模型读截图会幻觉**——对着截图问「有没有成功回执」它能逐字编出一条不存在的回执，连数字都编。
  真机验证的证据只认三种：AX 树里的文本/计数（`Swift` 走 `AXUIElement` 能拿按钮坐标与 aria-label）、
  文件系统、数据库；截图只当辅助。
- **别用文件 mtime 判断「内容变没变」**（实测教训）：Linux 的 inode 时间戳取自
  coarse clock，粒度约 1/HZ（4ms）——两次不同的写入可能拿到**同一个** mtime；
  而 macOS 是 ns 精度，本机永远复现不出来，CI（ubuntu）上才偶发。
  `db_library_signature` 因此从 mtime+大小改成内容指纹（SHA-256）。同理：
  「本地是绿的」不能当作跨平台结论。另一侧的坑：测试里裸 `listener.Accept()`
  会把整个 `go test` 挂死（Rust 时代实测 24 分钟；Go 侧同理）——起本地服务等连接一律用
  「非阻塞 accept + 截止时间」，`apps/workbench-go/internal/httpx` 的回环测试是范本。
