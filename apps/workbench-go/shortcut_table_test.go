package main

import "testing"

// 快捷键表是菜单与界面提示的共同来源（P1-3）。
// 这里守住表本身的规矩；表与前端提示的逐条一致性由 tools/check_shortcut_parity.py 守。
func TestShortcutTableIsConsistent(t *testing.T) {
	if len(shortcutTable) == 0 {
		t.Fatal("快捷键表是空的")
	}
	seenIDs := map[string]bool{}
	seenAccels := map[string]string{}
	seenOrders := map[string]map[int]bool{}
	for _, entry := range shortcutTable {
		if entry.ID == "" || entry.Action == "" || entry.Label == "" || entry.Accelerator == "" || entry.Display == "" {
			t.Fatalf("表项有字段没填: %+v", entry)
		}
		if seenIDs[entry.ID] {
			t.Fatalf("ID 重复: %s", entry.ID)
		}
		seenIDs[entry.ID] = true
		if previous, ok := seenAccels[entry.Accelerator]; ok {
			t.Fatalf("加速器 %s 重复（%s 与 %s）", entry.Accelerator, previous, entry.ID)
		}
		seenAccels[entry.Accelerator] = entry.ID
		if seenOrders[entry.Menu] == nil {
			seenOrders[entry.Menu] = map[int]bool{}
		}
		if seenOrders[entry.Menu][entry.Order] {
			t.Fatalf("子菜单 %s 里 Order %d 重复", entry.Menu, entry.Order)
		}
		seenOrders[entry.Menu][entry.Order] = true
	}
}

// 界面上写着的「记录（⌘N）」必须真有对应的菜单项——
// 这正是原先漂移掉的那一处（菜单里没有 ⌘N）。
func TestShortcutTableHasCaptureWithCommandN(t *testing.T) {
	entry, ok := shortcutByID("capture")
	if !ok {
		t.Fatal("快捷键表里没有 capture")
	}
	if entry.Accelerator != "CmdOrCtrl+n" {
		t.Fatalf("capture 的加速器 = %q，期望 CmdOrCtrl+n", entry.Accelerator)
	}
	if entry.Display != "⌘N" {
		t.Fatalf("capture 的显示写法 = %q，期望 ⌘N", entry.Display)
	}
}

// 表里每一条都要真的进菜单：shortcutsFor 按子菜单取，按 Order 升序。
func TestShortcutsForReturnsOrderedEntries(t *testing.T) {
	wantCounts := map[string]int{}
	for _, entry := range shortcutTable {
		wantCounts[entry.Menu]++
	}
	for group, wantCount := range wantCounts {
		items := shortcutsFor(group)
		if len(items) != wantCount {
			t.Fatalf("子菜单 %s 取到 %d 条，表里有 %d 条：%+v", group, len(items), wantCount, items)
		}
		seen := make(map[string]bool, len(items))
		for i, item := range items {
			if seen[item.ID] {
				t.Fatalf("子菜单 %s 的表项重复：%s", group, item.ID)
			}
			seen[item.ID] = true
			if i > 0 && item.Order < items[i-1].Order {
				t.Fatalf("子菜单 %s 的表项没有按 Order 排好: %+v", group, items)
			}
		}
	}
	if items := shortcutsFor("不存在的菜单"); len(items) != 0 {
		t.Fatalf("不存在的菜单应返回空表，实际为 %+v", items)
	}
}
