# 证据卫生与覆盖复活（2026-11-29）

本文件登记一次**面向证据本身**的治理：文档里的引用是不是真的、测试是不是
真的在跑、守门是不是真的在判。它不推进任何功能交付，只保证后面的验收结论
有依据。

背景：[ADR-0042](../adr/0042-remove-tauri-rust.md) 删掉 Rust 壳之后，仓库里
留下一批**指向已删文件**的引用与**永远跳过**的用例。两类东西都不会让 CI 变红，
但都会让人对现状产生错误判断——读者按路径找不到文件；或者以为某个行为被守住
了，其实一行没跑。

## 一、文档里的伪证据

### 判定标准

「现状类文档」指读者会照着它去仓库里找东西的文档：产品文档、进度文档、
工程设计文档。ADR、审计记录、发布记录、验收流水是**历史文档**，记录的是当时
的事实——改写它们等于伪造历史。

### 本轮改了什么

`docs/product/README.md`、`docs/product/BACKUP_COMPLETENESS_PLAN.md`、
`docs/product/R1_PROGRESS.md`、`docs/product/R2_PROGRESS.md`、
`docs/product/R3_PROGRESS.md`、`docs/product/R4_PROGRESS.md`、
`docs/product/future-plan/04-ENGINEERING-DESIGN.md` 里指向已删 Rust 文件的
引用，全部改成 Go 侧真实路径与真实用例名：

| 原引用 | 现引用 |
| --- | --- |
| `src-tauri/src/db.rs`（ADR-0042 已删） | `apps/workbench-go/internal/library/`（`schema.go` / `library.go`） |
| `src-tauri/src/media.rs`（ADR-0042 已删） | `apps/workbench-go/internal/media/media.go` |
| `src-tauri/src/mail.rs`（ADR-0042 已删） | `apps/workbench-go/internal/imap/imap.go` |
| `backup_r4.rs`（ADR-0042 已删） | `apps/workbench-go/internal/library/restore_r4.go` |
| `review_history.rs`（ADR-0042 已删） | `apps/workbench-go/internal/reviewhistory/` |

架构陈述也一并改掉：「桌面继续一份 React/Tauri」改成「React 前端 + Go 壳
（Wails v3）」——技术栈已经是 Go 事实，文档不能停在选型之前。

`docs/product/ACCEPTANCE_RUN.md` 里有大量 Rust 字样，那是**验收流水**，按上面的
口径不改写，只在文首加一句现状说明，指清它记录的是当时的事实。

### 守卫

`tools/check_doc_paths.py` 核对现状类文档里反引号包裹的仓库路径是否真实存在：

- 只认「仓库顶层目录前缀 + 文件后缀」——相对简写与协议方法名口径不唯一，判不准
  就不判；
- 已删的 Rust 目录前缀与根级 Rust 构建文件也查；
- 同一句里声明「已删除 / 不再有 / ADR-0042」时放行：指向不存在的路径是对的，
  但只放行**声明为已删**的那种，不放行把已删实现当现行证据的写法；
- 白名单每条写明依据；ADR、审计、发布记录等历史文档整体跳过。

零误报是硬要求——误报的守卫会被直接关掉，比没有守卫更糟。反向测试在
`tools/test_check_doc_paths.py`（7 项：缺失路径必报、存在路径不误报、已删
Rust 路径必报、裸 `.rs` 必报、声明已删除放行、相对简写不查、代码块忽略）。

守卫接进 `tools/verify_workbench.sh`，另有一条独立的
`.github/workflows/docs-consistency.yml`：只跑文档守卫，不带前端 + Go + 浏览器
冒烟，避免每次改文档都烧完整门禁的额度。

## 二、补回来的守卫：命令表与后端方法对拍

ADR-0042 删除 Tauri 壳时，连带删掉了「命令 / `build.rs` / capability 三处一致」
的检查（`tools/check_tauri_permissions.py`，已随 ADR-0042 删除）。Tauri 的 ACL 确实没有可守的对象，
但**桥接命令表必须指向真实存在的后端方法**这件事没变：前端 `invoke` 命令名后
会按命令表转成 `Call.ByName(service, method)`，表里写错一个方法名，运行时才炸，
而且没有任何静态检查会发现。

新增 `tools/check_command_parity.py`：命令表里的每一条都必须指向 Go 上真实存在
的服务方法（现为 137 条全部对上），命令名不得重复。反方向不查——Go 上有些导出
方法是给宿主生命周期用的（`ServiceShutdown` 之类），本来就不该暴露给前端，把它们
算成缺失会制造永久误报。反向测试 `tools/test_check_command_parity.py` 9 项：
缺失方法必报、存在方法不误报、未知服务必报、命令名重复必报、null 条目跳过、
空表必报（防「解析失败」看起来像「全部通过」）、两种接收者写法都认、真实仓库
必须干净。

