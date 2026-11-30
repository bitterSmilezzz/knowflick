package library

import (
	"encoding/json"
	"testing"
)

// 对象类型（P2-5）验收用例，对应 P2-STRUCTURE-SPEC §5。

// §5-1 应用类型时不重复建同名字段。
func TestApplyTypeReusesExistingField(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-author", "作者", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	if err := lib.CreateNoteProperty(ctx, "p-status-old", "状态", "select", "[]", "", 2); err != nil {
		t.Fatal(err)
	}
	ids, err := json.Marshal([]string{"p-author", "p-status"})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.CreateNoteType(ctx, NoteType{ID: "type-book", Name: "书", PropertyIDs: string(ids)}, 3); err != nil {
		t.Fatalf("建类型：%v", err)
	}
	created, err := lib.ApplyNoteType(ctx, "note-active", "type-book", true, 4)
	if err != nil {
		t.Fatalf("应用类型：%v", err)
	}
	if created != 0 {
		t.Fatalf("不该重复建同名字段，实际新建 %d 个", created)
	}
	props, err := lib.ListNoteProperties(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, item := range props {
		counts[item.Name]++
	}
	if counts["作者"] != 1 || counts["状态"] != 1 {
		t.Fatalf("每个字段名只该有一个：%v", counts)
	}
}

// 模板里不存在的字段 id 不该凭空造字段；应用后笔记确实挂上了类型。
func TestApplyTypeCreatesMissingField(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-author", "作者", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	ids, _ := json.Marshal([]string{"p-author", "p-year"})
	if err := lib.CreateNoteType(ctx, NoteType{ID: "type-book", Name: "书", PropertyIDs: string(ids)}, 2); err != nil {
		t.Fatal(err)
	}
	created, err := lib.ApplyNoteType(ctx, "note-active", "type-book", true, 3)
	if err != nil {
		t.Fatalf("应用类型：%v", err)
	}
	if created != 0 {
		t.Fatalf("模板里不存在的字段 id 不该凭空造字段，实际建了 %d 个", created)
	}
	var members int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM note_type_members WHERE note_id = ? AND type_id = ?",
		"note-active", "type-book").Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members != 1 {
		t.Fatalf("笔记应挂上类型，实际 %d 行", members)
	}
}

// §5-2 移除类型后取值一条不少，字段仍在。
func TestRemoveTypeKeepsValues(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-author", "作者", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNotePropertyValue(ctx, "note-active", "p-author", json.RawMessage(`"某人"`), 2); err != nil {
		t.Fatal(err)
	}
	ids, _ := json.Marshal([]string{"p-author"})
	if err := lib.CreateNoteType(ctx, NoteType{ID: "type-book", Name: "书", PropertyIDs: string(ids)}, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ApplyNoteType(ctx, "note-active", "type-book", true, 4); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ApplyNoteType(ctx, "note-active", "type-book", false, 5); err != nil {
		t.Fatalf("移除类型：%v", err)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-active")
	if err != nil || len(values) != 1 || string(values[0].ValueJSON) != `"某人"` {
		t.Fatalf("移除类型不该动取值：%+v, %v", values, err)
	}
	props, err := lib.ListNoteProperties(ctx)
	if err != nil || len(props) != 1 || props[0].Name != "作者" {
		t.Fatalf("移除类型不该删字段：%+v, %v", props, err)
	}
	var members int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM note_type_members WHERE note_id = ? AND type_id = ?",
		"note-active", "type-book").Scan(&members); err != nil {
		t.Fatal(err)
	}
	if members != 0 {
		t.Fatalf("移除后不该还有成员关系，实际 %d 行", members)
	}
}

// 删类型不删字段（类型不拥有字段）。
func TestDeleteTypeKeepsFields(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-author", "作者", "text", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	ids, _ := json.Marshal([]string{"p-author"})
	if err := lib.CreateNoteType(ctx, NoteType{ID: "type-book", Name: "书", PropertyIDs: string(ids)}, 2); err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteNoteType(ctx, "type-book"); err != nil {
		t.Fatalf("删类型：%v", err)
	}
	props, err := lib.ListNoteProperties(ctx)
	if err != nil || len(props) != 1 {
		t.Fatalf("删类型不该删字段：%+v, %v", props, err)
	}
}
