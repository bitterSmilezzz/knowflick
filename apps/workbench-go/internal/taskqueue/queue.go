// Package taskqueue 提供基于 SQLite 的本地持久化任务队列。
// 队列与业务数据可共用同一个库：入队支持在调用方事务里与业务写入原子提交。
package taskqueue

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type State string

const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StateSucceeded State = "succeeded"
	StateDead      State = "dead"
	StateCanceled  State = "canceled"
)

// 优先级数值越大越先执行：用户主动操作优先于后台抓取与索引任务。
const (
	PriorityLow        = 10
	PriorityBackground = 40
	PriorityForeground = 80
	PriorityUser       = 100
)

var (
	// ErrLeaseLost 表示任务已不在当前 worker 手中（被取消、租约过期被回收或被重分配）。
	ErrLeaseLost = errors.New("任务租约已失效（已被取消或重新分配）")
)

// Options 允许宿主注入时钟与策略；零值使用默认配置。
type Options struct {
	Now                func() time.Time
	Lease              time.Duration
	RetryBase          time.Duration
	RetryMax           time.Duration
	DefaultMaxAttempts int
}

func (o Options) withDefaults() Options {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Lease <= 0 {
		o.Lease = 2 * time.Minute
	}
	if o.RetryBase <= 0 {
		o.RetryBase = 5 * time.Second
	}
	if o.RetryMax <= 0 {
		o.RetryMax = 30 * time.Minute
	}
	if o.DefaultMaxAttempts <= 0 {
		o.DefaultMaxAttempts = 3
	}
	return o
}

type Queue struct {
	db                 *sql.DB
	now                func() time.Time
	lease              time.Duration
	retryBase          time.Duration
	retryMax           time.Duration
	defaultMaxAttempts int
}

type Job struct {
	ID              string `json:"id"`
	Kind            string `json:"kind"`
	Priority        int    `json:"priority"`
	Payload         string `json:"payload"`
	State           State  `json:"state"`
	Attempts        int    `json:"attempts"`
	MaxAttempts     int    `json:"maxAttempts"`
	NextRunAt       int64  `json:"nextRunAt"`
	LeaseOwner      string `json:"leaseOwner,omitempty"`
	LeaseUntil      int64  `json:"leaseUntil"`
	Progress        int    `json:"progress"`
	ProgressMessage string `json:"progressMessage"`
	LastError       string `json:"lastError"`
	IdempotencyKey  string `json:"idempotencyKey,omitempty"`
	CreatedAt       int64  `json:"createdAt"`
	UpdatedAt       int64  `json:"updatedAt"`
	StartedAt       *int64 `json:"startedAt"`
	FinishedAt      *int64 `json:"finishedAt"`
}

type JobInput struct {
	Kind           string
	Priority       int
	Payload        string
	IdempotencyKey string
	MaxAttempts    int
	// NextRunAt 是绝对毫秒时间戳；<= 0 表示立即可运行。
	NextRunAt int64
}

type Filter struct {
	Kind  string
	State State
	Limit int
}

const jobColumns = "id,kind,priority,payload,state,attempts,max_attempts,next_run_at,lease_owner," +
	"lease_until,progress,progress_message,last_error,idempotency_key,created_at,updated_at,started_at,finished_at"

// SchemaSQL 是任务队列的表结构；与资料库其它 DDL 一样用 IF NOT EXISTS，可在迁移事务里幂等执行。
const SchemaSQL = `
CREATE TABLE IF NOT EXISTS jobs (
    id               TEXT PRIMARY KEY,
    kind             TEXT NOT NULL,
    priority         INTEGER NOT NULL DEFAULT 0,
    payload          TEXT NOT NULL DEFAULT '',
    state            TEXT NOT NULL DEFAULT 'queued',
    attempts         INTEGER NOT NULL DEFAULT 0,
    max_attempts     INTEGER NOT NULL DEFAULT 3,
    next_run_at      INTEGER NOT NULL DEFAULT 0,
    lease_owner      TEXT NOT NULL DEFAULT '',
    lease_until      INTEGER NOT NULL DEFAULT 0,
    progress         INTEGER NOT NULL DEFAULT 0,
    progress_message TEXT NOT NULL DEFAULT '',
    last_error       TEXT NOT NULL DEFAULT '',
    idempotency_key  TEXT NOT NULL DEFAULT '',
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL,
    started_at       INTEGER,
    finished_at      INTEGER
);
CREATE INDEX IF NOT EXISTS idx_jobs_runnable ON jobs(state, next_run_at, priority DESC, created_at);
CREATE INDEX IF NOT EXISTS idx_jobs_kind ON jobs(kind, state);
CREATE INDEX IF NOT EXISTS idx_jobs_lease ON jobs(state, lease_until);
CREATE UNIQUE INDEX IF NOT EXISTS idx_jobs_idempotency ON jobs(idempotency_key) WHERE idempotency_key <> '';
CREATE TABLE IF NOT EXISTS job_pauses (
    kind      TEXT PRIMARY KEY,
    paused_at INTEGER NOT NULL
);
`

func EnsureSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("任务队列需要数据库连接")
	}
	_, err := db.ExecContext(ctx, SchemaSQL)
	return err
}

func New(ctx context.Context, db *sql.DB, opts Options) (*Queue, error) {
	if db == nil {
		return nil, errors.New("任务队列需要数据库连接")
	}
	if err := EnsureSchema(ctx, db); err != nil {
		return nil, err
	}
	o := opts.withDefaults()
	return &Queue{
		db:                 db,
		now:                o.Now,
		lease:              o.Lease,
		retryBase:          o.RetryBase,
		retryMax:           o.RetryMax,
		defaultMaxAttempts: o.DefaultMaxAttempts,
	}, nil
}

func (q *Queue) nowMillis() int64 { return q.now().UnixMilli() }

// Lease 是队列当前的任务租约时长，供 worker 计算心跳间隔。
func (q *Queue) Lease() time.Duration { return q.lease }

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type rowScanner interface {
	Scan(...any) error
}

func scanJob(s rowScanner) (Job, error) {
	var job Job
	var state string
	var started, finished sql.NullInt64
	err := s.Scan(
		&job.ID, &job.Kind, &job.Priority, &job.Payload, &state, &job.Attempts, &job.MaxAttempts,
		&job.NextRunAt, &job.LeaseOwner, &job.LeaseUntil, &job.Progress, &job.ProgressMessage,
		&job.LastError, &job.IdempotencyKey, &job.CreatedAt, &job.UpdatedAt, &started, &finished,
	)
	if err != nil {
		return Job{}, err
	}
	job.State = State(state)
	if started.Valid {
		v := started.Int64
		job.StartedAt = &v
	}
	if finished.Valid {
		v := finished.Int64
		job.FinishedAt = &v
	}
	return job, nil
}

func (q *Queue) Enqueue(ctx context.Context, in JobInput) (Job, bool, error) {
	return q.enqueue(ctx, q.db, in)
}

// EnqueueTx 允许把入队与业务写入放进同一个事务：要么都成功，要么都不生效。
func (q *Queue) EnqueueTx(ctx context.Context, tx *sql.Tx, in JobInput) (Job, bool, error) {
	if tx == nil {
		return Job{}, false, errors.New("入队事务不能为空")
	}
	return q.enqueue(ctx, tx, in)
}

func (q *Queue) enqueue(ctx context.Context, ex sqlExecutor, in JobInput) (Job, bool, error) {
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return Job{}, false, errors.New("任务类型不能为空")
	}
	key := strings.TrimSpace(in.IdempotencyKey)
	maxAttempts := in.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = q.defaultMaxAttempts
	}
	now := q.nowMillis()
	nextRunAt := in.NextRunAt
	if nextRunAt <= 0 {
		nextRunAt = now
	}
	id := uuid.NewString()
	res, err := ex.ExecContext(ctx,
		`INSERT OR IGNORE INTO jobs (id,kind,priority,payload,state,attempts,max_attempts,next_run_at,created_at,updated_at,idempotency_key)
		 VALUES (?,?,?,?,'queued',0,?,?,?,?,?)`,
		id, kind, in.Priority, in.Payload, maxAttempts, nextRunAt, now, now, key)
	if err != nil {
		return Job{}, false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return Job{}, false, err
	}
	if affected == 0 {
		if key == "" {
			return Job{}, false, fmt.Errorf("写入任务失败")
		}
		existing, err := scanJob(ex.QueryRowContext(ctx,
			`SELECT `+jobColumns+` FROM jobs WHERE idempotency_key = ?`, key))
		if err != nil {
			return Job{}, false, err
		}
		return existing, false, nil
	}
	job, err := scanJob(ex.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if err != nil {
		return Job{}, false, err
	}
	return job, true, nil
}

// Pause 暂停一个任务类型的领取：已在队列里的该类任务保持 queued 不动，
// 恢复前不会被 Claim 领走；其他类型照常运行。幂等。
func (q *Queue) Pause(ctx context.Context, kind string) error {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return errors.New("暂停任务需要任务类型")
	}
	_, err := q.db.ExecContext(ctx,
		`INSERT INTO job_pauses (kind, paused_at) VALUES (?, ?) ON CONFLICT(kind) DO NOTHING`,
		kind, q.nowMillis())
	return err
}

