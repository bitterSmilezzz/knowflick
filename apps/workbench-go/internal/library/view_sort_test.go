package library

import (
	"encoding/json"
	"testing"
)

// 排序口径（P2-1.3）：空值一律排在后，不随升降序翻转。

func seedSortRows(t *testing.T, lib *Library) map[string]NoteProperty {
	t.Helper()
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-year", "年份", "number", "[]", "", 1); err != nil {
		t.Fatal(err)
	}
	if err := lib.CreateNoteProperty(ctx, "p-title", "书名", "text", "[]", "", 2); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ id, title, year string }{
		{"n-a", "A", "2019"},
		{"n-b", "B", ""},
		{"n-c", "C", "2026"},
	} {
		if _, err := lib.db.ExecContext(ctx,
			"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES (?,?,?,1,?,?)",
			row.id, row.title, "正文", 1, 1); err != nil {
			t.Fatal(err)
		}
		if row.year != "" {
			value := json.RawMessage(row.year)
			if _, err := lib.SetNotePropertyValue(ctx, row.id, "p-year", value, 2); err != nil {
				t.Fatal(err)
			}
		}
	}
	defs, err := lib.notePropertyDefs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return defs
}

func buildSortRows() []ViewRow {
	return []ViewRow{
		{NoteID: "n-c", Title: "C", Values: map[string]json.RawMessage{"p-year": json.RawMessage("2026")}},
		{NoteID: "n-b", Title: "B", Values: map[string]json.RawMessage{}},
		{NoteID: "n-a", Title: "A", Values: map[string]json.RawMessage{"p-year": json.RawMessage("2019")}},
	}
}

func TestSortViewRowsEmptyAlwaysLast(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	defs := seedSortRows(t, lib)
	rows := buildSortRows()

	asc, err := SortViewRows(defs, rows, []ViewSort{{PropertyID: "p-year", Desc: false}})
	if err != nil {
		t.Fatal(err)
	}
	if len(asc) != 3 || asc[0].NoteID != "n-a" || asc[1].NoteID != "n-c" || asc[2].NoteID != "n-b" {
		t.Fatalf("升序应 2019 → 2026 → 空值在后，得到 %v", idsOf(asc))
	}

	desc, err := SortViewRows(defs, rows, []ViewSort{{PropertyID: "p-year", Desc: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(desc) != 3 || desc[0].NoteID != "n-c" || desc[1].NoteID != "n-a" || desc[2].NoteID != "n-b" {
		t.Fatalf("降序应 2026 → 2019 → 空值仍在后（不翻转），得到 %v", idsOf(desc))
	}
}

func TestSortViewRowsIgnoresDeletedProperty(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	defs := seedSortRows(t, lib)
	delete(defs, "p-year")
	rows := buildSortRows()
	got, err := SortViewRows(defs, rows, []ViewSort{{PropertyID: "p-year", Desc: false}})
	if err != nil {
		t.Fatal(err)
	}
	// 字段已删：排序规则失效但不报错，顺序保持原样。
	if len(got) != 3 || got[0].NoteID != "n-c" {
		t.Fatalf("字段已删时应保持原序：%v", idsOf(got))
	}
}

func idsOf(rows []ViewRow) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.NoteID)
	}
	return ids
}
