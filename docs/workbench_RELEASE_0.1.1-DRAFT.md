# KnowFlick Workbench 0.1.1（草稿）

> **Status: not released.** 这是回归 `0.1.x` 版本序列后的下一个发布草稿；正式发版前需补齐未签名说明、校验方法与回滚步骤并移除草稿标记。
>
> **未签名说明**：当前构建为 ad-hoc 签名的测试包，未经 Apple 公证；首次打开需手动放行，步骤见[安装和校验指南](INSTALL_UNSIGNED.md)。
>
> **校验方法**：正式发布后核对 Release 附带的 `SHA256SUMS.txt`（`shasum -a 256 -c SHA256SUMS.txt`），并可用 `gh attestation verify <安装包路径> --repo bitterSmilezzz/knowflick` 核对构建来源。
>
> **回滚**：若旧版应用遇到更高版本的资料库结构，升级前会自动保留 `store/backups/pre-upgrade-<时间戳>.db` 快照。回滚步骤见[安装指南的回滚一节](INSTALL_UNSIGNED.md#回滚)。

## 版本序列说明

- 自本版本起，桌面 Workbench 回归 `0.1.x` 序列，接续已发布的 `workbench-v0.1.0`。
- GitHub 上先前的 4 个 `0.9.0-rc1`～`rc4` 预发布与对应 tag 已按项目所有者要求移除；历史文档与 git 提交记录仍保留在仓库中供溯源。

## 主要变化（相对于 workbench-v0.1.0）

- 完整工作台底座：笔记（块引用、修订历史、表格公式、双向链接）、知识库、多端同步 v2 与通道加密（Argon2id v2 + AES-256-GCM）、SQLite 任务队列与媒体存储、混合语义检索、MCP 外部代理接入。
- 四个场景：会议录音与分片转写、浏览碎片收件箱、学习备考（目标/大纲/题库/模考/计划）、新闻信息流（RSS/Atom/X 官方 API 只读连接器）。
- 视觉与交互迭代：Clear Ground 设计令牌与 Lucide 图标集、场景页表单简化与微动效、修复 `notes.css` 花括号损坏及无边框标题特异性冲突、重排新建笔记与设置页右侧排版、修复块引用悬停预览顶移「回原件」按钮问题。
- 依赖安全修复：`vite 6.4.6`、`semver 6.3.2`（`npm audit` 0 漏洞）；ASR 模型目录与 Go 后端对齐并增加 `tiny` 中文精度提示。

## 当前发布门槛（尚未满足）

- macOS 5 项真机人工验收（系统通知横幅、`⌥Space` 唤起、Finder 拖入、VoiceOver 朗读、标点排印）。
- 真实外部服务实测（公网 IMAP、Nextcloud/S3 WebDAV、X API v2、中文 `small`/`medium` 会议 ASR 与 3 小时实体录音）。
- Apple Developer ID 签名与公证、图标母版与 42 张底图授权确认、E2EE 外部密码学审阅。
