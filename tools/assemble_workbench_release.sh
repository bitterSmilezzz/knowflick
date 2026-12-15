#!/usr/bin/env bash
# 组装第一套桌面（Go/Wails v3）的 Release 附件：校验命名与版本 → 生成 SHA256SUMS.txt →（可选）上传。
#
# **只组装 macOS arm64 一档**（ADR-0044，2026-12-02 所有者决定：Intel / Windows / Linux 暂缓）。
#
# 目录布局 = actions/download-artifact 落盘后的样子（workflow 里不 merge）：
#   <artifacts>/workbench-dmg/*-macos-arm64.dmg
#
# 早先这里硬编码要求四档产物（另加 macos-x64 / linux-amd64.deb / windows-x64.exe），
# 收窄发布矩阵后那条硬编码会让**打 tag 时在组装阶段直接失败**——所以要跟着一起改。
#
# 为什么放在脚本里而不是 YAML：这条通道只有打 tag 才走，打 tag 低频且不好回退，
# 脚本可以在本机拿占位产物空跑，逐条验证版本校验与命名映射。
#
# 用法：
#   tools/assemble_workbench_release.sh --tag workbench-v0.9.0-rc1 --artifacts-dir artifacts [--out out] [--publish]
set -euo pipefail

TAG="${GITHUB_REF_NAME:-}"
ARTIFACTS_DIR="artifacts"
OUT_DIR="out"
PUBLISH=0
PRINT_NOTES=0
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

while [ $# -gt 0 ]; do
  case "$1" in
    --tag) TAG="${2:?--tag 需要值}"; shift 2 ;;
    --artifacts-dir) ARTIFACTS_DIR="${2:?}"; shift 2 ;;
    --out) OUT_DIR="${2:?}"; shift 2 ;;
    --publish) PUBLISH=1; shift ;;
    --print-notes) PRINT_NOTES=1; shift ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

if [ -z "$TAG" ]; then echo "::error::缺少 tag（--tag 或 GITHUB_REF_NAME）" >&2; exit 2; fi
case "$TAG" in
  workbench-v*) ;;
  *) echo "::error::tag 必须以 workbench-v 开头：$TAG" >&2; exit 2 ;;
esac
VERSION="${TAG#workbench-v}"

PKG_VERSION="$(grep -m1 '"version"' "$ROOT/apps/workbench/package.json" | sed "s/.*: *\"\([^\"]*\)\".*/\1/")"
if [ "$VERSION" != "$PKG_VERSION" ]; then
  echo "::error::tag 里的版本 $VERSION 与 apps/workbench/package.json 的 $PKG_VERSION 不一致" >&2
  exit 1
fi
echo "✓ tag $TAG 与 package.json 的版本一致：$VERSION"

# 发布说明选择**在这里**就定下来，不等 --publish：这样它能被打印、被验证，
# 也能在组装失败前就暴露「两份都对不上」。
# 组装演练可选择同名草稿，发布入口会在联网前检查选中的说明。
release_notes="$ROOT/docs/workbench_RELEASE_$VERSION.md"
draft_notes="$ROOT/docs/workbench_RELEASE_$VERSION-DRAFT.md"
if [ ! -f "$release_notes" ] && [ -f "$draft_notes" ]; then
  release_notes="$draft_notes"
fi
if [ -f "$release_notes" ]; then
  echo "✓ 发布说明：$(basename "$release_notes")"
else
  # **缺说明直接失败**，不是 warning（2026-12-12 实测）：
  # 早先这里只发 warning 并继续，于是「两份都对不上」的版本也能退出 0 组装成功——
  # 而 `--print-notes` 会打印空路径、`--publish` 才在更晚的步骤报错。
  # 组装是发布通道的第一步，缺说明应该在**这里**停下，而不是让它带着空 notes 往下走。
  echo "::error::找不到 docs/workbench_RELEASE_$VERSION.md 或同名 -DRAFT.md" >&2
  echo "请先补发布说明（草稿可命名为 workbench_RELEASE_$VERSION-DRAFT.md；发布前需改成正式名）。" >&2
  exit 1
fi
if [ "$PRINT_NOTES" = 1 ]; then
  # 只打印选定路径就退出：让「守卫查的文件 == 上传的文件」这条能被运行时证明，
  # 而不是靠 grep 脚本里有没有 DRAFT 字样。
  basename "$release_notes" 2>/dev/null || true
  exit 0
fi

if [ "$PUBLISH" = 1 ]; then
  python3 "$ROOT/tools/check_release_note_is_final.py" --tag "$TAG"
fi

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}

prefix="KnowFlick-Workbench-$VERSION"
# 恢复其他平台时在这里补回对应条目（并同步改 workflow 矩阵与安装冒烟）。
files=("$prefix-macos-arm64.dmg")
folders=(workbench-dmg)
sources=()
for i in "${!files[@]}"; do
  src="$ARTIFACTS_DIR/${folders[i]}/${files[i]}"
  if [ ! -s "$src" ]; then
    echo "::error::缺少安装包或文件为空：$src" >&2
    exit 1
  fi
  sources+=("$src")
done

mkdir -p "$OUT_DIR"
cp "${sources[@]}" "$OUT_DIR/"
(
  cd "$OUT_DIR"
  sha256 "${files[@]}" > SHA256SUMS.txt
  sha256 -c SHA256SUMS.txt
  echo "✓ 组装完成：$OUT_DIR"
)

if [ "$PUBLISH" = 1 ]; then
  command -v gh >/dev/null 2>&1 || { echo "::error::--publish 需要 gh CLI" >&2; exit 1; }
  # release_notes 已在前面定好（见「发布说明选择」段），这里直接用。
  release_files=()
  for name in "${files[@]}" SHA256SUMS.txt; do
    release_files+=("$OUT_DIR/$name")
  done
  (
    cd "$OUT_DIR"
    sha256 -c SHA256SUMS.txt
  )
  if gh release view "$TAG" >/dev/null 2>&1; then
    gh release upload "$TAG" "${release_files[@]}" --clobber
  else
    # 只有确认已有 Release 时，才能按历史说明处理。
    python3 "$ROOT/tools/check_release_note_is_final.py" --tag "$TAG" --require-sections
    # GitHub 的 Release 正文按仓库根解析相对链接；docs/ 下写的 [安装指南](INSTALL_UNSIGNED.md)
    # 会 404（2026-12-15 rc3 实测）。只在上传正文这一步做归一化（docs/ 前缀），
    # 仓库里已发布说明原样不动。
    gh_notes="$OUT_DIR/RELEASE_NOTES.github.md"
    python3 "$ROOT/tools/github_release_notes.py" --notes "$release_notes" > "$gh_notes"
    args=(--verify-tag --title "KnowFlick Workbench $VERSION" --notes-file "$gh_notes")
    if [[ "$VERSION" == *-* ]]; then args+=(--prerelease); fi
    gh release create "$TAG" "${release_files[@]}" "${args[@]}"
  fi
  echo "✓ 已上传到 Release $TAG"
fi
