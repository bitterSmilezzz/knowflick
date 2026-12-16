// Package fragments 保存笔记的碎片来源元数据（来源地址、捕获时间、保存意图、状态、快照引用）。
// 碎片本身仍是 notes 的一行；本表只做附加属性，随笔记删除级联删除。
package fragments

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"net/url"
	"strings"
)

type Kind string

const (
	KindLink        Kind = "link"
	KindExcerpt     Kind = "excerpt"
	KindScreenshot  Kind = "screenshot"
	KindIdea        Kind = "idea"
	KindAVTimestamp Kind = "av_timestamp"
	KindDocument    Kind = "document"
	KindOther       Kind = "other"
)

type Status string

const (
	StatusInbox    Status = "inbox"
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
)

type Fragment struct {
	NoteID        string `json:"noteId"`
	Kind          Kind   `json:"kind"`
	SourceURL     string `json:"sourceUrl"`
	NormalizedURL string `json:"normalizedUrl"`
	Site          string `json:"site"`
	Author        string `json:"author"`
	CapturedAt    int64  `json:"capturedAt"`
	Intent        string `json:"intent"`
	Status        Status `json:"status"`
	SnapshotRef   string `json:"snapshotRef"`
	CreatedAt     int64  `json:"createdAt"`
	UpdatedAt     int64  `json:"updatedAt"`
}

type CreateInput struct {
	NoteID      string
	Kind        Kind
	SourceURL   string
	Site        string
	Author      string
	CapturedAt  int64
	Intent      string
	SnapshotRef string
}

type MetaPatch struct {
	Status      *Status
	Intent      *string
	SnapshotRef *string
	Site        *string
	Author      *string
	CapturedAt  *int64
}

type Filter struct {
	Kind   Kind   `json:"kind"`
	Status Status `json:"status"`
	Limit  int    `json:"limit"`
}

const SchemaSQL = `
CREATE TABLE IF NOT EXISTS note_fragments (
    note_id        TEXT PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
    kind           TEXT NOT NULL DEFAULT 'other',
    source_url     TEXT NOT NULL DEFAULT '',
    normalized_url TEXT NOT NULL DEFAULT '',
    site           TEXT NOT NULL DEFAULT '',
    author         TEXT NOT NULL DEFAULT '',
    captured_at    INTEGER NOT NULL,
    intent         TEXT NOT NULL DEFAULT '',
    status         TEXT NOT NULL DEFAULT 'inbox',
    snapshot_ref   TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_note_fragments_status ON note_fragments(status, captured_at DESC);
CREATE INDEX IF NOT EXISTS idx_note_fragments_kind ON note_fragments(kind, captured_at DESC);
CREATE INDEX IF NOT EXISTS idx_note_fragments_url ON note_fragments(normalized_url) WHERE normalized_url <> '';
`

const fragmentColumns = "note_id,kind,source_url,normalized_url,site,author,captured_at,intent,status,snapshot_ref,created_at,updated_at"

type rowScanner interface {
	Scan(...any) error
}

type sqlExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func validKind(kind Kind) bool {
	switch kind {
	case KindLink, KindExcerpt, KindScreenshot, KindIdea, KindAVTimestamp, KindDocument, KindOther:
		return true
	}
	return false
}

func validStatus(status Status) bool {
	switch status {
	case StatusInbox, StatusActive, StatusArchived:
		return true
	}
	return false
}

// NormalizeSourceURL 校验并规范化来源地址：只接受 http/https，拒绝带账号密码的地址；
// 去掉片段（#...）、小写 scheme/host、去掉默认端口。
func NormalizeSourceURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("来源地址不能为空")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", errors.New("来源地址格式不正确")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", errors.New("来源地址只支持 http/https")
	}
	if u.User != nil {
		return "", errors.New("来源地址不能包含账号或密码")
	}
	hostname := strings.ToLower(u.Hostname())
	if hostname == "" {
		return "", errors.New("来源地址缺少主机名")
	}
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	host := hostname
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else if strings.Contains(hostname, ":") {
		host = "[" + hostname + "]"
	}
	u.Scheme = scheme
	u.Host = host
	u.Fragment = ""
	u.RawFragment = ""
	u.User = nil
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func Create(ctx context.Context, db *sql.DB, in CreateInput, now int64) (Fragment, error) {
	if db == nil {
		return Fragment{}, errors.New("碎片存储需要数据库连接")
	}
	return create(ctx, db, in, now)
}

