package library

import (
	"encoding/json"
	"strings"
	"testing"
)

// 保存的视图（P2-2）验收用例，对应 P2-STRUCTURE-SPEC §2。

func seedViewFixture(t *testing.T, lib *Library) {
	t.Helper()
	ctx := t.Context()
	if err := lib.CreateNoteProperty(ctx, "p-status", "状态", "select",
		"[{\"id\":\"reading\",\"name\":\"在读\"},{\"id\":\"done\",\"name\":\"读完\"}]", "", 1); err != nil {
		t.Fatal(err)
	}
	if err := lib.CreateNoteProperty(ctx, "p-date", "读完日期", "date", "[]", "", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, "INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES ('note-book','一本书','正文',1,1800000000000,1800000000000)"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.db.ExecContext(ctx, "INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at) VALUES ('note-pic','有图的一篇','![封面](media/image/cover.png)',1,1900000000000,1900000000000)"); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNotePropertyValue(ctx, "note-book", "p-status", json.RawMessage("\"reading\""), 3); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNotePropertyValue(ctx, "note-book", "p-date", json.RawMessage("\"2026-11-30\""), 4); err != nil {
		t.Fatal(err)
	}
}

// §2-1 表格与看板对同一 filter_json 返回同一集合（只差分组）。
func TestViewQueryUsesSharedFilterSemantics(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedViewFixture(t, lib)
	ctx := t.Context()
	filter := "{\"conditions\":[{\"propertyId\":\"p-status\",\"op\":\"eq\",\"value\":\"reading\"}]}"
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v-table", Name: "表格", Kind: "table", FilterJSON: filter}, 5); err != nil {
		t.Fatal(err)
	}
	group := "p-status"
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v-kanban", Name: "看板", Kind: "kanban", FilterJSON: filter, GroupProperty: &group}, 6); err != nil {
		t.Fatal(err)
	}
	table, err := lib.QueryNoteView(ctx, "v-table")
	if err != nil {
		t.Fatal(err)
	}
	kanban, err := lib.QueryNoteView(ctx, "v-kanban")
	if err != nil {
		t.Fatal(err)
	}
	if table.Total != kanban.Total {
		t.Fatalf("同一筛选条件两个视图条数应一致：表格 %d / 看板 %d", table.Total, kanban.Total)
	}
	grouped := 0
	for _, item := range kanban.Groups {
		grouped += len(item.Rows)
	}
	if grouped != kanban.Total {
		t.Fatalf("分组行数之和应等于总数：分组 %d / 总数 %d", grouped, kanban.Total)
	}
}

// §2-2 看板拖动只改该单选字段，不动正文。
func TestKanbanDragUpdatesPropertyOnly(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedViewFixture(t, lib)
	ctx := t.Context()
	var bodyBefore string
	if err := lib.db.QueryRowContext(ctx, "SELECT body_md FROM notes WHERE id = ?", "note-book").Scan(&bodyBefore); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetNotePropertyValue(ctx, "note-book", "p-status", json.RawMessage("\"done\""), 7); err != nil {
		t.Fatal(err)
	}
	var bodyAfter string
	if err := lib.db.QueryRowContext(ctx, "SELECT body_md FROM notes WHERE id = ?", "note-book").Scan(&bodyAfter); err != nil {
		t.Fatal(err)
	}
	if bodyAfter != bodyBefore {
		t.Fatalf("拖动看板不该改正文：%q → %q", bodyBefore, bodyAfter)
	}
	values, err := lib.ListNotePropertyValues(ctx, "note-book")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range values {
		if item.PropertyID == "p-status" && strings.Contains(string(item.ValueJSON), "done") {
			found = true
		}
	}
	if !found {
		t.Fatalf("状态应已改成 done：%+v", values)
	}
}

