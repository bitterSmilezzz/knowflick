package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/media"
)

// ImportedMaterial 是订阅抓取要落库的一条素材；id 与哈希由调用方按前端同一规则生成，
// 避免 Go 与 TypeScript 各算一份指纹导致去重失效。
type ImportedMaterial struct {
	ID           string `json:"id"`
	SourceType   string `json:"sourceType"`
	Title        string `json:"title"`
	SourceURL    string `json:"sourceUrl"`
	RawText      string `json:"rawText"`
	MetadataJSON string `json:"metadataJson"`
	InboxStatus  string `json:"inboxStatus"`
	CreatedAt    int64  `json:"createdAt"`
	UpdatedAt    int64  `json:"updatedAt"`
}

// LoadSubscription 读一条订阅；不存在时返回明确错误。
func LoadSubscription(ctx context.Context, db *sql.DB, id string) (Subscription, error) {
	var item Subscription
	var polled sql.NullInt64
	var active int
	err := db.QueryRowContext(ctx, "SELECT id,type,title,target_url,interval_minutes,last_polled_at,is_active,created_at FROM subscriptions WHERE id = ?", id).
		Scan(&item.ID, &item.Type, &item.Title, &item.TargetURL, &item.IntervalMinutes, &polled, &active, &item.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return item, errors.New("订阅不存在")
	}
	if err != nil {
		return item, err
	}
	if polled.Valid {
		value := polled.Int64
		item.LastPolledAt = &value
	}
	item.IsActive = active != 0
	return item, nil
}

// MaterialSourceURLs 列出未删除素材的来源链接：抓取前用它做同链接去重。
func MaterialSourceURLs(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT source_url FROM materials WHERE is_deleted = 0 AND source_url IS NOT NULL AND source_url <> ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	urls := make([]string, 0)
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		urls = append(urls, value)
	}
	return urls, rows.Err()
}

// SaveImportedMaterial 插入一条素材并刷新全文索引。同 id 已存在时返回 false。
func SaveImportedMaterial(ctx context.Context, db *sql.DB, material ImportedMaterial) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	inserted, err := insertImportedMaterial(ctx, tx, material)
	if err != nil || !inserted {
		return false, err
	}
	return true, tx.Commit()
}

