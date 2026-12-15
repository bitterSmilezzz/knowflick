# 0.9.0-rc3 手动发布附件（本机构建）

> ⚠️ 已由 2026-12-15 的正式 CI 发布取代：见 [Release](https://github.com/bitterSmilezzz/knowflick/releases/tag/workbench-v0.9.0-rc3)（发布附件 SHA `597d9138…`）。此页仅留作 runner 失败时的备选。

> GitHub macOS runner 失败时用。Release 附上 DMG + SHA256SUMS.txt（见 `.scratch/rc3-head-234/`）。

| 文件 | SHA-256 |
|------|---------|
| KnowFlick-Workbench-0.9.0-rc3-macos-arm64.dmg | 3753e2438fd11b717b817258035d278fcbf191c13e486e1faed65f595c1f1848 |
| 字节 | 14,013,357 |

- 构建：`047abcf03048fc03055acea140c9cd4d46192537`
- 门禁：[49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) success

自检：`hdiutil verify` + `shasum -a 256 -c .scratch/rc3-head-234/SHA256SUMS.txt`

打 tag 的自动化路径见 [workbench_RELEASE_TAG_0.9.0-rc3.md](workbench_RELEASE_TAG_0.9.0-rc3.md)。
