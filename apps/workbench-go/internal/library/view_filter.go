package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 视图筛选的**唯一**求值实现（P2-2.6 / P2-1.3）。
//
// 表格、看板、日历、画廊都调 evaluateViewFilter，不允许各自写比较逻辑——
// 「同一组条件在不同视图里显示不同结果」正是一人一套比较规则的必然结果。

// ViewCondition 是一条筛选条件。结构在视图配置与属性筛选之间共用。
type ViewCondition struct {
	PropertyID string `json:"propertyId"`
	// Op 是操作符；支持性按字段类型在 matchCondition 里判定。
	Op    string          `json:"op"`
	Value json.RawMessage `json:"value"`
}

// ViewFilter 是一组条件（AND 连接，与规格一致）。
type ViewFilter struct {
	Conditions []ViewCondition `json:"conditions"`
}

func parseViewFilter(raw string) (ViewFilter, error) {
	var filter ViewFilter
	text := strings.TrimSpace(raw)
	if text == "" || text == "null" {
		return ViewFilter{Conditions: []ViewCondition{}}, nil
	}
	if err := json.Unmarshal([]byte(text), &filter); err != nil {
		return ViewFilter{}, errors.New("视图筛选条件不是合法的 JSON")
	}
	if filter.Conditions == nil {
		filter.Conditions = []ViewCondition{}
	}
	return filter, nil
}

// isEmptyPropertyValueForFilter 是判空的唯一口径（与 note_properties.go 同一实现）。
// 这里单独起名只是为了在筛选语境下读起来清楚，实现不复制。
func isEmptyPropertyValueForFilter(kind string, raw json.RawMessage) bool {
	return isEmptyPropertyValue(kind, raw)
}

// matchCondition 判定一条笔记是否满足某条条件。
//
// 空值一律不满足「有值类」条件（等于/包含/区间），只满足「为空」。
// 这条口径不因字段类型而变——空值不是「最小的值」。
func matchCondition(def NoteProperty, value json.RawMessage, cond ViewCondition) (bool, error) {
	empty := value == nil || isEmptyPropertyValueForFilter(def.Kind, value)
	if cond.Op == "isEmpty" {
		return empty, nil
	}
	if empty {
		return false, nil
	}
	switch def.Kind {
	case "text", "select":
		var actual, want string
		if err := json.Unmarshal(value, &actual); err != nil {
			return false, nil
		}
		if err := json.Unmarshal(cond.Value, &want); err != nil {
			return false, errors.New("筛选条件的值不是字符串")
		}
		switch cond.Op {
		case "eq":
			return actual == want, nil
		case "contains":
			return strings.Contains(actual, want), nil
		case "ne":
			return actual != want, nil
		}
	case "number", "date":
		actual, ok := propertySortKey(def.Kind, value)
		if !ok {
			return false, nil
		}
		want, ok := propertySortKey(def.Kind, cond.Value)
		if !ok {
			return false, errors.New("筛选条件的值格式无效")
		}
		switch cond.Op {
		case "eq":
			return actual == want, nil
		case "ne":
			return actual != want, nil
		case "gt":
			return actual > want, nil
		case "lt":
			return actual < want, nil
		}
	case "multiselect", "relation":
		var actual []string
		if err := json.Unmarshal(value, &actual); err != nil {
			return false, nil
		}
		var want []string
		if err := json.Unmarshal(cond.Value, &want); err != nil {
			var single string
			if err := json.Unmarshal(cond.Value, &single); err != nil {
				return false, errors.New("筛选条件的值格式无效")
			}
			want = []string{single}
		}
		switch cond.Op {
		case "containsAny":
			for _, item := range want {
				for _, have := range actual {
					if item == have {
						return true, nil
					}
				}
			}
			return false, nil
		case "containsAll":
			for _, item := range want {
				found := false
				for _, have := range actual {
					if item == have {
						found = true
						break
					}
				}
				if !found {
					return false, nil
				}
			}
			return len(want) > 0, nil
		}
	case "formula":
		// 公式只读，不参与筛选（规格 §2 边界）。
		return false, nil
	}
	return false, fmt.Errorf("字段「%s」不支持操作 %s", def.Name, cond.Op)
}

