# 文档索引（先读这一页）

`docs/` 下有 78 篇根级文档、44 篇 ADR、19 篇产品文档。它们**不是同一种东西**：
有的是「此刻还在生效的口径」，有的是「某个时点的快照」，有的是「已经失效的历史方案」。
不分类的话，读者会把一份 2026-09 的 Swift 基线当现行实现去按它改代码——这正是 P2-10 登记的那个缺口。

## 一、现役口径（引用时必须仍然成立）

这 10 篇由守卫 `tools/check_doc_consistency.py` 的 `CURRENT_STATE_DOCS` 逐个核对，
引用的仓库路径由 `tools/check_doc_paths.py` 验证真实存在：

| 文档 | 管什么 |
| --- | --- |
| [../README.md](../README.md) | 仓库入口、构建命令 |
| [../AGENTS.md](../AGENTS.md) | agent 工作手册（平台分工、验证命令、已知陷阱） |
| [MULTI_PLATFORM.md](MULTI_PLATFORM.md) | 多端协作规范、分支/提交/tag 规则、发版流程 |
| [UI_CONSOLIDATION.md](UI_CONSOLIDATION.md) | 界面收敛口径 |
| [FIRST_VERSION_ACCEPTANCE.md](FIRST_VERSION_ACCEPTANCE.md) | 第一版验收项 |
| [DATA_EGRESS.md](DATA_EGRESS.md) | 数据出口（导出/备份/网络）边界 |
| [WINDOWS_ONBOARDING.md](WINDOWS_ONBOARDING.md) | 双机环境事实（装什么、怎么起） |
| [product/CAPABILITIES.md](product/CAPABILITIES.md) | 能力清单 |
| [product/UNIFIED_CAPABILITY_MAP.md](product/UNIFIED_CAPABILITY_MAP.md) | 统一能力图谱 |
| [product/FEATURE_POINTS.md](product/FEATURE_POINTS.md) | 功能点与证据等级 |

**另有若干篇虽不在守卫名单、但仍是现行口径**（读的时候以代码为准，它们描述**设计意图与契约**）：

`../CONTEXT.md`（领域语言）、`MACOS_ACCEPTANCE_INDEX.md`（**哪些验收能自己跑、哪些要外部条件**，见该页第一节）、
`adr/*`（决策记录，见第三节）、`product/` 下的规划与路线
（`product/README.md`、`GA_PLAN.md`、`SYSTEM_DESIGN.md`、`UI_SPEC.md`、`DELIVERY_ROADMAP.md`、
`POST_MIGRATION_CHARTER.md`、`EVIDENCE_HYGIENE.md`、`LOCAL_DATA_AND_AI.md`、`MCP_SCOPED_ACCESS_DESIGN.md`、
`BACKUP_COMPLETENESS_PLAN.md`、`ACCEPTANCE_RUN.md`、`PROJECT_REVIEW_2026-12-03.md` 与 `R1..R4_PROGRESS.md`）。

根级的**规范/契约**类（设计意图仍在用，但细节以代码为准）：
`DATA_MODEL_SECOND_BRAIN.md`、`NOTES_MODEL.md`、`SYNC_PROTOCOL.md`、`PLUGIN_SPECIFICATION.md`、
`MCP_INTEGRATION.md`、`PRIVACY.md`、`DATA_EGRESS.md`（也在守卫名单）、`I18N_GLOSSARY.md`、
`EMAIL_INTEGRATION.md`、`NOTES_HANDWRITING_VOICE.md`、`SOURCE_INSIGHTS.md`、`LEARNING_WORKSPACE.md`、
`ROADMAP_M1_TO_M4.md`、`INSTALL_UNSIGNED.md`。

## 二、历史快照（**不要按它改代码**，只当事实记录读）

这些文档写的是「某个时点的事实」，其中引用的文件、行数、测试数、甚至技术栈**可能已经不是现在的样子**。
它们按仓规「历史文档不改写」保留原文，这里是唯一的分类来源。

