package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 属性备份（P2-1）保存字段定义与取值。

type backupNoteProperty struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	OptionsJSON string  `json:"optionsJson"`
	FormulaJSON *string `json:"formulaJson"`
	SortOrder   int     `json:"sortOrder"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
}

type backupNotePropertyValue struct {
	NoteID     string `json:"noteId"`
	PropertyID string `json:"propertyId"`
	ValueJSON  string `json:"valueJson"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type PropertyBackup struct {
	Properties []backupNoteProperty      `json:"properties"`
	Values     []backupNotePropertyValue `json:"values"`
}

// propertyTablesExist 检查两张表是否都在。旧库没有属性表时返回空备份而不是错误。
func propertyTablesExist(ctx context.Context, tx *sql.Tx) (bool, error) {
	var count int
	err := tx.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM sqlite_schema
        WHERE type = 'table' AND name IN ('note_properties','note_property_values')`).Scan(&count)
	return count == 2, err
}

// readBackupProperties 在调用方事务里采集。清单条数来自同一个切片，不会漂移。
func readBackupProperties(ctx context.Context, tx *sql.Tx) (*PropertyBackup, error) {
	exists, err := propertyTablesExist(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return &PropertyBackup{Properties: []backupNoteProperty{}, Values: []backupNotePropertyValue{}}, nil
	}
	properties, err := readBackupRows(ctx, tx, `
        SELECT id,name,kind,options_json,formula_json,sort_order,created_at,updated_at
        FROM note_properties ORDER BY sort_order,created_at,id`,
		func(rows *sql.Rows, item *backupNoteProperty) error {
			var options sql.NullString
			var formula sql.NullString
			if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &options, &formula,
				&item.SortOrder, &item.CreatedAt, &item.UpdatedAt); err != nil {
				return err
			}
			item.OptionsJSON = options.String
			if formula.Valid {
				value := formula.String
				item.FormulaJSON = &value
			}
			return nil
		})
	if err != nil {
		return nil, err
	}
	values, err := readBackupRows(ctx, tx, `
        SELECT note_id,property_id,value_json,updated_at
        FROM note_property_values ORDER BY note_id,property_id`,
		func(rows *sql.Rows, item *backupNotePropertyValue) error {
			var value sql.NullString
			if err := rows.Scan(&item.NoteID, &item.PropertyID, &value, &item.UpdatedAt); err != nil {
				return err
			}
			item.ValueJSON = value.String
			return nil
		})
	if err != nil {
		return nil, err
	}
	return &PropertyBackup{Properties: properties, Values: values}, nil
}

// NotePropertyBackup 供前端系统备份与归档使用；条数就是清单的来源。
func (l *Library) NotePropertyBackup(ctx context.Context) (*PropertyBackup, error) {
	tx, err := l.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, errtext.Wrap("读取笔记属性备份失败", err)
	}
	defer tx.Rollback()
	items, err := readBackupProperties(ctx, tx)
	if err != nil {
		return nil, errtext.Wrap("读取笔记属性备份失败", err)
	}
	return items, nil
}

// RestorePropertyBackup 恢复属性定义与取值。
//
// 冲突策略与 OCR 纠错一致：**保留目标库已有的值**。两处都是用户亲手写的，包里
// 没有权威时间戳能判断谁更新，静默覆盖等于删掉用户当前的工作。
// 定义冲突（同 id 但内容不同）也保留，并计入 conflicts 让回执说明。
type PropertyRestoreCounts struct {
	Inserted  int `json:"inserted"`
	Updated   int `json:"updated"`
	Skipped   int `json:"skipped"`
	Conflicts int `json:"conflicts"`
}

func parseBackupProperties(data json.RawMessage) (*PropertyBackup, error) {
	var items PropertyBackup
	if err := json.Unmarshal(data, &items); err != nil {
		return nil, errors.New("note_properties.json 不是有效的属性备份")
	}
	if items.Properties == nil || items.Values == nil {
		return nil, errors.New("note_properties.json 缺少 properties 或 values 数组")
	}
	kinds := make(map[string]string, len(items.Properties))
	for _, prop := range items.Properties {
		if _, duplicate := kinds[prop.ID]; duplicate {
			return nil, errors.New("备份里的字段标识重复，无法恢复")
		}
		if prop.ID == "" || prop.Name == "" {
			return nil, errors.New("备份里的字段缺少标识或名字，无法恢复")
		}
		if !propertyKinds[prop.Kind] || !json.Valid([]byte(prop.OptionsJSON)) {
			return nil, fmt.Errorf("备份里的字段「%s」类型或选项无效，无法恢复", prop.Name)
		}
		kinds[prop.ID] = prop.Kind
	}
	seen := make(map[[2]string]bool, len(items.Values))
	for index := range items.Values {
		value := &items.Values[index]
		kind, known := kinds[value.PropertyID]
		key := [2]string{value.NoteID, value.PropertyID}
		// **恢复要兼容历史形状**（2026-12-11）：早先前端把 relation 存成裸 id 数组
		// （["note-1"]），当时的写值校验只要求「是数组」就收了。现在 write 侧会拒绝这种形状，
		// 但如果这里也照write侧的标准直接判 err，**旧备份会整包恢复不了**——
		// 用户看到的是「备份里的字段取值无效」，等于把历史数据判成坏包。
		// 所以恢复路径先把旧形状规范化成 [{"kind":"note","id":...}]，再走同一套校验。
		normalized, legacyFix := upgradeLegacyRelationShape(kind, value.ValueJSON)
		_, empty, err := normalizePropertyValue(kind, json.RawMessage(normalized))
		if legacyFix && err == nil {
			// 必须写回 items（原来改的是 range 变量的副本，恢复出来的仍是旧形状——
			// 2026-12-11 实测：备份能恢复、但值还是 ["note-active"]，读取侧照样解析不出目标）。
			value.ValueJSON = normalized
		}
		if !known || value.NoteID == "" || seen[key] || err != nil || empty {
			return nil, errors.New("备份里的字段取值无效或重复，无法恢复")
		}
		seen[key] = true
	}
	return &items, nil
}

// upgradeLegacyRelationShape 把历史留下的「裸 id 数组」关系值改成 {kind,id} 形状。
//
// 只对 kind=relation 生效，且只在**每一项都是字符串**时改写——这既保留旧数据，
// 又不会把别的畸形写法（对象缺字段、混合类型）一并当正常数据放行：
// 那些仍然会被 normalizePropertyValue 拒绝（那才是真正的坏包）。
func upgradeLegacyRelationShape(kind string, raw string) (string, bool) {
	if kind != "relation" {
		return raw, false
	}
	var stringsOnly []string
	if err := json.Unmarshal([]byte(raw), &stringsOnly); err != nil || len(stringsOnly) == 0 {
		return raw, false
	}
	type ref struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	items := make([]ref, 0, len(stringsOnly))
	for _, id := range stringsOnly {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			return raw, false
		}
		items = append(items, ref{Kind: "note", ID: trimmed})
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		return raw, false
	}
	return string(encoded), true
}

func (l *Library) RestorePropertyBackup(ctx context.Context, data json.RawMessage) (PropertyRestoreCounts, error) {
	var counts PropertyRestoreCounts
	if !l.writable {
		return counts, ErrReadOnly
	}
	items, err := parseBackupProperties(data)
	if err != nil {
		return counts, err
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return counts, errtext.Wrap("无法开始恢复笔记属性", err)
	}
	defer tx.Rollback()
	counts, err = restorePropertyRows(ctx, tx, items)
	if err != nil {
		return PropertyRestoreCounts{}, err
	}
	if err := tx.Commit(); err != nil {
		return PropertyRestoreCounts{}, errtext.Wrap("恢复笔记属性失败", err)
	}
	return counts, nil
}

func restorePropertyRows(ctx context.Context, tx *sql.Tx, items *PropertyBackup) (PropertyRestoreCounts, error) {
	var counts PropertyRestoreCounts
	blocked := make(map[string]bool)
	for _, prop := range items.Properties {
		var matches bool
		err := tx.QueryRowContext(ctx, "SELECT name = ? AND kind = ? AND options_json = ? AND formula_json IS ? FROM note_properties WHERE id = ?",
			prop.Name, prop.Kind, prop.OptionsJSON, prop.FormulaJSON, prop.ID).Scan(&matches)
		if err == nil {
			if !matches {
				blocked[prop.ID] = true
				counts.Conflicts++
			} else {
				counts.Skipped++
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return counts, errtext.Wrap("检查已有字段失败", err)
		}
		// 同 id 不在、但**同名**已在（另一个字段）：库里靠应用层保证名字唯一，
		// 表上没有 UNIQUE 约束。这里必须挡，否则恢复会造出两个同名字段——
		// 检查器里会出现两行一样的名字，用户分不清该填哪个。
		var sameName int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM note_properties WHERE name = ?", prop.Name).Scan(&sameName); err != nil {
			return counts, errtext.Wrap("检查字段名冲突失败", err)
		}
		if sameName > 0 {
			blocked[prop.ID] = true
			counts.Conflicts++
			continue
		}
		var formula any
		if prop.FormulaJSON != nil {
			formula = *prop.FormulaJSON
		}
		if _, err := tx.ExecContext(ctx, `
            INSERT INTO note_properties (id,name,kind,options_json,formula_json,sort_order,created_at,updated_at)
            VALUES (?,?,?,?,?,?,?,?)`, prop.ID, prop.Name, prop.Kind, prop.OptionsJSON, formula,
			prop.SortOrder, prop.CreatedAt, prop.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复字段定义失败", err)
		}
		counts.Inserted++
	}
	for _, value := range items.Values {
		if blocked[value.PropertyID] {
			counts.Conflicts++
			continue
		}
		var existing string
		err := tx.QueryRowContext(ctx, `
            SELECT value_json FROM note_property_values WHERE note_id = ? AND property_id = ?`,
			value.NoteID, value.PropertyID).Scan(&existing)
		if err == nil {
			if existing != value.ValueJSON {
				counts.Conflicts++
			} else {
				counts.Skipped++
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return counts, errtext.Wrap("检查已有字段取值失败", err)
		}
		// 目标笔记或字段不存在就跳过：不能写入悬空取值。
		var reachable int
		if err := tx.QueryRowContext(ctx, `
            SELECT (SELECT COUNT(*) FROM notes WHERE id = ?)
                 * (SELECT COUNT(*) FROM note_properties WHERE id = ?)`,
			value.NoteID, value.PropertyID).Scan(&reachable); err != nil {
			return counts, errtext.Wrap("检查取值归属失败", err)
		}
		if reachable == 0 {
			counts.Skipped++
			continue
		}
		if _, err := tx.ExecContext(ctx, `
            INSERT INTO note_property_values (note_id,property_id,value_json,updated_at) VALUES (?,?,?,?)`,
			value.NoteID, value.PropertyID, value.ValueJSON, value.UpdatedAt); err != nil {
			return counts, errtext.Wrap("恢复字段取值失败", err)
		}
		counts.Inserted++
	}
	return counts, nil
}
