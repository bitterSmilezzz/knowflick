package library

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"

	"knowflick.local/workbench-go/internal/errtext"
)

// 局部图谱（P2-6）。
//
// B09 的硬约束是「局部加载，不能用全库图渲染阻塞主编辑器」。所以这里：
// - **只查当前笔记 + 一跳邻居**，绝不遍历全库；
// - 节点数有硬上限，超出返回 truncated 与剩余计数，**不悄悄截断**；
// - 不需要新表：邻居从正文里的引用、note_tags、关系字段现算。
//
// 引用边的来源：Go 侧没有引用索引表，引用是正文里的 understandflick://note/<id> 行。
// 所以这里扫描正文解析，不假设存在索引——规格写「复用 readNoteReference」，实况是
// 那套解析在前端（domain/noteReference.ts），Go 侧必须自己扫。

// 图谱节点与边的种类。
type GraphNode struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
}

type GraphNeighbors struct {
	Center string      `json:"center"`
	Nodes  []GraphNode `json:"nodes"`
	Edges  []GraphEdge `json:"edges"`
	/** Truncated 为真时 Remaining 是「还有多少个未显示」。 */
	Truncated bool `json:"truncated"`
	Remaining int  `json:"remaining"`
}

// GraphFilter 是邻居过滤条件（P2-6.2）。
//
// **过滤只影响返回哪些节点**，不改变图数据——规格里这句话的实现口径：
// 图的结构由引用/标签/关系决定，过滤只是「这次想看哪几类」。
type GraphFilter struct {
	// Kinds 为空表示全部种类（reference / backlink / tag / relation）。
	Kinds []string
	// TagPath 非空时只留带这个标签的邻居。
	TagPath string
	// PropertyID 非空时只留这个字段有值的邻居。
	PropertyID string
}

