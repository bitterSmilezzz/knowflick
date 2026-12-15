# 0.9.0-rc3 打 tag 清单（所有者授权后执行）

> ✅ **已于 2026-12-15 执行**（所有者授权「我授权」）：tag 指向 `ddfaa831` → run [49438340768](https://github.com/bitterSmilezzz/knowflick/actions/runs/49438340768) success → [Release](https://github.com/bitterSmilezzz/knowflick/releases/tag/workbench-v0.9.0-rc3) 已上线（prerelease）。下面是当时的前提与步骤留档。

## 前提

- 版本：`0.9.0-rc3`（package.json）
- 门禁 CI：[49350806244](https://github.com/bitterSmilezzz/knowflick/actions/runs/49350806244) 对 `047abcf0` success
- 本机备案 DMG：`.scratch/rc3-head-234/` · `3753e2438fd11b717b817258035d278fcbf191c13e486e1faed65f595c1f1848`

## 推荐命令（tag 打在已验门禁的提交）

```bash
git checkout 047abcf03048fc03055acea140c9cd4d46192537
git tag -a workbench-v0.9.0-rc3 -m "Workbench 0.9.0-rc3 macOS arm64"
git push origin workbench-v0.9.0-rc3
```

触发 [workbench-release.yml](../.github/workflows/workbench-release.yml)。

`HEAD`（9672bbee）较 047abcf0 仅文档提交；Release 会按 tag 所指 commit 在 CI 重打包。

## CI 打包因 runner 容量失败时（2026-12-15）

[49359380299](https://github.com/bitterSmilezzz/knowflick/actions/runs/49359380299)：**未编译失败**，而是 macOS arm64 托管 runner 在时限内拿不到槽位（`job was not acquired…`）。可稍后重跑 `gh workflow run workbench-release.yml`，或先用本机备案 DMG 做验收/内部分发。

## 打 tag 后

1. 核对 Release 附件 DMG SHA
2. 解锁后跑 verify_macos_acceptance.sh
3. HANDOFF 真人项仍须人工
