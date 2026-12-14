# 无签名安装指南（0.9 公开测试版）

> **从 0.9.0-rc2 之后的版本起，只发布 macOS（Apple Silicon / arm64）**。Intel、Windows、Linux 按
> [ADR-0044](adr/0044-macos-only-for-now.md) 暂缓，**不再产出安装包**。
>
> **已经发布的 0.9.0-rc2 与更早版本不受此影响**：它们当时确实提供了 Intel DMG、Windows EXE 与 Linux DEB，
> 若你手上的 Release 页面里有这些文件，按下面各节正常安装与校验即可。
> 没有这些文件的版本（rc2 之后）对应的段落可跳过。

> 0.9 是**未签名**的公开测试版：macOS 没有经过 Apple 公证，Windows 安装器没有 Authenticode 签名。
> 这不是缺陷隐瞒——签名证书要等产品通过商用可行性评审后再申请（见 [正式版计划](product/GA_PLAN.md)）。
> 本页给出各平台的安装、校验与回滚步骤。

## 先校验文件（按你手上的产物选命令）

Release 里附 `SHA256SUMS.txt`。**它列的是该 Release 的全部产物**，一条一行；
你通常只下载自己那档，这时**直接跑整份清单会失败**——缺失的文件会报 `FAILED open or read`
并让退出码变成 1，看起来像文件坏了。（2026-12-09 用真实 `workbench-v0.9.0-rc2` 附件实测：
只下 arm64 DMG 时整份校验输出 `WARNING: 3 listed files could not be read`、`EXIT=1`；
四档全下时才是全 OK。）

所以按你的情况选：

```sh
# macOS / Linux：只校验你下载的那一个（推荐）——用文件名过滤清单，再交给 -c -
grep 'KnowFlick-Workbench-<版本>-macos-arm64.dmg' SHA256SUMS.txt | shasum -a 256 -c -

# 若你把该 Release 的产物全下了，也可以整份校验
shasum -a 256 -c SHA256SUMS.txt

# Windows（PowerShell）：输出一个裸哈希值，需要自己与清单里的对应行比对
Get-FileHash .\KnowFlick-Workbench-<版本>-windows-x64.exe -Algorithm SHA256
# 清单行形如「<哈希>  <文件名>」（两个空格分隔），比对前半段
```

每个 Workbench Release 还带 GitHub 构建 provenance，可以用它核对**这个文件确实由本仓 CI 构建**，
而不是别人上传的同一份名字：

```sh
gh attestation verify KnowFlick-Workbench-<版本>-macos-arm64.dmg --repo bitterSmilezzz/knowflick
```

（**成功时它什么都不打印、退出码为 0**——2026-12-09 实测：对一个无关文件 `/etc/hosts` 跑同一条
命令会退出 1，说明「空输出 + 0」确实是「验过了」，不是「没执行」。别把空白当成没生效。）

（2026-12-09 逐个**跑过**`gh attestation verify`：`workbench-v0.9.0-rc1`、`workbench-v0.9.0-rc2`
两个 Release 验得通；**`workbench-v0.1.0` 验不通**——产物本身没问题（它的 SHA-256 与 Release
记录的 digest 一致），缺的是那一刻没有产生 provenance，所以对它只能说「没有可验证的来源」。
链路上的分界是 0.9 第一批（rc1 / rc2），不是 0.1.0。）

## macOS

> **先拖到「应用程序」再打开，不要直接从 DMG 里的副本运行。**
> DMG 里那个 `Applications` 快捷方式就是干这个用的。直接双击挂载点里的 app 会遇到两个问题：
> ① 它是**只读挂载点**上的副本，`xattr -dr` 对它的清理不可靠；
> ② 2026-12-14 实测：给挂载点里的 app 打上隔离属性后运行，日志会出现
> `sandbox_extension_issue_file_to_process failed … Operation not permitted`。
> 应用当时仍能启动，但这类报错会让「装好了没有」变得说不清——拖到「应用程序」再放行，
> 路径和属性都是稳定的。

1. 打开 DMG，把 `KnowFlick.app` 拖进「应用程序」。
2. 首次打开会被 Gatekeeper 拦下（「无法验证开发者」）。任选其一：
   - 右键（或按住 Control 点击）App →「打开」→ 在弹窗里再点「打开」；
   - 「系统设置 → 隐私与安全性」→ 页面底部「仍要打开」；
   - 终端执行：`xattr -dr com.apple.quarantine /Applications/KnowFlick.app`

   **三条的验证状态不同（2026-12-09）**：只有第三条被自动化验过——
   `tools/verify_unsigned_install.py` 给已发布产物打上浏览器下载的隔离属性、确认
   `spctl --assess` 判 rejected，再 `xattr -dr` 清掉，然后应用**能启动并建出资料库**。
   前两条要真人点系统弹窗，自动化取不到，**没有实测记录**（不是「大概也行」）。
   另注意 `spctl` 与「能不能打开」是两件事：本仓是 ad-hoc 签名，清掉隔离属性后
   `spctl` 仍然 rejected，但应用照常运行——别把前者当成「装不上」。
