package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 保存的视图（P2-2）。
//
// **视图是投影，不是副本**：note_views 只存「怎么显示」。不存正文、不存取值快照——
// 存了副本就永久分叉，而这一批的要求是「改一处、处处更新」。
// 求值永远现算（从 note_properties + note_property_values 读），不缓存结果。

var viewKinds = map[string]bool{"table": true, "kanban": true, "calendar": true, "gallery": true}

type NoteView struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	FilterJSON    string  `json:"filterJson"`
	SortJSON      string  `json:"sortJson"`
	GroupProperty *string `json:"groupProperty"`
	DateProperty  *string `json:"dateProperty"`
	ImageProperty *string `json:"imageProperty"`
	ColumnsJSON   string  `json:"columnsJson"`
	CreatedAt     int64   `json:"createdAt"`
	UpdatedAt     int64   `json:"updatedAt"`
}

// ViewGroup 是看板的一列：某个单选选项 + 落在这一列的行。
type ViewGroup struct {
	OptionID string    `json:"optionId"`
	Label    string    `json:"label"`
	Rows     []ViewRow `json:"rows"`
}

// ViewResult 是按视图求值的结果。
// UndatedCount / UnimagedCount 是「未参与排布」的条数——必须单独报出来，
// 否则用户会以为数据丢了（日历与画廊都要它）。
type ViewResult struct {
	View          NoteView    `json:"view"`
	Rows          []ViewRow   `json:"rows"`
	Groups        []ViewGroup `json:"groups"`
	Total         int         `json:"total"`
	HasMore       bool        `json:"hasMore"`
	UndatedCount  int         `json:"undatedCount"`
	UnimagedCount int         `json:"unimagedCount"`
}

func validateViewName(name string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", errors.New("视图名不能为空，请填写一个能看懂的名字")
	}
	if len([]rune(trimmed)) > 60 {
		return "", errors.New("视图名太长（上限 60 个字），请缩短后再保存")
	}
	return trimmed, nil
}

// ListNoteViews 列出全部视图，按创建时间。
func (l *Library) ListNoteViews(ctx context.Context) ([]NoteView, error) {
	items := make([]NoteView, 0)
	if !l.hasViews {
		return items, nil
	}
	rows, err := l.db.QueryContext(ctx, `
		SELECT id,name,kind,filter_json,sort_json,group_property,date_property,image_property,
		       columns_json,created_at,updated_at
		FROM note_views ORDER BY created_at, id`)
	if err != nil {
		return nil, errtext.Wrap("读取视图失败", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item NoteView
		var group, date, image sql.NullString
		if err := rows.Scan(&item.ID, &item.Name, &item.Kind, &item.FilterJSON, &item.SortJSON,
			&group, &date, &image, &item.ColumnsJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, errtext.Wrap("读取视图失败", err)
		}
		if group.Valid {
			value := group.String
			item.GroupProperty = &value
		}
		if date.Valid {
			value := date.String
			item.DateProperty = &value
		}
		if image.Valid {
			value := image.String
			item.ImageProperty = &value
		}
		items = append(items, item)
	}
	return items, errtext.Wrap("读取视图失败", rows.Err())
}

func nullableString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

// CreateNoteView 建视图。只存配置；任何正文或取值都不会写进这张表。
func (l *Library) CreateNoteView(ctx context.Context, view NoteView, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	if strings.TrimSpace(view.ID) == "" {
		return errors.New("缺少视图标识，请刷新后重试")
	}
	name, err := validateViewName(view.Name)
	if err != nil {
		return err
	}
	if !viewKinds[view.Kind] {
		return errors.New("视图类型无效：只支持表格 / 看板 / 日历 / 画廊")
	}
	filter, err := parseViewFilter(view.FilterJSON)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		return errtext.Wrap("编码视图筛选条件失败", err)
	}
	sortText := strings.TrimSpace(view.SortJSON)
	if sortText == "" {
		sortText = "[]"
	}
	if !json.Valid([]byte(sortText)) {
		return errors.New("视图排序配置不是合法的 JSON")
	}
	columnsText := strings.TrimSpace(view.ColumnsJSON)
	if columnsText == "" {
		columnsText = "[]"
	}
	if !json.Valid([]byte(columnsText)) {
		return errors.New("视图列配置不是合法的 JSON")
	}
	// 看板必须有单选分组字段、日历必须有日期字段：没有就明确拒绝，
	// 而不是建出一个打不开的空视图（规格要求「明确提示」）。
	switch view.Kind {
	case "kanban":
		if err := l.requirePropertyKind(ctx, view.GroupProperty, "select", "看板需要先把一个单选字段设为分组依据"); err != nil {
			return err
		}
	case "calendar":
		if err := l.requirePropertyKind(ctx, view.DateProperty, "date", "日历需要先把一个日期字段设为排布依据"); err != nil {
			return err
		}
	}
	res, err := l.db.ExecContext(ctx, `
		INSERT INTO note_views (id,name,kind,filter_json,sort_json,group_property,date_property,
		                        image_property,columns_json,created_at,updated_at)
		SELECT ?,?,?,?,?,?,?,?,?,?,?
		WHERE NOT EXISTS (SELECT 1 FROM note_views WHERE id = ? OR name = ?)`,
		view.ID, name, view.Kind, string(encoded), sortText,
		nullableString(derefString(view.GroupProperty)), nullableString(derefString(view.DateProperty)),
		nullableString(derefString(view.ImageProperty)), columnsText, now, now, view.ID, name)
	if err != nil {
		return errtext.Wrap("新增视图失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认视图新增结果失败", err)
	}
	if changed == 0 {
		return errors.New("视图名或标识已存在，请换一个名字")
	}
	return nil
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// requirePropertyKind 校验分组/排布字段存在且类型正确。
func (l *Library) requirePropertyKind(ctx context.Context, propertyID *string, kind, message string) error {
	if propertyID == nil || strings.TrimSpace(*propertyID) == "" {
		return errors.New(message)
	}
	var actual string
	if err := l.db.QueryRowContext(ctx,
		"SELECT kind FROM note_properties WHERE id = ?", *propertyID).Scan(&actual); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New(message)
		}
		return errtext.Wrap("读取字段类型失败", err)
	}
	if actual != kind {
		return errors.New(message)
	}
	return nil
}