// CreateTx 允许把碎片元数据与笔记创建放在同一事务里。
func CreateTx(ctx context.Context, tx *sql.Tx, in CreateInput, now int64) (Fragment, error) {
	if tx == nil {
		return Fragment{}, errors.New("碎片事务不能为空")
	}
	return create(ctx, tx, in, now)
}

func create(ctx context.Context, ex sqlExecutor, in CreateInput, now int64) (Fragment, error) {
	noteID := strings.TrimSpace(in.NoteID)
	if noteID == "" {
		return Fragment{}, errors.New("碎片必须关联一篇笔记")
	}
	kind := in.Kind
	if kind == "" {
		kind = KindOther
	}
	if !validKind(kind) {
		return Fragment{}, errors.New("不认识的碎片类型")
	}
	rawURL := strings.TrimSpace(in.SourceURL)
	if kind == KindLink && rawURL == "" {
		return Fragment{}, errors.New("链接碎片需要有来源地址")
	}
	normalized := ""
	if rawURL != "" {
		value, err := NormalizeSourceURL(rawURL)
		if err != nil {
			return Fragment{}, err
		}
		normalized = value
	}
	var exists int
	if err := ex.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE id = ? AND is_deleted = 0", noteID).Scan(&exists); err != nil {
		return Fragment{}, err
	}
	if exists == 0 {
		return Fragment{}, errors.New("笔记不存在或已在回收站，无法创建碎片")
	}
	var duplicated int
	if err := ex.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_fragments WHERE note_id = ?", noteID).Scan(&duplicated); err != nil {
		return Fragment{}, err
	}
	if duplicated > 0 {
		return Fragment{}, errors.New("这篇笔记已有碎片元数据")
	}
	capturedAt := in.CapturedAt
	if capturedAt <= 0 {
		capturedAt = now
	}
	if _, err := ex.ExecContext(ctx,
		`INSERT INTO note_fragments (note_id,kind,source_url,normalized_url,site,author,captured_at,intent,status,snapshot_ref,created_at,updated_at)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		noteID, string(kind), rawURL, normalized, strings.TrimSpace(in.Site), strings.TrimSpace(in.Author),
		capturedAt, strings.TrimSpace(in.Intent), string(StatusInbox), strings.TrimSpace(in.SnapshotRef), now, now); err != nil {
		return Fragment{}, err
	}
	return Fragment{
		NoteID:        noteID,
		Kind:          kind,
		SourceURL:     rawURL,
		NormalizedURL: normalized,
		Site:          strings.TrimSpace(in.Site),
		Author:        strings.TrimSpace(in.Author),
		CapturedAt:    capturedAt,
		Intent:        strings.TrimSpace(in.Intent),
		Status:        StatusInbox,
		SnapshotRef:   strings.TrimSpace(in.SnapshotRef),
		CreatedAt:     now,
		UpdatedAt:     now,
	}, nil
}

func scanFragment(s rowScanner) (Fragment, error) {
	var item Fragment
	var kind, status string
	if err := s.Scan(
		&item.NoteID, &kind, &item.SourceURL, &item.NormalizedURL, &item.Site, &item.Author,
		&item.CapturedAt, &item.Intent, &status, &item.SnapshotRef, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return Fragment{}, err
	}
	item.Kind = Kind(kind)
	item.Status = Status(status)
	return item, nil
}

func Get(ctx context.Context, db *sql.DB, noteID string) (*Fragment, error) {
	item, err := scanFragment(db.QueryRowContext(ctx,
		`SELECT `+fragmentColumns+` FROM note_fragments WHERE note_id = ?`, noteID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func List(ctx context.Context, db *sql.DB, filter Filter) ([]Fragment, error) {
	limit := filter.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	query := `SELECT ` + fragmentColumns + ` FROM note_fragments`
	var clauses []string
	var args []any
	if filter.Kind != "" {
		if !validKind(filter.Kind) {
			return nil, errors.New("不认识的碎片类型")
		}
		clauses = append(clauses, "kind = ?")
		args = append(args, string(filter.Kind))
	}
	if filter.Status != "" {
		if !validStatus(filter.Status) {
			return nil, errors.New("不认识的碎片状态")
		}
		clauses = append(clauses, "status = ?")
		args = append(args, string(filter.Status))
	}
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY captured_at DESC, note_id ASC LIMIT ?"
	args = append(args, limit)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Fragment, 0)
	for rows.Next() {
		item, err := scanFragment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// FindBySourceURL 按规范化后的来源地址查已有碎片（供捕获去重）。
func FindBySourceURL(ctx context.Context, db *sql.DB, rawURL string, limit int) ([]Fragment, error) {
	normalized, err := NormalizeSourceURL(rawURL)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := db.QueryContext(ctx,
		`SELECT f.note_id,f.kind,f.source_url,f.normalized_url,f.site,f.author,f.captured_at,f.intent,f.status,f.snapshot_ref,f.created_at,f.updated_at
		 FROM note_fragments f JOIN notes n ON n.id = f.note_id AND n.is_deleted = 0
		 WHERE f.normalized_url = ? ORDER BY f.captured_at DESC, f.note_id ASC LIMIT ?`,
		normalized, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Fragment, 0)
	for rows.Next() {
		item, err := scanFragment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// UpdateMeta 局部更新保存意图/状态/快照引用/站点/作者；未给出的字段保持不变。
func UpdateMeta(ctx context.Context, db *sql.DB, noteID string, patch MetaPatch, now int64) (Fragment, error) {
	current, err := Get(ctx, db, noteID)
	if err != nil {
		return Fragment{}, err
	}
	if current == nil {
		return Fragment{}, errors.New("碎片不存在")
	}
	sets := make([]string, 0, 6)
	args := make([]any, 0, 7)
	if patch.Status != nil {
		if !validStatus(*patch.Status) {
			return Fragment{}, errors.New("不认识的碎片状态")
		}
		sets = append(sets, "status = ?")
		args = append(args, string(*patch.Status))
	}
	if patch.Intent != nil {
		sets = append(sets, "intent = ?")
		args = append(args, strings.TrimSpace(*patch.Intent))
	}
	if patch.SnapshotRef != nil {
		sets = append(sets, "snapshot_ref = ?")
		args = append(args, strings.TrimSpace(*patch.SnapshotRef))
	}
	if patch.Site != nil {
		sets = append(sets, "site = ?")
		args = append(args, strings.TrimSpace(*patch.Site))
	}
	if patch.Author != nil {
		sets = append(sets, "author = ?")
		args = append(args, strings.TrimSpace(*patch.Author))
	}
	if patch.CapturedAt != nil {
		sets = append(sets, "captured_at = ?")
		args = append(args, *patch.CapturedAt)
	}
	if len(sets) == 0 {
		return *current, nil
	}
	sets = append(sets, "updated_at = ?")
	args = append(args, now, noteID)
	if _, err := db.ExecContext(ctx,
		"UPDATE note_fragments SET "+strings.Join(sets, ", ")+" WHERE note_id = ?", args...); err != nil {
		return Fragment{}, err
	}
	updated, err := Get(ctx, db, noteID)
	if err != nil {
		return Fragment{}, err
	}
	if updated == nil {
		return Fragment{}, errors.New("碎片不存在")
	}
	return *updated, nil
}
