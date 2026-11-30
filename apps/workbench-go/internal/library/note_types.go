package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 对象类型（P2-5）。
//
// **类型不拥有字段**：property_ids 只是引用。所以：
// - 应用类型时按**字段名**复用已有字段，不重复建同名（两个同名字段会让检查器出现两行一样的名字）；
// - 移除类型**不删已填的值**，字段仍留着（只是不再被类型管理）；
// - 删类型不删字段（default_view 用 ON DELETE SET NULL，字段本身不受影响）。

type NoteType struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	PropertyIDs string  `json:"propertyIds"`
	DefaultView *string `json:"defaultView"`
	CreatedAt   int64   `json:"createdAt"`
	UpdatedAt   int64   `json:"updatedAt"`
}

func validateTypeName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("类型名不能为空，请填写一个能看懂的名字")
	}
	if len([]rune(trimmed)) > 60 {
		return "", errors.New("类型名太长（上限 60 个字），请缩短后再保存")
	}
	return trimmed, nil
}

// ListNoteTypes 列出全部类型。
func (l *Library) ListNoteTypes(ctx context.Context) ([]NoteType, error) {
	items := make([]NoteType, 0)
	if !l.hasTypes {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT id,name,property_ids,default_view,created_at,updated_at FROM note_types
		ORDER BY created_at, id`)
	if err != nil {
		return nil, errtext.Wrap("读取类型失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item NoteType
		var view sql.NullString
		if err := rows.Scan(&item.ID, &item.Name, &item.PropertyIDs, &view,
			&item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, errtext.Wrap("读取类型失败", err)
		}
		if view.Valid {
			value := view.String
			item.DefaultView = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取类型失败", rows.Err())
}

// CreateNoteType 建类型。
func (l *Library) CreateNoteType(ctx context.Context, item NoteType, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	if strings.TrimSpace(item.ID) == "" {
		return errors.New("缺少类型标识，请刷新后重试")
	}
	name, err := validateTypeName(item.Name)
	if err != nil {
		return err
	}
	ids, err := normalizePropertyIDs(item.PropertyIDs)
	if err != nil {
		return err
	}
	var view any
	if item.DefaultView != nil && strings.TrimSpace(*item.DefaultView) != "" {
		view = *item.DefaultView
	}
	res, err := l.db.ExecContext(ctx, `
		INSERT INTO note_types (id,name,property_ids,default_view,created_at,updated_at)
		SELECT ?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM note_types WHERE id = ? OR name = ?)`,
		item.ID, name, ids, view, now, now, item.ID, name)
	if err != nil {
		return errtext.Wrap("新增类型失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认类型新增结果失败", err)
	}
	if changed == 0 {
		return errors.New("类型名或标识已存在，请换一个名字")
	}
	return nil
}

func normalizePropertyIDs(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "[]", nil
	}
	var ids []string
	if err := json.Unmarshal([]byte(text), &ids); err != nil {
		return "", errors.New("类型的字段列表不是合法的 JSON 数组")
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return "", errtext.Wrap("编码字段列表失败", err)
	}
	return string(encoded), nil
}

// DeleteNoteType 删类型：**字段与取值都不删**。
//
// 删类型顺手删字段是「用户没要求过的数据丢失」——他那本书的作者、状态还在那儿，
// 只是以后不再被这个类型管理。
func (l *Library) DeleteNoteType(ctx context.Context, id string) error {
	if !l.writable {
		return ErrReadOnly
	}
	res, err := l.db.ExecContext(ctx, "DELETE FROM note_types WHERE id = ?", id)
	if err != nil {
		return errtext.Wrap("删除类型失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认类型删除结果失败", err)
	}
	if changed == 0 {
		return errors.New("找不到要删除的类型，请刷新后重试")
	}
	return nil
}

// ApplyNoteType 给笔记应用（或移除）类型。
//
// 应用时按类型模板**按名复用**已有字段：模板里已有的字段不会重复建。
// 移除时只删 note_type_members 那一行——取值一条不动。
func (l *Library) ApplyNoteType(ctx context.Context, noteID, typeID string, apply bool, now int64) (int, error) {
	if !l.writable {
		return 0, ErrReadOnly
	}
	if !l.hasTypes {
		return 0, errors.New("资料库还没有类型表，请先打开一次资料库让应用建表")
	}
	var live int
	if err := l.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM notes WHERE id = ? AND is_deleted = 0)", noteID).Scan(&live); err != nil {
		return 0, errtext.Wrap("检查笔记归属失败", err)
	}
	if live == 0 {
		return 0, errors.New("找不到这条笔记，请刷新或从回收站恢复后重试")
	}
	if !apply {
		res, err := l.db.ExecContext(ctx,
			"DELETE FROM note_type_members WHERE note_id = ? AND type_id = ?", noteID, typeID)
		if err != nil {
			return 0, errtext.Wrap("移除类型失败", err)
		}
		changed, err := res.RowsAffected()
		if err != nil {
			return 0, errtext.Wrap("确认移除类型结果失败", err)
		}
		return int(changed), nil
	}
	var propertyIDs string
	if err := l.db.QueryRowContext(ctx,
		"SELECT property_ids FROM note_types WHERE id = ?", typeID).Scan(&propertyIDs); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errors.New("找不到这个类型，请刷新后重试")
		}
		return 0, errtext.Wrap("读取类型失败", err)
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, errtext.Wrap("无法开始应用类型", err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO note_type_members (note_id,type_id) VALUES (?,?)
		ON CONFLICT DO NOTHING`, noteID, typeID); err != nil {
		return 0, errtext.Wrap("应用类型失败", err)
	}
	// 补齐字段：按名复用。已填的取值一律不动。
	fields, err := l.missingTemplateFields(ctx, tx, propertyIDs)
	if err != nil {
		return 0, err
	}
	created := 0
	for _, field := range fields {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO note_properties (id,name,kind,options_json,formula_json,sort_order,created_at,updated_at)
			SELECT ?,?,?,?,?,COALESCE((SELECT MAX(sort_order)+1 FROM note_properties),0),?,?
			WHERE NOT EXISTS (SELECT 1 FROM note_properties WHERE name = ?)`,
			field.ID, field.Name, field.Kind, field.OptionsJSON, field.FormulaJSON, now, now,
			field.Name); err != nil {
			return 0, errtext.Wrap("应用类型时补齐字段失败", err)
		}
		created++
	}
	if err := tx.Commit(); err != nil {
		return 0, errtext.Wrap("应用类型失败", err)
	}
	return created, nil
}

// missingTemplateFields 找出模板里「库里还没有同名字段」的那些字段。
//
// 只按名判断：字段 id 在模板里是引用，换库后 id 可能对不上，
// 而用户认得的是名字。按 id 复用会让「同一批书」在新库里得到重复字段。
func (l *Library) missingTemplateFields(ctx context.Context, tx *sql.Tx, propertyIDs string) ([]NoteProperty, error) {
	var ids []string
	if err := json.Unmarshal([]byte(propertyIDs), &ids); err != nil {
		return nil, errors.New("类型的字段列表不是合法的 JSON 数组")
	}
	missing := make([]NoteProperty, 0)
	for _, id := range ids {
		var item NoteProperty
		var options, formula sql.NullString
		if err := tx.QueryRowContext(ctx, `
			SELECT id,name,kind,options_json,formula_json FROM note_properties WHERE id = ?`, id).Scan(
			&item.ID, &item.Name, &item.Kind, &options, &formula); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			return nil, errtext.Wrap("读取模板字段", err)
		}
		item.OptionsJSON = json.RawMessage(options.String)
		if formula.Valid {
			value := formula.String
			item.FormulaJSON = &value
		}
		var sameName int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM note_properties WHERE name = ?", item.Name).Scan(&sameName); err != nil {
			return nil, errtext.Wrap("检查同名字段", err)
		}
		if sameName == 0 {
			missing = append(missing, item)
		}
	}
	return missing, nil
}
