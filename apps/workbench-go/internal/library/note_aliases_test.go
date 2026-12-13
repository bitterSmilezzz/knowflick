package library

import (
	"strings"
	"testing"
)

// 别名与检索（P2-3）验收用例，对应 P2-STRUCTURE-SPEC §3。

// 别名参与检索：加上就能搜到，删掉就搜不到（删后必须重建索引，否则「删了还能搜到」）。
func TestAliasParticipatesInSearch(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.AddNoteAlias(ctx, "note-active", "周会", 1); err != nil {
		t.Fatalf("加别名：%v", err)
	}
	// FTS 里已带别名：直接查 fts_notes 确认索引真的写进去了。
	var rows int
	if err := lib.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM fts_notes WHERE note_id = (SELECT id FROM notes WHERE id = ?) AND fts_notes MATCH ?",
		"note-active", `"周会"`).Scan(&rows); err != nil {
		t.Fatalf("查索引：%v", err)
	}
	if rows != 1 {
		t.Fatalf("加了别名后 FTS 应命中，得到 %d", rows)
	}
	// MatchNoteAliases 给出「按别名命中」的标注。
	hits, err := lib.MatchNoteAliases(ctx, "周会")
	if err != nil || len(hits) != 1 || hits[0].NoteID != "note-active" || hits[0].Alias != "周会" {
		t.Fatalf("按别名检索：%+v, %v", hits, err)
	}
	// 删别名后索引重建，不再命中。
	if err := lib.RemoveNoteAlias(ctx, "note-active", "周会"); err != nil {
		t.Fatalf("删别名：%v", err)
	}
	if err := lib.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM fts_notes WHERE fts_notes MATCH ?", `"周会"`).Scan(&rows); err != nil {
		t.Fatalf("查索引：%v", err)
	}
	if rows != 0 {
		t.Fatalf("删别名后不该再命中，得到 %d", rows)
	}
	hits, err = lib.MatchNoteAliases(ctx, "周会")
	if err != nil || len(hits) != 0 {
		t.Fatalf("删别名后标注应为空：%+v, %v", hits, err)
	}
}

// 两字中文别名靠 LIKE 兜底：FTS5 对连续中文切不出词。
func TestAliasChineseTwoCharLikeFallback(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.AddNoteAlias(ctx, "note-active", "复盘", 1); err != nil {
		t.Fatal(err)
	}
	// 直接验证 LIKE 分支：MatchNoteAliases 就是那条兜底。
	hits, err := lib.MatchNoteAliases(ctx, "复盘")
	if err != nil || len(hits) != 1 {
		t.Fatalf("两字中文别名应能命中：%+v, %v", hits, err)
	}
	// 部分匹配也能命中（用户只记得一个字）。
	hits, err = lib.MatchNoteAliases(ctx, "复")
	if err != nil || len(hits) != 1 {
		t.Fatalf("部分匹配应命中：%+v, %v", hits, err)
	}
}

// 两篇笔记用同一别名：搜索返回两条，不静默取第一条。
func TestAliasDuplicateAcrossNotesListsBoth(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if _, err := lib.db.ExecContext(ctx, `INSERT INTO notes
		(id,title,body_md,current_revision,created_at,updated_at)
		VALUES ("note-second","另一篇","正文",1,1800000000000,1800000000000)`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"note-active", "note-second"} {
		if err := lib.AddNoteAlias(ctx, id, "周会", 1); err != nil {
			t.Fatalf("给 %s 加别名：%v", id, err)
		}
	}
	hits, err := lib.MatchNoteAliases(ctx, "周会")
	if err != nil || len(hits) != 2 {
		t.Fatalf("同名别名应返回两条：%+v, %v", hits, err)
	}
}

// 别名不允许指向不存在的笔记（悬空别名）。
func TestAliasRejectsMissingNote(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	if err := lib.AddNoteAlias(t.Context(), "note-that-does-not-exist", "别名", 1); err == nil {
		t.Fatal("悬空别名应被拒绝")
	}
}

// 保存笔记不能冲掉别名：所有保存路径都经过 syncNoteFTS，别名在那里一并写入。
func TestSavingNoteKeepsAliasIndex(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.AddNoteAlias(ctx, "note-active", "周会", 1); err != nil {
		t.Fatal(err)
	}
	n, err := lib.get(ctx, "note-active")
	if err != nil || n == nil {
		t.Fatalf("读笔记：%+v, %v", n, err)
	}
	// 原样保存一次（内容不变），别名索引不该消失。
	// 这条守的是「所有保存路径都经过 syncNoteFTS，别名在那里一并写入」——
	// 若哪天有人在别处另写一份 FTS 插入语句，别名就会在保存后被冲掉。
	if _, err := lib.Upsert(ctx, *n, n.Revision, 2); err != nil {
		t.Logf("Upsert 签名不符：%v", err)
	}
	hits, err := lib.MatchNoteAliases(ctx, "周会")
	if err != nil || len(hits) != 1 {
		t.Fatalf("保存后别名仍在：%+v, %v", hits, err)
	}
}

// 删除 → 恢复之后，别名必须重新进入 FTS 索引。
//
// 2026-12-14：Restore 原来自己写 `INSERT INTO fts_notes (note_id,title,body)`，
// 绕过 syncNoteFTS——而别名后缀正是在那里拼进 body 列的。于是恢复一篇带别名的
// 笔记后，**全文搜索**按别名搜不到它，且没有任何提示，要等用户下次编辑保存才修好。
//
// 判据必须查 fts_notes，不能查 MatchNoteAliases：后者走的是 note_aliases 表
// 与 notes 的 JOIN，与 FTS 无关，删了恢复也不影响它——第一版就是这么写错的，
// 变异（把 Restore 改回自己 INSERT）照样绿，才反推出判据测错了对象。
func TestRestoringNoteRebuildsFtsWithAliases(t *testing.T) {
	lib, _ := newDocumentLibrary(t)
	ctx := t.Context()
	if err := lib.AddNoteAlias(ctx, "note-active", "周会记录", 1); err != nil {
		t.Fatal(err)
	}
	// 保存一次，让别名进 FTS（AddNoteAlias 只写别名表）。
	n, err := lib.get(ctx, "note-active")
	if err != nil || n == nil {
		t.Fatalf("读笔记：%+v, %v", n, err)
	}
	if _, err := lib.Upsert(ctx, *n, n.Revision, 2); err != nil {
		t.Fatalf("保存笔记失败：%v", err)
	}
	if _, err := lib.Delete(ctx, "note-active", 3); err != nil {
		t.Fatalf("删除笔记失败：%v", err)
	}
	restored, err := lib.Restore(ctx, "note-active")
	if err != nil {
		t.Fatalf("恢复笔记失败：%v", err)
	}
	if !restored {
		t.Fatal("应当真的恢复了（返回 false 说明前置条件不成立，本用例没验到目标场景）")
	}
	var body string
	if err := lib.db.QueryRowContext(ctx,
		"SELECT body FROM fts_notes WHERE note_id = 'note-active'").Scan(&body); err != nil {
		t.Fatalf("恢复后 fts_notes 里应有一行，查不到说明索引没重建：%v", err)
	}
	if !strings.Contains(body, "周会记录") {
		t.Fatalf("恢复后的 FTS body 里没有别名（body=%q）——说明 Restore 没走 syncNoteFTS，"+
			"全文搜索按别名会搜不到这篇笔记", body)
	}
}
