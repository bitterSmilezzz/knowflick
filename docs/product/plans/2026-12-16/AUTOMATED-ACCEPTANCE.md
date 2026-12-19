# 自动化验收清单（无人值守）

> 所有者 2026-12-17 委托：需要人工验证的外部条件尽量改为本地可复跑的自动测试；真实凭据/真机仅作可选补充。
> 所有命令在仓库根执行，不依赖真实外部账号或设备。

## 1. 一键/分组命令

| 范围 | 命令 | 说明 |
| --- | --- | --- |
| 全量静态/单测门禁（Web） | `./tools/verify_workbench.sh web` | 前端单测+覆盖率+tsc+ESLint+全部静态守卫 |
| 全量 Go 门禁 | `./tools/verify_workbench.sh go` | go vet/build/test/race、Wails bindings、包体预算、懒加载守卫 |
| 四场景本地闭环 | `cd apps/workbench-go && go test ./internal/library -run TestFourScenarioAutomatedAcceptance -v` | httptest 模拟 OpenAI 兼容端点与 RSS 源，跑通会议纪要/选区 AI、权威候选确认导入、信息流过滤→收藏→提升碎片、同步 v2 往返 |
| 同步 v2/媒体 blob/加密/故障注入 | `cd apps/workbench-go && go test ./internal/library -run 'TestSyncV2|TestRunSyncV2' -v` | 真实本地 WebDAV httptest、批量打包、断点续传、断网重试幂等、ShardSealer 加密 |
| 同步契约一键回归 | `./tools/verify_sync_contracts.sh` | syncbatch 批量/媒体 blob 契约 + WebDAV 往返/加密/转写分段同步测试 |
| AI 引用依据评测夹具 | `./tools/verify_ai_grounding.sh` | 导师回答引用必须匹配实际资料，编造引用阻断落产物（本地可复跑） |
| X API 连接器夹具 | `cd apps/workbench-go && go test ./internal/feeds -v` | 分页/增量/限流/错误分类/令牌不泄漏（官方响应夹具，无需真实 token） |
| 媒体存储原子性故障注入 | `cd apps/workbench-go && go test ./internal/blobstore -v` | 临时路径不可写/目标被占导致 rename 失败/元数据写入失败时不留孤儿文件与元数据；元数据存在但文件缺失时补写自愈且不改创建时间 |
| 磁盘满故障注入 | `cd apps/workbench-go && go test ./internal/library -run TestSQLiteFullKeepsLibraryConsistent -v && go test ./internal/archive -run TestWriteSystemBackupV4PropagatesDiskFull -v` | SQLite `max_page_count` 注入 SQLITE_FULL：写入失败后 quick_check ok、已有笔记保留、解除上限可写；备份写入器 ENOSPC 错误传播 |
| 写入强杀崩溃恢复 | `cd apps/workbench-go && go test ./internal/library -run TestSQLiteCrashRecoveryKeepsCommittedWrite -v` | 子进程写大笔记中途被强杀：重开 quick_check ok、已提交记录完整无半截、种子笔记保留 |
| 数据库文件损坏检出与备份恢复 | `cd apps/workbench-go && go test ./internal/library -run TestCorruptedDatabaseFileIsDetectedAndRecoverableFromBackup -v` | 截断/中间页清零/页头写垃圾三种损坏都被检出，损坏前备份可恢复全部笔记，篡改备份被拒绝 |
| 故障注入一键回归（WP-11） | `./tools/verify_fault_injection.sh` | 聚合媒体存储写失败、SQLite 磁盘满与写入强杀恢复、数据库文件损坏检出与备份恢复、备份 ENOSPC、同步 v2 断网重试测试 |
| 3h 音频分片转码实测 | 见 `POC-RESULTS.md` P-03：`KF_POC_MEDIA_DIR=<生成的源目录> go test ./internal/mediapipe -run TestPocMedia -v` | ffmpeg 合成 3h 音频→18 片→ffprobe 校验总时长；不依赖真实麦克风 |
| 10 万切片×1536 维向量基准 | `KF_POC_VECTOR=1 go test ./internal/vectorindex -run TestPocVectorIndex100k1536 -v` | 建索引耗时/查询 p95（断言 ≤300ms）/召回@10（断言 ≥0.9） |
| 1 万笔记×10 万切片 FTS 基准 | `KF_POC_FTS=1 go test ./internal/library -run TestPocFullTextSearch10kNotes100kChunks -v` | 笔记搜索与分块搜索 p95（目标 ≤300ms） |
| 全尺寸基准一键入口 | `KF_FULL_BENCH=1 ./tools/run_benchmarks.sh` | 数据层基准 + FTS 与向量全尺寸场景 + 文本哈希嵌入分布校准（断言 NFR-PERF-04/05 阈值） |
| 浏览器 19 套冒烟 | `./tools/verify_workbench.sh`（本机 all 分片）或单独启动 Vite 后逐一运行 `tools/*_smoke.mjs` | 真实浏览器交互（Playwright/agent-browser 本机） |
| 无障碍逐路由自动审计 | 启动 Vite 后运行 `node tools/taste_usability_gate.mjs`（内含 `tools/a11y_audit.js`） | 逐条侧栏路由检查可访问名称/表单标签/图片 alt/重复 id/正 tabindex/aria-hidden 可聚焦/role=button 可键盘聚焦；覆盖 26 条路由；另用浏览器媒体模拟验证「跟随系统外观（浅/深）」与 `prefers-reduced-motion` 下交互控件无过渡/动画 |
| macOS arm64 安装包自动构建 | `./tools/package_workbench_go.sh --out .scratch/release-auto` + `hdiutil verify <dmg>` | 自动构建 DMG（ad-hoc 签名+codesign 校验）、校验 DMG 校验和；产物 14 MB |

