package library

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
	"knowflick.local/workbench-go/internal/media"
)

// 网页快照（P1-2）：剪藏当时的正文另存一份，原页改版或消失后仍能读回。
//
// 口径（与 P1-READBACK-SPEC §2 一致，偏差都在注释里写明）：
// - 大正文走文件：media/snapshot/<随机名>.html 与 .txt，行里只存相对路径；
// - 快照是**用户数据**：不进「可清理」列表，随 .kfbackup 迁移；
// - 素材软删除时快照**保留**（不跟着进回收站被清掉），恢复素材后正文还在；
// - 只存正文 HTML 与提取文本，不存图片/CSS/脚本——界面必须说清「只保留文字」。
const (
	// MaxSnapshotHTML 是正文 HTML 的字节上限。8 MiB 容得下长文，
	// 也把「一次剪藏」能占的备份体积封住（快照要随备份迁移，不能无上限）。
	MaxSnapshotHTML = 8 * 1024 * 1024
	// MaxSnapshotText 是提取文本的字节上限。纯文本远小于 HTML，4 MiB 已覆盖长文。
	MaxSnapshotText = 4 * 1024 * 1024
)

// SnapshotInfo 是一条快照的元信息（保存回执与读回结果共用）。
type SnapshotInfo struct {
	MaterialID  string `json:"materialId"`
	CapturedAt  int64  `json:"capturedAt"`
	ContentHash string `json:"contentHash"`
	HTMLPath    string `json:"htmlPath"`
	TextPath    string `json:"textPath"`
	HTMLBytes   int64  `json:"htmlBytes"`
	TextBytes   int64  `json:"textBytes"`
}

// Snapshot 是读回来的快照内容：正文 HTML 与提取文本。
type Snapshot struct {
	SnapshotInfo
	HTML string `json:"html"`
	Text string `json:"text"`
}

// SnapshotDeleteResult 是删除回执：FreedBytes 是真正从磁盘释放的字节数。
type SnapshotDeleteResult struct {
	MaterialID string `json:"materialId"`
	CapturedAt int64  `json:"capturedAt"`
	Found      bool   `json:"found"`
	FreedBytes int64  `json:"freedBytes"`
}

// SnapshotEntry 是清单里的一条（设置 → 存储：按来源查看与删除）。
// MaterialID 这里也带一份，前端按条目渲染时能直接拿到来源，
// 不必回头查父级（少一次 undefined 的机会）。
type SnapshotEntry struct {
	MaterialID  string `json:"materialId"`
	CapturedAt  int64  `json:"capturedAt"`
	ContentHash string `json:"contentHash"`
	Bytes       int64  `json:"bytes"`
	// Missing 表示行还在、正文文件没了。界面必须如实显示「这条快照读不回」，
	// 不能算成 0 字节的空文件。
	Missing bool `json:"missing"`
}

// SnapshotMaterialUsage 是按来源（素材）分组的占用。
type SnapshotMaterialUsage struct {
	MaterialID      string          `json:"materialId"`
	Title           string          `json:"title"`
	SourceURL       *string         `json:"sourceUrl"`
	MaterialGone    bool            `json:"materialGone"`
	MaterialInTrash bool            `json:"materialInTrash"`
	Bytes           int64           `json:"bytes"`
	Snapshots       []SnapshotEntry `json:"snapshots"`
}

// SnapshotUsage 是快照总占用，供设置 → 存储显示与按来源删除。
type SnapshotUsage struct {
	TotalBytes int64                   `json:"totalBytes"`
	TotalCount int                     `json:"totalCount"`
	Materials  []SnapshotMaterialUsage `json:"materials"`
}