// UpdateNoteView 改视图配置（重命名也走这里）。
func (l *Library) UpdateNoteView(ctx context.Context, view NoteView, now int64) error {
	if !l.writable {
		return ErrReadOnly
	}
	name, err := validateViewName(view.Name)
	if err != nil {
		return err
	}
	if !viewKinds[view.Kind] {
		return errors.New("视图类型无效：只支持表格 / 看板 / 日历 / 画廊")
	}
	filter, err := parseViewFilter(view.FilterJSON)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(filter)
	if err != nil {
		return errtext.Wrap("编码视图筛选条件失败", err)
	}
	res, err := l.db.ExecContext(ctx, `
		UPDATE note_views SET name = ?, kind = ?, filter_json = ?, sort_json = ?,
		                      group_property = ?, date_property = ?, image_property = ?,
		                      columns_json = ?, updated_at = ?
		WHERE id = ? AND NOT EXISTS (SELECT 1 FROM note_views v2 WHERE v2.name = ? AND v2.id <> ?)`,
		name, view.Kind, string(encoded), view.SortJSON,
		nullableString(derefString(view.GroupProperty)), nullableString(derefString(view.DateProperty)),
		nullableString(derefString(view.ImageProperty)), view.ColumnsJSON, now, view.ID, name, view.ID)
	if err != nil {
		return errtext.Wrap("修改视图失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认视图修改结果失败", err)
	}
	if changed == 0 {
		return errors.New("找不到要修改的视图，或视图名已被其它视图使用")
	}
	return nil
}

// DeleteNoteView 删视图配置。笔记与取值一条不动——视图只是显示方式。
func (l *Library) DeleteNoteView(ctx context.Context, id string) error {
	if !l.writable {
		return ErrReadOnly
	}
	res, err := l.db.ExecContext(ctx, "DELETE FROM note_views WHERE id = ?", id)
	if err != nil {
		return errtext.Wrap("删除视图失败", err)
	}
	changed, err := res.RowsAffected()
	if err != nil {
		return errtext.Wrap("确认视图删除结果失败", err)
	}
	if changed == 0 {
		return errors.New("找不到要删除的视图，请刷新后重试")
	}
	return nil
}

