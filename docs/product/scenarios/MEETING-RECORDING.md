# 场景分析：会议录音 → 转写 → 纪要（同一篇笔记，两端可同步）

> 状态：**需求场景综合分析与可行性结论（2026-12-16 落档）**。未排期、未实现，不改变既有能力编号与现状等级；
> 由项目所有者提出并确认「手机端和 PC 端都能实现、且能同步」的目标。本文用于后续拆任务、评审与验收引用。
> 相关：[产品重规划](../README.md)、[能力目录](../CAPABILITIES.md)、[交付路线](../DELIVERY_ROADMAP.md)、[界面与交互方案](../UI_SPEC.md)。

## 1. 场景与目标

- 日常工作常有会议需要录音记录，录音时长一般 **3 小时以内**。
- 语音转文字至少支持**中英文**，并对**汉语方言与口音**有较准确的识别。
- 录音完成文字自动转换完成，并**按需生成会议纪要**（3 种形态/模板待定义：音频、语音转文字、会议纪要）。
- 音频、转写、会议纪要放在**同一篇笔记**内。
- 会议中的**照片、文档、拍的照片、录音**也放进笔记，并可**一起生成会议纪要**。
- 生成后还能对整篇笔记或**任意位置**用 AI 分析或补充情况。
- 笔记内容的**导出、分享**灵活且快速。
- 云端保存时对**安全性与隐私性**有要求。
- **PC 端与手机端都要能实现，并且能同步。**

参考体验：千问 / 豆包的录音纪要，以及 OPPO 手机（ColorOS 17+）便签与笔记软件的录音；本仓库当前只有 macOS 桌面与 Android 两套。

## 2. 现状对照（2026-12-16 代码核对）

