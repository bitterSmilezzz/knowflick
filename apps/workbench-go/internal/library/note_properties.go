package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"knowflick.local/workbench-go/internal/errtext"
)

// 笔记属性（P2-1）。
//
// 七种字段类型的**类型建好后不可改**：改类型会让已填的值含义漂移（把日期改成文本，
// "2026-11-30" 变成字符串，排序立刻失真）。库层没有「改 kind」的写路径，
// 只提供新建字段 + 迁移值这条显式操作。

// NoteProperty 是一个字段定义。
type NoteProperty struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Kind        string          `json:"kind"`
	OptionsJSON json.RawMessage `json:"optionsJson"`
	FormulaJSON *string         `json:"formulaJson"`
	SortOrder   int             `json:"sortOrder"`
	CreatedAt   int64           `json:"createdAt"`
	UpdatedAt   int64           `json:"updatedAt"`
}

// NotePropertyValue 是一条笔记某个字段的取值。value_json 的形状按 kind 解释。
type NotePropertyValue struct {
	NoteID     string          `json:"noteId"`
	PropertyID string          `json:"propertyId"`
	ValueJSON  json.RawMessage `json:"valueJson"`
	UpdatedAt  int64           `json:"updatedAt"`
}

var propertyKinds = map[string]bool{
	"text": true, "number": true, "date": true, "select": true,
	"multiselect": true, "relation": true, "formula": true,
}

// 属性名长度上限：只是防手滑贴进一整段正文，不是语义限制。
const maxPropertyNameRunes = 60

func validatePropertyKind(kind string) error {
	if propertyKinds[kind] {
		return nil
	}
	return errors.New("字段类型无效：只支持文本 / 数字 / 日期 / 单选 / 多选 / 关系 / 公式")
}

func validatePropertyName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("字段名不能为空，请填写一个能看懂的名字")
	}
	if len([]rune(trimmed)) > maxPropertyNameRunes {
		return "", errors.New("字段名太长（上限 60 个字），请缩短后再保存")
	}
	return trimmed, nil
}

// isEmptyPropertyValue 判断一个取值是否算「空」。
//
// 全仓只此一处判定：界面「空值不占行」与筛选「为空」都调它。
// 两处各写一份的话，会出现「界面上不显示、筛选却算有值」这种自相矛盾。
func isEmptyPropertyValue(kind string, raw json.RawMessage) bool {
	text := strings.TrimSpace(string(raw))
	if text == "" || text == "null" {
		return true
	}
	switch kind {
	case "text", "select", "date":
		var value string
		if err := json.Unmarshal(raw, &value); err == nil {
			return strings.TrimSpace(value) == ""
		}
		return false
	case "number":
		var value *float64
		if err := json.Unmarshal(raw, &value); err == nil {
			return value == nil
		}
		return false
	case "multiselect", "relation":
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err == nil {
			return len(list) == 0
		}
		return false
	}
	return false
}

// normalizePropertyValue 把取值按 kind 校验并规整成可存储的 JSON。
//
// 为什么要规整而不是原样存：同义写法（数字写成字符串、日期带时区偏移）会让排序与
// 判空各处解释不一致。这里统一成一种形状，后面所有读路径都只有一种解释。
func normalizePropertyValue(kind string, raw json.RawMessage) (json.RawMessage, bool, error) {
	switch kind {
	case "text":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, errors.New("文本字段只接受字符串")
		}
		trimmed := value
		encoded, _ := json.Marshal(trimmed)
		return encoded, strings.TrimSpace(trimmed) == "", nil
	case "select":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, errors.New("单选字段只接受一个选项 id")
		}
		encoded, _ := json.Marshal(strings.TrimSpace(value))
		return encoded, strings.TrimSpace(value) == "", nil
	case "date":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, errors.New("日期字段只接受 'YYYY-MM-DD' 字符串或毫秒时间戳")
		}
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			encoded, _ := json.Marshal("")
			return encoded, true, nil
		}
		if _, err := time.Parse("2006-01-02", trimmed); err != nil {
			return nil, false, errors.New("日期格式应为 YYYY-MM-DD（例如 2026-11-30）")
		}
		encoded, _ := json.Marshal(trimmed)
		return encoded, false, nil
	case "number":
		// null 必须判空：json.Unmarshal(null, &float64) 会得到 0 且无错误，
		// 若不先拦，用户清空数字字段会变成「填了 0」——静默把空变零。
		var value *float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, false, errors.New("数字字段只接受数值")
		}
		if value == nil {
			encoded, _ := json.Marshal((*float64)(nil))
			return encoded, true, nil
		}
		if math.IsNaN(*value) || math.IsInf(*value, 0) {
			return nil, false, errors.New("数字字段不能是 NaN 或无穷大")
		}
		encoded, _ := json.Marshal(*value)
		return encoded, false, nil
	case "multiselect", "relation":
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, false, errors.New("多选与关系字段只接受数组")
		}
		encoded, _ := json.Marshal(list)
		return encoded, len(list) == 0, nil
	case "formula":
		return nil, false, errors.New("公式字段是只读的，不能直接设值")
	}
	return nil, false, errors.New("字段类型无效")
}