// QueryNoteView 按视图求值。
//
// **不缓存求值结果**：每次调用都从 note_properties + note_property_values 现算。
// 缓存会让「改一处、处处更新」变成一句空话——而那是 P2-2.6 的全部要求。
// 行数上限复用 PageSize，超出的用 HasMore 说明，不静默截断。
func (l *Library) QueryNoteView(ctx context.Context, id string) (ViewResult, error) {
	result := ViewResult{Rows: []ViewRow{}, Groups: []ViewGroup{}}
	if !l.hasViews {
		return result, errors.New("资料库还没有视图表，请先打开一次资料库让应用建表")
	}
	var view NoteView
	var group, date, image sql.NullString
	if err := l.db.QueryRowContext(ctx, `
		SELECT id,name,kind,filter_json,sort_json,group_property,date_property,image_property,
		       columns_json,created_at,updated_at FROM note_views WHERE id = ?`, id).Scan(
		&view.ID, &view.Name, &view.Kind, &view.FilterJSON, &view.SortJSON,
		&group, &date, &image, &view.ColumnsJSON, &view.CreatedAt, &view.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return result, errors.New("找不到这个视图，请刷新后重试")
		}
		return result, errtext.Wrap("读取视图失败", err)
	}
	if group.Valid {
		value := group.String
		view.GroupProperty = &value
	}
	if date.Valid {
		value := date.String
		view.DateProperty = &value
	}
	if image.Valid {
		value := image.String
		view.ImageProperty = &value
	}

	defs, err := l.notePropertyDefs(ctx)
	if err != nil {
		return result, err
	}
	// 取全部未删除笔记 + 它们在本视图里用得上的取值。
	rows, err := l.viewRows(ctx)
	if err != nil {
		return result, err
	}
	filter, err := parseViewFilter(view.FilterJSON)
	if err != nil {
		return result, err
	}
	kept, err := l.EvaluateViewFilter(ctx, defs, rows, filter)
	if err != nil {
		return result, err
	}
	// 排序在筛选之后：切换排序不该改变「有哪些行」，只改顺序（规格 §1）。
	sorts, err := parseViewSorts(view.SortJSON)
	if err != nil {
		return result, err
	}
	kept, err = SortViewRows(defs, kept, sorts)
	if err != nil {
		return result, err
	}
	result.View = view
	result.Total = len(kept)
	if result.Total > PageSize {
		result.HasMore = true
		kept = kept[:PageSize]
	}
	result.Rows = kept

	switch view.Kind {
	case "kanban":
		if view.GroupProperty == nil {
			return result, errors.New("看板需要先把一个单选字段设为分组依据")
		}
		groups, err := l.kanbanGroups(ctx, defs[*view.GroupProperty], kept)
		if err != nil {
			return result, err
		}
		result.Groups = groups
	case "calendar":
		// 未填日期的条数必须单独报出来，否则用户以为数据丢了。
		for _, row := range kept {
			if view.DateProperty == nil {
				result.UndatedCount++
				continue
			}
			value, present := row.Values[*view.DateProperty]
			if !present || isEmptyPropertyValue("date", value) {
				result.UndatedCount++
			}
		}
	case "gallery":
		for _, row := range kept {
			if !strings.Contains(row.Body, "media/image/") {
				result.UnimagedCount++
			}
		}
	}
	return result, nil
}

// parseViewSorts 解析视图排序配置。空串等价于不排序。
func (l *Library) notePropertyDefs(ctx context.Context) (map[string]NoteProperty, error) {
	items, err := l.ListNoteProperties(ctx)
	if err != nil {
		return nil, err
	}
	defs := make(map[string]NoteProperty, len(items))
	for _, item := range items {
		defs[item.ID] = item
	}
	return defs, nil
}

