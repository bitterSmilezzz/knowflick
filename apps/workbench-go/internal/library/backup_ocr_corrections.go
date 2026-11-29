package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"knowflick.local/workbench-go/internal/archive"
	"knowflick.local/workbench-go/internal/errtext"
)

// OCRCorrection 是一页人工纠错（P1-1.3）。
//
// 为什么单独列出来：引擎识别结果是派生数据（丢了可以重跑），但 corrected_text 是用户
// 亲手改的文字——原图重新识别**不可能**再生成同一份。它是用户数据，只能随备份迁移。
//
// 字段覆盖恢复后重建 FTS 所需的一切：生效文本是 CorrectedText（为空时回落到 Text），
// 归属四元组是 ocr_texts 的主键。采集入口返回的 len(rows) 就是清单
// stats["ocrCorrections"] 的唯一来源——条数与包内行数出自同一个切片，不会各自算一遍再漂移。
type OCRCorrection struct {
	OwnerKind     string   `json:"ownerKind"`
	OwnerID       string   `json:"ownerId"`
	RelativePath  string   `json:"relativePath"`
	Page          int      `json:"page"`
	CorrectedText string   `json:"correctedText"`
	Text          string   `json:"text"`
	Provider      string   `json:"provider"`
	Confidence    *float64 `json:"confidence"`
	UpdatedAt     int64    `json:"updatedAt"`
}

// OCRCorrectionCounts 是一次纠错恢复的回执计数。冲突页单独列出，
// 为的是「拒绝覆盖」这件事对用户可见，而不是只在日志里。
type OCRCorrectionCounts struct {
	Inserted  int `json:"inserted"`
	Updated   int `json:"updated"`
	Skipped   int `json:"skipped"`
	Conflicts int `json:"conflicts"`
	// ConflictRecords 是被保留的目标库纠错页（中文可读），恢复回执据此说明「哪些没动、为什么」。
	ConflictRecords []string `json:"conflictRecords"`
}

func ocrTableExists(ctx context.Context, tx *sql.Tx) (bool, error) {
	var exists bool
	err := tx.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'ocr_texts')").Scan(&exists)
	return exists, err
}

func requireOCRTable(ctx context.Context, tx *sql.Tx) error {
	exists, err := ocrTableExists(ctx, tx)
	if err != nil {
		return errtext.Wrap("无法检查文字识别表", err)
	}
	if !exists {
		return errors.New("资料库缺少文字识别表，无法恢复人工纠错；请先打开一次资料库让应用建表后重试")
	}
	return nil
}

// OCRCorrections 采集所有非空人工纠错行（P1-1.3），供备份与前端归档使用。
//
// 刻意不过滤回收站：素材进回收站只移除检索（见 schema 的 sync_ocr_material_visibility），
// 纠错本身保留——它可能被恢复，恢复后要能搜到当时改过的文字。
// 旧库没有 ocr_texts 表时返回空数组而不是错误：它本来就没建过表，不是读坏了。
func (l *Library) OCRCorrections(ctx context.Context) ([]OCRCorrection, error) {
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errtext.Wrap("读取文字识别纠错失败", err)
	}
	defer tx.Rollback()
	items, err := readBackupOCRCorrections(ctx, tx)
	if err != nil {
		return nil, errtext.Wrap("读取文字识别纠错失败", err)
	}
	return items, nil
}

// readBackupOCRCorrections 在调用方的事务里读取纠错行。条数与行本身同源，
// 清单条数因此不会与包内内容不一致。
func readBackupOCRCorrections(ctx context.Context, tx *sql.Tx) ([]OCRCorrection, error) {
	exists, err := ocrTableExists(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return []OCRCorrection{}, nil
	}
	return readBackupRows(ctx, tx, `SELECT owner_kind,owner_id,relative_path,page,corrected_text,text,provider,confidence,updated_at
		FROM ocr_texts
		WHERE corrected_text IS NOT NULL AND corrected_text <> ''
		ORDER BY owner_kind,owner_id,relative_path,page`,
		func(rows *sql.Rows, item *OCRCorrection) error {
			return rows.Scan(&item.OwnerKind, &item.OwnerID, &item.RelativePath, &item.Page,
				&item.CorrectedText, &item.Text, &item.Provider, &item.Confidence, &item.UpdatedAt)
		})
}

