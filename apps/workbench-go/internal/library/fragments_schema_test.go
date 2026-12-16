package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/fragments"
)

func TestLibrarySchemaIncludesFragments(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()

	insertNote := func(id string, deleted int) {
		t.Helper()
		if _, err := lib.db.ExecContext(ctx,
			"INSERT INTO notes (id,title,body_md,current_revision,created_at,updated_at,is_deleted) VALUES (?,?,?,?,?,?,?)",
			id, "标题", "正文", 1, 1000, 1000, deleted); err != nil {
			t.Fatalf("插入笔记失败：%v", err)
		}
	}
	insertNote("n1", 0)
	insertNote("n2", 1)

	frag, err := fragments.Create(ctx, lib.db, fragments.CreateInput{
		NoteID:    "n1",
		Kind:      fragments.KindLink,
		SourceURL: "https://Example.com/a#frag",
		Site:      "Example",
		Author:    "作者",
		Intent:    "参考这个风格",
	}, 2000)
	if err != nil {
		t.Fatalf("创建碎片失败：%v", err)
	}
	if frag.Status != fragments.StatusInbox || frag.NormalizedURL != "https://example.com/a" {
		t.Fatalf("碎片字段不符：%+v", frag)
	}
	if frag.CapturedAt != 2000 || frag.CreatedAt != 2000 || frag.UpdatedAt != 2000 {
		t.Fatalf("时间戳不符：%+v", frag)
	}

	got, err := fragments.Get(ctx, lib.db, "n1")
	if err != nil || got == nil || got.Intent != "参考这个风格" {
		t.Fatalf("读取碎片失败：%+v %v", got, err)
	}
	listed, err := fragments.List(ctx, lib.db, fragments.Filter{Status: fragments.StatusInbox, Limit: 10})
	if err != nil || len(listed) != 1 || listed[0].NoteID != "n1" {
		t.Fatalf("列表不符：%+v %v", listed, err)
	}
	found, err := fragments.FindBySourceURL(ctx, lib.db, "https://example.com/a", 5)
	if err != nil || len(found) != 1 || found[0].NoteID != "n1" {
		t.Fatalf("按 URL 查重不符：%+v %v", found, err)
	}

	active := fragments.StatusActive
	intent := " 做成工具类前端 "
	updated, err := fragments.UpdateMeta(ctx, lib.db, "n1", fragments.MetaPatch{Status: &active, Intent: &intent}, 3000)
	if err != nil {
		t.Fatalf("更新碎片失败：%v", err)
	}
	if updated.Status != fragments.StatusActive || updated.Intent != "做成工具类前端" || updated.Author != "作者" || updated.UpdatedAt != 3000 {
		t.Fatalf("更新结果不符：%+v", updated)
	}
	if empty, err := fragments.List(ctx, lib.db, fragments.Filter{Status: fragments.StatusInbox}); err != nil || len(empty) != 0 {
		t.Fatalf("按状态筛选应为空：%+v %v", empty, err)
	}

	if _, err := fragments.Create(ctx, lib.db, fragments.CreateInput{
		NoteID: "n2", Kind: fragments.KindIdea, Intent: "回收站笔记不能有碎片",
	}, 4000); err == nil {
		t.Fatal("回收站中的笔记不应允许创建碎片")
	}
	if _, err := fragments.Create(ctx, lib.db, fragments.CreateInput{
		NoteID: "n1", Kind: fragments.KindIdea,
	}, 4000); err == nil {
		t.Fatal("同一笔记不应重复创建碎片")
	}
	if _, err := fragments.Create(ctx, lib.db, fragments.CreateInput{
		NoteID: "n1", Kind: fragments.Kind("unknown"),
	}, 4000); err == nil {
		t.Fatal("未知碎片类型应被拒绝")
	}
	if _, err := fragments.Create(ctx, lib.db, fragments.CreateInput{
		NoteID: "n1", Kind: fragments.KindLink, SourceURL: "javascript:alert(1)",
	}, 4000); err == nil {
		t.Fatal("非 http/https 来源地址应被拒绝")
	}

	if _, err := lib.db.ExecContext(ctx, "DELETE FROM notes WHERE id = ?", "n1"); err != nil {
		t.Fatalf("删除笔记失败：%v", err)
	}
	if gone, err := fragments.Get(ctx, lib.db, "n1"); err != nil || gone != nil {
		t.Fatalf("笔记删除后碎片应级联删除：%+v %v", gone, err)
	}
}
