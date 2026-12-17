package feeds

import (
	"encoding/json"
	"errors"
	"strings"
)

// SourceFilters 是订阅源 filters_json 的结构：include 命中任一关键词且不命中 exclude 才写入条目。
type SourceFilters struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

func normalizeKeywords(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		value := strings.ToLower(strings.TrimSpace(raw))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

// ParseSourceFilters 解析来源过滤规则；空串/{}/null 视为无过滤。
func ParseSourceFilters(raw string) (SourceFilters, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return SourceFilters{}, nil
	}
	var parsed SourceFilters
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil {
		return SourceFilters{}, errors.New("订阅源过滤规则不是合法 JSON 对象")
	}
	parsed.Include = normalizeKeywords(parsed.Include)
	parsed.Exclude = normalizeKeywords(parsed.Exclude)
	return parsed, nil
}

// Match 判断标题/摘要/作者是否满足过滤规则（不区分大小写子串匹配）。
func (f SourceFilters) Match(title, summary, author string) bool {
	if len(f.Include) == 0 && len(f.Exclude) == 0 {
		return true
	}
	text := strings.ToLower(strings.Join([]string{title, summary, author}, "\n"))
	for _, word := range f.Exclude {
		if strings.Contains(text, word) {
			return false
		}
	}
	if len(f.Include) == 0 {
		return true
	}
	for _, word := range f.Include {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
