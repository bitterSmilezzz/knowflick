#!/usr/bin/env bash
# 第一套桌面（Go/Wails v3）的安装包：macOS DMG、Linux DEB、Windows NSIS 安装器。
#
# 三个平台都只能在自己的系统上构建（cgo + 平台框架，不支持交叉编译），CI 的矩阵与这里一一对应。
# 命名统一为 KnowFlick-Workbench-<版本>-<系统>-<架构>.<扩展名>。
#
# 用法：
#   ./tools/package_workbench_go.sh [--version 0.1.0] [--out dist/workbench] [--skip-build]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION=""
OUT=""
SKIP_BUILD=0
while [ $# -gt 0 ]; do
  case "$1" in
    --version) VERSION="${2:?--version 需要值}"; shift 2 ;;
    --out) OUT="${2:?--out 需要值}"; shift 2 ;;
    --skip-build) SKIP_BUILD=1; shift ;;
    *) echo "未知参数：$1" >&2; exit 2 ;;
  esac
done

PKG_VERSION="$(grep -m1 '"version"' "$ROOT/apps/workbench/package.json" | sed "s/.*: *\"\([^\"]*\)\".*/\1/")"
if [ -z "$VERSION" ]; then VERSION="$PKG_VERSION"; fi
if [ "$VERSION" != "$PKG_VERSION" ]; then
  echo "::error::版本 $VERSION 与 apps/workbench/package.json 的 $PKG_VERSION 不一致" >&2
  exit 1
fi

# 预发布版本（如 0.9.0-rc1）：产物名保留完整版本（便于识别 RC），但
# macOS 的 CFBundleShortVersionString 与 NSIS 的 VIProductVersion 只接受数字段，
# DEB 则用 ~ 表示 RC（0.9.0~rc1），保证 apt 排序正确。
VERSION_NUM="${VERSION%%-*}"
DEB_VERSION="$VERSION"
if [[ "$VERSION" == *-* ]]; then
  DEB_VERSION="$VERSION_NUM~${VERSION#*-}"
fi

if [ -z "$OUT" ]; then OUT="$ROOT/dist/workbench"; fi
mkdir -p "$OUT"
# 统一成绝对路径：CI 里 --out 传的是相对路径，NSIS 的 File 会按脚本目录解析相对路径而找不到产物。
OUT="$(cd "$OUT" && pwd)"

if [ "$SKIP_BUILD" = 0 ]; then
  "$ROOT/tools/build_workbench_go.sh"
fi
BIN="$ROOT/apps/workbench-go/bin/knowflick"
if [ ! -x "$BIN" ]; then echo "::error::没有可执行文件：${BIN}（先跑 tools/build_workbench_go.sh）" >&2; exit 1; fi

OS="$(go env GOOS)"
# 目标架构：默认本机；KF_TARGET_ARCH 可让同一台机器出另一档（如 Apple Silicon 出 x64）。
ARCH_RAW="${KF_TARGET_ARCH:-$(go env GOARCH)}"
case "$ARCH_RAW" in
  arm64) ARCH=arm64 ;;
  amd64) ARCH=x64 ;;
  *) ARCH="$ARCH_RAW" ;;
esac

# 产物架构必须与**二进制真实架构**一致：名字写 arm64 而里面是 x64，
# 用户装上去会得到一句「无法打开」而看不出原因。
if command -v file >/dev/null 2>&1; then
  actual="$(file -b "$BIN" 2>/dev/null || true)"
  case "$ARCH_RAW" in
    arm64) case "$actual" in *arm64*) ;; *) echo "::error::产物标 arm64 但二进制不是（${actual}）" >&2; exit 1 ;; esac ;;
    amd64) case "$actual" in *x86_64*) ;; *) echo "::error::产物标 x64 但二进制不是（${actual}）" >&2; exit 1 ;; esac ;;
  esac
fi

NOTICE_DIR="$(mktemp -d)"
trap 'rm -rf -- "$NOTICE_DIR"' EXIT
node "$ROOT/tools/collect_workbench_notices.mjs" > "$NOTICE_DIR/KnowFlick-Licenses.txt"