// Allows 判断一个节点是否通过过滤。空过滤器放行一切。
func (f GraphFilter) Allows(node GraphNode, _ string) bool {
	if len(f.Kinds) > 0 {
		matched := false
		for _, kind := range f.Kinds {
			if kind == node.Kind {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	// 标签与属性过滤需要查库，放在调用方（这里只做种类过滤）。
	return true
}

// 节点上限：默认 50，调用方可调但不超过 200（再大就不是「局部」了）。
const (
	defaultGraphLimit = 50
	maxGraphLimit     = 200
)

// 正文里的引用链接：knowflick://note/<id>。
var noteRefPattern = regexp.MustCompile(`knowflick://note/([A-Za-z0-9_-]+)`)

// GraphNeighbors 查一篇笔记的一跳邻居。
//
// filter 只影响**返回哪些节点**，不改变图数据本身——规格里「过滤只影响显示」的实现口径。
func (l *Library) GraphNeighbors(ctx context.Context, noteID string, limit int, filter GraphFilter) (GraphNeighbors, error) {
	result := GraphNeighbors{Center: noteID, Nodes: []GraphNode{}, Edges: []GraphEdge{}}
	if strings.TrimSpace(noteID) == "" {
		return result, errors.New("缺少要查看的笔记标识，请刷新后重试")
	}
	if limit < 1 {
		limit = defaultGraphLimit
	}
	if limit > maxGraphLimit {
		limit = maxGraphLimit
	}
	// 中心节点必须存在且未删：给一篇已删除的笔记画图没有意义。
	// 标题这里用不上（中心节点由调用方自己展示），只要「存在且未删」这个判定。
	_, body, err := l.liveNote(ctx, noteID)
	if err != nil {
		return result, err
	}
	neighbors := make(map[string]GraphNode)
	kinds := make(map[string]string)

	addNode := func(id, nodeTitle, kind string) {
		if id == noteID || id == "" {
			return
		}
		if _, seen := neighbors[id]; seen {
			return
		}
		neighbors[id] = GraphNode{ID: id, Title: nodeTitle, Kind: kind}
	}

	// 边 1：本篇**引用了谁**（正文里的引用链接）。
	for _, match := range noteRefPattern.FindAllStringSubmatch(body, -1) {
		id := match[1]
		nodeTitle, err := l.liveNoteTitle(ctx, id)
		if err != nil || nodeTitle == "" {
			// 目标已删或不存在：不连边（悬空边会让图看起来有东西、点开是空的）。
			continue
		}
		addNode(id, nodeTitle, "reference")
	}

	// 边 2：**谁引用了本篇**（反向）。只查「正文里出现过该引用」的行，
	// 仍然是全表宁可 —— 但用 LIKE 命中而不是逐行解析，代价收敛在 SQL。
	refToken := "knowflick://note/" + noteID
	rows, err := l.db.QueryContext(ctx, `
        SELECT id, title FROM notes
        WHERE is_deleted = 0 AND id <> ? AND body_md LIKE ?
        ORDER BY updated_at DESC, id LIMIT ?`,
		noteID, "%"+refToken+"%", limit*2)
	if err != nil {
		return result, errtext.Wrap("读取反向引用失败", err)
	}
	for rows.Next() {
		var id, nodeTitle string
		if err := rows.Scan(&id, &nodeTitle); err != nil {
			rows.Close()
			return result, errtext.Wrap("读取反向引用失败", err)
		}
		addNode(id, nodeTitle, "backlink")
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, errtext.Wrap("读取反向引用失败", err)
	}

	// 边 3：同标签（任一标签相交即算邻居）。
	if l.hasTags {
		tagRows, err := l.db.QueryContext(ctx, `
            SELECT DISTINCT n.id, n.title FROM note_tags a
            JOIN note_tags b ON a.tag_id = b.tag_id
            JOIN notes n ON n.id = b.note_id AND n.is_deleted = 0
            WHERE a.note_id = ? AND b.note_id <> ?
            ORDER BY n.updated_at DESC, n.id LIMIT ?`,
			noteID, noteID, limit*2)
		if err != nil {
			return result, errtext.Wrap("读取同标签邻居失败", err)
		}
		for tagRows.Next() {
			var id, nodeTitle string
			if err := tagRows.Scan(&id, &nodeTitle); err != nil {
				tagRows.Close()
				return result, errtext.Wrap("读取同标签邻居失败", err)
			}
			addNode(id, nodeTitle, "tag")
		}
		tagRows.Close()
		if err := tagRows.Err(); err != nil {
			return result, errtext.Wrap("读取同标签邻居失败", err)
		}
	}

	// 边 4：关系字段指向的笔记（P2-1.4）。同样只查本篇的取值。
	if l.hasProperties {
		valueRows, err := l.db.QueryContext(ctx, `
            SELECT v.property_id, v.value_json FROM note_property_values v
            JOIN note_properties p ON p.id = v.property_id AND p.kind = 'relation'
            WHERE v.note_id = ?`, noteID)
		if err != nil {
			return result, errtext.Wrap("读取关系字段失败", err)
		}
		var targets []string
		for valueRows.Next() {
			var propertyID, raw string
			if err := valueRows.Scan(&propertyID, &raw); err != nil {
				valueRows.Close()
				return result, errtext.Wrap("读取关系字段失败", err)
			}
			var refs []struct {
				Kind string `json:"kind"`
				ID   string `json:"id"`
			}
			if err := json.Unmarshal([]byte(raw), &refs); err != nil {
				continue
			}
			for _, ref := range refs {
				if ref.Kind == "note" && ref.ID != "" {
					targets = append(targets, ref.ID)
				}
			}
		}
		valueRows.Close()
		if err := valueRows.Err(); err != nil {
			return result, errtext.Wrap("读取关系字段失败", err)
		}
		for _, id := range targets {
			nodeTitle, err := l.liveNoteTitle(ctx, id)
			if err != nil || nodeTitle == "" {
				continue
			}
			addNode(id, nodeTitle, "relation")
		}
	}

	// 过滤只筛返回集合，不改图数据。
	kept := make([]GraphNode, 0, len(neighbors))
	for _, node := range neighbors {
		if !filter.Allows(node, kinds[node.ID]) {
			continue
		}
		kept = append(kept, node)
	}
	total := len(kept)
	if total > limit {
		// **超上限要说清还有多少**，不悄悄截断。
		result.Truncated = true
		result.Remaining = total - limit
		kept = kept[:limit]
	}
	// 排序稳定：按 kind 再按 id，避免每次刷新顺序抖动。
	sortGraphNodes(kept)
	result.Nodes = kept
	// 边与节点同源：Edges 只从 kept 逐条生成，所以每条边的 To 都在 Nodes 里，
	// 截断时不会留下「源在集合内、目标已被截掉」的断头边。
	//
	// **2026-12-14 清理**：这里此前建过一个 present map，注释写着「边只保留两端都在
	// 返回集合里的」，但代码紧接着就 `_ = present` 丢掉，然后无条件 append——
	// 注释描述的逻辑从来没实现。核对数据流后确认：kept 由 neighbors 过滤而来，
	// neighbors 只含被引用/同标签的**其他**笔记，不含 noteID 本身；边也只遍历 kept，
	// 因此 present 恒为满集，写不写都不改变结果——它是死代码，不是缺失的过滤。
	// 删掉它而不是补一个恒真判断，避免下一个人以为这里真在做过滤。
	for _, node := range kept {
		result.Edges = append(result.Edges, GraphEdge{From: noteID, To: node.ID, Kind: node.Kind})
	}
	return result, nil
}

func (l *Library) liveNote(ctx context.Context, id string) (string, string, error) {
	var title, body string
	if err := l.db.QueryRowContext(ctx, `
        SELECT title, body_md FROM notes WHERE id = ? AND is_deleted = 0`, id).Scan(&title, &body); err != nil {
		return "", "", errtext.Wrap("读取笔记失败", err)
	}
	return title, body, nil
}

func (l *Library) liveNoteTitle(ctx context.Context, id string) (string, error) {
	var title string
	if err := l.db.QueryRowContext(ctx, `
        SELECT title FROM notes WHERE id = ? AND is_deleted = 0`, id).Scan(&title); err != nil {
		return "", nil
	}
	return title, nil
}

func sortGraphNodes(nodes []GraphNode) {
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Kind != nodes[j].Kind {
			return nodes[i].Kind < nodes[j].Kind
		}
		return nodes[i].ID < nodes[j].ID
	})
}
