package main

import (
	"os"
	"regexp"
	"testing"
)

// 菜单表里的每一条都必须真的被装进菜单。
//
// 2026-12-13：check_shortcut_parity 只核「Go 表与前端提示表写法一致」，
// 但写法一致不等于真的绑上了菜单。菜单只有一个消费点 addShortcuts(menu, group, emit)，
// 按 group 过滤——如果有人往表里加一条 Menu: menuWindow，却忘了在 buildMacMenu 里
// 调 addShortcuts(windowMenu, menuWindow, emit)，那条快捷键会**静默消失**，
// 而所有现有测试仍会绿。
func TestEveryShortcutGroupIsMounted(t *testing.T) {
	table, err := os.ReadFile("shortcut_table.go")
	if err != nil {
		t.Fatal(err)
	}
	menu, err := os.ReadFile("menu_service.go")
	if err != nil {
		t.Fatal(err)
	}

	// 表里出现过的所有 Menu 常量名。
	// 匹配形如 `Menu: menuFile` 的字段。
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`Menu:\s*(menu[A-Za-z]+|"[a-zA-Z]+")`).FindAllStringSubmatch(string(table), -1) {
		used[m[1]] = true
	}
	if len(used) == 0 {
		t.Fatal("在 shortcut_table.go 里一条 Menu: 都没解析出来——格式变了，先修这条测试")
	}

	// menu_service.go 里 addShortcuts 的第二个实参就是被装载的分组常量。
	mounted := map[string]bool{}
	for _, m := range regexp.MustCompile(`addShortcuts\([^,]+,\s*(menu[A-Za-z]+|"[a-zA-Z]+")`).FindAllStringSubmatch(string(menu), -1) {
		mounted[m[1]] = true
	}
	if len(mounted) == 0 {
		t.Fatal("在 menu_service.go 里一处 addShortcuts 调用都没找到——结构变了")
	}

	for group := range used {
		if !mounted[group] {
			t.Fatalf("shortcut_table.go 里有条目挂在 %s，但 menu_service.go 没有调用 " +
				"addShortcuts(..., %s, ...)——这条快捷键不会出现在菜单里，也没有任何现有测试会红",
				group, group)
		}
	}
}

// 反向：每个被装载的分组，表里都得有内容。
// 反过来漏也同样是静默的——addShortcuts 对空分组不报错。
func TestNoEmptyMountedGroup(t *testing.T) {
	table, err := os.ReadFile("shortcut_table.go")
	if err != nil {
		t.Fatal(err)
	}
	menu, err := os.ReadFile("menu_service.go")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]int{}
	for _, m := range regexp.MustCompile(`Menu:\s*(menu[A-Za-z]+|"[a-zA-Z]+")`).FindAllStringSubmatch(string(table), -1) {
		used[m[1]]++
	}
	for _, m := range regexp.MustCompile(`addShortcuts\([^,]+,\s*(menu[A-Za-z]+|"[a-zA-Z]+")`).FindAllStringSubmatch(string(menu), -1) {
		if used[m[1]] == 0 {
			t.Fatalf("menu_service.go 调了 addShortcuts(..., %s, ...) 装载 %s 分组，" +
				"但 shortcut_table.go 里没有任何条目挂在它下面——这个分组是空的", m[1], m[1])
		}
	}
}