func ocrCorrectionLabel(item OCRCorrection) string {
	kind := "素材"
	if item.OwnerKind == "note" {
		kind = "笔记"
	}
	return fmt.Sprintf("%s %s / %s 第 %d 页", kind, item.OwnerID, item.RelativePath, item.Page)
}

// parseBackupOCRCorrections 的校验口径与 parseBackupSnapshots 同级：字段齐全、
// 归属只认 material|note、页码从 1 起、路径是库内 media 路径、纠错文本非空。
//
// 「非空」按 SQL 的 corrected_text <> ” 判定（不 trim）：采集用的是同一条判据，
// 两边同口径才不会出现「自己导出的包被自己拒绝」。
func parseBackupOCRCorrections(data json.RawMessage) ([]OCRCorrection, error) {
	var items []OCRCorrection
	if err := json.Unmarshal(data, &items); err != nil || items == nil {
		return nil, errors.New("ocr_corrections.json 必须是有效的 JSON 数组")
	}
	seen := make(map[string]struct{}, len(items))
	for _, item := range items {
		label := ocrCorrectionLabel(item)
		if _, err := ocrOwnerTable(item.OwnerKind, item.OwnerID); err != nil {
			return nil, fmt.Errorf("备份里的文字识别纠错记录归属无效，无法恢复（%s）：%s", label, err.Error())
		}
		if err := validateOCRPage(item.RelativePath, item.Page); err != nil {
			return nil, fmt.Errorf("备份里的文字识别纠错记录格式无效，无法恢复（%s）：%s", label, err.Error())
		}
		if item.CorrectedText == "" {
			return nil, fmt.Errorf("备份里的文字识别纠错缺少纠错文本，无法恢复（%s）", label)
		}
		if item.UpdatedAt <= 0 {
			return nil, fmt.Errorf("备份里的文字识别纠错缺少更新时间，无法恢复（%s）", label)
		}
		key := fmt.Sprintf("%s\n%s\n%s\n%d", item.OwnerKind, item.OwnerID, item.RelativePath, item.Page)
		if _, duplicate := seen[key]; duplicate {
			return nil, fmt.Errorf("备份里的文字识别纠错记录重复，无法恢复（%s）", label)
		}
		seen[key] = struct{}{}
	}
	return items, nil
}

// RestoreOCRCorrections 逐条恢复人工纠错并在同一事务里重建该页 FTS 行。
//
// 冲突策略：**目标库已有不同的非空纠错时不覆盖，保留目标值并计入「冲突」**。
// 理由：备份恢复在这个库里是「合并」而不是「覆盖」（RestoreCoreBackup 与网页快照
// 都是同标识跳过），而且两份值都是用户亲手写的，包里没有权威时间可以判谁更新——
// 静默用包内值替换目标值等于删掉用户当前的工作，只留一个计数。冲突页逐条列出来，
// 恢复回执可以说清「哪些没动、为什么」。
//
// 目标行没有纠错时写入包内纠错（计入「更新」）；同值视为「跳过」，但仍重建该页索引，
// 这样即使目标库的 FTS 行曾经丢失，恢复后也能按纠错值搜到。
func (l *Library) RestoreOCRCorrections(ctx context.Context, snapshotJSON json.RawMessage) (OCRCorrectionCounts, error) {
	if !l.writable {
		return OCRCorrectionCounts{}, ErrReadOnly
	}
	items, err := parseBackupOCRCorrections(snapshotJSON)
	if err != nil {
		return OCRCorrectionCounts{}, err
	}
	// 空数组是「这份快照没有纠错」的合法表达，不需要目标库有文字识别表：
	// 旧库没有该表时，空快照恢复仍应成功，只有真要写行时才拒绝。
	if len(items) == 0 {
		return OCRCorrectionCounts{}, nil
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return OCRCorrectionCounts{}, errtext.Wrap("无法开始恢复文字识别纠错", err)
	}
	defer tx.Rollback()
	if err := requireOCRTable(ctx, tx); err != nil {
		return OCRCorrectionCounts{}, err
	}
	counts, err := applyBackupOCRCorrections(ctx, tx, items)
	if err != nil {
		return OCRCorrectionCounts{}, err
	}
	if err := tx.Commit(); err != nil {
		return OCRCorrectionCounts{}, errtext.Wrap("提交文字识别纠错恢复失败", err)
	}
	return counts, nil
}