## 三、永远跳过的用例

Rust 壳删除时，它造的**测试夹具**也一起没了，而仓库里 17 处测试仍按老路径去找
那个夹具目录（环境变量 `KF_SYSTEM_BACKUP_DB_FIXTURE_DIR`）。结果是一批服务层
用例**永远跳过**——看着在守附件、产物、卡片、MCP 授权、笔记转换、画像、录音、
设置、统计、目标、项目、复习、素材、桥接、图片导入、手写、导出、媒体、聊天、
壳与旧存储，实际一行没跑。这类「永久跳过」等于假覆盖：CI 是绿的，覆盖是空的。

处置分两种，理由不同：

1. **夹具改由 Go 自建**：`apps/workbench-go/internal/library/fixture.go` 的
   `BuildFixtureLibrary` 用 `library.Create` 建表后直接播种，既满足服务层用例的
   精确数字断言，也满足恢复用例的精确计数断言。13 个 package main 测试文件改为
   就地造夹具，17 处测试名由 `...OnRustLibrary` 改为 `...OnSeededLibrary`。
   `apps/workbench-go/internal/library/backup_test.go` 里与 Rust 产物逐字节比对的
   断言已删除——参照物永远拿不到，留着只是给不存在的覆盖背书；改为断言当前实现
   契约（10 个 JSON 条目齐全可解析、含指定标识、附件字节不变、缺附件中止、
   卡片/笔记/产物字段损坏中止导出）。
2. **9 个 Rust 兼容探针删除**（`internal/archive` 两处、`internal/cards`、
   `internal/creds`、`internal/e2ee`、`internal/libfiles`、`internal/mail`、
   `internal/media`）：Rust 版**从未对外发布**——第一个 workbench 版本
   `workbench-v0.1.0` 已经是 Go 版。不存在需要兼容的真实用户数据，参照物也永远
   拿不到，保留永久跳过等于假覆盖。删除理由写进各文件顶部。

结果：`t.Skip` 从 64 处降到 32 处。余下的是「导出夹具」辅助工具与平台/模型依赖
项，不是可以顺手消掉的假覆盖。

## 四、假通过的门禁

品味门禁里有一条断言只量了滚动条宽度（`width >= 0`），却挂着「深色滚动条不该
是浏览器默认的亮白条」的说法——宽度正常和是不是白条毫无关系。本轮改成查真实
的东西：计算后的 `scrollbar-color` 拇指色在深色档下亮度必须低于 0.5。

另外补了两条会抓住同类事故的判据：

1. **原生控件必须自己声明底色**（`tools/native_control_audit.js`）。原因：原生
   select 的底色由浏览器默认样式绘制，computed style 只说「透明」，看不出实际
   渲染成白底还是深底——深色模式下「选择模板」白底白字那次事故就是这么漏过去的。
   判据分两层：`color-scheme` 必须与应用外观一致；每个原生控件自己声明底色
   （显式写 transparent 也算声明，那表示透出父层底色，与「压根没写」不同）。
2. **审计必须跑在它声称的档位上**。深色档的对比度断言现在先核对
   `data-appearance`，避免主题键改名后「深色审计」其实跑在浅色上。

## 五、仍未覆盖

本轮做完的只是**证据层面**的事。产品验收里那些依赖外部条件的项一件都没变：

- Windows 真机首启、Linux VM 首启（需目标机）；
- 真实 IMAP 账号（Gmail 与 Outlook 需 OAuth）；
- 真实商用模型端点；
- 100 条人工标注的检索基准集；
- 5–8 人两周真实试用；
- E2EE 前端入口只在桌面壳下渲染，**没有截图证据**；真实 WebDAV 服务端的密文
  落位与取回未实测。

这些项本轮一律记「待验」，不用自动化的绿灯冒充。

## 六、验证口径

前端单测与类型检查、Go 的 `vet` 与 `go test ./...`、静态守卫、浏览器冒烟
（含品味门禁）由 `tools/verify_workbench.sh` 一次跑完；文档守卫单独一条轻量
workflow。门禁输出里的 PASS 与本文件里记的「待验」是两类东西，不要混用。

---

相关：[证据分级与迁移章程](POST_MIGRATION_CHARTER.md)、
[R3 实施进度与证据](R3_PROGRESS.md)、[ADR-0042](../adr/0042-remove-tauri-rust.md)。