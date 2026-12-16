// Package feeds 保存新闻信息流来源配置与轻量条目（WP-01/WP-06）。
// 条目不默认写入知识资产：state=saved/收藏 后才由上层提升为碎片/笔记。
package feeds

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"knowflick.local/workbench-go/internal/fragments"
)

const (
	TypeRSS     = "rss"
	TypeX       = "x"
	TypeFinance = "finance"
	TypeOther   = "other"

	StatusIdle         = "idle"
	StatusOK           = "ok"
	StatusPartial      = "partial"
	StatusError        = "error"
	StatusUnauthorized = "unauthorized"
	StatusRateLimited  = "rate_limited"

	ItemUnread   = "unread"
	ItemRead     = "read"
	ItemSaved    = "saved"
	ItemArchived = "archived"
)

type Source struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Title           string `json:"title"`
	TargetURL       string `json:"targetUrl"`
	CredentialRef   string `json:"credentialRef"`
	IntervalMinutes int    `json:"intervalMinutes"`
	FiltersJSON     string `json:"filtersJson"`
	RetentionDays   int    `json:"retentionDays"`
	Enabled         bool   `json:"enabled"`
	LastCursor      string `json:"lastCursor"`
	LastStatus      string `json:"lastStatus"`
	LastError       string `json:"lastError"`
	LastSuccessAt   int64  `json:"lastSuccessAt"`
	LastPolledAt    int64  `json:"lastPolledAt"`
	CreatedAt       int64  `json:"createdAt"`
	UpdatedAt       int64  `json:"updatedAt"`
}

type SourceInput struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Title           string `json:"title"`
	TargetURL       string `json:"targetUrl"`
	CredentialRef   string `json:"credentialRef"`
	IntervalMinutes int    `json:"intervalMinutes"`
	FiltersJSON     string `json:"filtersJson"`
	RetentionDays   int    `json:"retentionDays"`
	Enabled         *bool  `json:"enabled"`
}

type PollResult struct {
	Status   string
	Error    string
	Cursor   string
	PolledAt int64
	Success  bool
}

