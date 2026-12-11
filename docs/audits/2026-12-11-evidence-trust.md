# 验收证据可信度审计（2026-12-11）

> 这份文档记录一轮**针对「证据是否可信」的审计**，不是功能开发记录。
> 起因：同一类问题在一轮里出现三次——**测试静默跳过，却显示绿**。
> 目标读者是下一个人：照着这里的方法，能自己复核我下的结论是否仍成立。

## 一、审计方法（可直接复跑）

```sh
./tools/verify_workbench.sh web        # 前端 + 守卫
./tools/verify_workbench.sh go         # Go
python3 tools/check_evidence_runs.py   # 证据表的 run/提交对应关系
python3 tools/check_frontend_skip_fixtures.py   # 本轮新增
python3 tools/check_doc_consistency.py # 三类统计口径
```

三类统计的当前值（**都是统计出来的，不是手写**）：

| 统计 | 值 | 口径与理由 |
| --- | --- | --- |
| 前端用例 | **1383** | 含 `it.skipIf`。旧正则漏数 5 条，2026-12-11 已修 |
| Go 用例 | **646** | `^func Test`。**不含** 3 个 `Benchmark`（`b *testing.B`、无断言、只测耗时） |
| 浏览器冒烟 | **19** | 从 `run_all_smokes.sh` 的 `SUITES` 块解析，不是数 `*_smoke.mjs` |

## 二、发现的六处「证据不可信」

### 1. 升级验收取的是被截断的老库

`verify_published_upgrade.py` 原来「一看到 db 文件出现就 terminate」，而老版本首启是**分批建表**。同一个 `workbench-v0.1.0` 三次跑出 **29 / 30 / 45** 张表。

**危害**：拿被半路截断的库去比「升级前后一致」，这个结论不成立——「一致」可能只是两边都不完整。

**修法**：判据改为「表数连续两次采样相同且 > 0」。修后三次均 45。

### 2. 升级工具测试在新机器上 9 条全跳过

夹具指向 `.scratch` 缓存，缓存不在时走 `skipTest`。模拟新机器：`Ran 9 tests / OK (skipped=9)`。

**危害**：它在 `verify_workbench.sh:471` 被直接调用，CI 上同样没有 `.scratch`，**云端一直零覆盖而 job 绿**。

**修法**：缓存缺失时自建最小老库。无缓存模拟现为 `ran=9 skipped=0 failures=0 errors=0`。

### 3 & 4. 两条跨端用例的夹具变量在 CI 从未设置

`KF_GO_HASH_FIXTURE`、`KF_GO_SYSTEM_BACKUP_FIXTURE` 在 workflow 里出现 **0 次**，于是 `hashParity` / `goSystemBackup` 的那几条只在本地跑过。

**修法**：CI 补一步「先 Go 导出夹具、再带变量跑前端用例」。CI 日志实证：有夹具的步骤里 `✓ hashParity (1 test)`，前端门禁 job 里 `↓ 1 skipped`。

### 5. 用例统计漏数 `it.skipIf`

正则要求 `it` 后紧跟 `(`，而 `it.skipIf(!x)(...)` 里是 `.`——漏掉 5 条，**恰好是上面那几条「靠夹具才跑」的用例**。1378 → 1383。

### 6. 我自己写的自检自欺

第一版自检把正则**抄了一份**进测试文件。变异（改坏实现里的正则）照样通过——测的是副本，不是被测代码。

**修法**：抽出 `count_tests_in_text()` 让自检调用。变异现在如实报「AssertionError: 1 != 2」。

## 三、避免复发的自动判据

新增 `check_frontend_skip_fixtures.py`，已接进门禁：

- 扫前端所有 `it.skipIf`，取出依赖的变量名（支持三种写法：直接写、先赋局部变量、多个各依赖一个）；
- 该变量必须在 CI 出现，或在 `EXEMPT_WITH_REASON` 里写明为什么不需要跑；
- **反向验证**：模拟修复前状态（CI 无任何夹具变量），精确报出 hashParity 与 goSystemBackup 两个文件、退出码 1。

**不覆盖**（写进 docstring，别高估它）：
- Go 侧 55 处 `t.Skip`——逐条查过的分布是导出夹具 22 / 真实语音 4 / 真实图片 OCR 5 / 其它环境变量 6 / 仅 macOS 3 / 文件系统能力 4 / 真实 IMAP 1 / 真实同步对端 1 / 生成模式与 PDFKit 各 1，**没有一处是「跨端互操作但因 CI 不设变量而从未执行」**；
- 「变量设了但值不对」。

## 四、仍未解决（别以为审计做完了就能发）

1. **`KF_GO_SQLITE_BACKUP_FIXTURE` 那条旧用例仍跳过**——不是「链路断了」（**这个说法我当天核实后推翻了**：纯 Go 的 `BuildFixtureLibrary` 就能生成 10,762 字节夹具，不需要 Rust），而是**断言绑定特定夹具**（写死顺序、`deletedAt: 1700000000004`、`subscriptionsExcluded: 1`）。我另写了一条按 id 断言的解耦用例顶上，旧那条原样保留并加注。
2. E3 真人七项、真实 IMAP / 扫描件 OCR / 真实 Nextcloud 与 S3 对端、外部密码学评审、图标再分发授权、胶囊菜单与托盘取舍 —— 全部仍待外部条件或所有者决定。
3. 三类统计如今自洽，但**基线数字会随测量条件漂移**（物理占用已从 37 变 39–40 MB）。看到旧数字先重跑工具，别直接引用。

## 五、复核本审计结论的最快路径

```sh
# 1. 看守卫是否能抓到「假绿」
python3 tools/test_check_frontend_skip_fixtures.py

# 2. 看统计口径是否仍自洽
python3 tools/check_doc_consistency.py

# 3. 看证据表的 run 与提交是否仍对得上（需 gh 登录）
python3 tools/check_evidence_runs.py

# 4. 看老库升级是否仍稳定（需先出包）
python3 tools/verify_published_upgrade.py --all-tags --new-binary <解出的二进制>
```