// SaveSnapshot 存一条网页快照：先校验，再写文件，最后写行。
//
// 拒绝：只读库、未知或已软删除的素材、空 HTML、超过上限的正文/文本。
// capturedAt 传 0 表示「现在」（前端既有的 snapshot_save 不带时间参数）。
// 同一 (素材, 抓取时刻) 重复保存按覆盖处理：新行提交后才清掉被替换的旧文件。
// 行写不进去时，刚写的文件会被删掉——不留孤儿文件。
func (l *Library) SaveSnapshot(ctx context.Context, dir, materialID string, capturedAt int64, html, text string) (SnapshotInfo, error) {
	if !l.writable {
		return SnapshotInfo{}, ErrReadOnly
	}
	materialID = strings.TrimSpace(materialID)
	if materialID == "" {
		return SnapshotInfo{}, errors.New("网页快照缺少来源素材标识，未保存")
	}
	if strings.TrimSpace(html) == "" {
		return SnapshotInfo{}, errors.New("网页快照正文为空，未保存：这条来源需要手动粘贴正文")
	}
	if len(html) > MaxSnapshotHTML {
		return SnapshotInfo{}, fmt.Errorf("网页快照正文超过 %d MB 上限，未保存", MaxSnapshotHTML/1024/1024)
	}
	if len(text) > MaxSnapshotText {
		return SnapshotInfo{}, fmt.Errorf("网页快照提取文本超过 %d MB 上限，未保存", MaxSnapshotText/1024/1024)
	}
	if capturedAt < 0 {
		return SnapshotInfo{}, errors.New("网页快照的抓取时间无效，未保存")
	}
	if capturedAt == 0 {
		capturedAt = time.Now().UnixMilli()
	}
	var exists int
	if err := l.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM materials WHERE id = ? AND is_deleted = 0", materialID).Scan(&exists); err != nil {
		return SnapshotInfo{}, errtext.Wrap("检查网页快照来源失败", err)
	}
	if exists == 0 {
		return SnapshotInfo{}, errors.New("网页快照的来源素材不存在或已删除，未保存")
	}
	sum := sha256.Sum256([]byte(html))
	hash := hex.EncodeToString(sum[:])
	if err := ctx.Err(); err != nil {
		return SnapshotInfo{}, err
	}
	htmlPath, err := media.Save(dir, "snapshot", "text/html; charset=utf-8", []byte(html))
	if err != nil {
		return SnapshotInfo{}, errtext.Wrap("保存网页快照正文失败", err)
	}
	textPath := ""
	if strings.TrimSpace(text) != "" {
		textPath, err = media.Save(dir, "snapshot", "text/plain; charset=utf-8", []byte(text))
		if err != nil {
			_, _ = media.Remove(dir, htmlPath)
			return SnapshotInfo{}, errtext.Wrap("保存网页快照提取文本失败", err)
		}
	}
	info := SnapshotInfo{
		MaterialID: materialID, CapturedAt: capturedAt, ContentHash: hash,
		HTMLPath: htmlPath, TextPath: textPath,
		HTMLBytes: int64(len(html)), TextBytes: int64(len(text)),
	}
	old, err := l.writeSnapshotRow(ctx, info)
	if err != nil {
		// 行没写成功：刚写的文件必须清掉，否则媒体目录里留下谁也认不出的孤儿。
		for _, path := range []string{htmlPath, textPath} {
			if path == "" {
				continue
			}
			_, _ = media.Remove(dir, path)
		}
		return SnapshotInfo{}, err
	}
	// 行提交成功之后才删被替换掉的旧文件：反过来会先丢正文再失败，读回就成了空。
	for _, path := range old {
		if path == "" || path == htmlPath || path == textPath {
			continue
		}
		_, _ = media.Remove(dir, path)
	}
	return info, nil
}

// writeSnapshotRow 写快照行，返回被这次覆盖掉的旧文件路径（供调用方清理）。
func (l *Library) writeSnapshotRow(ctx context.Context, info SnapshotInfo) ([]string, error) {
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, errtext.Wrap("无法开始保存网页快照", err)
	}
	defer tx.Rollback()
	var oldHTML, oldText sql.NullString
	err = tx.QueryRowContext(ctx,
		"SELECT html_path, text_path FROM source_snapshots WHERE source_id = ? AND captured_at = ?",
		info.MaterialID, info.CapturedAt).Scan(&oldHTML, &oldText)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, errtext.Wrap("读取已有网页快照失败", err)
	}
	var textValue any
	if info.TextPath != "" {
		textValue = info.TextPath
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO source_snapshots (source_id, captured_at, content_hash, html_path, text_path) VALUES (?,?,?,?,?) "+
			"ON CONFLICT(source_id, captured_at) DO UPDATE SET content_hash=excluded.content_hash, "+
			"html_path=excluded.html_path, text_path=excluded.text_path",
		info.MaterialID, info.CapturedAt, info.ContentHash, info.HTMLPath, textValue); err != nil {
		return nil, errtext.Wrap("保存网页快照记录失败", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, errtext.Wrap("保存网页快照记录失败", err)
	}
	return []string{oldHTML.String, oldText.String}, nil
}