| 场景要求 | PC（`apps/workbench` + Go 壳） | Android（`apps/android`） |
| --- | --- | --- |
| 录音采集 | 有：`MediaRecorder` 采集 webm/mp4/ogg；先存音频再转写（`apps/workbench/src/ui/workspace/NotePads.tsx`、`apps/workbench/src/ui/workspace/Workspace.tsx`） | **没有**：`apps/android/app/src/main/AndroidManifest.xml` 无 `RECORD_AUDIO`；代码中未找到 `AudioRecord` / `MediaRecorder` / 转写实现 |
| 长录音容量 | 音频单文件上限 64 MiB（`apps/workbench-go/internal/media/media.go`）——64 kbps 约 2.3 小时、128 kbps 约 1.2 小时；无分段/断点续录 | 未实现 |
| 本地转写 | `whisper-cli` + 模型 tiny/base/small，`-l auto`（`apps/workbench-go/internal/asr/asr.go`、`apps/workbench-go/internal/asr/convert.go`）；`ReadWAVMonoF32` 整段读入内存（`apps/workbench-go/internal/asr/asr.go`）；无时间戳、无说话人分离 | 未实现 |
| 转写结果落库 | 写回音频素材的元数据与正文（`apps/workbench-go/internal/library/recording_transcript.go`、`apps/workbench-go/internal/library/import_audio.go`）；录音本身是**收件箱素材**，不是笔记 | 未实现 |
| 同一篇笔记内混合内容 | 笔记正文可引用库内附件：`media/audio` / `image` / `document`（pdf/docx/pptx）/ `ink`（`apps/workbench/src/domain/attachmentKind.ts`、`apps/workbench/src/ui/workspace/MarkdownRenderer.tsx`）；图片与文档上限见 `apps/workbench-go/internal/media/media.go`；有图片 OCR 服务（`apps/workbench-go/ocr_service.go`） | `NoteDetailScreen.kt` 目前只有标题 + Markdown 正文，无附件渲染/插入（`apps/android/shared-ui/src/commonMain/kotlin/com/knowflick/app/ui/NoteDetailScreen.kt`） |
| 会议纪要生成 | **没有**会议纪要模型/模板/生成流程；有 `apps/workbench-go/chat_service.go` 可调用户配置的 OpenAI 兼容端点，可用于按模板生成——但需要新建编排与数据落点 | 未实现 |
| 任意位置 AI 分析/补充 | 有知识问答（范围选择、引用回原文，`apps/workbench/src/ui/BrainViews.tsx`）与笔记选区概念，但选区目前只服务 Markdown 编辑/查找/插图；**没有「选中一段 → AI 分析/补充并写回该位置」** | 未实现 |
| 导出/分享 | 笔记导出 Markdown、合集、`.kfbackup`（含附件）；无 HTML/PDF/DOCX 导出、无系统分享面板；单导 Markdown 不带音视频（`apps/workbench/src/domain/markdownExport.ts`、`apps/workbench/src/ui/workspace/NotesView.tsx`） | 未核对 |
| 笔记编辑与存储 | 完整：标题/正文/修订/自动保存/回收站/附件引用（`apps/workbench-go/internal/library/schema.go`） | 已有笔记工作区与存储：`apps/android/shared-ui/src/commonMain/kotlin/com/knowflick/app/ui/NoteWorkspaceScreen.kt`、`apps/android/shared-ui/src/commonMain/kotlin/com/knowflick/app/ui/NoteSyncPanel.kt`、`apps/android/shared-data/src/jvmAndAndroidMain/kotlin/com/knowflick/app/data/NoteStorage.kt` |
| 同步 | `apps/workbench-go/internal/library/sync_engine.go`：WebDAV / S3 预签名分片、冲突与墓碑；用户设置口令时 `apps/workbench-go/sync_service.go` 走 E2EE 封包。**分片只覆盖 notes/materials 记录（含 `media_path` 元数据），音频/图片等媒体字节未见纳入同步** | `apps/android/shared-data/src/jvmAndAndroidMain/kotlin/com/knowflick/app/data/SyncEngine.kt` 与桌面同一套分片协议（有 parity 测试）；**未见 Android 侧 E2EE 对等实现**；媒体字节同步同样缺失 |
| 平台范围 | 当前只发布 macOS arm64；Windows/Linux 与 Android 一律暂缓（`docs/adr/0044-macos-only-for-now.md`） | 代码保留、暂缓推进；本文目标意味着需要恢复 Android 路线决策 |

补充事实：`docs/NOTES_HANDWRITING_VOICE.md` 自述「录音→保存→转写只在浏览器与 Go 单测层面验证过，未在真机按下录音键做端到端验收」。

## 3. 硬缺口

1. **长音频链路**：64 MiB 上限、整段读入内存、无分段转写/时间戳；3 小时真实录音会超限或内存峰值过大。
2. **转写质量**：只有 whisper small 及以下、无方言/口音专门优化、无说话人分离；「较准确」需要评测集与可测指标，并可能需要更大模型或用户自配云端 ASR。
3. **会议笔记结构**：没有「音频 + 转写 + 纪要 + 附件」同一篇笔记的模型与模板；转写与纪要是派生数据，需要版本与来源锚点。
4. **纪要与选区 AI**：没有会议纪要模板/生成编排，也没有「任意位置 AI 分析/补充」的选区锚点、插入方式与撤销。
5. **导出/分享**：缺「笔记包」打包导出（Markdown + 全部媒体）与系统分享；分享链接需要服务端，与本地优先路径冲突，应单列可选模块。
6. **两端同步**：媒体字节通道、Android 侧 E2EE 对等实现、Android 录音/附件 UI、离线队列与冲突规则；以及 ADR-0044 的平台范围决策。

## 4. 建议数据模型（会议笔记）

