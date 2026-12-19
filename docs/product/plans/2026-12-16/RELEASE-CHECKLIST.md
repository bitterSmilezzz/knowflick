# 发布验收清单（WP-12）

> 用途：发版前的自动化门禁、可选真实验收与回滚准备。
> **进展（2026-12-19）**：Workbench `0.9.0-rc4` **已作为 prerelease 发布**——tag `workbench-v0.9.0-rc4`
> （提交 `3f63cf7f`）→ release workflow run `50433182413` success（DMG 打包 + 组装上传 + 发布后 provenance 核对）→
> 附件 `KnowFlick-Workbench-0.9.0-rc4-macos-arm64.dmg`（14,406,653 字节）与 `SHA256SUMS.txt`；
> 版本号/CHANGELOG/正式说明（`docs/workbench_RELEASE_0.9.0-rc4.md`）与工作流路径登记均在仓库内。
> 本清单只汇总已有自动证据与剩余人工/外部条件，不替代 `docs/MULTI_PLATFORM.md` 的发版流程。

## 1. 自动门禁（本地与 CI 均可复跑）

| 范围 | 命令 / 工作流 | 当前证据 |
| --- | --- | --- |
| Workbench 前端 + Go | `./tools/verify_workbench.sh web` / `go`；CI `workbench.yml` | 前端单测/覆盖率/tsc/ESLint/静态守卫；Go vet/build/test/race、回环对拍、包体预算与懒加载守卫 |
| 浏览器冒烟（19 套）与无障碍审计 | `tools/run_all_smokes.sh`（需 Vite + agent-browser）；`node tools/taste_usability_gate.mjs` | 19 套通过；taste gate 含逐路由无障碍审计 26 条路由 |
| 四场景本地自动验收 | `cd apps/workbench-go && go test ./internal/library -run TestFourScenarioAutomatedAcceptance -v` | 会议/学习/信息流/同步 v2 本地夹具闭环 |
| 故障注入一键回归 | `./tools/verify_fault_injection.sh` | 媒体存储写失败/孤儿清理、SQLite `SQLITE_FULL`、写入强杀恢复、数据库文件损坏检出与备份恢复、备份 ENOSPC、同步 v2 断网重试 |
| 全尺寸基准 | `KF_FULL_BENCH=1 ./tools/run_benchmarks.sh` | FTS 1 万笔记/10 万切片 p95 37ms/20.6ms；向量 10 万×1536 建索引 46.76s、p95 18.13ms、召回 1.000 |
| Android 共享逻辑与装配层 | `JAVA_HOME=<JDK17> ANDROID_HOME=<SDK> ./gradlew :app:assembleDebug :app:testDebugUnitTest :domain:jvmTest :shared-data:jvmTest :shared-ui:jvmTest :desktop:test` | 共享 Kotlin 514 项通过；`:app:assembleDebug` / `:app:testDebugUnitTest` 通过（CI `android.yml`） |
| 同步 E2EE 跨端夹具 | `cd apps/workbench-go && go test ./internal/e2ee -run TestDecryptAndroidE2EEVector -v` | Go 解 Kotlin 密文；Kotlin `SyncE2eeTest` 解 Go/legacy 密文 |
| macOS arm64 安装包 | `./tools/package_workbench_go.sh --out .scratch/release-auto && hdiutil verify <dmg>` | 本地自动构建 DMG（ad-hoc 签名），`hdiutil verify` VALID，产物不入库 |
| 文档守卫 | 文档一致性 workflow / `check_doc_*` | 路径/文案/ADR 状态/门禁对账等均通过 |

## 2. 仍为可选的真实条件验收（不阻塞自动化门禁，发布前需人工确认）

- **真实外部凭据**：X API Bearer Token、真实模型服务（OpenAI 兼容端点/音频转写）、真实 WebDAV/S3 账号；现有验证使用本地 httptest 夹具，凭据不落配置/导出/日志。 AI 引用依据已有本地评测夹具（`tools/verify_ai_grounding.sh`），真实模型输出质量评测集仍可选。
- **真实设备录音**：Android 真机麦克风开始/暂停/继续/停止、长录音与 Sharesheet 分享、真实端点转写；macOS 真机 3h 会议录音。
- **整机断电 / 文件系统损坏**：已有 SQLite 写入进程强杀（WAL + SIGKILL/`Process.Kill`）恢复注入、数据库文件损坏（截断/中间页清零/页头写垃圾）检出与备份恢复注入、双开、回滚探针与 SQLite `SQLITE_FULL`/备份 ENOSPC 注入；物理掉电与真实文件系统损坏仍需 VM 快照或可断电介质级验收。
- **Beta 安装与手感**：macOS arm64 DMG 首次打开放行（[安装指南](../../../INSTALL_UNSIGNED.md)）、Android 真机安装包与升级路径冒烟。
- **版本与发布**：`0.9.0-rc4` 候选的版本号、CHANGELOG、`docs/workbench_RELEASE_0.9.0-rc4.md` 与工作流发布说明路径已就绪并过守卫（`check_version_sync` / `check_changelog_entry` / `check_release_note_is_final --require-sections` / `check_release_matrix`）；tag（`workbench-v0.9.0-rc4`）与 Release 附件、签名/公证按 `docs/MULTI_PLATFORM.md` §提交与发布 执行，签名公证仍为未验项。

## 3. 回滚准备

- 资料库升级前自动保留 `store/backups/pre-upgrade-<时间戳>.db` 快照（最多 5 份）；恢复前需完全退出所有使用资料库的进程，并同时保留主库与 WAL/SHM 文件。
- 同步回退点：笔记页同步面板提供同步前回退点（本机状态快照）。
- Android 同步 E2EE：关闭通道加密仅在设置页删除本机口令；远端已加密分片仍按旧口令保存，切换口令前需确认各端已同步完成。

## 4. 关联证据

- [目标完成度审计](GOAL-COMPLETION-AUDIT.md)
- [实现状态](IMPLEMENTATION-STATUS.md)
- [PoC 与基准实测](POC-RESULTS.md)
- [自动化验收清单](AUTOMATED-ACCEPTANCE.md)