// ReadSnapshot 读回一条快照的正文与提取文本；capturedAt 传 0 时取该来源最新一条。
//
// 正文文件缺失会直接报错，不返回空正文——「行还在但读不回」必须说清，
// 否则界面会把「快照丢了」显示成「当时页面是空的」。
func (l *Library) ReadSnapshot(ctx context.Context, dir, materialID string, capturedAt int64) (Snapshot, error) {
	materialID = strings.TrimSpace(materialID)
	if materialID == "" {
		return Snapshot{}, errors.New("网页快照缺少来源素材标识")
	}
	query := "SELECT source_id, captured_at, content_hash, html_path, text_path FROM source_snapshots WHERE source_id = ?"
	args := []any{materialID}
	if capturedAt > 0 {
		query += " AND captured_at = ?"
		args = append(args, capturedAt)
	}
	query += " ORDER BY captured_at DESC LIMIT 1"
	var (
		info SnapshotInfo
		html string
		text sql.NullString
	)
	if err := l.db.QueryRowContext(ctx, query, args...).Scan(&info.MaterialID, &info.CapturedAt, &info.ContentHash, &html, &text); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Snapshot{}, errors.New("这条来源没有网页快照：可能还没剪藏完成，或快照已被删除")
		}
		return Snapshot{}, errtext.Wrap("读取网页快照失败", err)
	}
	info.HTMLPath = html
	info.TextPath = text.String
	body, err := media.Read(dir, info.HTMLPath)
	if err != nil {
		return Snapshot{}, errtext.Wrap("网页快照正文文件读不回（可能已被移动或删除）", err)
	}
	info.HTMLBytes = int64(len(body))
	extracted := ""
	if info.TextPath != "" {
		if raw, readErr := media.Read(dir, info.TextPath); readErr == nil {
			extracted = string(raw)
			info.TextBytes = int64(len(raw))
		}
	}
	return Snapshot{SnapshotInfo: info, HTML: string(body), Text: extracted}, nil
}

// DeleteSnapshot 删除一条快照（行与文件），返回真正释放的字节数。
//
// capturedAt 传 0 时删该来源最新一条。先删行再删文件：行是真相来源，
// 文件清理失败只留下不可达的孤儿文件（可再清），反过来会留下「行在、正文没了」的假记录。
func (l *Library) DeleteSnapshot(ctx context.Context, dir, materialID string, capturedAt int64) (SnapshotDeleteResult, error) {
	if !l.writable {
		return SnapshotDeleteResult{}, ErrReadOnly
	}
	materialID = strings.TrimSpace(materialID)
	if materialID == "" {
		return SnapshotDeleteResult{}, errors.New("网页快照缺少来源素材标识，未删除")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return SnapshotDeleteResult{}, errtext.Wrap("无法开始删除网页快照", err)
	}
	defer tx.Rollback()
	query := "SELECT captured_at, html_path, text_path FROM source_snapshots WHERE source_id = ?"
	args := []any{materialID}
	if capturedAt > 0 {
		query += " AND captured_at = ?"
		args = append(args, capturedAt)
	}
	query += " ORDER BY captured_at DESC LIMIT 1"
	var (
		at   int64
		html string
		text sql.NullString
	)
	if err := tx.QueryRowContext(ctx, query, args...).Scan(&at, &html, &text); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SnapshotDeleteResult{MaterialID: materialID, CapturedAt: capturedAt}, nil
		}
		return SnapshotDeleteResult{}, errtext.Wrap("读取要删除的网页快照失败", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM source_snapshots WHERE source_id = ? AND captured_at = ?", materialID, at); err != nil {
		return SnapshotDeleteResult{}, errtext.Wrap("删除网页快照记录失败", err)
	}
	if err := tx.Commit(); err != nil {
		return SnapshotDeleteResult{}, errtext.Wrap("删除网页快照记录失败", err)
	}
	result := SnapshotDeleteResult{MaterialID: materialID, CapturedAt: at, Found: true}
	var freed int64
	var failures []string
	for _, path := range []string{html, text.String} {
		if path == "" {
			continue
		}
		size, removeErr := media.Remove(dir, path)
		freed += size
		if removeErr != nil {
			failures = append(failures, path+": "+errtext.Explain(removeErr))
		}
	}
	result.FreedBytes = freed
	if len(failures) > 0 {
		return result, fmt.Errorf("快照记录已删除，但正文文件没清干净（%s），可稍后在设置里重试", strings.Join(failures, "；"))
	}
	return result, nil
}

