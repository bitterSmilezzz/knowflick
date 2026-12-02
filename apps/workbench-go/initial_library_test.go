package main

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/library"
)

// P1-1：本应用自己建的默认库首启直接可写，用户不必再点一次「启用编辑」；
// 外部库仍保持只读——ADR-0009 的边界不能因为省一步点击就被打破。
//
// 两个方向都要断言：只验「可写」会漏掉「顺手把别人的库也写成可写」，
// 所以这里还各写一次笔记，确认权限真的生效而不是只有个布尔值。
func TestOpenInitialLibraryWritableOnlyForOwnLibrary(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "store", "knowflick.db")
	created, err := library.Create(ctx, path)
	if err != nil {
		t.Fatalf("建库: %v", err)
	}
	if err := created.Close(); err != nil {
		t.Fatalf("关闭新建的库: %v", err)
	}

	own := &PreviewService{initialPath: path, initialWritable: true}
	t.Cleanup(func() { _ = own.ServiceShutdown() })
	view, err := own.OpenInitialLibrary(ctx)
	if err != nil {
		t.Fatalf("打开本应用的默认库: %v", err)
	}
	if !view.Writable {
		t.Fatal("本应用的默认库应以可写打开，否则用户还得点一次「启用编辑」")
	}
	if _, err := own.SaveNote(ctx, view.Generation, library.Note{ID: "own-1", Title: "标题", Body: "正文"}, 0); err != nil {
		t.Fatalf("可写库应能保存笔记: %v", err)
	}

	external := &PreviewService{initialPath: path, initialWritable: false}
	t.Cleanup(func() { _ = external.ServiceShutdown() })
	extView, err := external.OpenInitialLibrary(ctx)
	if err != nil {
		t.Fatalf("打开外部库: %v", err)
	}
	if extView.Writable {
		t.Fatal("外部库必须保持只读")
	}
	if _, err := external.SaveNote(ctx, extView.Generation, library.Note{ID: "ext-1", Title: "标题", Body: "正文"}, 0); err == nil {
		t.Fatal("只读库不应允许保存")
	}
}