// restoreOCRCorrections 在 RestoreCoreBackup 的事务里恢复纠错：整包恢复要么全成要么全退。
func restoreOCRCorrections(ctx context.Context, tx *sql.Tx, backup archive.SystemBackup) (OCRCorrectionCounts, error) {
	if len(backup.OCRCorrections) == 0 {
		return OCRCorrectionCounts{}, nil
	}
	items, err := parseBackupOCRCorrections(backup.OCRCorrections)
	if err != nil {
		return OCRCorrectionCounts{}, err
	}
	if err := requireOCRTable(ctx, tx); err != nil {
		return OCRCorrectionCounts{}, err
	}
	return applyBackupOCRCorrections(ctx, tx, items)
}

func applyBackupOCRCorrections(ctx context.Context, tx *sql.Tx, items []OCRCorrection) (OCRCorrectionCounts, error) {
	var counts OCRCorrectionCounts
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return counts, errtext.Wrap("恢复文字识别纠错失败", err)
		}
		var current string
		err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(corrected_text, '') FROM ocr_texts
			WHERE owner_kind = ? AND owner_id = ? AND relative_path = ? AND page = ?`,
			item.OwnerKind, item.OwnerID, item.RelativePath, item.Page).Scan(&current)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if err := insertBackupOCRCorrection(ctx, tx, item); err != nil {
				return counts, err
			}
			counts.Inserted++
		case err != nil:
			return counts, errtext.Wrap("读取目标库的文字识别纠错失败", err)
		case current == item.CorrectedText:
			counts.Skipped++
		case current != "":
			counts.Conflicts++
			counts.ConflictRecords = append(counts.ConflictRecords, ocrCorrectionLabel(item))
			continue
		default:
			if err := updateBackupOCRCorrection(ctx, tx, item); err != nil {
				return counts, err
			}
			counts.Updated++
		}
		page := ocrPage{item.OwnerKind, item.OwnerID, item.RelativePath, item.Page}
		if err := rebuildOCRIndex(ctx, tx, page); err != nil {
			return counts, err
		}
	}
	return counts, nil
}

// insertBackupOCRCorrection 先建行：包里的引擎文本、提供方与置信度照抄，状态记为 done。
// created_at 用纠错时间——这一页不需要（也不应该）重新排队识别。
func insertBackupOCRCorrection(ctx context.Context, tx *sql.Tx, item OCRCorrection) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO ocr_texts
		(owner_kind, owner_id, relative_path, page, text, corrected_text, provider, confidence, status, error, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'done', NULL, ?, ?)`,
		item.OwnerKind, item.OwnerID, item.RelativePath, item.Page, item.Text, item.CorrectedText,
		item.Provider, nullableFloat(item.Confidence), item.UpdatedAt, item.UpdatedAt)
	if err != nil {
		return errtext.Wrap("恢复文字识别纠错失败", err)
	}
	return nil
}

// updateBackupOCRCorrection 只写纠错与时间：目标库的引擎文本、状态与失败原因属于它自己的
// 识别历史，恢复不该抹掉（那会把「识别失败、由人工补上」改写成「识别成功」）。
func updateBackupOCRCorrection(ctx context.Context, tx *sql.Tx, item OCRCorrection) error {
	_, err := tx.ExecContext(ctx, `UPDATE ocr_texts SET corrected_text = ?, updated_at = ?
		WHERE owner_kind = ? AND owner_id = ? AND relative_path = ? AND page = ?`,
		item.CorrectedText, item.UpdatedAt, item.OwnerKind, item.OwnerID, item.RelativePath, item.Page)
	if err != nil {
		return errtext.Wrap("恢复文字识别纠错失败", err)
	}
	return nil
}

func nullableFloat(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}