// Resume 恢复一个被暂停的任务类型；返回是否真的从暂停态恢复。
func (q *Queue) Resume(ctx context.Context, kind string) (bool, error) {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return false, errors.New("恢复任务需要任务类型")
	}
	res, err := q.db.ExecContext(ctx, `DELETE FROM job_pauses WHERE kind = ?`, kind)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// PausedKinds 列出当前被暂停的任务类型（按类型名排序）。
func (q *Queue) PausedKinds(ctx context.Context) ([]string, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT kind FROM job_pauses ORDER BY kind`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var kind string
		if err := rows.Scan(&kind); err != nil {
			return nil, err
		}
		out = append(out, kind)
	}
	return out, rows.Err()
}

// Claim 领取一个到期的 queued 任务并标为 running（attempts+1）。
// 领取前会回收租约过期的 running 任务：未达上限的重新排队，达上限的记 dead。
// 没有可运行任务时返回 (nil, nil)。
func (q *Queue) Claim(ctx context.Context, workerID string) (*Job, error) {
	workerID = strings.TrimSpace(workerID)
	if workerID == "" {
		return nil, errors.New("领取任务需要 worker 标识")
	}
	now := q.nowMillis()
	// 空闲时不要开写事务：后台 Runner 每 250ms 领取一次，若空队列也执行
	// UPDATE/BEGIN 会周期性拿写锁，与其他读后写事务（同步/保存）在 SQLite 上
	// 形成升级竞争并立即返回 SQLITE_BUSY。先用只读查询确认有可领取任务或过期租约。
	var hasWork bool
	if err := q.db.QueryRowContext(ctx,
		`SELECT EXISTS(
			SELECT 1 FROM jobs WHERE state = 'running' AND lease_until <= ?
			UNION ALL
			SELECT 1 FROM jobs WHERE state = 'queued' AND next_run_at <= ?
			  AND kind NOT IN (SELECT kind FROM job_pauses)
		)`, now, now).Scan(&hasWork); err != nil {
		return nil, err
	}
	if !hasWork {
		return nil, nil
	}
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`UPDATE jobs
		 SET state = CASE WHEN attempts >= max_attempts THEN 'dead' ELSE 'queued' END,
		     last_error = CASE WHEN attempts >= max_attempts THEN '任务租约过期（达到最大尝试次数）' ELSE last_error END,
		     finished_at = CASE WHEN attempts >= max_attempts THEN ? ELSE finished_at END,
		     next_run_at = CASE WHEN attempts >= max_attempts THEN next_run_at ELSE ? END,
		     lease_owner = '', lease_until = 0, updated_at = ?
		 WHERE state = 'running' AND lease_until <= ?`,
		now, now, now, now); err != nil {
		return nil, err
	}
	job, err := scanJob(tx.QueryRowContext(ctx,
		`UPDATE jobs
		 SET state = 'running', lease_owner = ?, lease_until = ?, attempts = attempts + 1,
		     started_at = COALESCE(started_at, ?), updated_at = ?
		 WHERE id = (
		     SELECT id FROM jobs
		     WHERE state = 'queued' AND next_run_at <= ?
		       AND kind NOT IN (SELECT kind FROM job_pauses)
		     ORDER BY priority DESC, next_run_at ASC, created_at ASC, id ASC
		     LIMIT 1
		 )
		 RETURNING `+jobColumns,
		workerID, now+q.lease.Milliseconds(), now, now, now))
	if errors.Is(err, sql.ErrNoRows) {
		// 回收过期租约的 UPDATE 也要提交；直接 return 会让它随事务回滚。
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &job, nil
}

func (q *Queue) Heartbeat(ctx context.Context, id, workerID string, extend time.Duration) error {
	if extend <= 0 {
		extend = q.lease
	}
	now := q.nowMillis()
	res, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET lease_until = ?, updated_at = ? WHERE id = ? AND state = 'running' AND lease_owner = ?`,
		now+extend.Milliseconds(), now, id, workerID)
	return requireAffected(res, err)
}

func (q *Queue) SetProgress(ctx context.Context, id, workerID string, progress int, message string) error {
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	message = truncateRunes(strings.TrimSpace(message), 500)
	now := q.nowMillis()
	res, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET progress = ?, progress_message = ?, updated_at = ? WHERE id = ? AND state = 'running' AND lease_owner = ?`,
		progress, message, now, id, workerID)
	return requireAffected(res, err)
}

func (q *Queue) Complete(ctx context.Context, id, workerID string) error {
	now := q.nowMillis()
	res, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET state = 'succeeded', progress = 100, progress_message = '',
		 lease_owner = '', lease_until = 0, finished_at = ?, updated_at = ?
		 WHERE id = ? AND state = 'running' AND lease_owner = ?`,
		now, now, id, workerID)
	return requireAffected(res, err)
}

