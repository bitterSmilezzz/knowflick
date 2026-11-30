package library

import (
	"strings"
	"testing"
)

// 局部图谱（P2-6）验收用例，对应 P2-STRUCTURE-SPEC §6。

const graphRefPrefix = "knowflick://note/"

// §6-1 只返回一跳：邻居的邻居不出现。
func TestGraphNeighborsOnlyOneHop(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	// 链：center → mid → far。
	insert := func(id, title, body string) {
		t.Helper()
		if _, err := lib.db.ExecContext(ctx,
			"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
			id, title, body, 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	insert("note-mid", "中间", "正文")
	insert("note-far", "远端", "正文")
	centerBody := "看这段：" + graphRefPrefix + "note-mid"
	// center 引用 mid；mid 引用 far。
	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
		"note-center", "中心", centerBody, 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx,
		"UPDATE notes SET body_md = ? WHERE id = ?", "引用 far："+graphRefPrefix+"note-far", "note-mid"); err != nil {
		t.Fatal(err)
	}

	result, err := lib.GraphNeighbors(ctx, "note-center", 50, GraphFilter{})
	if err != nil {
		t.Fatalf("查邻居：%v", err)
	}
	ids := make([]string, 0, len(result.Nodes))
	for _, node := range result.Nodes {
		ids = append(ids, node.ID)
	}
	if len(ids) != 1 || ids[0] != "note-mid" {
		t.Fatalf("只该有一跳邻居 note-mid，得到 %v", ids)
	}
	// far 不能出现——它是二跳。
	for _, id := range ids {
		if id == "note-far" {
			t.Fatalf("二跳节点不该出现：%v", ids)
		}
	}
}

// 反向引用也是邻居（谁引用了本篇）。
func TestGraphNeighborsIncludesBacklink(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
		"note-quoter", "引用者", "转引："+graphRefPrefix+"note-active", 1, 1); err != nil {
		t.Fatal(err)
	}
	result, err := lib.GraphNeighbors(ctx, "note-active", 50, GraphFilter{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range result.Nodes {
		if node.ID == "note-quoter" && node.Kind == "backlink" {
			found = true
		}
	}
	if !found {
		t.Fatalf("反向引用应作为邻居出现：%+v", result.Nodes)
	}
}

// 同标签也是邻居。
func TestGraphNeighborsIncludesSameTag(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
		"note-tagged", "同标签", "正文", 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNoteTags(ctx, "note-active", []string{"工作/会议"}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNoteTags(ctx, "note-tagged", []string{"工作/会议"}, 2); err != nil {
		t.Fatal(err)
	}
	result, err := lib.GraphNeighbors(ctx, "note-active", 50, GraphFilter{})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, node := range result.Nodes {
		if node.ID == "note-tagged" && node.Kind == "tag" {
			found = true
		}
	}
	if !found {
		t.Fatalf("同标签应作为邻居出现：%+v", result.Nodes)
	}
}

// §6-2 超上限时返回 truncated 与剩余计数，不悄悄截断。
func TestGraphTruncatesWithExplicitCount(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	// 造 12 篇都引用 note-active 的笔记。
	for i := 0; i < 12; i++ {
		id := "note-fan-" + strings.Repeat("x", i+1)
		if _, err := lib.db.ExecContext(ctx,
			"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
			id, "扇"+id, "引："+graphRefPrefix+"note-active", 1, 1); err != nil {
			t.Fatal(err)
		}
	}
	result, err := lib.GraphNeighbors(ctx, "note-active", 5, GraphFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Nodes) != 5 {
		t.Fatalf("上限 5 应只返回 5 个，得到 %d", len(result.Nodes))
	}
	if !result.Truncated {
		t.Fatal("超上限必须标 truncated")
	}
	if result.Remaining <= 0 {
		t.Fatalf("必须报出还有多少个未显示，得到 %d", result.Remaining)
	}
}

// 已删除的目标不连边（悬空边点开是空的）。
func TestGraphSkipsDeletedTargets(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.db.ExecContext(ctx,
		"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at,is_deleted) VALUES (?,?,?,1,?,?,1)",
		"note-gone", "已删除", "正文", 1, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx,
		"UPDATE notes SET body_md = ? WHERE id = ?", "引用已删的："+graphRefPrefix+"note-gone", "note-active"); err != nil {
		t.Fatal(err)
	}
	result, err := lib.GraphNeighbors(ctx, "note-active", 50, GraphFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range result.Nodes {
		if node.ID == "note-gone" {
			t.Fatalf("已删除的目标不该连边：%+v", result.Nodes)
		}
	}
}