type Item struct {
	ID            string `json:"id"`
	SourceID      string `json:"sourceId"`
	GUID          string `json:"guid"`
	URL           string `json:"url"`
	NormalizedURL string `json:"normalizedUrl"`
	Title         string `json:"title"`
	Summary       string `json:"summary"`
	Author        string `json:"author"`
	PublishedAt   int64  `json:"publishedAt"`
	FetchedAt     int64  `json:"fetchedAt"`
	ContentHash   string `json:"contentHash"`
	State         string `json:"state"`
	SnapshotRef   string `json:"snapshotRef"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type ItemInput struct {
	ID          string
	SourceID    string
	GUID        string
	URL         string
	Title       string
	Summary     string
	Author      string
	PublishedAt int64
	ContentHash string
}

type ItemFilter struct {
	SourceID string `json:"sourceId"`
	State    string `json:"state"`
	Limit    int    `json:"limit"`
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS feed_sources (
    id               TEXT PRIMARY KEY,
    type             TEXT NOT NULL DEFAULT 'rss',
    title            TEXT NOT NULL DEFAULT '',
    target_url       TEXT NOT NULL DEFAULT '',
    credential_ref   TEXT NOT NULL DEFAULT '',
    interval_minutes INTEGER NOT NULL DEFAULT 360,
    filters_json     TEXT NOT NULL DEFAULT '{}',
    retention_days   INTEGER NOT NULL DEFAULT 30,
    enabled          INTEGER NOT NULL DEFAULT 1,
    last_cursor      TEXT NOT NULL DEFAULT '',
    last_status      TEXT NOT NULL DEFAULT 'idle',
    last_error       TEXT NOT NULL DEFAULT '',
    last_success_at  INTEGER NOT NULL DEFAULT 0,
    last_polled_at   INTEGER NOT NULL DEFAULT 0,
    created_at       INTEGER NOT NULL,
    updated_at       INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS feed_items (
    id             TEXT PRIMARY KEY,
    source_id      TEXT NOT NULL REFERENCES feed_sources(id) ON DELETE CASCADE,
    guid           TEXT NOT NULL DEFAULT '',
    url            TEXT NOT NULL DEFAULT '',
    normalized_url TEXT NOT NULL DEFAULT '',
    title          TEXT NOT NULL DEFAULT '',
    summary        TEXT NOT NULL DEFAULT '',
    author         TEXT NOT NULL DEFAULT '',
    published_at   INTEGER NOT NULL DEFAULT 0,
    fetched_at     INTEGER NOT NULL,
    content_hash   TEXT NOT NULL DEFAULT '',
    state          TEXT NOT NULL DEFAULT 'unread',
    snapshot_ref   TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_feed_items_source_published ON feed_items(source_id, published_at DESC, id);
CREATE INDEX IF NOT EXISTS idx_feed_items_state ON feed_items(state, published_at DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_feed_items_guid ON feed_items(source_id, guid) WHERE guid <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_feed_items_url ON feed_items(source_id, normalized_url) WHERE normalized_url <> '';
`

func validSourceType(t string) bool {
	return t == TypeRSS || t == TypeX || t == TypeFinance || t == TypeOther
}

func validSourceStatus(status string) bool {
	switch status {
	case StatusIdle, StatusOK, StatusPartial, StatusError, StatusUnauthorized, StatusRateLimited:
		return true
	}
	return false
}

func validItemState(state string) bool {
	return state == ItemUnread || state == ItemRead || state == ItemSaved || state == ItemArchived
}

const sourceColumns = "id,type,title,target_url,credential_ref,interval_minutes,filters_json,retention_days,enabled,last_cursor,last_status,last_error,last_success_at,last_polled_at,created_at,updated_at"
const itemColumns = "id,source_id,guid,url,normalized_url,title,summary,author,published_at,fetched_at,content_hash,state,snapshot_ref,created_at,updated_at"

func scanSource(s interface{ Scan(...any) error }) (Source, error) {
	var item Source
	var enabled int
	err := s.Scan(&item.ID, &item.Type, &item.Title, &item.TargetURL, &item.CredentialRef,
		&item.IntervalMinutes, &item.FiltersJSON, &item.RetentionDays, &enabled,
		&item.LastCursor, &item.LastStatus, &item.LastError, &item.LastSuccessAt,
		&item.LastPolledAt, &item.CreatedAt, &item.UpdatedAt)
	item.Enabled = enabled != 0
	return item, err
}

// SaveSource 新增或更新订阅源（按 ID upsert）。凭据只保存引用名，不保存密钥本体。
func SaveSource(ctx context.Context, db *sql.DB, in SourceInput, now int64) (Source, error) {
	kind := strings.TrimSpace(in.Type)
	if kind == "" {
		kind = TypeRSS
	}
	if !validSourceType(kind) {
		return Source{}, errors.New("订阅源类型无效")
	}
	interval := in.IntervalMinutes
	if interval < 0 {
		return Source{}, errors.New("订阅刷新间隔不能为负")
	}
	if interval == 0 {
		interval = 360
	}
	retention := in.RetentionDays
	if retention < 0 {
		return Source{}, errors.New("保留天数不能为负")
	}
	if retention == 0 {
		retention = 30
	}
	filters := strings.TrimSpace(in.FiltersJSON)
	if filters == "" {
		filters = "{}"
	}
	if !json.Valid([]byte(filters)) || !strings.HasPrefix(filters, "{") {
		return Source{}, errors.New("订阅源过滤规则必须是合法 JSON 对象")
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if _, err := db.ExecContext(ctx,
		`INSERT INTO feed_sources (id, type, title, target_url, credential_ref, interval_minutes, filters_json, retention_days, enabled, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?)
		 ON CONFLICT(id) DO UPDATE SET type = excluded.type, title = excluded.title, target_url = excluded.target_url,
		 credential_ref = excluded.credential_ref, interval_minutes = excluded.interval_minutes, filters_json = excluded.filters_json,
		 retention_days = excluded.retention_days, enabled = excluded.enabled, updated_at = excluded.updated_at`,
		id, kind, strings.TrimSpace(in.Title), strings.TrimSpace(in.TargetURL), strings.TrimSpace(in.CredentialRef),
		interval, filters, retention, boolInt(enabled), now, now); err != nil {
		return Source{}, err
	}
	got, err := GetSource(ctx, db, id)
	if err != nil {
		return Source{}, err
	}
	if got == nil {
		return Source{}, errors.New("订阅源保存失败")
	}
	return *got, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func GetSource(ctx context.Context, db *sql.DB, id string) (*Source, error) {
	item, err := scanSource(db.QueryRowContext(ctx, "SELECT "+sourceColumns+" FROM feed_sources WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func ListSources(ctx context.Context, db *sql.DB, includeDisabled bool) ([]Source, error) {
	query := "SELECT " + sourceColumns + " FROM feed_sources"
	if !includeDisabled {
		query += " WHERE enabled = 1"
	}
	query += " ORDER BY created_at ASC, id ASC"
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Source, 0)
	for rows.Next() {
		item, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RecordPollResult 记录一次拉取的真实状态；成功时推进游标与 last_success_at，失败保留上次成功信息。
func RecordPollResult(ctx context.Context, db *sql.DB, sourceID string, result PollResult, now int64) error {
	status := strings.TrimSpace(result.Status)
	if status == "" {
		if result.Success {
			status = StatusOK
		} else {
			status = StatusError
		}
	}
	if !validSourceStatus(status) {
		return errors.New("订阅源拉取状态无效")
	}
	if result.Success {
		_, err := db.ExecContext(ctx,
			`UPDATE feed_sources SET last_cursor = ?, last_status = ?, last_error = '', last_success_at = ?,
			 last_polled_at = ?, updated_at = ? WHERE id = ?`,
			strings.TrimSpace(result.Cursor), status, polledOrNow(result, now), polledOrNow(result, now), now, sourceID)
		return err
	}
	_, err := db.ExecContext(ctx,
		`UPDATE feed_sources SET last_status = ?, last_error = ?, last_polled_at = ?, updated_at = ? WHERE id = ?`,
		status, strings.TrimSpace(result.Error), polledOrNow(result, now), now, sourceID)
	return err
}

func polledOrNow(result PollResult, now int64) int64 {
	if result.PolledAt > 0 {
		return result.PolledAt
	}
	return now
}

func scanItem(s interface{ Scan(...any) error }) (Item, error) {
	var item Item
	err := s.Scan(&item.ID, &item.SourceID, &item.GUID, &item.URL, &item.NormalizedURL,
		&item.Title, &item.Summary, &item.Author, &item.PublishedAt, &item.FetchedAt,
		&item.ContentHash, &item.State, &item.SnapshotRef, &item.CreatedAt, &item.UpdatedAt)
	return item, err
}

// UpsertItem 写入一条轻量信息流条目：同一来源按 GUID / 规范化 URL 去重；
// 已存在时更新内容字段但**保留阅读状态与收藏**，不覆盖用户行为。
func UpsertItem(ctx context.Context, db *sql.DB, in ItemInput, now int64) (Item, bool, error) {
	sourceID := strings.TrimSpace(in.SourceID)
	if sourceID == "" {
		return Item{}, false, errors.New("条目必须属于一个订阅源")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return Item{}, false, errors.New("信息流条目标题不能为空")
	}
	rawURL := strings.TrimSpace(in.URL)
	normalized := ""
	if rawURL != "" {
		value, err := fragments.NormalizeSourceURL(rawURL)
		if err != nil {
			return Item{}, false, err
		}
		normalized = value
	}
	guid := strings.TrimSpace(in.GUID)
	fetchedAt := now
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var sourceExists int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM feed_sources WHERE id = ?", sourceID).Scan(&sourceExists); err != nil {
		return Item{}, false, err
	}
	if sourceExists == 0 {
		return Item{}, false, errors.New("订阅源不存在")
	}
	existing, err := findExistingItem(ctx, tx, sourceID, guid, normalized)
	if err != nil {
		return Item{}, false, err
	}
	if existing != nil {
		if _, err := tx.ExecContext(ctx,
			`UPDATE feed_items SET guid = CASE WHEN ? <> '' THEN ? ELSE guid END,
			 url = CASE WHEN ? <> '' THEN ? ELSE url END,
			 normalized_url = CASE WHEN ? <> '' THEN ? ELSE normalized_url END,
			 title = ?, summary = ?, author = ?, published_at = ?, fetched_at = ?, content_hash = ?, updated_at = ?
			 WHERE id = ?`,
			guid, guid, rawURL, rawURL, normalized, normalized,
			title, strings.TrimSpace(in.Summary), strings.TrimSpace(in.Author),
			in.PublishedAt, fetchedAt, strings.TrimSpace(in.ContentHash), now, existing.ID); err != nil {
			return Item{}, false, err
		}
		updated, err := scanItem(tx.QueryRowContext(ctx, "SELECT "+itemColumns+" FROM feed_items WHERE id = ?", existing.ID))
		if err != nil {
			return Item{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return Item{}, false, err
		}
		return updated, false, nil
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		id = uuid.NewString()
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO feed_items (id, source_id, guid, url, normalized_url, title, summary, author, published_at, fetched_at, content_hash, state, created_at, updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, sourceID, guid, rawURL, normalized, title, strings.TrimSpace(in.Summary), strings.TrimSpace(in.Author),
		in.PublishedAt, fetchedAt, strings.TrimSpace(in.ContentHash), ItemUnread, now, now); err != nil {
		return Item{}, false, err
	}
	created, err := scanItem(tx.QueryRowContext(ctx, "SELECT "+itemColumns+" FROM feed_items WHERE id = ?", id))
	if err != nil {
		return Item{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, false, err
	}
	return created, true, nil
}

func findExistingItem(ctx context.Context, tx *sql.Tx, sourceID, guid, normalizedURL string) (*Item, error) {
	var scanner *sql.Row
	if guid != "" {
		scanner = tx.QueryRowContext(ctx,
			"SELECT "+itemColumns+" FROM feed_items WHERE source_id = ? AND guid = ? LIMIT 1", sourceID, guid)
		item, err := scanItem(scanner)
		if err == nil {
			return &item, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	if normalizedURL != "" {
		scanner = tx.QueryRowContext(ctx,
			"SELECT "+itemColumns+" FROM feed_items WHERE source_id = ? AND normalized_url = ? LIMIT 1", sourceID, normalizedURL)
		item, err := scanItem(scanner)
		if err == nil {
			return &item, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	}
	return nil, nil
}

// GetItem 按 ID 读取一条信息流条目；不存在返回 nil。
func GetItem(ctx context.Context, db *sql.DB, itemID string) (*Item, error) {
	item, err := scanItem(db.QueryRowContext(ctx, "SELECT "+itemColumns+" FROM feed_items WHERE id = ?", strings.TrimSpace(itemID)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func SetItemState(ctx context.Context, db *sql.DB, itemID, state string, now int64) (bool, error) {
	if !validItemState(state) {
		return false, errors.New("信息流条目状态无效")
	}
	result, err := db.ExecContext(ctx, "UPDATE feed_items SET state = ?, updated_at = ? WHERE id = ?", state, now, itemID)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func ListItems(ctx context.Context, db *sql.DB, filter ItemFilter) ([]Item, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := "SELECT " + itemColumns + " FROM feed_items"
	var clauses []string
	var args []any
	if filter.SourceID != "" {
		clauses = append(clauses, "source_id = ?")
		args = append(args, filter.SourceID)
	}
	if filter.State != "" {
		if !validItemState(filter.State) {
			return nil, errors.New("信息流条目状态无效")
		}
		clauses = append(clauses, "state = ?")
		args = append(args, filter.State)
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY published_at DESC, created_at DESC, id DESC LIMIT ?"
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Item, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// CountsByState 汇总各阅读状态的条目数（可按 sourceID 过滤）。
func CountsByState(ctx context.Context, db *sql.DB, sourceID string) (map[string]int, error) {
	query := "SELECT state, COUNT(*) FROM feed_items"
	var args []any
	if strings.TrimSpace(sourceID) != "" {
		query += " WHERE source_id = ?"
		args = append(args, strings.TrimSpace(sourceID))
	}
	query += " GROUP BY state"
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{ItemUnread: 0, ItemRead: 0, ItemSaved: 0, ItemArchived: 0}
	for rows.Next() {
		var state string
		var count int
		if err := rows.Scan(&state, &count); err != nil {
			return nil, err
		}
		out[state] = count
	}
	return out, rows.Err()
}