// ListSnapshots 列出全部快照占用，按来源分组（设置 → 存储：占用量与按来源删除）。
//
// 字节数按磁盘上的真实文件算：删掉快照时报告的「已释放」必须和这里对得上，
// 拿行里的元数据估数会和实际释放量对不上。
func (l *Library) ListSnapshots(ctx context.Context, dir string) (SnapshotUsage, error) {
	rows, err := l.db.QueryContext(ctx,
		"SELECT s.source_id, s.captured_at, s.content_hash, s.html_path, s.text_path, m.title, m.source_url, m.is_deleted "+
			"FROM source_snapshots s LEFT JOIN materials m ON m.id = s.source_id "+
			"ORDER BY s.source_id, s.captured_at DESC")
	if err != nil {
		return SnapshotUsage{}, errtext.Wrap("读取网页快照清单失败", err)
	}
	defer rows.Close()
	usage := SnapshotUsage{Materials: make([]SnapshotMaterialUsage, 0)}
	index := make(map[string]int)
	for rows.Next() {
		var (
			materialID string
			at         int64
			hash       string
			htmlPath   string
			textPath   sql.NullString
			title      sql.NullString
			sourceURL  sql.NullString
			deleted    sql.NullInt64
		)
		if err := rows.Scan(&materialID, &at, &hash, &htmlPath, &textPath, &title, &sourceURL, &deleted); err != nil {
			return SnapshotUsage{}, errtext.Wrap("读取网页快照清单失败", err)
		}
		entry := SnapshotEntry{MaterialID: materialID, CapturedAt: at, ContentHash: hash}
		htmlSize, htmlFound, statErr := media.Stat(dir, htmlPath)
		if statErr != nil {
			htmlFound = false
		}
		entry.Bytes = htmlSize
		if textPath.Valid && textPath.String != "" {
			textSize, textFound, textErr := media.Stat(dir, textPath.String)
			if textErr == nil && textFound {
				entry.Bytes += textSize
			}
		}
		entry.Missing = !htmlFound
		position, seen := index[materialID]
		if !seen {
			group := SnapshotMaterialUsage{
				MaterialID:      materialID,
				Title:           title.String,
				MaterialGone:    !title.Valid,
				MaterialInTrash: deleted.Valid && deleted.Int64 == 1,
				Snapshots:       make([]SnapshotEntry, 0),
			}
			if sourceURL.Valid {
				url := sourceURL.String
				group.SourceURL = &url
			}
			usage.Materials = append(usage.Materials, group)
			position = len(usage.Materials) - 1
			index[materialID] = position
		}
		group := &usage.Materials[position]
		group.Snapshots = append(group.Snapshots, entry)
		group.Bytes += entry.Bytes
		usage.TotalBytes += entry.Bytes
		usage.TotalCount++
	}
	if err := rows.Err(); err != nil {
		return SnapshotUsage{}, errtext.Wrap("读取网页快照清单失败", err)
	}
	return usage, nil
}