// propertySortKey 给数字与日期一个可比较的数值键（统一成「同一把尺子」）。
func propertySortKey(kind string, raw json.RawMessage) (float64, bool) {
	switch kind {
	case "number":
		var value *float64
		if err := json.Unmarshal(raw, &value); err != nil || value == nil {
			return 0, false
		}
		return *value, true
	case "date":
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return 0, false
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return 0, false
		}
		// YYYY-MM-DD 可直接按字典序比较；转成数字只为与数字字段共用一把尺子。
		parts := strings.Split(trimmed, "-")
		if len(parts) != 3 {
			return 0, false
		}
		year, month, day := 0, 0, 0
		if _, err := fmt.Sscanf(parts[0], "%d", &year); err != nil {
			return 0, false
		}
		if _, err := fmt.Sscanf(parts[1], "%d", &month); err != nil {
			return 0, false
		}
		if _, err := fmt.Sscanf(parts[2], "%d", &day); err != nil {
			return 0, false
		}
		return float64(year*10000 + month*100 + day), true
	}
	return 0, false
}

// ViewRow 是视图求值后的一行：笔记 + 该笔记的取值。**只是投影，不是副本**。
type ViewRow struct {
	NoteID string
	Title  string
	Body   string
	Values map[string]json.RawMessage
}

// EvaluateViewFilter 按视图条件筛选一组行。所有视图共用这一个函数。
func (l *Library) EvaluateViewFilter(ctx context.Context, defs map[string]NoteProperty, rows []ViewRow, filter ViewFilter) ([]ViewRow, error) {
	if len(filter.Conditions) == 0 {
		return rows, nil
	}
	kept := make([]ViewRow, 0, len(rows))
	for _, row := range rows {
		matched := true
		for _, cond := range filter.Conditions {
			def, ok := defs[cond.PropertyID]
			if !ok {
				// 字段已被删除：条件失效但**不报错**——视图不该因为删字段就打不开。
				matched = false
				break
			}
			value, present := row.Values[cond.PropertyID]
			if !present {
				value = nil
			}
			ok2, err := matchCondition(def, value, cond)
			if err != nil {
				return nil, errtext.Wrap("求值视图筛选条件失败", err)
			}
			if !ok2 {
				matched = false
				break
			}
		}
		if matched {
			kept = append(kept, row)
		}
	}
	return kept, nil
}

// ViewSort 是一条排序规则。
type ViewSort struct {
	PropertyID string `json:"propertyId"`
	Desc       bool   `json:"desc"`
}

// SortViewRows 按排序规则重排。
//
// **空值一律排在后，不随升降序翻转**——空值不是「最小的值」，
// 升序时把它排最前、降序时排最后，用户会以为数据在跳。这条是规格 §1 的硬口径。
func SortViewRows(defs map[string]NoteProperty, rows []ViewRow, sorts []ViewSort) ([]ViewRow, error) {
	kept := make([]ViewRow, len(rows))
	copy(kept, rows)
	if len(sorts) == 0 {
		return kept, nil
	}
	// 稳定排序：先按最后一条规则排，再往前 —— 多级排序的标准做法。
	for index := len(sorts) - 1; index >= 0; index-- {
		rule := sorts[index]
		def, ok := defs[rule.PropertyID]
		if !ok {
			// 字段已删：排序规则失效但不报错——视图不该因为删字段就打不开。
			continue
		}

		sort.SliceStable(kept, func(i, j int) bool {
			left, leftOK := sortableValue(def.Kind, kept[i].Values[rule.PropertyID])
			right, rightOK := sortableValue(def.Kind, kept[j].Values[rule.PropertyID])
			// 空值恒定排在后，与升/降序无关。
			if !leftOK && !rightOK {
				return false
			}
			if !leftOK {
				return false
			}
			if !rightOK {
				return true
			}
			if rule.Desc {
				return left > right
			}
			return left < right
		})

	}
	return kept, nil
}

// sortableValue 把取值转成可比较的字符串键；空值返回 false。
//
// 用字符串比较而不是数值：日期（YYYY-MM-DD）与文本都能按字典序，
// 数字先补零对齐位数——否则 "10" < "9"。这样三种类型共用一把尺子。
func sortableValue(kind string, raw json.RawMessage) (string, bool) {
	if raw == nil || isEmptyPropertyValue(kind, raw) {
		return "", false
	}
	switch kind {
	case "number":
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return "", false
		}
		// 固定宽度 + 符号处理，保证字典序等于数值序。
		return fmt.Sprintf("%+030.10f", value), true
	case "date", "text", "select":
		var text string
		if err := json.Unmarshal(raw, &text); err != nil || strings.TrimSpace(text) == "" {
			return "", false
		}
		return text, true
	}
	return "", false
}