// viewRows 读未删除笔记与它们的取值。正文只用于画廊判断有没有图片。
func (l *Library) viewRows(ctx context.Context) ([]ViewRow, error) {
	notes, err := l.db.QueryContext(ctx, "SELECT id, title, body_md FROM notes WHERE is_deleted = 0")
	if err != nil {
		return nil, errtext.Wrap("读取笔记失败", err)
	}
	rows := make([]ViewRow, 0)
	order := make([]string, 0)
	seen := make(map[string]int)
	for notes.Next() {
		var row ViewRow
		if err := notes.Scan(&row.NoteID, &row.Title, &row.Body); err != nil {
			notes.Close()
			return nil, errtext.Wrap("读取笔记失败", err)
		}
		row.Values = map[string]json.RawMessage{}
		seen[row.NoteID] = len(rows)
		order = append(order, row.NoteID)
		rows = append(rows, row)
	}
	notes.Close()
	if err := notes.Err(); err != nil {
		return nil, errtext.Wrap("读取笔记失败", err)
	}
	if len(rows) == 0 {
		return rows, nil
	}
	values, err := l.db.QueryContext(ctx, `
		SELECT v.note_id, v.property_id, v.value_json FROM note_property_values v
		JOIN notes n ON n.id = v.note_id AND n.is_deleted = 0`)
	if err != nil {
		return nil, errtext.Wrap("读取属性取值失败", err)
	}
	defer values.Close()
	for values.Next() {
		var noteID, propertyID, raw string
		if err := values.Scan(&noteID, &propertyID, &raw); err != nil {
			return nil, errtext.Wrap("读取属性取值失败", err)
		}
		if index, ok := seen[noteID]; ok {
			rows[index].Values[propertyID] = json.RawMessage(raw)
		}
	}
	if err := values.Err(); err != nil {
		return nil, errtext.Wrap("读取属性取值失败", err)
	}
	_ = order
	return rows, nil
}

// kanbanGroups 按单选字段的选项分组。没有填值的单列一组（label 用「未设置」），
// 不把未设置的卡片丢掉——用户会以为数据丢了。
func (l *Library) kanbanGroups(ctx context.Context, def NoteProperty, rows []ViewRow) ([]ViewGroup, error) {
	var options []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if len(def.OptionsJSON) > 0 {
		if err := json.Unmarshal(def.OptionsJSON, &options); err != nil {
			return nil, errors.New("单选字段的选项不是合法 JSON")
		}
	}
	groups := make([]ViewGroup, 0, len(options)+1)
	byOption := make(map[string][]ViewRow, len(options)+1)
	for _, option := range options {
		byOption[option.ID] = nil
	}
	unset := make([]ViewRow, 0)
	for _, row := range rows {
		value, present := row.Values[def.ID]
		var picked string
		if present && !isEmptyPropertyValue("select", value) {
			if err := json.Unmarshal(value, &picked); err != nil {
				unset = append(unset, row)
				continue
			}
		}
		if picked == "" {
			unset = append(unset, row)
			continue
		}
		byOption[picked] = append(byOption[picked], row)
	}
	for _, option := range options {
		groups = append(groups, ViewGroup{OptionID: option.ID, Label: option.Name, Rows: byOption[option.ID]})
	}
	if len(unset) > 0 {
		groups = append(groups, ViewGroup{OptionID: "", Label: "未设置", Rows: unset})
	}
	return groups, nil
}

// parseViewSorts 解析视图排序配置：空串或 [] 等价于不排序。
func parseViewSorts(raw string) ([]ViewSort, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == "null" {
		return nil, nil
	}
	var sorts []ViewSort
	if err := json.Unmarshal([]byte(text), &sorts); err != nil {
		return nil, errors.New("视图排序配置不是合法的 JSON")
	}
	return sorts, nil
}

// FilterNotes 是**独立筛选入口**（P2-1.3）：不依赖已有视图，直接按一组条件求值。
//
// 为什么要它：视图是「存下来的显示方式」，但用户经常只是想临时筛一下。
// 让它复用 EvaluateViewFilter + SortViewRows，就不再是第二套比较规则。
func (l *Library) FilterNotes(ctx context.Context, filterJSON, sortJSON string) (ViewResult, error) {
	result := ViewResult{Rows: []ViewRow{}, Groups: []ViewGroup{}}
	defs, err := l.notePropertyDefs(ctx)
	if err != nil {
		return result, err
	}
	rows, err := l.viewRows(ctx)
	if err != nil {
		return result, err
	}
	filter, err := parseViewFilter(filterJSON)
	if err != nil {
		return result, err
	}
	kept, err := l.EvaluateViewFilter(ctx, defs, rows, filter)
	if err != nil {
		return result, err
	}
	sorts, err := parseViewSorts(sortJSON)
	if err != nil {
		return result, err
	}
	kept, err = SortViewRows(defs, kept, sorts)
	if err != nil {
		return result, err
	}
	result.Total = len(kept)
	if result.Total > PageSize {
		result.HasMore = true
		kept = kept[:PageSize]
	}
	result.Rows = kept
	result.View = NoteView{ID: "", Name: "临时筛选", Kind: "table", FilterJSON: filterJSON, SortJSON: sortJSON}
	return result, nil
}
