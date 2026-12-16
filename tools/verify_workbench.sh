#!/usr/bin/env bash
# ADR-0002 第一套桌面：与 .github/workflows/workbench.yml 同口径的本地门禁。
#
# 用法：
#   ./tools/verify_workbench.sh           # 全部（本机默认：含 19 套浏览器冒烟）
#   ./tools/verify_workbench.sh web       # 只前端：单测 + 类型检查 + 全部守卫
#   ./tools/verify_workbench.sh go        # 只 Go 后端：go vet + go test ./...
#
# 为什么要能分片：CI 里前端那半几分钟就绿，Go 那半要编译 Wails 依赖与整棵服务代码，
# 两者绑在一个 job 里时，慢的那半会把「门禁是否通过」的信号一直拖住。
# 拆成两个 job 各跑一段，信号来得快，失败也能一眼看出是哪一半。
set -euo pipefail
SCOPE="${1:-all}"
case "$SCOPE" in
  all|web|go) ;;
  *)
    echo "用法：${0} [all|web|go]（收到：${SCOPE}）" >&2
    exit 2
    ;;
esac
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

trap 'status=$?; echo "::error::门禁失败（退出码 ${status}）：第 ${LINENO} 行：${BASH_COMMAND}" >&2; exit ${status}' ERR

# 跑一步并把**失败现场**写成 CI 注解。
#
# 为什么：ERR trap 只说得清「哪一行挂了」，说不清「哪条断言挂了」。公开仓库的
# job 日志要 admin 权限才拿得到，注解是唯一读得到的失败细节——所以把该步输出的
# 尾部逐行打成 ::error::。正常输出照常流到日志（tee），看日志的人不受影响。
run_step() {
  local label="$1"
  shift
  local log
  log="$(mktemp -t "kf-step.XXXXXX.log")"
  if "$@" 2>&1 | tee "$log"; then
    rm -f "$log"
    return 0
  fi
  echo "::error::步骤失败：${label}" >&2
  # 注解配额一步只有 10 条：先放**最像原因**的行，再用尾部收口。
  # 为什么改：Windows 的 cmake 失败那次只放 tail -10，真正的「CMake Error」被挤出去了，
  # 留下来的是 panic 的尾巴与几行空行——知道挂了，不知道为什么挂。
  # 只给「命中行」还不够：CMake Error 的下一行才是具体原因（缺编译器/找不到库）。
  # 所以每条关键行后面再带两行上下文——那两行通常就是真正能动手修的东西。
  local hits
  hits="$(grep -niE 'error|panick|cannot find|not found|failed|could not' "$log" | head -3 | cut -d: -f1 || true)"
  if [ -n "$hits" ]; then
    printf '%s\n' "$hits" | while IFS= read -r line; do
      sed -n "${line},$((line + 2))p" "$log" | while IFS= read -r ctx; do
        echo "::error::${label} 关键行：${ctx}" >&2
      done
    done
  fi
  tail -4 "$log" | while IFS= read -r line; do
    echo "::error::${label} 现场：${line}" >&2
  done
  rm -f "$log"
  return 1
}
# 浏览器冒烟需要运行中的 Vite（KNOWFLICK_UI_URL，默认 http://localhost:1420）。
#
# 为什么由本脚本负责起停：此前这一整段假定「开发者自己开着 npm run dev」。
# 那意味着门禁是否通过取决于机器上恰好有没有残留的 dev server——
# 实测过一次 taste_usability_gate 直接 ERR_CONNECTION_REFUSED 把整条门禁打红，
# 而代码本身没问题。门禁不能依赖环境残留状态，必须自带前置。
UI_SERVER_PID=""

stop_ui_server() {
  if [ -n "${UI_SERVER_PID}" ] && kill -0 "${UI_SERVER_PID}" 2>/dev/null; then
    # 先 TERM 再 KILL：vite 收到 TERM 会正常释放端口，直接 KILL 可能留下占用。
    kill "${UI_SERVER_PID}" 2>/dev/null || true
    for _ in $(seq 1 20); do
      kill -0 "${UI_SERVER_PID}" 2>/dev/null || break
      sleep 0.2
    done
    kill -9 "${UI_SERVER_PID}" 2>/dev/null || true
  fi
  UI_SERVER_PID=""
}

start_ui_server() {
  local port="${KNOWFLICK_UI_PORT:-1420}"
  local log
  log="$(mktemp -t "kf-vite.XXXXXX.log")"
  # 清掉共享的优化缓存再起：同一台机器上可能还有别的 vite 指向同一目录（实测有一个
  # 跑了两天的 dev server），两边会互相清 node_modules/.vite，表现是
  # `Failed to fetch dynamically imported module: .../deps/react.js`。
  # 缓存位置本身是**契约**（有 3 套冒烟直接 import /node_modules/.vite/deps/react.js），
  # 所以不能把它挪走，只能在启动前清空、让本轮自己重建。
  # 这是共享目录：本机可能还有别的 dev server 指向同一 apps/workbench。清掉缓存后
  # Vite 会自己重建（那个进程不受影响，实测根/入口/deps 仍 200），但不该悄悄动它——
  # 所以打一行说明，出问题时知道是谁清的。
  if [ -d "${ROOT}/apps/workbench/node_modules/.vite" ]; then
    echo "清理共享的 Vite 优化缓存（node_modules/.vite）——Vite 会自行重建"
    rm -rf "${ROOT}/apps/workbench/node_modules/.vite"
  fi
  ( cd "${ROOT}/apps/workbench" && exec npx vite --port "${port}" --strictPort ) >"${log}" 2>&1 &
  UI_SERVER_PID=$!
  # 等就绪：只认 HTTP 能连上，不认日志里出现某个字符串（日志格式会变）。
  local ready=""
  for _ in $(seq 1 150); do
    if ! kill -0 "${UI_SERVER_PID}" 2>/dev/null; then
      break
    fi
    # 探测用 localhost 而不是 127.0.0.1：Vite 6 默认只绑 IPv6（[::1]），
    # 实测探 127.0.0.1 会一直 ECONNREFUSED，等满超时后误报「服务没起来」。
    if node -e "const http=require('http');const r=http.get('http://localhost:${port}/',()=>{process.exit(0)});r.on('error',()=>process.exit(1));r.setTimeout(1000,()=>{r.destroy();process.exit(1)})" 2>/dev/null; then
      ready="1"
      break
    fi
    sleep 0.2
  done
  if [ -z "${ready}" ]; then
    echo "::error::Vite 开发服务器未能在端口 ${port} 就绪，浏览器冒烟无法进行" >&2
    tail -20 "${log}" >&2 || true
    rm -f "${log}"
    stop_ui_server
    return 1
  fi
  echo "Vite 开发服务器已就绪：http://localhost:${port}（pid ${UI_SERVER_PID}）"
  rm -f "${log}"
  return 0
}