// §2-3 删视图不动笔记与取值。
func TestViewDeleteKeepsNotesAndValues(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedViewFixture(t, lib)
	ctx := t.Context()
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v1", Name: "视图一", Kind: "table"}, 8); err != nil {
		t.Fatal(err)
	}
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v2", Name: "视图二", Kind: "table"}, 9); err != nil {
		t.Fatal(err)
	}
	if err := lib.DeleteNoteView(ctx, "v1"); err != nil {
		t.Fatalf("删视图：%v", err)
	}
	views, err := lib.ListNoteViews(ctx)
	if err != nil || len(views) != 1 || views[0].ID != "v2" {
		t.Fatalf("另一个视图应还在：%+v, %v", views, err)
	}
	var notes, values int
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM notes WHERE is_deleted = 0").Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if err := lib.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM note_property_values").Scan(&values); err != nil {
		t.Fatal(err)
	}
	if notes == 0 || values == 0 {
		t.Fatalf("删视图不该动笔记或取值：笔记 %d / 取值 %d", notes, values)
	}
}

// §2-4 视图表只存配置。
func TestViewHoldsOnlyConfiguration(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	rows, err := lib.db.QueryContext(ctx, "SELECT name FROM pragma_table_info('note_views')")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		columns[name] = true
	}
	for _, forbidden := range []string{"body_md", "value_json", "raw_text", "text"} {
		if columns[forbidden] {
			t.Fatalf("视图表不该有 %s 列——那是数据副本，不是配置", forbidden)
		}
	}
}

// §2-5 日历单独报出未填日期的条数。
func TestCalendarListsUndatedCount(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedViewFixture(t, lib)
	ctx := t.Context()
	dateField := "p-date"
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v-cal", Name: "日历", Kind: "calendar", DateProperty: &dateField}, 10); err != nil {
		t.Fatal(err)
	}
	result, err := lib.QueryNoteView(ctx, "v-cal")
	if err != nil {
		t.Fatal(err)
	}
	if result.UndatedCount == 0 {
		t.Fatalf("未填日期的条数必须单独报出，得到 %+v", result)
	}
	if result.Total <= result.UndatedCount {
		t.Fatalf("至少有一条填了日期：总数 %d / 未填 %d", result.Total, result.UndatedCount)
	}
}

// 看板没有单选字段时明确拒绝。
func TestViewKanbanRequiresSelectProperty(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v-bad", Name: "空看板", Kind: "kanban"}, 11); err == nil {
		t.Fatal("看板缺分组字段应被拒绝")
	} else if !strings.Contains(err.Error(), "单选字段") {
		t.Fatalf("拒绝理由要说清需要单选字段：%v", err)
	}
}

// 独立筛选与视图用同一套语义：同一组条件、同样的条数。
func TestFilterNotesSharesSemanticsWithView(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	seedViewFixture(t, lib)
	ctx := t.Context()
	filter := "{\"conditions\":[{\"propertyId\":\"p-status\",\"op\":\"eq\",\"value\":\"reading\"}]}"
	if err := lib.CreateNoteView(ctx, NoteView{ID: "v1", Name: "表格", Kind: "table", FilterJSON: filter}, 5); err != nil {
		t.Fatal(err)
	}
	view, err := lib.QueryNoteView(ctx, "v1")
	if err != nil {
		t.Fatal(err)
	}
	filtered, err := lib.FilterNotes(ctx, filter, "[]")
	if err != nil {
		t.Fatal(err)
	}
	if view.Total != filtered.Total {
		t.Fatalf("独立筛选与视图应得同一条数：视图 %d / 筛选 %d", view.Total, filtered.Total)
	}
	// 排序也走同一套：按日期降序时，填了日期的排前面。
	desc, err := lib.FilterNotes(ctx, "{\"conditions\":[]}", "[{\"propertyId\":\"p-date\",\"desc\":true}]")
	if err != nil {
		t.Fatal(err)
	}
	if len(desc.Rows) == 0 || desc.Rows[0].NoteID != "note-book" {
		t.Fatalf("按日期降序时填了日期的应在最前：%v", idsOf(desc.Rows))
	}
}