func insertImportedMaterial(ctx context.Context, tx *sql.Tx, material ImportedMaterial) (bool, error) {
	if material.ID == "" || material.RawText == "" {
		return false, errors.New("素材缺少标识或正文")
	}
	sum := sha256.Sum256([]byte(material.RawText))
	hash := hex.EncodeToString(sum[:])
	result, err := tx.ExecContext(ctx, "INSERT INTO materials (id,source_type,title,source_url,raw_text,cleaned_markdown,content_hash,media_path,media_size_bytes,metadata_json,inbox_status,created_at,updated_at,version,is_deleted) "+
		"VALUES (?,?,?,?,?,NULL,?,NULL,0,?,?,?,?,1,0) ON CONFLICT(id) DO NOTHING",
		material.ID, material.SourceType, material.Title, nullableText(material.SourceURL), material.RawText, hash, material.MetadataJSON, material.InboxStatus, material.CreatedAt, material.UpdatedAt)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil || affected == 0 {
		return false, err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO fts_materials (material_id,title,raw_text,source_url) VALUES (?,?,?,?)", material.ID, material.Title, material.RawText, material.SourceURL)
	if err != nil {
		return false, err
	}
	// 新素材必须同时登记同步状态（2026-12-15 审查）：剪藏、订阅、邮件摘要、图片/文档导入
	// 全都走这里。漏了这一步，同步界面显示成功，另一台机器却永远收不到这条素材——
	// 只有用户手动跑「补同步状态」才会补上。
	now := material.UpdatedAt
	if now == 0 {
		now = material.CreatedAt
	}
	if err := touchSyncStateTx(ctx, tx, "material", material.ID, now); err != nil {
		return false, errtext.Wrap("推进素材同步版本失败", err)
	}
	return true, nil
}

func nullableText(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// SaveAttachmentBytes 写一个库内附件并返回相对路径（不建素材行）。
//
// 共享前端先用它落附件、再用 UpsertMaterial 写素材行——两步都要成功才算保存完成。
func (l *Library) SaveAttachmentBytes(dir, kind, mime string, data []byte) (string, error) {
	if !l.writable {
		return "", ErrReadOnly
	}
	if len(data) == 0 {
		return "", errors.New("附件内容为空")
	}
	return media.Save(dir, kind, mime, data)
}

// saveMaterialAttachment 新建素材、全文索引及库内附件。
func (l *Library) saveMaterialAttachment(ctx context.Context, material ImportedMaterial, dir, kind, mime string, data []byte) (string, error) {
	id, _, err := l.saveMaterialAttachmentWithPath(ctx, material, dir, kind, mime, data)
	return id, err
}

// saveMaterialAttachmentWithPath 与 saveMaterialAttachment 同一事务，额外返回附件相对路径：
// 文档导入要立刻把规范化后的素材（含 mediaPath）交给界面，避免提交后再查一次而误报失败。
func (l *Library) saveMaterialAttachmentWithPath(ctx context.Context, material ImportedMaterial, dir, kind, mime string, data []byte) (string, string, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	inserted, err := insertImportedMaterial(ctx, tx, material)
	if err != nil {
		return "", "", err
	}
	if !inserted {
		return "", "", errors.New("素材标识冲突，请重试")
	}
	relative, err := commitMaterialAttachment(ctx, tx, material.ID, dir, kind, mime, data)
	if err != nil {
		return "", "", err
	}
	return material.ID, relative, nil
}

// saveMaterialAttachmentWithSegments 与 saveMaterialAttachmentWithPath 同一事务，
// 额外在同一事务里写入附件文本分段与全文索引（文档导入用）。
//
// 顺序：素材行 + 素材索引 → 附件字节 → 关联附件 → 附件分段索引 → 提交。
// 分段写在最后、但仍在同一个事务里：任一步失败，素材、索引、附件引用全部回滚，
// 分段也不会以「没有素材」的孤儿行出现。
func (l *Library) saveMaterialAttachmentWithSegments(ctx context.Context, material ImportedMaterial, dir, kind, mime string, data []byte, segments []AttachmentSegment, parser string, now int64) (string, string, error) {
	if len(segments) == 0 {
		return l.saveMaterialAttachmentWithPath(ctx, material, dir, kind, mime, data)
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback()
	inserted, err := insertImportedMaterial(ctx, tx, material)
	if err != nil {
		return "", "", err
	}
	if !inserted {
		return "", "", errors.New("素材标识冲突，请重试")
	}
	relative, err := linkMaterialAttachment(ctx, tx, material.ID, dir, kind, mime, data)
	if err != nil {
		return "", "", err
	}
	// 新素材的版本固定为 1（见 insertImportedMaterial），索引修订号与它对齐。
	if err := writeAttachmentSegments(ctx, tx, material.ID, relative, segments, parser, 1, now); err != nil {
		return "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", err
	}
	return material.ID, relative, nil
}

func commitMaterialAttachment(ctx context.Context, tx *sql.Tx, id, dir, kind, mime string, data []byte) (string, error) {
	relative := ""
	err := media.SaveLinked(dir, kind, mime, data, func(saved string) error {
		relative = saved
		result, err := tx.ExecContext(ctx, "UPDATE materials SET media_path = ?, media_size_bytes = ? WHERE id = ?", relative, len(data), id)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return errors.New("未能将附件关联到素材")
		}
		return tx.Commit()
	})
	return relative, err
}

// linkMaterialAttachment 把附件字节写盘并关联到素材行，返回相对路径；**不提交事务**。
// 需要提交前再做其它写入（如附件分段索引）的路径用这个，提交由调用方决定。
func linkMaterialAttachment(ctx context.Context, tx *sql.Tx, id, dir, kind, mime string, data []byte) (string, error) {
	relative := ""
	err := media.SaveLinked(dir, kind, mime, data, func(saved string) error {
		relative = saved
		result, err := tx.ExecContext(ctx, "UPDATE materials SET media_path = ?, media_size_bytes = ? WHERE id = ?", relative, len(data), id)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected != 1 {
			return errors.New("未能将附件关联到素材")
		}
		return nil
	})
	return relative, err
}
