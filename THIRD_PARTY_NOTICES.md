# 第三方组件与许可

KnowFlick Workbench 以 **MITNC-1.0**（MIT + NO CLAUDE）分发（见 [LICENSE](LICENSE)）。该许可不是 OSI 开源许可。安装包内含 Go 二进制（Wails v3 桌面壳）
与内嵌的前端 bundle（React），本文件列出其中每一个第三方组件、其许可，以及**许可原文实际放在安装包的哪里**。

本表按 **0.9.0-rc4（2026-12-28 依赖同步后，commit `527cfc27`）** 的 `go.mod` / `package-lock.json` 与 `go list -deps -tags production`（darwin/arm64）结果核对更新。
依赖升级后本表应同步更新；安装包内的最终许可原文仍由构建脚本自动收集，不会与 `go.sum` / `package-lock.json` 脱节。

## 许可文本如何随安装包分发

打包时 [tools/collect_workbench_notices.mjs](tools/collect_workbench_notices.mjs) 会读本仓 `LICENSE`、Go 工具链、
**本平台实际链接的** Go 模块和 `node_modules` 里的生产依赖，把许可原文拼成一份 `KnowFlick-Licenses.txt`
（按 `=== 组件 / 文件名 ===` 分节，不改写原文）。[tools/package_workbench_go.sh](tools/package_workbench_go.sh) 把它放进：

| 安装包 | 许可文本位置 |
| --- | --- |
| macOS（DMG / .app） | `KnowFlick.app/Contents/Resources/KnowFlick-Licenses.txt` |
| Linux（.deb） | `/usr/share/doc/knowflick/copyright`（Debian 的文档惯例） |
| Windows（NSIS 安装器） | 安装目录下的 `KnowFlick-Licenses.txt` |

各平台包里的文本**不完全相同**，这是有意的：Windows 包多 `go-ole/go-ole`，Linux 包多 `godbus/dbus/v5`，
macOS 包没有这两个；Go 标准库的许可来自构建机上的 Go 工具链。仓库里的本文件是**索引**，
许可原文以构建产物里的那份为准——它由依赖内容生成，不会与 `go.sum` / `package-lock.json` 脱节。

## 随 Go 二进制分发的模块