case "$OS" in
  darwin)
    APP="$OUT/KnowFlick.app"
    rm -rf "$APP"
    mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/tools"
    cp "$BIN" "$APP/Contents/MacOS/KnowFlick"
    cp "$ROOT/shared/icons/AppIcon.icns" "$APP/Contents/Resources/AppIcon.icns"
    cp "$NOTICE_DIR/KnowFlick-Licenses.txt" "$APP/Contents/Resources/"
    cp "$ROOT/tools/mcp-server.mjs" "$ROOT/tools/mcp-access.mjs" "$APP/Contents/Resources/tools/"
    BUILD_NUMBER="$(git -C "$ROOT" rev-list --count HEAD 2>/dev/null || echo 0)"
    sed -e "s/__VERSION__/$VERSION_NUM/g" -e "s/__BUILD__/$BUILD_NUMBER/g" \
      "$ROOT/packaging/macos/Info.plist" > "$APP/Contents/Info.plist"
    chmod +x "$APP/Contents/MacOS/KnowFlick"
    plutil -lint "$APP/Contents/Info.plist" >/dev/null
    # ad-hoc 签名：本机可运行；正式分发仍需 Developer ID 与公证（未接入）。
    codesign --force --deep --sign - "$APP"
    codesign --verify --deep --strict "$APP"
    STAGE="$(mktemp -d)"
    cp -R "$APP" "$STAGE/"
    ln -s /Applications "$STAGE/Applications"
    DMG="$OUT/KnowFlick-Workbench-$VERSION-macos-$ARCH.dmg"
    rm -f "$DMG"
    hdiutil create -volname "KnowFlick" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
    rm -rf "$STAGE"
    echo "✓ $DMG"
    ;;
  linux)
    command -v dpkg-deb >/dev/null 2>&1 || { echo "::error::缺少 dpkg-deb（Debian 系系统上才能打 .deb）" >&2; exit 1; }
    DEB_ARCH="$ARCH_RAW"
    PKGDIR="$OUT/pkg-linux"
    rm -rf "$PKGDIR"
    mkdir -p "$PKGDIR/DEBIAN" "$PKGDIR/usr/bin" "$PKGDIR/usr/share/applications" "$PKGDIR/usr/share/icons/hicolor/512x512/apps"
    install -m 755 "$BIN" "$PKGDIR/usr/bin/knowflick"
    install -m 644 "$ROOT/packaging/linux/knowflick.desktop" "$PKGDIR/usr/share/applications/knowflick.desktop"
    install -m 644 "$ROOT/shared/icons/AppIcon.png" "$PKGDIR/usr/share/icons/hicolor/512x512/apps/knowflick.png"
    install -d "$PKGDIR/usr/share/doc/knowflick"
    install -m 644 "$NOTICE_DIR/KnowFlick-Licenses.txt" "$PKGDIR/usr/share/doc/knowflick/copyright"
    SIZE_KB="$(du -sk "$PKGDIR/usr" | cut -f1)"
    sed -e "s/__VERSION__/$DEB_VERSION/g" -e "s/__ARCH__/$DEB_ARCH/g" -e "s/__SIZE__/$SIZE_KB/g" \
      "$ROOT/packaging/linux/control" > "$PKGDIR/DEBIAN/control"
    chmod 644 "$PKGDIR/DEBIAN/control"
    DEB="$OUT/KnowFlick-Workbench-$VERSION-linux-$ARCH_RAW.deb"
    rm -f "$DEB"
    dpkg-deb --root-owner-group --build "$PKGDIR" "$DEB" >/dev/null
    rm -rf "$PKGDIR"
    echo "✓ $DEB"
    ;;
  windows|msys*|cygwin*)
    command -v makensis >/dev/null 2>&1 || { echo "::error::缺少 makensis（CI 上先 choco install nsis）" >&2; exit 1; }
    EXE="$OUT/KnowFlick.exe"
    cp "$BIN" "$EXE"
    if command -v cygpath >/dev/null 2>&1; then
      WIN_EXE="$(cygpath -w "$EXE")"
      WIN_ICON="$(cygpath -w "$ROOT/shared/icons/AppIcon.ico")"
      WIN_LICENSE="$(cygpath -w "$NOTICE_DIR/KnowFlick-Licenses.txt")"
      WIN_OUT="$(cygpath -w "$OUT/KnowFlick-Workbench-$VERSION-windows-$ARCH.exe")"
    else
      WIN_EXE="$EXE"; WIN_ICON="$ROOT/shared/icons/AppIcon.ico"
      WIN_LICENSE="$NOTICE_DIR/KnowFlick-Licenses.txt"
      WIN_OUT="$OUT/KnowFlick-Workbench-$VERSION-windows-$ARCH.exe"
    fi
    ( cd "$ROOT" && makensis -V1 -DVERSION="$VERSION" -DVERSION_NUM="$VERSION_NUM" -DOUT="$WIN_OUT" -DBIN="$WIN_EXE" -DICON="$WIN_ICON" -DLICENSES="$WIN_LICENSE" packaging/windows/installer.nsi >/dev/null )
    rm -f "$EXE"
    echo "✓ $WIN_OUT"
    ;;
  *)
    echo "::error::$OS 不支持（CI 矩阵只覆盖 darwin / linux / windows）" >&2
    exit 1
    ;;
esac