// ListNoteProperties 列出全部字段定义，按 sort_order 与创建时间排。
func (l *Library) ListNoteProperties(ctx context.Context) ([]NoteProperty, error) {
	items := make([]NoteProperty, 0)
	if !l.hasProperties {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT id, name, kind, options_json, formula_json, sort_order, created_at, updated_at
        FROM note_properties ORDER BY sort_order, created_at, id`)
	if err != nil {
		return nil, errtext.Wrap("读取笔记字段失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item NoteProperty
		var options, formula sql.NullString
		if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &options, &formula,
			&item.SortOrder, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, errtext.Wrap("读取笔记字段失败", err)
		}
		item.OptionsJSON = json.RawMessage(options.String)
		if item.OptionsJSON == nil {
			item.OptionsJSON = json.RawMessage("[]")
		}
		if formula.Valid {
			value := formula.String
			item.FormulaJSON = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取笔记字段失败", rows.Err())
}

// CreateNoteProperty 新增字段。名称允许重名吗？不允许——两个同名字段会让检查器里
// 出现两行同样的名字，用户分不清该填哪个。id 由调用方生成，保持与命令表一致。
func (l *Library) CreateNoteProperty(ctx context.Context, id, name, kind, optionsJSON, formulaJSON string, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("缺少字段标识，请刷新后重试")
	}
	name, err := validatePropertyName(name)
	if err != nil {
		return err
	}
	if err := validatePropertyKind(kind); err != nil {
		return err
	}
	// 公式字段必须有表达式；非公式字段不接受表达式（避免存了却不生效）。
	var formula any
	if kind == "formula" {
		if strings.TrimSpace(formulaJSON) == "" {
			return errors.New("公式字段需要有表达式，请先填写表达式")
		}
		formula = formulaJSON
	} else if strings.TrimSpace(formulaJSON) != "" {
		return errors.New("只有公式字段才能设置表达式")
	}
	options := strings.TrimSpace(optionsJSON)
	if options == "" {
		options = "[]"
	}
	if !json.Valid([]byte(options)) {
		return errors.New("字段选项不是合法的 JSON")
	}
	res, err := l.db.ExecContext(ctx, `
        INSERT INTO note_properties (id, name, kind, options_json, formula_json, sort_order, created_at, updated_at)
        SELECT ?, ?, ?, ?, ?, COALESCE((SELECT MAX(sort_order) + 1 FROM note_properties), 0), ?, ?
        WHERE NOT EXISTS (SELECT 1 FROM note_properties WHERE id = ? OR name = ?)`,
		id, name, kind, options, formula, now, now, id, name)
	if err != nil {
		return errtext.Wrap("新增笔记字段失败", err)
	}
	// 直接看插入影响的行数：刚插进去之后再查「是否存在」永远为真，
	// 那样会把每一次成功的新增都误报成「已存在」。
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认字段新增结果失败", err)
	}
	if changed == 0 {
		return errors.New("字段名或标识已存在，请换一个名字")
	}
	return nil
}

// UpdateNoteProperty 改名字、选项、顺序、表达式——**不接受 kind 参数**。
// 改类型不是可支持的操作，调用方想换类型得新建字段再迁移值。
func (l *Library) UpdateNoteProperty(ctx context.Context, id, name, optionsJSON, formulaJSON string, sortOrder int, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	var current NoteProperty
	if err := l.db.QueryRowContext(ctx, `
        SELECT id, kind FROM note_properties WHERE id = ?`, id).Scan(&current.ID, &current.Kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("找不到要修改的字段，请刷新后重试")
		}
		return errtext.Wrap("读取字段定义失败", err)
	}
	name, err := validatePropertyName(name)
	if err != nil {
		return err
	}
	options := strings.TrimSpace(optionsJSON)
	if options == "" {
		options = "[]"
	}
	if !json.Valid([]byte(options)) {
		return errors.New("字段选项不是合法的 JSON")
	}
	var formula any
	if current.Kind == "formula" {
		if strings.TrimSpace(formulaJSON) == "" {
			return errors.New("公式字段需要有表达式")
		}
		formula = formulaJSON
	} else if strings.TrimSpace(formulaJSON) != "" {
		return errors.New("只有公式字段才能设置表达式")
	}
	res, err := l.db.ExecContext(ctx, `
        UPDATE note_properties SET name = ?, options_json = ?, formula_json = ?, sort_order = ?, updated_at = ?
        WHERE id = ? AND NOT EXISTS (SELECT 1 FROM note_properties p2 WHERE p2.name = ? AND p2.id <> ?)`,
		name, options, formula, sortOrder, now, id, name, id)
	if err != nil {
		return errtext.Wrap("修改笔记字段失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认字段修改结果失败", err)
	}
	if changed == 0 {
		return errors.New("字段名已被其它字段使用，请换一个名字")
	}
	return nil
}

// DeleteNoteProperty 删除字段定义。取值随之删除（外键 ON DELETE CASCADE）——
// 这是唯一允许的级联：字段都没了，取值没有可解释的含义。用户会看到删除前确认。
func (l *Library) DeleteNoteProperty(ctx context.Context, id string) error {
	if !l.writable {
		return ErrReadOnly
	}
	res, err := l.db.ExecContext(ctx, "DELETE FROM note_properties WHERE id = ?", id)
	if err != nil {
		return errtext.Wrap("删除笔记字段失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认字段删除结果失败", err)
	}
	if changed == 0 {
		return errors.New("找不到要删除的字段，请刷新后重试")
	}
	return nil
}

// SetNotePropertyValue 设置一条笔记某字段的取值。
//
// 空值**不写行**：已存在行则删除。这既是「空值不占行」的界面口径，
// 也让筛选「为空」只需查缺失行，不需要逐行解释 value_json。
func (l *Library) SetNotePropertyValue(ctx context.Context, noteID, propertyID string, raw json.RawMessage, now int64) (bool, error) {
	if !l.writable {
		return false, ErrReadOnly
	}
	var kind string
	if err := l.db.QueryRowContext(ctx,
		"SELECT kind FROM note_properties WHERE id = ?", propertyID).Scan(&kind); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, errors.New("找不到要填写的字段，请刷新后重试")
		}
		return false, errtext.Wrap("读取字段类型失败", err)
	}
	value, empty, err := normalizePropertyValue(kind, raw)
	if err != nil {
		return false, err
	}
	// 目标笔记必须未删除：回收站里的笔记不接受新取值。
	var live int
	if err := l.db.QueryRowContext(ctx,
		"SELECT EXISTS(SELECT 1 FROM notes WHERE id = ? AND is_deleted = 0)", noteID).Scan(&live); err != nil {
		return false, errtext.Wrap("检查笔记归属失败", err)
	}
	if live == 0 {
		return false, errors.New("找不到要填写的笔记，请刷新或从回收站恢复后重试")
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return false, errtext.Wrap("无法开始保存字段取值", err)
	}
	defer tx.Rollback()
	if empty {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM note_property_values WHERE note_id = ? AND property_id = ?", noteID, propertyID); err != nil {
			return false, errtext.Wrap("清空字段取值失败", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
            INSERT INTO note_property_values (note_id, property_id, value_json, updated_at) VALUES (?, ?, ?, ?)
            ON CONFLICT (note_id, property_id) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
			noteID, propertyID, string(value), now); err != nil {
			return false, errtext.Wrap("保存字段取值失败", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, errtext.Wrap("保存字段取值失败", err)
	}
	return !empty, nil
}

// ListNotePropertyValues 读一条笔记的全部取值。分页不需要：字段数受定义表约束。
func (l *Library) ListNotePropertyValues(ctx context.Context, noteID string) ([]NotePropertyValue, error) {
	items := make([]NotePropertyValue, 0)
	if !l.hasProperties {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
        SELECT v.note_id, v.property_id, v.value_json, v.updated_at
        FROM note_property_values v
        JOIN notes n ON n.id = v.note_id AND n.is_deleted = 0
        WHERE v.note_id = ? ORDER BY v.property_id`, noteID)
	if err != nil {
		return nil, errtext.Wrap("读取笔记字段取值失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item NotePropertyValue
		var value sql.NullString
		if err := rows.Scan(&item.NoteID, &item.PropertyID, &value, &item.UpdatedAt); err != nil {
			return nil, errtext.Wrap("读取笔记字段取值失败", err)
		}
		item.ValueJSON = json.RawMessage(value.String)
		items = append(items, item)
	}
	return items, errtext.Wrap("读取笔记字段取值失败", rows.Err())
}
