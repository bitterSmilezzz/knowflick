# ADR-0045：本地持久化任务队列（SQLite jobs，Go 进程内 worker）

- 状态：**已接受**（2026-12-16，依据所有者批准的四场景方案，R0/WP-02 首切片）。
- 影响面：`apps/workbench-go` 新增 `internal/taskqueue`；后续抓取、转写、OCR、嵌入、索引、摘要、同步等后台任务统一走此队列；数据库 schema 后续并入 library 迁移。
- 关联：[2026-12-16 方案 README](../product/plans/2026-12-16/README.md)、[技术选型](../product/plans/2026-12-16/03-TECH-SELECTION.md)（WP-02 / PoC P-02）、[架构设计](../product/plans/2026-12-16/04-ARCHITECTURE.md)。

## 背景

四场景引入大量异步工作：网页抓取/快照、转写、OCR、嵌入、索引、摘要、新闻拉取、同步上传等。当前实现里这些工作散在各服务或前端循环（例如 `Workspace.tsx` 的批量转换逐文件循环），缺少：

- 持久化与崩溃恢复（进程退出后任务丢失或状态不明）；
- 并发上限、优先级、限速/退避、取消、重试与失败记录；
- 与业务写入同事务提交（入队成功但业务回滚，或反过来）；
- 进度可观测与统一失败诊断。

产品红线是本地优先、无我方服务端，因此不引入 Redis/NATS 等外部 broker。

## 决策

在 Go 壳内实现基于 SQLite 的持久化任务队列 `apps/workbench-go/internal/taskqueue`（与业务库共用 `knowflick.db`），由进程内 worker 消费：

1. **表结构**：`jobs` 表（id、kind、priority、payload、state、attempts、max_attempts、next_run_at、lease_owner、lease_until、progress、progress_message、last_error、idempotency_key、created_at、updated_at、started_at、finished_at）与索引（可运行排序、kind/state、租约、幂等键部分唯一索引）。
2. **状态机**：`queued → running → succeeded`，失败可回到 `queued`（指数退避）或进入 `dead`（达到 max_attempts），参与者可 `canceled`。
3. **领取与租约**：`Claim(workerID)` 在一个事务中回收过期租约（未达上限的重新排队、达上限的记 dead）并领取最高优先级、最早到期的可运行任务，设置 `lease_owner/lease_until` 并 `attempts+1`；`Heartbeat` 续租；所有完成/失败/进度写入校验租约持有者，失配返回 `ErrLeaseLost`。
4. **幂等与事务入队**：`IdempotencyKey` 部分唯一索引去重；`EnqueueTx(ctx, tx, input)` 允许与业务写入同事务提交；`Enqueue` 供独立调用。
5. **失败与重试**：`Fail` 记录 `last_error`（截断保留可读摘要），未达上限按 `RetryBase × 2^(attempts-1)` 退避（封顶 `RetryMax`）回到 queued；达到上限进入 dead。租约过期按同样上限规则处理。
6. **可观测**：`SetProgress`/`Heartbeat`/`Get`/`List`/`Counts` 供服务层与前端展示进度/失败；事件推送留给服务层，不把轮询塞进前端数据库。
7. **可注入策略**：`Options` 支持注入时钟、租约时长、退避参数与默认最大尝试次数，测试用假时钟验证租约过期/退避。

已落地（2026-12-16，R0/WP-02 两切片）：

- 队列包与测试：`apps/workbench-go/internal/taskqueue/queue.go`、`apps/workbench-go/internal/taskqueue/queue_test.go`；
- 运行器：`apps/workbench-go/internal/taskqueue/runner.go`（并发 worker、handler 注册表、租约心跳、进度上报、panic 捕获为失败、优雅停止时在途任务重新排队）与 `runner_test.go`；
- 接线：`taskqueue.SchemaSQL` 已并入 `apps/workbench-go/internal/library/schema.go` 的迁移事务（`migrateSchema`），新建/升级资料库自动带 `jobs` 表，`internal/library/taskqueue_schema_test.go` 走真实 `Create` 入口验证可入队/领取/完成；
- 尚未接入具体业务 handler（抓取/转写/索引等）与 Go 服务层/Wails 事件推送；后续工作包按 [实施计划](../product/plans/2026-12-16/05-IMPLEMENTATION-PLAN.md) WP-02/WP-03/04 接入。

## 被拒绝的备选

- **Redis / NATS / 外部消息队列**：引入外部服务与部署成本，违反本地优先与单二进制交付。
- **纯内存 channel/goroutine 队列**：进程退出即丢、无崩溃恢复、无持久失败记录，不能用于转写/同步等长任务。
- **仅靠前端循环/定时器**：WebView 挂起/切页即停，不能后台继续，且把持久化责任放错层。

## 后果

- 正向：异步任务可崩溃恢复、幂等重放、限流退避、可取消、可观测；与业务同事务入队避免「业务成功任务丢」或反向不一致；无外部依赖。
- 代价与注意：
  - SQLite 单写者：任务频繁入队/更新与业务写入共享写锁，需批量事务与短事务；worker 并发上限建议默认 1–2，避免长事务阻塞界面。
  - 后续接线时必须把 `jobs` 表纳入库的迁移/升级快照与备份兼容测试（不能只在运行时临时建表）。
  - `attempts` 在领取时递增，租约过期次数也计入尝试次数；调用方需按任务耗时设置合理租约并通过 `Heartbeat` 续租。
  - Android 侧若恢复需要独立实现等价语义（可将状态机/字段作为契约 parity 测试对象）。

## 验证

- `cd apps/workbench-go && go test -race ./internal/taskqueue/...`：幂等入队、事务回滚、优先级/到期顺序、租约回收与旧 worker 失配、指数退避与 dead、续租/进度/完成、取消、并发领取不重复（20 任务 4 worker）、计数与列表。
- `go vet ./internal/taskqueue/...`、`gofmt` 通过。