if [ "$SCOPE" != go ]; then
  cd "$ROOT/apps/workbench"
  # npm test 的脚本已带 --coverage（实测只多 ~0.5s），所以跑完就有 coverage-summary.json。
  run_step "前端单测" npm test
  # 覆盖率基线：数字不许比登记的下降。不设阈值——存量不足时设阈值只会被关掉。
  run_step "前端覆盖率不低于基线" python3 "$ROOT/tools/check_coverage_baseline.py"
  run_step "覆盖率守卫的反向测试" python3 "$ROOT/tools/test_check_coverage_baseline.py"
  run_step "TypeScript 类型检查" npx tsc --noEmit
  # eslint（批 2-C1）：只开能明确判定的规则。存量警告 29 条**允许通过**，
  # 但 error 必须为 0——hook 条件调用这类问题会在运行时崩，且没有任何提示。
  run_step "ESLint（error 必须为 0）" npx eslint .
fi

# Go 那半单独成段：go test ./... 要编译 Wails 依赖与整棵服务代码，慢得多。
if [ "$SCOPE" != web ]; then
  cd "$ROOT/apps/workbench-go"
  # 分片只守后端本身；前端与守卫仍走 web 分片，CI 两 job 并行。
  run_step "Go 静态检查" go vet -p "${KF_GO_PARALLEL:-2}" ./...
  # **先构建再测试**（2026-12-09 实测教训）：测试构建里 _test.go 的符号可见，
  # 所以「go test 全绿」并不代表能构建。我上一轮让生产代码引用了一个测试文件里的类型，
  # 本机 go test 过、go build 才报 undefined——CI 的竞态 job 因此红了。
  # 这一条把「能不能构建」放到测试之前，避免同类缺陷只能靠 CI 发现。
  run_step "Go 构建（非测试）" go build ./...
  # Go 侧错误文案也要中文（2026-12-09 补）：这条此前只在 web 分片里跑，
  # 于是「只改 Go 代码、只跑 go 分片」时漏检——实测就是这样让半中半英的消息过了本机、
  # 到云端 web job 才被拦下。守卫本身不依赖前端产物，两个分片都跑它是对的。
  run_step "Go 错误文案全中文" python3 "$ROOT/tools/check_go_error_messages.py"
  # 这两道也守 **Go 代码**（backup.go 的目录遍历、Go 侧硬编码上报端点），
  # 与上一条同源：只改 Go 代码、只跑 go 分片时必须能被拦住。
  # 之前它们只挂在 web 分片里，正是「结构性漏检」——同一类问题我上一轮刚修过。
  run_step "备份不遍历库目录" python3 "$ROOT/tools/check_backup_no_walk.py"
  run_step "无遥测（硬编码端点）" python3 "$ROOT/tools/check_no_telemetry.py"
  # 这两道守卫此前只有代码没有可复跑用例（当时 33 道里缺测试的 4 道之一；现在是 41 道）。
  run_step "无遥测守卫的反向测试" python3 "$ROOT/tools/test_check_no_telemetry.py"
  # 「守 Go 代码的检查必须在 go 分片里」这条规律我犯过两次（check_go_error_messages
  # 一次、backup_no_walk 与 no_telemetry 一次）。放错分片不会报错，只会静默不执行，
  # 而本机 all 分片照样跑——所以"本机绿"证明不了分片正确。交给守卫。
  run_step "门禁分片归属" python3 "$ROOT/tools/check_gate_scopes.py"
  # 那道守卫连续两次静默失效，两次都靠手工反向验证才发现——现在有可复跑的测试。
  run_step "分片归属守卫的反向测试" python3 "$ROOT/tools/test_check_gate_scopes.py"
  # 分块判据遇到内层 if/fi 就截断会把 go 块后半段全排除（2026-12-10 实测），
  # 这条自检按嵌套深度核顶层 fi，并验证删掉 go 块末尾守卫能被发现。
  run_step "分片分块深度的自检" python3 "$ROOT/tools/test_check_gate_scopes_depth.py"
  # 这三道测试一直没接进门禁——它们已登记在 workflow 的 paths 里，却从没被执行过。
  # 是 check_gate_paths_coverage 的「守卫与测试都要在门禁里」这条判据抓出来的。
  run_step "注释引用守卫的反向测试（Go 侧守卫）" python3 "$ROOT/tools/test_check_go_error_messages.py"
  run_step "无遥测守卫的 Go 侧归属测试" python3 "$ROOT/tools/test_check_go_guard_coverage.py"
  run_step "剪藏不带 Cookie 守卫的反向测试" python3 "$ROOT/tools/test_check_no_cookie_jar.py"
  # 「读 Go 的守卫必须有归属结论」——靠印象找漏了四次，改成枚举。
  # 它自己也在 go 分片里跑（测试在 web 分片）。
  run_step "读 Go 的守卫都有归属结论" python3 "$ROOT/tools/check_go_guard_coverage.py"
  # PRIVACY.md 写着剪藏「不带 Cookie」，靠的是 http.Client 不配 Jar 这个默认行为。
  # 有人为了记住登录态顺手加一个 Jar，第三方 Cookie 就会静默随请求出去。
  run_step "剪藏不带 Cookie" python3 "$ROOT/tools/check_no_cookie_jar.py"
  # 跨端一致性：命令表要对照 Go 服务方法、快捷键要对照 Go 菜单表。
  # 只改 Go 那半边时，这两道原先（只在 web 分片）不会跑。耗时 ~0.03s。
  run_step "命令表与 Go 服务方法一致" python3 "$ROOT/tools/check_command_parity.py"
  run_step "快捷键单一口径" python3 "$ROOT/tools/check_shortcut_parity.py"
  # go.mod 依赖卫生与 Go 侧 source_type 写入同样只改 Go 就会变。
  run_step "依赖卫生（go.mod）" python3 "$ROOT/tools/check_dependency_hygiene.py"
  run_step "来源标签与 Go 写入类型" python3 "$ROOT/tools/check_source_labels.py"
  # 这两道守的是 Go 源码本身：占位符/坏转义污染、会落进用户数据的英文字面量。
  run_step "源码无占位符或坏转义" python3 "$ROOT/tools/check_source_pollution.py"
  run_step "落进用户数据的文案全中文" python3 "$ROOT/tools/check_user_facing_content.py"

  # 它扫的是 apps/workbench-go 里 Go 文件头部的注释：核对注释引用的 tools/*.py 是否存在。
  # 原先只在 web 分片跑，「只改 Go 注释」时不会执行——由 check_gate_scopes 的枚举抓出来的。
  run_step "注释引用的工具存在" python3 "$ROOT/tools/check_comment_tool_refs.py"

  # 首启五步（导入→转卡→牌堆→评分幂等→导出备份）一直只是一条 go test，却从没进门禁：
  # 「服务层已验」那条证据只能靠谁记得手动跑。它自己 1.3 秒，没理由不带上。
  # 注意：go test 的 -run 写成不存在的用例名时**返回成功**，只打印 [no tests to run]。
  # 2026-12-09 实测：改成 TestNoSuchTestExists 仍然 exit 0——那一步等于什么都没验。
  run_step "首启五步用例确实存在" bash "$ROOT/tools/assert_go_test_matched.sh" TestFirstRunFiveSteps
  run_step "首启五步业务闭环" env KF_FIRSTRUN_E2E=1 go test -count=1 -timeout 180s -run '^TestFirstRunFiveSteps$' .
  run_step "注释引用守卫的反向测试" python3 "$ROOT/tools/test_check_comment_tool_refs.py"
  # 限并发：整棵服务代码的测试并行跑会同时吃 CPU 与内存（本机曾把可用内存压到几百 MB）。
  run_step "Go 单测" go test -p "${KF_GO_PARALLEL:-2}" -parallel "${KF_GO_PARALLEL:-2}" ./...
  # 数据竞争检测（批 3-D1）：与 CI 的 go-race job **同一个脚本**，避免两边口径分叉。
  # 单项在最重的 library 包上要 54 秒（本机实测），所以只在 go 分片里跑；
  # 想跳过用 KF_SKIP_RACE=1（本地快速迭代时用，CI 永远跑）。
  # 基准脚本本身也要跑一次，否则「脚本改坏了」只有手动执行时才发现。
  # 用极短轮数（10x）只验它能不能起跑，不追求数字——数字由 tools/run_benchmarks.sh 专门跑。
  if [ "${KF_SKIP_BENCH:-0}" = "1" ]; then
    echo "跳过基准冒烟（KF_SKIP_BENCH=1）"
  else
    run_step "基准脚本可用性" env BENCHTIME=10x bash "$ROOT/tools/run_benchmarks.sh"
  fi
  if [ "${KF_SKIP_RACE:-0}" = "1" ]; then
    echo "跳过数据竞争检测（KF_SKIP_RACE=1）"
  else
    run_step "数据竞争检测" bash "$ROOT/tools/verify_go_race.sh"
  fi
  # 回环判定要与 TypeScript 逐条对拍：这一条要 Go + 前端 node_modules 两套都在。
  # 它在 go 分片里，因为主要成本是编译 Go；CI 的 go-checks job 先跑过 npm ci。
  cd "$ROOT"
  run_step "回环判定两端对照" node tools/check_loopback_parity.mjs
  # 构建入口本身也要在本地跑：CI 的 go-checks 用 tools/build_workbench_go.sh 产出
  # assets/dist（go test 的嵌入产物）。本地此前只生成绑定、不跑这个脚本，
  # 于是「脚本本身改坏了」只有 CI 能发现——2026-12-03 的口径守卫抓出来的。
  run_step "Go 构建入口（产出前端 bundle 与绑定）" bash "$ROOT/tools/build_workbench_go.sh"
  # 懒加载组件必须真的进了刚产出的 bundle：源码里 7 个 lazy(import(...)) 目标
  # （9 个组件），若某个没落地，安装版点进去就是白屏——浏览器冒烟跑 dev server，
  # 抓不到这类问题。放在构建入口之后：判据依赖 dist。
  run_step "懒加载组件都在产物里" python3 "$ROOT/tools/check_lazy_chunks_present.py"
  run_step "懒加载判据自检" python3 "$ROOT/tools/test_check_lazy_chunks_present.py"
  run_step "前端包体预算" python3 "$ROOT/tools/check_bundle_budget.py"
  run_step "包体预算判据自检" python3 "$ROOT/tools/test_check_bundle_budget.py"
  # 数据安全两条一直只写在差距表里说「有可复跑入口」，却从没进门禁——
  # 备份恢复 0.3 秒、强杀 0.6 秒，零外部依赖，没理由只靠谁记得手动跑。
  # 强杀那条要用构建入口刚产出的 bin/knowflick，所以放在它后面。
  run_step "备份到新目录可恢复" python3 "$ROOT/tools/verify_backup_restore.py"
  run_step "写入中强杀后库可打开" python3 "$ROOT/tools/verify_wal_crash.py" --binary "$ROOT/apps/workbench-go/bin/knowflick"
  # 安装指南的回滚一节要求把 -wal/-shm 整组移走，理由是「只换主库会读回升级后的内容」。
  # 这条断言此前只写在文档里，没有任何东西在它失效时报警。零依赖（纯 SQLite），秒级。
  run_step "回滚前提：只换主库会被 WAL 覆盖" python3 "$ROOT/tools/verify_wal_rollback_premise.py"
  run_step "回滚前提的分辨力对照" python3 "$ROOT/tools/test_verify_wal_rollback_premise.py"
  # WebDAV 前缀验收的断言必须与被测输入独立。实测它曾用同一个变量既喂 --baseurl
  # 又做 grep：改前缀时两处一起变、脚本仍 PASS（同义反复）。这条自检每次真验一次。
  if command -v rclone >/dev/null 2>&1; then
    run_step "WebDAV 前缀断言独立性" python3 "$ROOT/tools/test_verify_webdav_prefix_independence.py"
  else
    echo "跳过 WebDAV 前缀断言自检：没有 rclone"
  fi
  # 复跑安装指南的回滚和撤回步骤。夹具的升级后正文存在已提交的 WAL 中。
  run_step "隔离库回滚并恢复留底" python3 "$ROOT/tools/verify_rollback_steps.py"
  run_step "回滚步骤的故障注入" python3 "$ROOT/tools/test_verify_rollback_steps.py"
  # Wails 绑定 ↔ 前端调用点：Go 方法加了参数而前端没跟上，只有这一档能发现。
  # CI 的 go-checks job 会跑 tools/build_workbench_go.sh（重新生成绑定 + tsc
  # go-preview），本地门禁此前不跑——于是出现「本地绿、CI 红」。这里补上：
  # 重新生成绑定，再拿它类型检查 go-preview。缺 Wails CLI 时明说跳过。
  if command -v wails3 >/dev/null || [[ -x "$(go env GOPATH)/bin/wails3" ]]; then
    export PATH="$(go env GOPATH)/bin:$PATH"
    (
      cd "$ROOT/apps/workbench-go"
      wails3 generate bindings -ts -i -b -names -noevents -d ../workbench/go-preview/bindings
    )
    run_step "go-preview 类型检查（对照新生成的 Wails 绑定）" \
      "$ROOT/apps/workbench/node_modules/.bin/tsc" --project "$ROOT/apps/workbench/go-preview/tsconfig.json"
  else
    echo "跳过 go-preview 绑定类型检查：需要 Wails CLI v3.1.0（go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0）"
  fi
