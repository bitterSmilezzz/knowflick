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
| 4 | 首启验收（安装→首启→导入→刷卡→测验→导出→重装） | **部分验**：服务层与安装层已验，**测验页与重装后界面读回需真人** | 用户 |
| 5 | 数据安全（升级/备份/强杀/双开） | **已验**（四项都有可复跑入口） | — |
| 6 | 真实依赖（模型 / IMAP / 麦克风） | **1/3 已验**：模型已验（三条判据有 Go 侧用例）、麦克风已验、**IMAP 未验** | 用户（账号） |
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
| 单实例含窗口（AX 树窗口数 ≥ 1） | 已验 |
| 卸载/重装后库哈希与笔记卡片一致 | 已验（`--reinstall-only`） |
| **安装版里的测验页** | **未验（需真人）** |
| **重装后由界面打开原库** | **未验（需真人）** |

### 5. 数据安全 —— 已验（四项齐全）

| 项 | 入口 |
| --- | --- |
| 0.1.0 → 当前版升级不丢库 | `tools/verify_published_upgrade.py`（用老版本自己的二进制建库，逐字比对） |
| 备份到新目录可恢复 | `tools/verify_backup_restore.py`（含 `note_chunks` 非空） |
| 写入中强杀后库可打开 | `tools/verify_wal_crash.py`（含双开最终值属于某一方） |
| 升级后的退路 | `tools/verify_upgrade_rollback.py`（升级前快照放回可再打开） |

**注意**：`verify_macos_acceptance.sh` 的"有真实数据就拒绝"护栏原先只看 `notes`，
本机 `notes=0` 但有 `materials=3`、`cards=2`，会被误判成空库放行——**已修为数三张表**。

### 6. 真实依赖 —— 1/3 已验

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
| 版本号随 `package.json` | 已验（当前 `0.9.0-rc2`；rc3 待改） |
| 待发布说明三段（未签名 / 校验 / 回滚） | 已验（`check_release_notes_sections.py`，4 条反向测试） |
| SHA256SUMS 生成与校验 | 已验（`check_release_assembly.py`） |
| 回滚说明 | **已按实测改写**：装回旧版打不开新库，真正可用的是升级前快照 |
| **tag 触发的真发布全绿** | **未验**：只在真 tag 上跑，本轮未触发 |
| **发布后核验那一步** | **未演练过**（详见下） |

**关于"手动 dispatch 能不能演练上传与核验"——不能**（2026-12-09 核对）：
`release` job 的条件是 `refs/tags/workbench-v* || inputs.tag != ''`，所以填 `tag` 能跑"组装"，
但**上传到 Release** 与**发布后核验**这两步各自还带 `if: startsWith(github.ref, 'refs/tags/workbench-v')`，
在手动 dispatch 下会被跳过。也就是说 `tools/verify_release_provenance.py --require` 那一步
**至今没有任何一次执行记录**，它只能在真发布时第一次跑。

风险是真实的：如果这一步有 bug（`GH_TOKEN` 权限不足、attestation 写入有传播延迟导致刚发布时查不到），
失败会发生在**上传之后**——Release 已经公开，但核对红。缓解方式只有两条：
- 真发布前把这一步当作"可能失败"来预期，别假设它会自动通过；
- 或者先发一个**预发布 tag**（比如 `workbench-v0.9.0-rc3`）把它跑通，再发正式版。
这两条都需要所有者授权打 tag，所以我停在这里。
| 打 tag | **需用户授权**（会产公开 Release 与 provenance） |

## 建议门槛（不阻塞，但要记录结论）

- 基线数字：DMG 13.4 MB、physical footprint 37 MB 已知；**`ps -o rss` 73 MB 复现不出来**
  （同一产物实测 118 MB），已记入待发布草稿并说明两个口径不要混用。
- WebView 可访问性：AX 树只暴露 `AXApplication`，读不到 `AXWindow`/`AXWebArea`——
  结论是「列为已知限制」，需真人 VoiceOver 走查确认。
- 冷启动到「窗口出现」：需窗口级 AX，本会话拿不到，以原记录 775 ms 为准。

## 结论

**能自动验的，除 IMAP 外都已验过并有可复跑入口**（18 个工具，索引见
[MACOS_ACCEPTANCE_INDEX](MACOS_ACCEPTANCE_INDEX.md)）。
剩下四件都需要用户参与：真实 IMAP 账号、E3 真人 6 项、打 tag 的真发布、以及合并 350 个提交到 main。
