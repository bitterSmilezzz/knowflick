/**
 * 界面上的快捷键提示，与原生菜单共用同一份约定（P1-3）。
 *
 * 为什么单独列：菜单的加速器在 Go 侧（`apps/workbench-go/shortcut_table.go`），
 * 界面的提示在这里。两边各写各的就会漂移——实际发生过：界面工具栏写着
 * 「记录（⌘N）」，菜单里却没有 ⌘N 这一项，用户按 ⌘N 找不到对应菜单项。
 *
 * **键名与 Go 侧表的 ID 一一对应**，`tools/check_shortcut_parity.py` 会逐条核对：
 * 这里的每个 mac 写法都必须在 Go 表里以同一个 ID 登记，且写法相同。
 *
 * macOS 用 ⌘，其它平台用 Ctrl；界面按平台取对应写法。
 */

/** macOS 上显示的快捷键写法。必须与 Go 侧 shortcut_table.go 的 Display 逐条相同。 */
export const macShortcutHints = {
  "settings": "⌘,",
  "capture": "⌘N",
  "import": "⌘O",
  "export": "⌘⇧E",
  "find": "⌘F",
  "search": "⌘K",
  "inbox": "⌘1",
  "library": "⌘2",
  "quiz": "⌘3",
  "toggle-nav": "⌘⇧S",
} as const;

/** 非 macOS 平台的写法（Ctrl 取代 ⌘）。 */
export const otherShortcutHints = {
  "settings": "Ctrl+,",
  "capture": "Ctrl+N",
  "import": "Ctrl+O",
  "export": "Ctrl+Shift+E",
  "find": "Ctrl+F",
  "search": "Ctrl+K",
  "inbox": "Ctrl+1",
  "library": "Ctrl+2",
  "quiz": "Ctrl+3",
  "toggle-nav": "Ctrl+Shift+S",
} as const;

export type ShortcutId = keyof typeof macShortcutHints;

/** 当前平台是不是 mac 系（⌘ 键）。 */
export function isMacPlatform(platform: string): boolean {
  return /Mac|iPhone|iPad/.test(platform);
}

/**
 * 取某个动作在当前平台上的提示写法。
 *
 * platform 传 navigator.platform：iPad 上 Safari 会报 "MacIntel"，
 * 但原生应用不会，这里仍按同样的判定处理 iPad。
 */
export function shortcutHint(id: ShortcutId, platform: string): string {
  return isMacPlatform(platform) ? macShortcutHints[id] : otherShortcutHints[id];
}