## 2. 四个场景的自动覆盖对应

| 场景 | 自动验收证据 |
| --- | --- |
| 会议录音/转写/纪要/选区 AI | `TestFourScenarioAutomatedAcceptance`（段落→纪要→选区）、`internal/asr` 假 whisper CLI 分段、`internal/meeting` 模板/提示词/附件聚合、`meeting_export_test` 会议包导出、`mediapipe` 3h 分片转码 PoC |
| 浏览碎片 | `TestFourScenarioAutomatedAcceptance`（收藏提升碎片）、`capture_fragment_test`、`fragments` URL/状态测试、前端碎片收件箱/虚拟列表测试 |
| 学习备考 | `TestFourScenarioAutomatedAcceptance`（权威候选→确认导入）、`learning` 计划/就绪度/进度测试、`questions` 模考/错题本测试、前端备考/练习页测试 |
| 新闻信息流 | `TestFourScenarioAutomatedAcceptance`（本地 RSS→过滤→收藏→提升）、`feeds` RSS/Atom/X 夹具/摘要/保留清理测试、前端信息流页测试 |
| 跨端同步 | `sync_v2_test`/`sync_v2_failure_test`/`sync_v2_service_test`（WebDAV 往返、加密、断网重试）、`TestFourScenarioAutomatedAcceptance`（新实体同步） |

## 3. 仍为可选的「真实条件」验收（无凭据/设备不阻塞自动化门禁）

- 真实 X API token、真实模型服务、真实 WebDAV/S3 账号：用本地 httptest/fixture 等价测试替代；有凭据时可手工跑对应设置页并观察状态。
- 真实麦克风 3h 录音与真机安装：以合成 3h 音频 + 浏览器/Go 测试 + macOS 构建脚本替代；发布前在真机补一次冒烟并记录。
- Android 原生能力（D-01 已批准分阶段恢复）：契约 parity、练习界面/持久化、原生会议录音屏与录音系统分享、录音转写接入（OpenAI 兼容 `/audio/transcriptions`，MockWebServer 夹具测试）、同步 v2 批量推送/拉取与同步 E2EE（与 Go 同容器格式，跨端夹具 `go test ./internal/e2ee -run TestDecryptAndroidE2EEVector`）已落地，并通过本机 SDK 的 `:app:assembleDebug`、`:app:testDebugUnitTest` 与共享模块 JVM 测试；真机麦克风录音/真实转写端点与 Sharesheet 仍建议发布前手动补一次冒烟，本地存储 SQLite 化、学习/信息流分阶段交互（只读缓存/筛选/详情/本地练习/保存为本地笔记）与录音前台服务已落；真机 3h 录音/系统中断验收、截图捕获与真实转写端点仍建议发布前真机补一次。
