package library

import (
	"context"
	"path/filepath"
	"testing"

	"knowflick.local/workbench-go/internal/fragments"
)

func TestListAndSetFragmentStatus(t *testing.T) {
	ctx := context.Background()
	lib, err := Create(ctx, filepath.Join(t.TempDir(), "knowflick.db"))
	if err != nil {
		t.Fatalf("建库失败：%v", err)
	}
	defer func() { _ = lib.Close() }()
	queue, err := lib.NewQueue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.CaptureFragment(ctx, queue, CaptureFragmentInput{
		NoteID: "frag-a", NoteTitle: "碎片A", Kind: "link", SourceURL: "https://example.com/a", Intent: "稍后读",
	}, 1000); err != nil {
		t.Fatalf("捕获碎片失败：%v", err)
	}
	if _, err := lib.CaptureFragment(ctx, queue, CaptureFragmentInput{
		NoteID: "frag-b", NoteTitle: "碎片B", Kind: "idea", Intent: "灵感",
	}, 1100); err != nil {
		t.Fatalf("捕获碎片失败：%v", err)
	}
	all, err := lib.ListFragments(ctx, fragments.Filter{Limit: 10})
	if err != nil || len(all) != 2 {
		t.Fatalf("列表不符：%+v err=%v", all, err)
	}
	links, err := lib.ListFragments(ctx, fragments.Filter{Kind: fragments.KindLink})
	if err != nil || len(links) != 1 || links[0].NoteID != "frag-a" {
		t.Fatalf("按类型过滤不符：%+v err=%v", links, err)
	}
	updated, err := lib.SetFragmentStatus(ctx, "frag-a", string(fragments.StatusArchived), 2000)
	if err != nil || updated.Status != fragments.StatusArchived {
		t.Fatalf("更新状态失败：%+v err=%v", updated, err)
	}
	archived, err := lib.ListFragments(ctx, fragments.Filter{Status: fragments.StatusArchived})
	if err != nil || len(archived) != 1 || archived[0].NoteID != "frag-a" {
		t.Fatalf("按状态过滤不符：%+v err=%v", archived, err)
	}
	for name, run := range map[string]func() error{
		"空笔记":  func() error { _, err := lib.SetFragmentStatus(ctx, " ", "active", 1); return err },
		"非法状态": func() error { _, err := lib.SetFragmentStatus(ctx, "frag-a", "bogus", 1); return err },
		"不存在":  func() error { _, err := lib.SetFragmentStatus(ctx, "missing", "active", 1); return err },
	} {
		if err := run(); err == nil {
			t.Fatalf("%s 应报错", name)
		}
	}
}