| 组件 | 版本 | 许可 | 平台 | 随包分发的许可文本 |
| --- | --- | --- | --- | --- |
| [Wails v3](https://github.com/wailsapp/wails)（桌面壳，含内置 WebView 运行时） | v3.2.0 | MIT | macOS / Windows / Linux | `LICENSE` |
| [modernc.org/sqlite](https://modernc.org/sqlite)（纯 Go SQLite） | v1.64.0 | BSD-3-Clause；内含 SQLite（公有领域）与 sqlite-vec（MIT） | 三平台 | `LICENSE`、`LICENSE-3RD-PARTY.md`、`LICENSE-SQLITE`、`LICENSE-SQLITE_VEC` |
| [modernc.org/libc](https://modernc.org/libc) | v1.80.1 | BSD-3-Clause；内含 musl 等第三方（见其 3RD-PARTY 文件） | 三平台 | `LICENSE`、`LICENSE-3RD-PARTY.md` |
| [modernc.org/memory](https://modernc.org/memory) | v1.12.1 | BSD-3-Clause | 三平台 | `LICENSE`、`LICENSE-GO`、`LICENSE-LOGO`、`LICENSE-MMAP-GO` |
| [modernc.org/mathutil](https://modernc.org/mathutil) | v1.7.1 | BSD-3-Clause | 三平台 | `LICENSE` |
| [dustin/go-humanize](https://github.com/dustin/go-humanize) | v1.1.0 | MIT | 三平台 | `LICENSE` |
| [ebitengine/purego](https://github.com/ebitengine/purego) | v0.11.3 | Apache-2.0 | macOS / Linux | `LICENSE` |
| [google/uuid](https://github.com/google/uuid) | v1.6.0 | BSD-3-Clause | 三平台 | `LICENSE` |
| [remyoudompheng/bigfft](https://github.com/remyoudompheng/bigfft) | v0.0.0-20230129092748-24d4a6f8daec | BSD-3-Clause | 三平台 | `LICENSE` |
| [mattn/go-isatty](https://github.com/mattn/go-isatty) | v0.0.24 | MIT | macOS / Windows | `LICENSE` |
| [ncruces/go-strftime](https://github.com/ncruces/go-strftime) | v1.1.0 | MIT | macOS / Windows | `LICENSE` |
| [go-ole/go-ole](https://github.com/go-ole/go-ole) | v1.3.0 | MIT | Windows | `LICENSE` |
| [godbus/dbus/v5](https://github.com/godbus/dbus) | v5.2.2 | BSD-2-Clause | Linux | `LICENSE` |
| [golang.org/x/crypto](https://pkg.go.dev/golang.org/x/crypto) | v0.62.0 | BSD-3-Clause + PATENTS | 三平台 | `LICENSE`、`PATENTS` |
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | v0.65.0 | BSD-3-Clause + PATENTS | 三平台 | `LICENSE`、`PATENTS` |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | v0.51.0 | BSD-3-Clause + PATENTS | 三平台 | `LICENSE`、`PATENTS` |
| [golang.org/x/term](https://pkg.go.dev/golang.org/x/term) | v0.49.0 | BSD-3-Clause + PATENTS | 三平台 | `LICENSE`、`PATENTS` |
| [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) | v0.45.0 | BSD-3-Clause + PATENTS | 三平台 | `LICENSE`、`PATENTS` |
| Go 标准库 | go1.27 系列（本机核对为 go1.27.4） | BSD-3-Clause + PATENTS | 三平台 | 构建机 `GOROOT/LICENSE`、`GOROOT/PATENTS` |

补充说明：

- **SQLite 是公有领域**（`LICENSE-SQLITE`），不要求署名；这里登记它是为了把「二进制里有一份 SQLite」写清楚。
- `modernc.org/sqlite` 自带的 `LICENSE-3RD-PARTY.md` 已逐一列出其传递依赖（含 `go-humanize`、`uuid`、`bigfft`、
  `go-strftime`、`x/sys`）与内嵌 C 代码的来源，原文照收，不做摘要。
- `go list -deps -tags production`（darwin/arm64，2026-12-28）共列出 **16 个** 外部模块（不含 `go-ole`、`godbus` 与 Windows 通知依赖 `git.sr.ht/~jackmordaunt/go-toast/v2`）。
  实际二进制包含哪些模块随目标平台与构建标签变化，复核时以 `go version -m` 或 `go list -deps -tags production` 的实际输出为准。

## 随前端 bundle 分发的 npm 包

前端由 Vite 构建。**随包分发的运行时依赖不止 React 家族**——`MermaidBlock.tsx` 用
`import("mermaid")` 动态加载 mermaid（用户查看图表时才拉取），它同样会被打进产物并在用户机器上执行。
下面这三项是**每个构建都必然加载**的那部分（打进 `vendor-*.js`，包内保留各自的 `@license` 注释）：

| 组件 | 版本 | 许可 | 说明 |
| --- | --- | --- | --- |
| [React](https://react.dev/) | 19.3.1 | MIT | `react.production` / `react-jsx-runtime` |
| [React DOM](https://react.dev/) | 19.3.1 | MIT | `react-dom.production` / `react-dom-client` |
| [scheduler](https://www.npmjs.com/package/scheduler) | 0.28.0 | MIT | React DOM 的运行时依赖，**同样是随包分发的第三方代码** |
| [KaTeX](https://katex.org/) | 0.19.1 | MIT | 数学公式渲染（按需加载） |
| [Mermaid](https://mermaid.js.org/) | 12.4.0 | MIT | 图表渲染（`MermaidBlock.tsx` 动态加载，含其传递依赖） |

以上三个包的许可原文取自 `node_modules/<包>/LICENSE`，与 Go 模块一起拼进 `KnowFlick-Licenses.txt`。
React 系列的版权声明是 `Copyright (c) Meta Platforms, Inc. and affiliates.`

## 只用于构建与测试（不随安装包分发）

| 组件 | 版本 | 许可 |
| --- | --- | --- |
| [Vite](https://vite.dev/) | 6.4.4 | MIT |
| [@vitejs/plugin-react](https://github.com/vitejs/vite-plugin-react) | 4.7.0 | MIT |
| [TypeScript](https://www.typescriptlang.org/) | 5.9.3 | Apache-2.0 |
| [Vitest](https://vitest.dev/) | 5.1.2 | MIT |
| `@types/*`（node / react / react-dom） | 见 lock | MIT |

这些包只出现在构建机与 CI 上，不进安装包，因此不需要随包分发许可文本；列在这里是为了让「仓库里有哪些第三方代码」一眼可查。

## 图标、底图与字体

- **界面图标（Lucide v1.52.0，ISC 许可；部分源自 Feather，MIT 许可）**：自 2026-12-25 起，`apps/workbench/src/ui/workspace/Icon.tsx` 内置了取自 [Lucide](https://lucide.dev/) 的 SVG 路径数据（共 49 个图标，其中若干图形源自 Feather）。不安装 `lucide-react` npm 运行时包，因此**不会出现在 `package.json` / `npm ls` 列表中**，但属于随前端 bundle 分发的第三方代码。完整许可原文（ISC 与 Feather MIT）存放在仓库 [apps/workbench/src/ui/licenses/LICENSE-Lucide.txt](apps/workbench/src/ui/licenses/LICENSE-Lucide.txt)，并由 [tools/collect_workbench_notices.mjs](tools/collect_workbench_notices.mjs) 拼入安装包的 `KnowFlick-Licenses.txt`（节名 `Lucide Icons v1.52.0 (inlined SVG paths)`）。
- **字体**：没有打包第三方字体，界面使用系统字体。已核：仓库内没有 `@font-face`，也没有 `.woff/.woff2/.ttf/.otf` 文件。
- **应用图标**：`shared/icons/` 的 `.icns` / `.ico` / `.png` 是派生产物，**随应用分发**
  （实测 HEAD 产物内含 `AppIcon.icns`）。母版 `AppIcon.iconset/` **不在仓库内**：
  `.gitignore:24` 明确忽略它（`git check-ignore` 可验），因此新克隆的机器上没有母版。
  仓库里**没有**图标美术的来源、作者或授权记录——**这是本版唯一的素材类发布阻塞**：
  派生图标已经在分发包里，而它的再分发权利没有书面依据。
- **界面底图**：`shared/assets/bg/*.webp`（42 张，2.4 MB）**当前不随应用分发**——
  2026-12-11 对 HEAD `84884f51` 产物复测：包内 webp 数为 `0`，**且整包没有任何 png/jpg/webp**
  （`find ... -name '*.webp' | wc -l` = 0；图片类扩展名逐个查也是 0）。2026-12-10 的旧读数同为 `0`，
  `apps/workbench-go/assets/dist`（真正被 `//go:embed` 的目录）里也没有 `bg/`：`go-preview/vite.config.mts` 写的是
  `publicDir: false`。而且 `themeImageUrl()` **没有调用点**，界面卡片背景一直用 `GRADIENTS` 渐变（42 个 key 全覆盖）。
  仓库里**没有**这些图片的来源、作者或授权记录；由于目前不分发，它暂不构成发布阻塞。
  **若将来把底图接进界面**，它就是随包分发的第三方素材，必须在此登记来源与授权后才能发。

最后两类素材**没有被本文件按本仓许可再许可**：它们是项目自用素材，能否再分发取决于项目所有者对美术来源的确认
（自绘/自摄/AI 生成，或已获授权的第三方作品）。在确认之前，不要把本仓许可当作它们的授权依据；如果其中确有第三方作品，
必须在此登记来源与授权。今后引入任何第三方代码、图片、图标、字体或示例数据，都要在本文件登记来源、版本与许可，
并在 `CHANGELOG.md` 写明。

> **待所有者答复（2026-12-10）**：上面两类素材的来源属于哪一类——
> ①项目自绘或 AI 生成，可随本仓 MITNC-1.0 分发；②第三方作品，需登记来源与授权；③暂不确定，先按「仅自用、不宣称随本仓许可分发」处理。
> 只有本人明确答复后，才能把结论写进本节并视为对外声明；自动选项、超时默认与推断都不算确认。
> 同时可核对的客观事实：图标母版 `AppIcon.iconset/` 不在仓库内（派生 `.icns`/`.ico`/`.png` 是派生物）；
> 42 张 webp 内没有可读的作者/软件元数据；两者都是随首个提交 `94ab54c3` 进入仓库的。

## 复核方式

```sh
# Go 侧：二进制里实际链接了哪些模块（版本与校验和都在 build info 里）
go version -m apps/workbench-go/bin/knowflick

# 逐平台看模块（-tags production 与实际构建一致；不加会多出 dev 专用依赖）
cd apps/workbench-go && GOOS=windows GOARCH=amd64 go list -deps -tags production \
  -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}{{end}}{{end}}' . | sort -u

# 前端生产依赖（**实测 120 个**：react / react-dom 之外还有 mermaid、chevrotain、
# iconify、d3 等一整串；2026-12-09 实测，此前这里误写成"应为三个"）
cd apps/workbench && npm ls --omit=dev --all --parseable | wc -l
```
