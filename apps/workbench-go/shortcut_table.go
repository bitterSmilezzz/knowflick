package main

// shortcutTable 是原生菜单动作与快捷键的**单一来源**（P1-3）。
//
// 为什么必须集中：加速器原先散在 menu_service.go 的各个 Add(...) 里，
// 界面上给用户看的提示（「记录（⌘N）」「⌘K」）又是自己写死的另一份。
// 两边不同步时，用户看到菜单写着 ⌘N、按下去没反应，只会觉得应用坏了。
// 实际就发生过：界面工具栏写着「记录（⌘N）」，菜单里却没有 ⌘N 这一项。
//
// 现在菜单**由这张表生成**：menu_service.go 里不允许再出现加速器字面量
// （tools/check_shortcut_parity.py 盯着这一点），标签与加速器只有这一处来源。
type shortcutEntry struct {
	// ID 是表内唯一标识。不能用 Action 当主键：「查找」与「搜索」都发 find 动作，
	// 但加速器不同，混成一条就分不清菜单实际挂的是哪个。
	ID string
	// Action 是发给前端的动作标识（knowflick:menu 的 detail）。
	Action string
	// Label 是菜单上显示的中文文本。
	Label string
	// Accelerator 是 Wails 形式的快捷键（CmdOrCtrl 表示 macOS 的 ⌘）。
	Accelerator string
	// Menu 是它挂在哪个子菜单下。
	Menu string
	// Order 是同一子菜单内的排列顺序（小的在前）。
	Order int
	// Display 是界面上给用户看的写法（⌘N / ⌘K），供一致性校验使用。
	Display string
}

// 子菜单分组名。
const (
	menuApp  = "app"
	menuFile = "file"
	menuEdit = "edit"
	menuView = "view"
)

// shortcutTable 是有序的清单：同一 Menu 内按 Order 排列。
//
// 顺序按 macOS 习惯排：文件菜单里「记录」在最前（它是最高频动作），
// 编辑菜单的「查找…」放在系统标准项之后。
var shortcutTable = []shortcutEntry{
	{ID: "settings", Action: "settings", Label: "设置…", Accelerator: "CmdOrCtrl+,", Menu: menuApp, Order: 10, Display: "⌘,"},
	{ID: "capture", Action: "capture", Label: "记录", Accelerator: "CmdOrCtrl+n", Menu: menuFile, Order: 10, Display: "⌘N"},
	{ID: "import", Action: "import", Label: "导入文件…", Accelerator: "CmdOrCtrl+o", Menu: menuFile, Order: 20, Display: "⌘O"},
	{ID: "export", Action: "export", Label: "导出备份…", Accelerator: "CmdOrCtrl+Shift+e", Menu: menuFile, Order: 30, Display: "⌘⇧E"},
	{ID: "find", Action: "find", Label: "查找…", Accelerator: "CmdOrCtrl+f", Menu: menuEdit, Order: 10, Display: "⌘F"},
	{ID: "search", Action: "find", Label: "搜索…", Accelerator: "CmdOrCtrl+k", Menu: menuView, Order: 10, Display: "⌘K"},
	{ID: "inbox", Action: "inbox", Label: "收件箱", Accelerator: "CmdOrCtrl+1", Menu: menuView, Order: 20, Display: "⌘1"},
	{ID: "library", Action: "library", Label: "全部知识", Accelerator: "CmdOrCtrl+2", Menu: menuView, Order: 30, Display: "⌘2"},
	{ID: "quiz", Action: "quiz", Label: "知识测验", Accelerator: "CmdOrCtrl+3", Menu: menuView, Order: 40, Display: "⌘3"},
	{ID: "toggle-nav", Action: "toggle-nav", Label: "显示/隐藏侧栏", Accelerator: "CmdOrCtrl+Shift+s", Menu: menuView, Order: 50, Display: "⌘⇧S"},
}

// shortcutByID 按 ID 取一条表项。
func shortcutByID(id string) (shortcutEntry, bool) {
	for _, entry := range shortcutTable {
		if entry.ID == id {
			return entry, true
		}
	}
	return shortcutEntry{}, false
}

// shortcutsFor 按子菜单取表项，按 Order 升序。
//
// 排的是插入顺序，所以菜单项的先后完全由表里的 Order 决定——
// 调整菜单顺序不用碰 buildMacMenu。
func shortcutsFor(menu string) []shortcutEntry {
	items := make([]shortcutEntry, 0, 4)
	for _, entry := range shortcutTable {
		if entry.Menu == menu {
			items = append(items, entry)
		}
	}
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].Order < items[j-1].Order; j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	return items
}
