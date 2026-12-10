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
	// MissingRelationIDs 是这个 relation 字段里**指向已不存在目标**的 id 列表。
	//
	// 规格（P2-STRUCTURE-SPEC §属性取值）：读取时 LEFT JOIN 目标表，目标缺失即标注
	// missing: true；**不在目标删除时改写值**——改写会让「目标恢复」永远复原不了。
	// 所以这里只是读取时的标注，value_json 保持原样（见 TestRelationValueSurvivesTargetNoteDelete）。
	// 空数组表示全部目标都在，前端据此不渲染任何缺失提示。
	MissingRelationIDs []string `json:"missingRelationIds,omitempty"`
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
	case "multiselect":
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, false, errors.New("多选字段只接受数组")
		}
		encoded, _ := json.Marshal(list)
		return encoded, len(list) == 0, nil
	case "relation":
		// 关系值必须是 [{kind,id}, ...]。**不能只要求"是个数组"**：
		// 那样 ["note-1"] 也会被接受并存进去，而读取侧按 {kind,id} 解析，
		// 结果是「值看起来有内容、目标却一个都不存在」——无声的数据丢失。
		// 2026-12-11 实测复现：存 ["note-active"] 后 targets=0（不报错、界面照常显示）。
		// 这里逐条校验形状，形状不对就整条拒绝，让调用方拿到中文原因而不是静默丢目标。
		var list []relationRef
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, false, errors.New("关系字段只接受 [{kind,id}] 数组")
		}
		for _, item := range list {
			if strings.TrimSpace(item.Kind) == "" || strings.TrimSpace(item.ID) == "" {
				return nil, false, errors.New("关系字段的每一项都要同时有 kind 与 id")
			}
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

// relationRef 是关系取值里的一项（存储形状 [{kind,id}]）。
// 与 relationTargetRef 同名不同用：这个用于**写入校验**，要求 kind 与 id 都非空；
// relationTargetRef 用于读取解析，畸形条目直接跳过而不是报错。
type relationRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// relationTargetRef 是一个关系取值指向的目标（kind=none 表示写法不规范、无法判定）。
type relationTargetRef struct {
	kind string // "note" / "material" / ""（未知）
	id   string
}

// relationTargetsOf 从 relation 取值的 value_json 里取出目标引用。
//
// 形状按规格是 [{kind,id}, ...]。这里对**畸形写法**采取「忽略而不猜」：
// 解析不出来的条目直接跳过——凭空标成「目标已删除」会冤枉用户，
// 而漏标一条诚实的提示代价小得多。
func relationTargetsOf(raw json.RawMessage) []relationTargetRef {
	// 先试新形状 [{kind,id}]。解析不出来再试**旧形状**——不能只认新形状：
	// 属性功能已随 rc2 发布（dcda2dd9 早于 rc2 基点），当时前端把关系值存成 ["note-1"]，
	// 于是已经有人库里留了这种数据。只认新形状的话，这些关系读出来是**空的**：
	// 界面上「有内容」，读取侧 targets=0，连「目标已不存在」都标不出来（2026-12-11 核实）。
	var list []struct {
		Kind string `json:"kind"`
		ID   string `json:"id"`
	}
	if err := json.Unmarshal(raw, &list); err == nil {
		out := make([]relationTargetRef, 0, len(list))
		for _, item := range list {
			if strings.TrimSpace(item.ID) == "" {
				continue
			}
			out = append(out, relationTargetRef{kind: strings.TrimSpace(item.Kind), id: strings.TrimSpace(item.ID)})
		}
		return out
	}
	// 旧形状：纯字符串数组，按 kind=note 解释（当时也只支持笔记间关联）。
	var legacy []string
	if err := json.Unmarshal(raw, &legacy); err != nil {
		return nil
	}
	out := make([]relationTargetRef, 0, len(legacy))
	for _, id := range legacy {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			continue
		}
		out = append(out, relationTargetRef{kind: "note", id: trimmed})
	}
	return out
}

