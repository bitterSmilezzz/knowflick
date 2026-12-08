# KnowFlick Workbench 0.9.0-rc3（草稿，未发布）

> **Status: not released.** 当前候选版在 `workbench/p3-multidevice` 分支验收。
> 云端验收结果按提交记录在 [验收证据](EVIDENCE_E1_E2_LOCAL_2026-12-05.md#云端交叉验证2026-12-06)。
> `apps/workbench/package.json` 目前为 `0.9.0-rc2`，准备 rc3 时再同步版本号与安装包名。
> 发布时才建 tag 并把标题改成正式版本号。

> **未签名说明**：本版是 ad-hoc 签名的公开测试版，未经 Apple 公证；首次打开需手动放行，步骤见
> [安装和校验指南](INSTALL_UNSIGNED.md)。
>
> **校验方法**：下载后核对 Release 附带的 `SHA256SUMS.txt`（`shasum -a 256 -c SHA256SUMS.txt`），
> 可用 `gh attestation verify <产物> --repo bitterSmilezzz/knowflick` 核对它确实由本仓 CI 构建。
>
> **回滚**：卸载当前版本、装回上一版即可；资料库在你自己的目录里，重装不会清空它，
> 具体步骤与「出问题怎么报」见[指南的回滚一节](INSTALL_UNSIGNED.md#回滚)。
> 已发布版本的说明在 `docs/workbench_RELEASE_<版本>.md`，**不要事后改写它们**——
> 那是用户当初拿到的文案，改一个字都等于伪造历史（`tools/check_release_matrix.py` 只管待发布的那一份）。

## 相对 0.9.0-rc2 的变化

- **发布范围收窄到 macOS arm64 单档**（[ADR-0044](adr/0044-macos-only-for-now.md)）：
  Intel DMG、Windows EXE、Linux DEB 三档不再产出。发布矩阵、组装脚本与这份说明的一致性由
  `tools/check_release_matrix.py` 守着（含 5 条反向测试）。
  注意：rc2 当时**确实**提供了那三档，不受影响；此后版本才收窄。
- **同步通道加密的迁移改为「远端就地加密」**（`RepushRemote`）：列举远端 → 按分片命名规则过滤 →
  对还不是密文的对象同名加密上传，跨设备与历史修订一次全覆盖，名字不合规的文件（如备份包）原样不碰。
  此前「本机重新生成分片再覆盖」只能覆盖本机推过的那一个。
- 回执计数拆开（`objects / shardObjects / sealed / alreadySealed / notShards / failed`），
  界面文案只用 `shardObjects` 说「共 N 个分片」，非分片文件单列。

## 安装包

- 只有一档：`KnowFlick-Workbench-<版本>-macos-arm64.dmg`（Apple Silicon / arm64）。
  Intel Mac 装不上，属已接受的范围收窄；Windows 与 Linux 暂缓，没有对应产物。
- 下载后先核对 `SHA256SUMS.txt`，可用 `gh attestation verify <安装包> --repo bitterSmilezzz/knowflick` 验证构建来源。
- 安装与校验步骤见[安装和校验指南](INSTALL_UNSIGNED.md)。

## 已知限制（本版仍未解决）

1. **未签名、未公证**：macOS 首次打开需手动放行。
2. **Intel / Windows / Linux 暂缓**：不产出安装包、不进验收门槛。恢复时须连同安装冒烟一起补回——
   只加矩阵不加冒烟，等于发布一个从没验过的安装包。
3. **同步仍是实验功能**：分片可加密上行，且能把远端已有明文就地加密一次覆盖；
   但**没有真实 Nextcloud / S3 端点**，未在真机跑过「设口令 → 加密远端 → 另一台设备解密读取」全程，
   也**没有外部密码学评审**。在验完之前不要把它当保密通道。
4. **库锁与单篇加密未提供**（排到 1.0）：本机资料库没有整体加密，也没有单篇锁定。
5. **真实模型端点：已验商用上游（2026-12-08）**：经本机 Magpie 的 Open Design / DeepSeek V4.1 Flash 跑通出卡、问答、
   原文引用三条判据，路由日志 `provider=opendesign status=200`。**仍缺**：官方直连（钱包余额与配额未验）、内容质量的人工对比。
6. **素材来源待确认**：图标美术与 42 张底图在仓库里没有来源与授权记录，详见 [第三方组件与许可](../THIRD_PARTY_NOTICES.md)。
7. **真实 IMAP 未验**：没有可用邮箱账号，只验了界面、校验与错误文案。

## 性能与包体基线（2026-12-09 复测）

| 项 | 实测 | 说明 |
| --- | --- | --- |
| DMG 体积 | **13.4 MB** | `tools/verify_release_baseline.py`，在基线内 |
| 物理占用（`vmmap` physical footprint） | **36.7–37.2 MB** | 同一数据目录启动 10–20 s 稳定，不随时间增长 |
| `ps -o rss` 口径 | **118 MB** | WebKit 预留的 JS VM 地址空间会被计入 RSS |

**一处必须说清的偏差**：已发布 `0.9.0-rc2` 的说明写「常驻内存 73 MB（`ps -o rss` 口径）」，
而 2026-12-09 在**同一份产物**（SHA-256 与 Release 记录一致）上复测，`ps -o rss` 稳定是 **118 MB**，
2 s 到 20 s 连续采样都不变。那 73 MB 用当前方法复现不出来，原因（环境差异还是测法出入）现有证据判不出，
所以不臆断。已发布说明按规则不改写，取证细节见[验收证据的「内存口径」一节](docs/EVIDENCE_E1_E2_LOCAL_2026-12-05.md#内存口径发布记录-73-mb-与复测-118-mb-的差2026-12-09)。
用 RSS 做验收会得出"内存涨了"的结论，而物理占用一直是 37 MB 左右——**两个口径不要混用**。
冷启动到「窗口出现」需 AX，本会话拿不到，这一项以原记录为准（775 ms）。

## 发布前还要做的事

- 跑完整门禁（本机需 `KF_BROWSER_MIN_FREE_MB=64`，这是环境妥协，交付时必须写明）。
- 按 [macOS 真人验收单](MAC_ARM64_HUMAN_ACCEPTANCE.md) 完成通知横幅、⌥Space 唤起、Finder 拖放、VoiceOver 朗读与标点排印。
- 真机补验测验及重装后的界面读回。首启五步服务层已通过，隔离目录里的重装前后库哈希和笔记、卡片读取结果一致。
- 用真实 IMAP 测试账号验收收信。
- 最后才建 tag：`python3 tools/check_release_matrix.py` 必须绿，它会在打 tag 前拦住三处档位不一致。
