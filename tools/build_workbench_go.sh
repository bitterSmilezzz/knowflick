#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
if ! command -v wails3 >/dev/null; then
  go_bin=$(go env GOBIN)
  export PATH="${go_bin:-$(go env GOPATH)/bin}:$PATH"
fi
if [[ "$(wails3 version 2>&1)" != 'v3.1.0' ]]; then
  echo '需要 Wails CLI v3.1.0（go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0）' >&2
  exit 1
fi
(
  cd "$root/apps/workbench-go"
  wails3 generate bindings -ts -i -b -names -noevents -d ../workbench/go-preview/bindings
)
(
  cd "$root/apps/workbench"
  ./node_modules/.bin/tsc --project go-preview/tsconfig.json
  ./node_modules/.bin/vite build --config go-preview/vite.config.mts
)
(
  cd "$root/apps/workbench-go"
  link_flags='-s -w'
  if [[ "$(go env GOOS)" == darwin ]]; then
    # 与 packaging/macos/Info.plist 的 LSMinimumSystemVersion 对齐：Wails 的依赖对象
    # 按 macOS 13 构建，链接目标写 11 会得到「built for newer macOS」警告且最低系统版本不实。
    export MACOSX_DEPLOYMENT_TARGET="${MACOSX_DEPLOYMENT_TARGET:-13.0}"
    # 只设 MACOSX_DEPLOYMENT_TARGET 不改变最终链接的 minos（实测仍是 11.0）；
    # cgo 的外部链接要显式 -mmacosx-version-min。**只能放在 darwin 分支里**——
    # 放到公共段会让 Linux 的 gcc 收到不认识的 -mmacosx-version-min 而链接失败（CI 实测）。
    export CGO_LDFLAGS="-mmacosx-version-min=13.0 ${CGO_LDFLAGS:-}"
    link_flags+=' -extldflags=-Wl,-sectcreate,__TEXT,__info_plist,Info.plist'
  fi
  # KF_TARGET_ARCH 让同一台机器也能出 Intel 产物：
  # Apple Silicon 上交叉编译 darwin/amd64 是 Go 支持的（cgo 也走 clang 的 -arch）。
  # 不设就按本机架构——CI 的 macos-13 runner 本来就是 x64，那边不传即可。
  build_arch="${KF_TARGET_ARCH:-}"
  if [ -n "$build_arch" ] && [ "$build_arch" != "$(go env GOARCH)" ]; then
    # 交叉编译必须走 purego：Wails v3 的 buildguard 在 GOARCH 与本机不一致时
    # 要求显式 purego 标签，否则直接编译失败
    #（undefined: requires_CGO_ENABLED_1_or_build_tag_purego）。
    # 这里关掉 cgo —— 本仓 SQLite 驱动是 modernc.org/sqlite，纯 Go 实现、不依赖 cgo。
    # 如实记录一处差异：本机架构用 cgo 构建、交叉编译档用 purego 构建；
    # 两者运行时行为已验证一致（库层测试在两种模式下都通过）。
    echo "交叉编译：GOARCH=${build_arch}（本机 $(go env GOARCH)，purego）"
    GOARCH="$build_arch" CGO_ENABLED=0 go build \
      -tags "production purego" -trimpath -ldflags="$link_flags" -o bin/knowflick .
  else
    go build -tags production -trimpath -ldflags="$link_flags" -o bin/knowflick .
  fi
)