fi

  if [ "$SCOPE" != go ]; then
    # 守卫与冒烟不需要编译 Go：go 分片不跑它们。
  # 脚本里的 bash 陷阱（$VAR 紧跟全角标点会被并进变量名）只在 UTF-8 locale 下复现，
  # 本仓库的脚本里中文很多，顺手在本地门禁里挡一道。
  cd "$ROOT"
  ./tools/lint_shell_vars.sh

  # MCP 是外部 agent 读写这个库的入口，坏掉不会有界面报错——纳入门禁。
  run_step "MCP smoke" node tools/mcp_smoke.mjs
  # 独立临时库的正常实现也必须通过，不能只运行预期失败的退化版本。
  run_step "MCP 独立临时库 smoke" node tools/mcp_server_smoke.mjs

  # 项目授权、撤销与事务审计的反例测试（实际入口接入前也持续验证底层策略）。
  run_step "MCP 项目授权反例" node --test tools/mcp_access_test.mjs
  run_step "MCP 范围化服务端" node --test tools/mcp_scoped_server_test.mjs
  # 旧卡片 MCP 也要遵守同一授权，保留其检索与人工暂存回归。
  run_step "旧卡片 MCP" node --test tools/knowflick-mcp/test.mjs

  # MCP 安装接入（T10，审计 KF-013）：安装用户复制配置就能用——
  # 绝对路径 + --dir 库目录、任意 cwd、默认只读、显式授权写成功、
  # 模块停用后独立进程被阻断。这套不需要浏览器，CI 上也能跑。
  run_step "MCP 安装接入" node tools/mcp_install_smoke.mjs

  # MCP 素材检索的断言**真的**能抓住缺陷吗？
  # 断言「绿」不等于「在守东西」——把实现改回缺陷状态，它可能照样绿。
  # 这一步把实现逐个改坏，确认对应断言会报红。
  run_step "MCP 素材检索反例" node tools/mcp_material_search_reverse_test.mjs

  # 浏览器冒烟的前置：自己起 Vite（不再依赖机器上残留的 dev server）。
  # EXIT 兜底清理：中途任何一步失败都不能把 1420 端口留在占用状态。
  start_ui_server
  trap 'stop_ui_server' EXIT

  # 注意：taste_usability_gate 与 source_matrix_smoke **不在**这里单独跑。
  # 两者都在 run_all_smokes.sh 的 SUITES 里，而 all 分片末尾会整体跑一遍——
  # 之前两处都调，等于同一套冒烟跑两遍，本机内存常年偏低时是实打实的浪费。
  # 只有 all 分片才跑冒烟（web 分片本来就跳过），所以这里不需要补位。


  # 文档一致性：描述「当前状态」的文档里的数字与命令要和实际相符。
  # 输出走 UTF-8 字节：Windows 控制台默认 cp1252，直接 print 中文会 UnicodeEncodeError。
  # 这轮手工核对时发现 README / UI_CONSOLIDATION 写的门禁内容已经差了好几轮——
  # 靠人查迟早会再犯，交给脚本。
  python3 -m unittest discover -s tools -p test_check_doc_consistency.py
  python3 -m unittest discover -s tools -p test_check_doc_paths.py
  python3 -m unittest discover -s tools -p test_check_command_parity.py
  python3 -m unittest discover -s tools -p test_check_release_matrix.py
  python3 -m unittest discover -s tools -p test_check_capability_ids.py
  python3 -m unittest discover -s tools -p test_check_capability_partition.py
  # 这个反向测试不走 unittest（它直接导入守卫模块数登记表），所以直接执行而非 discover。
  python3 tools/test_check_capability_reality.py
  # 数据入口守卫也要验它真抓得住：临时造一个绕开领域层的文件，确认报红后清理。
  python3 tools/test_check_data_entry.py
  python3 -m unittest discover -s tools -p test_workflow_paths.py
  python3 -m unittest discover -s tools -p test_desktop_ci_triggers.py
  python3 -m unittest discover -s tools -p test_check_frontend_error_text.py
  python3 -m unittest discover -s tools -p test_check_user_facing_content.py
  python3 -m unittest discover -s tools -p test_check_source_pollution.py
  python3 -m unittest discover -s tools -p test_check_destructive_confirm.py
  python3 -m unittest discover -s tools -p test_check_test_assertions.py
  python3 -m unittest discover -s tools -p test_check_responsibility.py
  python3 -m unittest discover -s tools -p test_check_design_tokens.py
  python3 -m unittest discover -s tools -p test_check_source_labels.py
  python3 -m unittest discover -s tools -p test_windows_console.py
  # E2 的模型选型判据：带推理的档必须排在纯正文之后、且**要打印出来**。
  # 这条曾经静默跳过后来的 provider，让「E2 通过的是谁」说不清。
  python3 -m unittest discover -s tools -p test_verify_model_endpoint_e2e.py
  python3 tools/check_doc_consistency.py
  # 文档引用的仓库文件必须真实存在：Rust 壳删掉后，现状文档仍拿已删的
  # notes.rs / db.rs 当现行证据——那是伪证据，读者照着找不到东西。
  python3 tools/check_doc_paths.py
  # 桥接命令表必须指向真实存在的后端方法。Tauri 时代的「命令 / build.rs / capability
  # 三处一致」检查随 Rust 壳一起删了——Tauri 的 ACL 确实没有可守的对象，但
  # 「命令表写错方法名」这类问题还在，且运行时才炸。这里补一条 Go 侧的等价守卫。
  python3 tools/check_command_parity.py
  # 菜单快捷键只允许有一处来源（Go 表）：界面提示与菜单加速器曾经各写各的，
  # 漂移过（界面写着 ⌘N，菜单里没有 ⌘N）。这里守住「同一 ID 同一写法」。
  python3 tools/check_shortcut_parity.py
  # 能力编号是唯一权威（docs/product/CAPABILITIES.md）。其他文档引用了不存在的编号，
  # 读者按图索骥就找不到东西——和「引用不存在的文件」是同一类伪证据，只是对象变成了编号。
  python3 tools/check_capability_ids.py
  # 统一功能图谱要把 182 项能力**恰好**分到 14 个域：漏一项读者会以为它不重要，
  # 重一项则「做完了没有」永远说不清。这两种漂移不会让别的东西报错。
  python3 tools/check_capability_partition.py
  # 图谱说「未开始」但实现与用例都在——读到这种文档的接手人会重做一遍。
  python3 tools/check_capability_reality.py
  # CI 调用的脚本本地也得跑——「本地绿、CI 红」就是这么来的。
  python3 tools/check_gate_parity.py
  # 这条守卫的判据是「删 CI 命令会报红」；没有这条测试，那句话从没被执行过。
  python3 tools/test_check_gate_parity.py
  # 依赖更新机制存在、且覆盖在发布的端；go.mod 跑 tidy 幂等（手工改过会漂）。
  python3 tools/check_dependency_hygiene.py
  python3 tools/test_check_dependency_hygiene.py
  # 发布组装链路本地能跑通（脚本存在 ≠ 跑得通）；用非空占位产物空跑并独立核 SHA256。
  python3 tools/check_release_assembly.py
  python3 tools/test_check_release_assembly.py
  # 「菜单里不许出现加速器字面量」那三条判据要有反向测试，否则只是文档承诺。
  # （守卫本体在上面的快捷键盘点跑，这里只补它的测试，不重复跑守卫。）
  python3 tools/test_check_shortcut_parity.py
  # 待发布的 Release 说明顶部必须固定带三段（未签名 / 校验 / 回滚）。
  # 丢了的话用户被 Gatekeeper 拦住时既不知道原因，也不知道能不能退回去。
  # 这里提前发现说明缺失，`--publish` 入口会另行强制检查正式说明。
  python3 tools/check_release_notes_present.py
  python3 tools/check_release_notes_sections.py
  # 上面两道都**有意容许草稿**（版本没 bump 时草稿是唯一可选项）。这道只管一件事：
  # 真要发版时选中项不能是草稿——否则 Release 页会带着「Status: not released」上线。
  python3 tools/check_release_note_is_final.py
  python3 -m unittest discover -s tools -p test_check_release_note_is_final.py
  # 打 tag 走的是另一条 workflow（workbench-release.yml），它此前只跑档位守卫：
  # 版本没同步、或 CHANGELOG 缺本版分节，都要到用户打开 Release 页才发现。
  # 这条守卫钉住「发布链路的上传之前必须自查这两项」。
  python3 tools/check_release_workflow_gates.py
  python3 -m unittest discover -s tools -p test_check_release_workflow_gates.py
  # 上传成功后立刻核对来源时，provenance 可能还在传播：`gh attestation verify` 会短暂报
  # 「no attestation found / 404」。可传播的失败有上限重试，权限/网络这类立刻判红——
  # 边界由假 gh 的四个用例钉住，两种变异（全重试 / 全不重试）实测都会报红。
  python3 -m unittest discover -s tools -p test_verify_release_provenance.py
  # 验收脚本结束自己启动的实例时必须**等到它真的没了**：只发 TERM 就返回过一次，
  # 留下 PPID 已变 1、握着单实例锁 8 小时的孤儿；`--reinstall-only` 当时还整段跳过清理。
  # 用例用真进程钉住这两条（忽略 TERM 的进程只能被兜底 KILL 结束），不需要启动应用。
  python3 -m unittest discover -s tools -p test_verify_macos_acceptance.py
  # 启动测量：**只跑离线口径自检**，不启动应用、不需要 .app。
  # 守的是三条实测教训：锁屏要认出来并关掉内容检查点（否则两项等满超时，
  # 看上去像「启动慢」）；读不到必须记「未测到」，不能折成 0 毫秒的假通过；
  # 平台判断要可打桩（CI 跑 ubuntu，直接读 sys.platform 会让用例在 Linux 上全拿 2）。
  python3 -m unittest discover -s tools -p test_measure_startup_macos.py
  # 界面点击取证（ax_click_macos.swift）的契约自检：只读源码 + 在 macOS 上真编译，
  # 不启动应用。守四条实测教训（入口要 app+AXWindows 双走、要读 AXValue、
  # 找不到要重试、遍历不能按菜单角色剪枝）——每一条都曾让工具静默失灵，
  # 而失灵会把「工具没走到」写成「产品没有这个入口」。
  python3 -m unittest discover -s tools -p test_ax_click_macos.py
  # 重装后从界面读回原库的口径自检：只读源码 + 退出码，不启动应用。
  # 守「判据是侧栏徽标（数据库来源）而不是笔记标题」——编辑器内容不暴露给 AX，
  # 拿标题当判据会假阴性；同时钉住平台条件能注射进子进程。
  python3 -m unittest discover -s tools -p test_verify_reinstall_ui_macos.py
  # 标点挤压那条结论（"text-spacing-trim 在本机零效果"）以前只有一次性记录、没有脚本，
  # 现在有可复跑的宽度测量工具 + 契约自检。工具本身要浏览器，门禁里只跑离线自检。
  python3 -m unittest discover -s tools -p test_check_text_spacing_trim.py
  # Wails 入口在安装崩溃上报和挂载界面前必须设置桌面标记。
  python3 tools/check_shell_marker.py
  python3 -m unittest discover -s tools -p test_check_shell_marker.py
  # 版本号要跨文件同步：package.json 是打包脚本唯一来源，package-lock.json 有两处副本。
  # 切 rc3 时只改一处，`npm ci` 会失败或产物元数据错位，而旧守卫要到打 tag 才报。
  python3 tools/check_version_sync.py
  python3 -m unittest discover -s tools -p test_check_version_sync.py
  # 当前版本必须有自己的 CHANGELOG 分节：rc3 曾有正式发布说明、有 DMG、有 SHA256SUMS，
  # 而 CHANGELOG 里一条 rc3 都没有（rc1/rc2 都有）。GA_PLAN §7 要求「CHANGELOG 分节」，
  # 但「有没有写」只能靠人比对两个文件，此前没有任何东西守着。
  # 判据刻意窄：只对**已有正式说明**的版本要求（草稿不算），且必须锚定 Workbench 前缀
  # （CHANGELOG 里 mac 与 android 是两条版本序列，裸版本号会互相误中）。
  python3 tools/check_changelog_entry.py
  python3 -m unittest discover -s tools -p test_check_changelog_entry.py
  # 可访问性：2026-12-10 复测确认界面内容**确实**对 AX 暴露（此前「读不到」的结论已收回）。
  # 这里只跑**离线**判据自检（打桩探针输出，钉住五种结局：对照失效/无窗口/截断记 SKIP、
  # 真未暴露报红、已暴露通过）。真机那条要 macOS + 已构建 .app + 辅助功能权限，
  # 写在验收索引里手动跑：python3 tools/check_ax_content_exposure.py --app <解出的 .app>
  python3 tools/test_check_ax_content_exposure.py
  # 底图清单与文件必须一一对应：themeImageUrl 直接拼 /bg/<key>.webp，缺文件不会报错，
  # 只在运行时得到一个 404 和空背景；反过来多一张没人用的 webp 只是白占安装包体积。
  python3 tools/check_background_assets.py
  python3 -m unittest discover -s tools -p test_check_background_assets.py
  # D05 画像建议的判据（不需要模型）：模型编造证据 id、非数组、重复证据都必须被拒。
  # 真实模型那条要回环中转，不进默认门禁；这里守住「拒绝了什么」这一半。
  python3 -m unittest discover -s tools -p test_verify_profile_learning_e2e.py
  # 运行时观测「启动后是否对外联网」：check_no_telemetry 只查硬编码端点，自己就写着
  # 「不能据此认为已证明无遥测」。真实那条要启动安装包、几十秒，不进默认门禁；
  # 这里守住过滤判据（回环必须被忽略、公网必须被抓到）与「方法没有分辨力就报错」。
  python3 -m unittest discover -s tools -p test_verify_no_network_on_start.py
  # 隐私页的否定式承诺（「不内置遥测/广告」「更新是手动，没有自动更新器」）:
  # check_no_telemetry 只查硬编码上报端点，**不覆盖自动更新器**。这条补结构侧另一半个。
  python3 tools/check_no_auto_update.py
  python3 -m unittest discover -s tools -p test_check_no_auto_update.py
  # 提交前自查工具的**判据**（不是它本身）：两种漏法各有用例——
  # 改了没暂存（44175227 那次云端红灯的形态）、未跟踪文件没入库。
  # 工具本身要在提交前手动跑（门禁运行时工作树本来就带着改动）。
  python3 -m unittest discover -s tools -p test_check_staged_completeness.py
  # 文档给的命令必须能照抄执行：裸工具名（少 tools/ 前缀）会在仓库根 no such file。
  # 判据只看命令上下文，正文随文提到工具名不算。
  python3 tools/check_doc_tool_paths.py
  python3 -m unittest discover -s tools -p test_check_doc_tool_paths.py
  # 恒绿自检：把源码目录移走后，依赖源码的守卫必须报错而不是报通过。
  # 2026-12-10 实测四个守卫在空扫描时仍报「通过」——那种绿比没有守卫更糟。
  # 门禁跑的是工作树，所以这里必须带 --worktree；否则自检取的是 HEAD 版本，
  # 修复未提交时会误报红（本轮实测踩过）。
  python3 tools/check_empty_scan_guards.py --worktree
  python3 -m unittest discover -s tools -p test_check_empty_scan_guards.py
  # /tmp 存量自检的**判据**（不是它本身）：那工具要在本机手动跑，
  # 云端 /tmp 与本地无关，接进门禁会报与代码无关的红。
  python3 -m unittest discover -s tools -p test_check_tmp_artifacts.py
  # 文档引用的**界面按钮原文**必须能在代码里找到。实测两次踩坑：真人单曾要求
  # 「选项能选、交卷后给出对错与解析」（代码里根本没有），评分档位也写成
  # 「较难/一般/简单」而实际是「重来/较难/良好/容易」四档。照错判据验收会记成产品坏了。
  python3 tools/check_doc_ui_phrases.py
  python3 -m unittest discover -s tools -p test_check_doc_ui_phrases.py
  # 界面里「从某菜单 / 托盘打开某功能」的指路必须指向真实入口。实测三处都指向不存在的东西：
  # 设置页说「从系统托盘呼出胶囊」（Go 壳零托盘实现）、「请从文件菜单打开胶囊」（菜单里没有），
  # Go 端报错文案说「请从应用菜单打开胶囊」（同样没有）。用户照做只会找不到入口。
  python3 tools/check_ui_entry_pointers.py
  python3 tools/test_check_ui_entry_pointers.py
  # 文档对 ADR 状态的转述必须与 ADR 自己的状态行一致。实测过真矛盾：
  # ADR-0043 写着「已接受并实现」，而 P3 规格仍写「尚未被接受、本节仍处阻塞」、
  # 产品 README 仍写「待批准 ADR-0043」——同一件事两边结论相反。
  python3 tools/check_adr_status_claims.py
  python3 tools/test_check_adr_status_claims.py
  # 规格开头的「整体状态」不能与代码事实相反。实测 P2 规格写「都还没有做」，
  # 而七个 WP 的表与 42 个用例都在；P3-3 也写「尚未开工」而实际早已落地。
  python3 tools/check_spec_status_claims.py
  python3 tools/test_check_spec_status_claims.py
  # 共享 Kotlin 模块的「N 项」声明必须与实测一致。实测两处都写 201 项，实跑 467 项
  # （domain 266 / shared-data 164 / shared-ui 17 / desktop 20）。没有 XML 时跳过，不猜。
  # **它在这里从不真核**（2026-12-13 查明）：web 分片不跑 Android jvmTest，
  # 因此这条每次都走「跳过」分支退出 0——门禁日志看着绿，实际一个数字都没比。
  # 不能在这里设 KF_REQUIRE_INPUT=1：CI 的 web job 同样没有 build/test-results，
  # 那样只会制造假红。真正的核对在 Android 那条门禁里（build_android 脚本）。
  python3 tools/check_shared_test_count.py
  python3 tools/test_check_shared_test_count.py
  # 验收索引里点名的每个工具都必须结构上可运行（语法 / 可执行位）。
  # check_acceptance_index 只核文件是否存在，不核工具本身坏没坏。
  python3 tools/check_acceptance_tools_runnable.py
  python3 tools/test_check_acceptance_tools_runnable.py
  # 体积/内存基线的**阈值判据**也要守着：它判定的是 physical footprint，而默认上限
  # 曾是 120 MB——实测只有 37 MB，等于允许涨 3 倍、抓不到回归。这条自检核上限、
  # 两个参数名（旧名 --max-rss-mb 向后兼容）与超限文案是否写明判据。纯静态，不需要产物。
  python3 tools/test_check_release_baseline_threshold.py
  # WP9 验收「应用内关于/隐私入口可打开对应说明」：入口在宿主里，冒烟看不到它。
  python3 tools/check_about_entry.py
  # 验收工具索引不能指向不存在的工具：改名后索引不跟着改，接手的人会照着跑不了的命令折腾。
  python3 tools/check_acceptance_index.py
  python3 tools/test_check_acceptance_index.py
  # 文档里写的"N 个工具"必须与索引实际列出一致——这个数字已经过期过一次（18 vs 20）。
  python3 tools/check_tool_count_claims.py
  python3 tools/test_check_tool_count_claims.py
  # 动态 import 的外部包最容易漏声明：它不在启动时的 vendor 清单里，但许可义务照旧。
  # 曾漏掉 mermaid（文档写"运行时依赖只有 React 家族"）。
  python3 tools/check_dynamic_imports_declared.py
  python3 tools/test_check_dynamic_imports_declared.py
  # 真人单每一项都要在差距表里有落点——OCR 与其余五项都曾因"不属于任何一格"而漏掉。
  python3 tools/check_human_gap_coverage.py
  python3 tools/test_check_human_gap_coverage.py
  # 门槛里提到暂缓平台必须标"暂缓"——第 3 条曾漏标 Windows，读起来像它还在门槛内。
  python3 tools/check_gate_platform_scope.py
  python3 tools/test_check_gate_platform_scope.py
  # 老库升级的逐字比对：只比行数会放过「行数一样但字段被改」这类安静的损坏。
  # 反向测试里有一条钉住实测过的漏检（手写列清单漏了 cards.interval_days）。
  python3 -m unittest discover -s tools -p test_verify_library_upgrade.py
  # dispatch 前的并发预检也要验它真拦得住：同分支连开两轮会让前一轮被取消，
  # 这条坑我踩了两次——所以判据不能只靠记性，得有可复跑的退化测试。
  python3 -m unittest discover -s tools -p test_dispatch_workbench.py
  # 证据表里「这一轮验过某提交」必须真在那一轮历史里：run 的 headSha 只是分支顶端，
  # 我两次把「写这行时手上的最新提交」当成「那一轮验过的提交」（eaaa36e8 / be3322f2）。
  # 守卫本体要 gh 与网络，只在基准机跑；判据逻辑在这里守——用例里钉住了实测出现的那两处错配。
  python3 -m unittest discover -s tools -p test_check_evidence_runs.py
  # 证据行「声称全绿」而 run 实际 failure/cancelled —— 旧判据只比对祖先关系，
  # 回答不了「那一轮到底绿没绿」。这条自检注入成功后也要保证如实失败记录不被误报
  # （第一版用全文匹配，把八行诚实的失败记录全误报了）。
  python3 tools/test_check_evidence_runs_verdict.py
  # 门禁调用的脚本改了必须能触发云端门禁——2026-12-09 实测 61 个里 26 个没登记，
  # 只改它们时云端不会启动，而本机照样绿（本机不看 paths）。它自己也在 paths 里。
  python3 tools/check_gate_paths_coverage.py
  # 全量冒烟不许「缺环境 exit 0」：那样本机 all 分片全绿可能一套都没跑。
  python3 tools/check_smoke_skip_trap.py
  python3 -m unittest discover -s tools -p test_check_smoke_skip_trap.py
  # 同一族：前端靠夹具才跑的用例，夹具变量必须在 CI 里有人设置。
  # 2026-12-11 实测两次假绿——hashParity / goSystemBackup 的 it.skipIf 变量在 CI 从未设置，
  # 于是从未执行；而 test_verify_library_upgrade 那 9 条在无缓存时全跳过、unittest 仍打印 OK。
  python3 tools/check_frontend_skip_fixtures.py
  python3 -m unittest discover -s tools -p test_check_frontend_skip_fixtures.py
  # 门禁脚本自己必须语法正确：我用拼字符串的方式改它时漏过一个闭合引号，
  # 结果整条脚本在 442 行报 unexpected EOF——而那道守卫当时是绿的（它只看调用了谁）。
  # bash -n 只解析不执行，0.01 秒。
  bash -n tools/verify_workbench.sh
  python3 -m unittest discover -s tools -p test_check_gate_paths_coverage.py
  # 「不内置遥测」是对用户的承诺；悄悄加一个上报端点，没有任何测试会红。
  # 这条只认字面量（动态目标看不到），跑绿时它会明说"本次没有可比对的字面量"，
  # 不许把它读成"已证明无遥测"。
  # **守卫本体在 go 分片跑**（它扫的是 Go 与前端生产代码，Go 侧改动走 go 分片）；
  # 这里不再重复跑它，避免同一道检查在两个分片各跑一遍。
  # 备份「按清单采集、不遍历库目录」是个很脆的结构保证：现有用例在两种实现下都通过，
  # 而一旦有人把备份改成扫目录，凭据（credentials/）会静默进包，没有任何测试会红。
  # **守卫本体在 go 分片跑**（它守的是 Go 代码）；这里只跑它的反向测试，
  # 免得同一道守卫在两个分片里各跑一遍。
  python3 -m unittest discover -s tools -p test_check_backup_no_walk.py
  python3 -m unittest discover -s tools -p test_check_release_notes_present.py
  # 「未公证会被拦下、xattr 之后能启动」这两句一直只写在指南里，没被执行过——
  # 之前装的是 curl 下载的包（不带隔离属性），"会被拦下"那一步根本没发生。
  # 需要一次真实 GUI 启动（约 20 秒）且依赖一个已发布安装包，所以**不进每次门禁**：
  # 默认跳过，用 KF_UNSIGNED_INSTALL=1 显式请求。文档索引里仍列为可复跑条目。
  if [ "${KF_UNSIGNED_INSTALL:-0}" = "1" ]; then
    if [ -f "$ROOT/.scratch/published-upgrade/rc2.dmg" ]; then
      run_step "无签名安装指南（隔离属性 + xattr 启动）" \
        python3 "$ROOT/tools/verify_unsigned_install.py" --dmg "$ROOT/.scratch/published-upgrade/rc2.dmg"
    else
      echo "::error::KF_UNSIGNED_INSTALL=1 但找不到 .scratch/published-upgrade/rc2.dmg" >&2
      exit 1
    fi
  else
    echo "SKIP 无签名安装指南验收：默认不跑（设 KF_UNSIGNED_INSTALL=1 显式请求；需一次真实启动）"
  fi
  python3 -m unittest discover -s tools -p test_check_about_entry.py
  python3 -m unittest discover -s tools -p test_check_release_notes_sections.py
  # 发布档位：矩阵 / 组装脚本 / 发布说明三处对「发几个平台」的说法必须一致（ADR-0044）。
  # 矩阵收窄而组装脚本仍要四档，会让打 tag 时在组装阶段直接失败——本仓真实发生过。
  python3 tools/check_release_matrix.py
  # workflow 以 ./ 直接调用的 .sh 必须有可执行位：100644 时 Runner 上直接 126，
  # 而这类问题本地发现不了（本机文件系统可能恰好有 x 位）。2026-12-06 发布演练暴露过一次。
  python3 tools/check_workflow_exec_bits.py
  python3 tools/test_check_workflow_exec_bits.py
  # 界面层不许绕开领域层：同一个业务动作两边各写一份，读写规则会分叉。
  python3 tools/check_data_entry.py
  # 剪藏规则表：前端与 Android 服务同一篇文章，规则必须同源。
  # 此前只在 CI 的 web-checks 里单独跑，本地门禁没有——2026-12-03 的口径守卫抓出来的。
  python3 tools/check_clip_parity.py
  # 它的三条判据（逐条相同 / 大小写一致 / 嗅探窗口对齐）此前只是文档承诺——补反向测试。
  python3 tools/test_check_clip_parity.py
  # 学科契约：契约 JSON 自洽 + Kotlin 内嵌表逐条一致。
  # 与上一条同类——此前只在 android.yml 里跑，本地门禁没有；改 shared 契约时本地看不到问题。
  python3 tools/check_taxonomy.py
  python3 tools/test_check_taxonomy.py
  # 前端把错误原样交给用户的地方也要有中文兜底。
  python3 tools/check_frontend_error_text.py
  # 会**落进用户数据**的文案也要中文（收件箱里直接显示的那些）。
  python3 tools/check_user_facing_content.py
  # 面向用户的错误消息整句英文是同一类问题；扫的是 Go 后端（Rust 壳已随 ADR-0042 删除）。
  python3 tools/check_go_error_messages.py
  # 不可撤销的删除都要有二次确认——「一点即删」用户救不回来。
  python3 tools/check_destructive_confirm.py
  # 源码里不许留「生成时被吃掉」的残留（人名占位符、坏转义）——
  # 两者都静默：能编译、能跑，只有 grep 看得见。退化验证在 test_check_source_pollution.py。
  python3 tools/check_source_pollution.py
  # 这个守卫真的抓得住缺确认的写法吗？把实现改坏，确认守卫会报红。
  python3 tools/destructive_confirm_reverse_test.py
  # 测试里的 expect(...) 都得带 matcher——空断言什么都不检查，测试却照样绿。
  python3 tools/check_test_assertions.py
  # 会被写进库的来源类型都要有中文标签——没登记的类型会显示英文内部名。
  python3 tools/check_source_labels.py
  # 职责边界（T11）：恢复/备份/保存的规则各只能有一处入口，纯规则模块不依赖宿主。
  python3 tools/check_responsibility.py
  # 设计令牌（UI_DESIGN_SPEC_2026-10-19 §2–§4）：圆角只用 4/8px、颜色令牌都得定义、
  # 文字色不用裸 accent、纯文本里不留 Markdown 标记。
  python3 tools/check_design_tokens.py

  # 全部浏览器冒烟：19 套界面级回归。
  # 它们要真实浏览器与运行中的 Vite；**缺任一个现在算失败**（2026-12-09 改，原先 exit 0），
  # 确需跳过要显式设 KF_ALLOW_SMOKE_SKIP=1。所以 CI 只跑 web/go 分片、不跑 all；
  # 在本机，门禁应当把它们一起跑完——否则界面退化只在「谁记得手动跑」时才被发现。
  # 本机跑前记得先起 Vite 并等依赖预热（缺预热会大片报 Failed to fetch …/.vite/deps/）。
  if [ "$SCOPE" = all ]; then ./tools/run_all_smokes.sh; fi
fi