// Fail 记录一次失败：未达 max_attempts 的任务按指数退避回到 queued，
// 达到上限的任务进入 dead 并保留错误摘要。调用方必须仍持有该任务的租约。
func (q *Queue) Fail(ctx context.Context, id, workerID, message string) (Job, error) {
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return Job{}, err
	}
	defer tx.Rollback()

	current, err := scanJob(tx.QueryRowContext(ctx,
		`SELECT `+jobColumns+` FROM jobs WHERE id = ? AND state = 'running' AND lease_owner = ?`, id, workerID))
	if errors.Is(err, sql.ErrNoRows) {
		return Job{}, ErrLeaseLost
	}
	if err != nil {
		return Job{}, err
	}
	now := q.nowMillis()
	msg := truncateRunes(strings.TrimSpace(message), 2000)
	nextState := StateQueued
	nextRunAt := now + q.backoff(current.Attempts).Milliseconds()
	var finishedAt any
	if current.Attempts >= current.MaxAttempts {
		nextState = StateDead
		nextRunAt = current.NextRunAt
		finishedAt = now
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE jobs SET state = ?, last_error = ?, next_run_at = ?, finished_at = ?,
		 lease_owner = '', lease_until = 0, updated_at = ?
		 WHERE id = ? AND state = 'running' AND lease_owner = ?`,
		string(nextState), msg, nextRunAt, finishedAt, now, id, workerID); err != nil {
		return Job{}, err
	}
	updated, err := scanJob(tx.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if err != nil {
		return Job{}, err
	}
	if err := tx.Commit(); err != nil {
		return Job{}, err
	}
	return updated, nil
}

// Retry 把一条 dead（失败到上限）的任务重新放回队列，用于诊断面板的「重试」入口。
// 次数清零、退避归零、错误摘要清空：重试是一次全新的执行，不继承上一次的失败计数。
// 只允许 dead：queued/running 本来就在队列里，succeeded 不该重跑。返回是否真的发生了变化。
func (q *Queue) Retry(ctx context.Context, id string) (bool, error) {
	now := q.nowMillis()
	res, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET state = 'queued', attempts = 0, next_run_at = 0, last_error = '',
		 lease_owner = '', lease_until = 0, progress = 0, progress_message = '', finished_at = NULL, updated_at = ?
		 WHERE id = ? AND state = 'dead'`,
		now, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// Cancel 取消 queued 或 running 的任务；返回是否真的发生了状态变化。
// 正在运行的 worker 之后的 Complete/Fail/Heartbeat 会得到 ErrLeaseLost。
func (q *Queue) Cancel(ctx context.Context, id string) (bool, error) {
	now := q.nowMillis()
	res, err := q.db.ExecContext(ctx,
		`UPDATE jobs SET state = 'canceled', lease_owner = '', lease_until = 0, finished_at = ?, updated_at = ?
		 WHERE id = ? AND state IN ('queued','running')`,
		now, now, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (q *Queue) Get(ctx context.Context, id string) (*Job, error) {
	job, err := scanJob(q.db.QueryRowContext(ctx, `SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (q *Queue) List(ctx context.Context, f Filter) ([]Job, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := `SELECT ` + jobColumns + ` FROM jobs`
	var clauses []string
	var args []any
	if f.Kind != "" {
		clauses = append(clauses, "kind = ?")
		args = append(args, f.Kind)
	}
	if f.State != "" {
		clauses = append(clauses, "state = ?")
		args = append(args, string(f.State))
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY created_at DESC, id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := q.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Job, 0)
	for rows.Next() {
		job, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, job)
	}
	return out, rows.Err()
}

func (q *Queue) Counts(ctx context.Context) (map[State]int, error) {
	rows, err := q.db.QueryContext(ctx, `SELECT state, COUNT(*) FROM jobs GROUP BY state`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[State]int{
		StateQueued: 0, StateRunning: 0, StateSucceeded: 0, StateDead: 0, StateCanceled: 0,
	}
	for rows.Next() {
		var state string
		var count int
		if err := rows.Scan(&state, &count); err != nil {
			return nil, err
		}
		out[State(state)] = count
	}
	return out, rows.Err()
}

func (q *Queue) backoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	delay := q.retryBase
	for i := 1; i < attempts; i++ {
		if delay >= q.retryMax/2 {
			return q.retryMax
		}
		delay *= 2
	}
	if delay > q.retryMax {
		return q.retryMax
	}
	return delay
}

func requireAffected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrLeaseLost
	}
	return nil
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit <= 0 {
		return ""
	}
	return string(runes[:limit]) + "…"
}