- **note**：已有 `notes` / `note_revisions` 记录（id、标题、正文、修订、回收站等）。
- **附件**：音频原件（唯一一份，`media/audio/...`）、会议照片（`media/image/...`）、文档（`media/document/...`）；正文通过既有附件引用嵌入。
- **转写（派生）**：分段 `{start_ms, end_ms, text, lang?, speaker?}`；记录模型/版本/生成时间，可重转写；**原件与派生分离**，换模型或重切片不丢原件。
- **纪要（派生）**：`{template, markdown, model, generated_at, based_on}`，基于转写修订/内容哈希；可编辑、可重生成；纪要中引用锚定到转写时间段或附件。
- **冲突策略**：录音按追加分片保存，避免整文件冲突；转写/纪要冲突保留双版本或生成冲突副本；与现有同步语义一致。

## 5. 两端分工与同步

- **推荐分工：哪里录都行，哪里有能力就在哪里算。**
  - 手机负责「录 + 拍照 + 同步音频」：Android 需 `RECORD_AUDIO`、前台服务与通知、处理厂商后台限制（如 ColorOS）与电耗；3 小时录音可用 AAC/Opus 约 64–96 kbps 编码（约 80–130 MB）。
  - 转写与纪要可由桌面或用户自配云端 ASR 完成，结果同步回手机——手机端不必先在本地跑 3 小时 Whisper。
- **同步扩展**：在现有 notes/materials 分片协议之上增加媒体字节通道（按 SHA-256 内容寻址、分块、断点续传、去重、manifest 引用）；Android 补 E2EE 对等实现；离线队列与冲突处理。
- **云端边界**：保持「用户自选 WebDAV / S3 兼容 + E2EE，不做我方托管云订阅」；音频属于敏感大文件，云端只应有密文。

## 6. 建议路线（D0–D4，未排期）

| 阶段 | 交付 | 退出条件 |
| --- | --- | --- |
| D0 契约 | 会议笔记数据模型、媒体同步协议、两端 E2EE 对齐方案 | 两端 schema 与同步协议冻结，有 parity 测试 |
| D1 桌面闭环 | 长录音分段/转写时间戳、3 种纪要模板、附件入笔记并一起生成纪要、笔记包导出 | 3 小时真实录音端到端通过；真机录音验收 |
| D2 手机闭环 | Android 录音前台服务与权限、附件渲染/播放、同步客户端扩媒体通道 + E2EE、离线队列 | 手机录 3 小时 → 同步 → 桌面出转写/纪要 → 同步回手机，内容与附件一致 |
| D3 两端 AI 与分享 | 手机端转写/纪要接入（本机或用户云端 ASR）、选区 AI 分析/补充、灵活导出/分享 | 同一篇会议笔记两端可编辑、可看转写与纪要；冲突不丢数据 |
| D4 质量验收 | 方言/口音评测集、大文件弱网/断点/恢复、数据出口核查 | 未验证前不宣称「方言准确」「云端安全」 |

## 7. 待所有者拍板

1. 是否现在恢复 Android 路线（修订 ADR-0044）？PC 先只保 macOS，还是同时恢复 Windows/Linux？
2. 转写放在哪：手机本地模型、用户自配云端 ASR，还是「手机录 → 桌面转写」分工优先？
3. 会议纪要的 3 种模板具体定义；是否必须逐句时间戳与说话人标注？
4. 同步后端继续走用户自选 WebDAV/S3 + E2EE、不做托管云，确认不变？
5. 分享是否只要「导出笔记包 + 系统分享」，分享链接作为后续可选模块？

## 8. 能力归属（不改编号）

- 语音/会议/媒体：A04、A05、A08、A10、B06、B07、B23、B26
- 笔记与引用：B01、B02、B04、B12、B20、C03
- 应用与模板：D01、D07、D08
- 本地 AI 与外部工具：E05、E06、E07
- 平台：F01、F02
- 同步备份：K01、K03、K04、K06
- 隐私与质量：L01、L05、L08、L10、N01、N03、N05

> 若确认纳入路线，再同步更新 [能力目录](../CAPABILITIES.md) 的阶段标记与 [交付路线](../DELIVERY_ROADMAP.md) 的批次顺序。