3. 装好后从「应用程序」正常启动即可；**后续更新要重复步骤 1–2**。
   2026-12-09 用真实 rc2 DMG 实测过这一点：把带隔离属性的 app 拖去覆盖已在「应用程序」里的旧版，
   **覆盖后隔离属性仍然存在**（`xattr -p com.apple.quarantine` 有值），所以更新后照样会被拦一次；
   同一轮里也验了被覆盖后的属性即使已变形，`xattr -dr com.apple.quarantine` 仍能把它清掉、
   清掉后二进制可以正常启动。

**不要**在系统设置里全局关闭 Gatekeeper 来绕过——只对这一个 App 放行。

## Windows（0.9.0-rc2 及更早版本；其后暂缓）

> 自 0.9.0-rc2 之后不再产出 `.exe`。若你的 Release 页面里没有它，本节可跳过。


1. 运行 `.exe` 安装器；SmartScreen 提示「Windows 已保护你的电脑」时：
   点「更多信息」→「仍要运行」。
2. 安装完成后从开始菜单启动；卸载走「设置 → 应用 → KnowFlick → 卸载」。
3. 安装器未签名，属性里的发布者显示为未知——以 SHA256 校验为准。

## Linux（0.9.0-rc2 及更早版本；其后暂缓）

> 自 0.9.0-rc2 之后不再产出 `.deb`。若你的 Release 页面里没有它，本节可跳过。


```sh
sudo dpkg -i KnowFlick-Workbench-<版本>-linux-amd64.deb
# 若缺依赖，先看清缺的是什么（见下），再补：
sudo apt-get -f install
knowflick
```

DEB 未做 GPG 签名；用 `dpkg-deb -I` 查看 control 字段，用上面的 SHA256 校验文件。

**2026-12-09 实地解包 `workbench-v0.9.0-rc2` 的 `.deb` 核对过 control 字段**
（用 `ar` + zstd 解 `control.tar.zst`；注意 rc2 用的是 zstd 而不是 gzip，
写死 `control.tar.gz` 会解不开）：

```
Package: knowflick    Version: 0.9.0~rc2    Architecture: amd64
Installed-Size: 19040
Depends: libgtk-4-1, libwebkitgtk-6.0-4
```

`dpkg -i` 报依赖缺失时，缺的一般就是这两个：`libgtk-4-1`（GTK4）与 `libwebkitgtk-6.0-4`（WebKitGTK 6.0）。
发行版包名不同时（如较老的发行版），按你装的那个版本打包时的依赖名为准。

## 回滚

- 安装包回滚：卸载当前版本，装回上一版（Release 历史里保留 `0.1.0`、`0.9.0-rc1`、`0.9.0-rc2`）。
  > **2026-12-12 更正**：原文写「保留 0.1.0 与 0.9.0」——**没有名为 `0.9.0` 的 Release**，
  > 实际发布的是两个 rc 预发布版（`gh release list` 核对：`workbench-v0.9.0-rc2`、`workbench-v0.9.0-rc1`
  > 均为 prerelease，`workbench-v0.1.0` 为正式）。按旧的写法去 Release 历史里找「0.9.0」会找不到。
  **但装回旧版打不开新库**：资料库结构版本比旧版认识的高时，旧版会明确拒绝
  （「资料库由更新版本的应用创建…请升级后再打开」），而不是按旧语义冒险跑。
- **真正可用的退路是升级前快照**：升级那一刻应用会把老库按字节复制到
  `store/backups/pre-upgrade-<时间戳>.db`（保留最近 5 份）。

  **在 macOS 恢复快照**

  1. 确认资料库位置，完全退出 KnowFlick（⌘Q），并关闭仍在使用这个库的 CLI 或 MCP 进程。
  2. 在 `store` 里新建一个单独的留底文件夹。把当前的 `knowflick.db` 以及同目录中存在的 `knowflick.db-wal`、`knowflick.db-shm`、`knowflick.db-journal` 一并移入，保留原文件名。其他文件和 `backups` 保持原位。
  3. 从 `backups` 选中需要的升级前快照，**复制**到 `store`，只把这份复制品改名为 `knowflick.db`。复制完成后再启动应用。
  4. 若要恢复刚留底的资料库，先退出应用，将当前主库和附属文件整组移到另一个新留底文件夹，再把第 2 步保留的文件按原名整组复制回 `store`。

  如果只替换主库，残留的 WAL 可能让 SQLite 读回升级后的内容，完整性检查也可能仍返回 `ok`。
  因此第 2 步要把现存的 `-wal`、`-shm`、`-journal` 和主库整组留底。
  `tools/verify_rollback_steps.py` 用带有效 WAL 的隔离库复跑了恢复快照和撤回回滚的步骤，并分别核对正文与库完整性。
  升级前快照的生成与重开验证见 `tools/verify_upgrade_rollback.py`。
- 回退应用时使用升级前的资料库副本，并单独保留升级后的库。资料库默认在
  - macOS：`~/Library/Application Support/KnowFlick`
  - Windows：`%APPDATA%\KnowFlick`（以应用内「打开资料库」显示的路径为准）
  - Linux：`$XDG_DATA_HOME/KnowFlick`，默认 `~/.local/share/KnowFlick`
- 升级前建议在应用内做一次「导出/备份」，备份包会排除凭据文件。

## 出问题时怎么报

带上：系统版本、安装包文件名、`SHA256SUMS.txt` 校验结果、应用内「关于」显示的版本、
以及复现步骤。不要附完整资料库或含密码的截图。