// missingRelationTargets 返回「这些目标里已经不存在的那部分 id」。
//
// 判据是**目标行还在不在**，与回收站/软删除无关：被软删除的目标仍算存在，
// 所以「从回收站恢复」前后标注一致——规格要的正是「恢复后标注自动消失」，
// 而软删根本没有让标注出现过。真正消失（硬删）才会被标出来。
func (l *Library) missingRelationTargets(ctx context.Context, targets []relationTargetRef) (map[string]bool, error) {
	noteIDs := map[string]bool{}
	for _, target := range targets {
		// 非 note 的目标没有可查的表（本批只支持笔记间关联），一律「无法判定」→ 不标缺失。
		if target.kind == "note" {
			noteIDs[target.id] = true
		}
	}
	if len(noteIDs) == 0 {
		return map[string]bool{}, nil
	}
	ids := make([]string, 0, len(noteIDs))
	for id := range noteIDs {
		ids = append(ids, id)
	}
	exists := map[string]bool{}
	// 分批查：单条 IN 的参数个数有硬上限，关系值的目标数量没有——不分批就会在超大值上整条报错。
	for start := 0; start < len(ids); start += sqlInClauseBatch {
		end := start + sqlInClauseBatch
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, 0, len(chunk))
		for _, id := range chunk {
			args = append(args, id)
		}
		rows, err := l.db.QueryContext(ctx, `SELECT id FROM notes WHERE id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, errtext.Wrap("读取关系目标失败", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, errtext.Wrap("读取关系目标失败", err)
			}
			exists[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, errtext.Wrap("读取关系目标失败", err)
		}
		rows.Close()
	}
	missing := map[string]bool{}
	for id := range noteIDs {
		if !exists[id] {
			missing[id] = true
		}
	}
	return missing, nil
}

// relationRow 把「第几行取值」与「它引用了哪些目标」绑在一起，
// 供后面按真实查询结果写回缺失标注（而不是先预填再过滤）。
type relationRow struct {
	index   int
	targets []relationTargetRef
}

// ListNotePropertyValues 读一条笔记的全部取值。分页不需要：字段数受定义表约束。
func (l *Library) ListNotePropertyValues(ctx context.Context, noteID string) ([]NotePropertyValue, error) {
	items := make([]NotePropertyValue, 0)
	if !l.hasProperties {
		return items, nil
	}
	// 连 property 定义一起读：只有 kind=relation 的取值才需要标注缺失目标，
	// 而 kind 只存在定义表里（取值表本身没有类型信息）。
	rows, err := l.db.QueryContext(ctx, `
        SELECT v.note_id, v.property_id, v.value_json, v.updated_at, p.kind
        FROM note_property_values v
        JOIN notes n ON n.id = v.note_id AND n.is_deleted = 0
        JOIN note_properties p ON p.id = v.property_id
        WHERE v.note_id = ? ORDER BY v.property_id`, noteID)
	if err != nil {
		return nil, errtext.Wrap("读取笔记字段取值失败", err)
	}
	defer rows.Close()
	var relationTargets []relationTargetRef
	var relations []relationRow
	for rows.Next() {
		var item NotePropertyValue
		var value sql.NullString
		var kind string
		if err := rows.Scan(&item.NoteID, &item.PropertyID, &value, &item.UpdatedAt, &kind); err != nil {
			return nil, errtext.Wrap("读取笔记字段取值失败", err)
		}
		item.ValueJSON = json.RawMessage(value.String)
		if kind == "relation" {
			// 这里只**登记引用**，不预填标注：预填再过滤要求「过滤一定跑得到」，
			// 一旦某条早退就会把「目标存在」误报成缺失（2026-12-10 反向验证抓到过）。
			// 标注只由下面那一步按真查到的结果写入。
			relations = append(relations, relationRow{index: len(items), targets: relationTargetsOf(item.ValueJSON)})
			for _, target := range relations[len(relations)-1].targets {
				relationTargets = append(relationTargets, target)
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, errtext.Wrap("读取笔记字段取值失败", err)
	}
	if err := rows.Close(); err != nil {
		return nil, errtext.Wrap("读取笔记字段取值失败", err)
	}
	// 标注必须在读完取值行之后单独查：同一批目标 id 只查一次，缺一个就报一个。
	// 这里**只读**——绝不改写 value_json（规格要求目标恢复后标注能自动消失）。
	if len(relationTargets) > 0 {
		missing, err := l.missingRelationTargets(ctx, relationTargets)
		if err != nil {
			return nil, err
		}
		if len(missing) > 0 {
			// 只把**真的缺失**的目标写进对应那一行；不改 value_json。
			for _, rel := range relations {
				var flagged []string
				for _, target := range rel.targets {
					if missing[target.id] {
						flagged = append(flagged, target.id)
					}
				}
				if len(flagged) > 0 {
					items[rel.index].MissingRelationIDs = flagged
				}
			}
		}
	}
	return items, errtext.Wrap("读取笔记字段取值失败", rows.Err())
}