- **Swift / `apps/mac` 时代**（该端已于 2026-10-13 整体删除，见 ADR-0042）：
  `MAC_RELEASE_0.1.0` `MAC_RELEASE_0.2.0` `MAC_RELEASE_4.2.0` `MAC_RELEASE_4.3.0` `MAC_RELEASE_4.4.0`
  `MAC_RELEASE_4.4.1` `MAC_RELEASE_4.4.2` `MAC_RELEASE_4.4.3` `MAC_RELEASE_4.4.4` `MAC_RELEASE_4.5.0` `MAC_RELEASE_4.6.0`
  `MAC_CONVERGENCE` `MAC_TOOLCHAIN_2026-09-27` `MAC_OPTIMIZATION_2026-09-09` `MAC_INTERACTION_SIMPLIFICATION`
- **Rust / Tauri 壳时代**（已整体删除，见 ADR-0042）：`SMOOTHNESS`（正文有免责声明，但仍有 `src-tauri/src/error_text.rs` 这类「改法」段落，**当历史读**）
- **旧基线审计**（写的是当时的规模与结论）：`FULL_SWEEP_2026-09-11` `PROJECT_ANALYSIS` `PROJECT_HEALTH_2026-09-22` `PROJECT_REVALIDATION_2026-09-09` `STATUS_2026-09-14` `OPTIMIZATION_PLAN_2026-10` `OPTIMIZATION_ROUNDS` `DEEP_REFINEMENT` `KNOWLEDGE_SYSTEM_ROADMAP_2026-09` `CLIP_INGEST_DESIGN_2026-10` `FEATURE_COMPLETION_TRACKER_2026-10-19` `PRODUCT_REDIRECT_2026-10-18` `TECH_SELECTION_MEMORY_2026-10`
- **界面改版轮次**：`UI_DESIGN_SPEC_2026-10-19` `UI_REDESIGN_RESULT_2026-10-19` `UI_REFINEMENT` `UI_TASTE_USABILITY_2026-10-20` `WORKSPACE_UI_REPAIR_2026-10-19`
- **验证轮次报告**：`WORKBENCH_VALIDATION_ROUND56` `WORKBENCH_VALIDATION_ROUND57` `WORKBENCH_VALIDATION_ROUND58` `WORKBENCH_CI_VALIDATION_2026-10-20`
  ——这三份是 2026-10 的旧轮次，正文里的「41 套件 / 195 项 / Rust 40 项」属 Rust 时代史实。
  **当前门禁轮次与结论以 `EVIDENCE_E1_E2_LOCAL_2026-12-05` 的轮次表为准**（每行都有 run ID 与提交号，由 `tools/check_evidence_runs.py` 核过）。
- **跨会话交接快照**：`HANDOFF_2026-12-02`（记录当时进度与待办；当前进度以 `product/PROJECT_REVIEW_2026-12-03.md` 为准）
- **Android 端**（ADR-0044 后暂缓推进，代码保留）：
  `ADN` 前缀而非本文写法——实际文件名是 `ANDROID_RELEASE_0.8.0` 到 `ANDROID_RELEASE_0.10.3` 共 **17 篇**
  （0.8.0–0.8.9、0.9.0、0.9.1、0.10.0–0.10.3），另有 `ANDROID_FIREBASE_TESTLAB`
- **发布记录（已发布，**冻结不可改**）**：`workbench_RELEASE_0.1.0` `workbench_RELEASE_0.9.0-rc1` `workbench_RELEASE_0.9.0-rc2`。
  已发布说明只许追加、不许删改旧行；新事实写进 `workbench_RELEASE_0.9.0-rc3-DRAFT`（草稿，未发布）。

## 三、ADR 是决策记录，不是现状

`docs/adr/` 的 44 篇记录「当时为什么这么定」，**被取代的 ADR 不删**（那是历史）。
当前活计划：**ADR-0002**（桌面=Web+Go 壳、安卓独立）、**ADR-0044**（当前只做 macOS arm64）。
ADR-0001（三平台共用 Compose）与 ADR-0042（删 Rust 壳）都是已落地的历史决策，读它们是为理解来路。

## 四、怎么判断一篇文档的有效性

1. 先看它在上面哪一节——不在「现役」里的，默认按历史读；
2. 再看正文有没有自述时效（`> 快照基线声明`、`> 最后核对：…`）；
3. 最后**以代码与门禁输出为准**：文档说某能力「未开始」而 `tools/check_capability_reality.py` 通过，说明实现与用例都在，图是旧的。

> 新增根级文档时：若它是「现状口径」，加进 `CURRENT_STATE_DOCS`（守卫会替你盯着路径漂移）；
> 若它是「某时点快照」，在本文对应的分节里登记一行，并在文首写清基线日期。
