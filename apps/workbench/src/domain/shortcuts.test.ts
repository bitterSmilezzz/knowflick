import { describe, expect, it } from "vitest";

import { isMacPlatform, macShortcutHints, otherShortcutHints, shortcutHint } from "./shortcuts";

describe("快捷键提示", () => {
  it("mac 上用 ⌘，其它平台用 Ctrl", () => {
    expect(shortcutHint("capture", "MacIntel")).toBe("⌘N");
    expect(shortcutHint("capture", "Win32")).toBe("Ctrl+N");
    expect(isMacPlatform("MacIntel")).toBe(true);
    expect(isMacPlatform("Win32")).toBe(false);
  });

  it("两个平台的键名完全一致", () => {
    // 用键名集合比对，不写循环断言：空集合时循环会直接通过，那是伪证据。
    expect(Object.keys(otherShortcutHints).sort()).toEqual(Object.keys(macShortcutHints).sort());
  });

  it("界面显示出来的快捷键都有文案", () => {
    // 直接断言这两个具体项，不走循环——界面上真的显示的就是「记录」与搜索框里的提示。
    expect(macShortcutHints.capture).toBe("⌘N");
    expect(otherShortcutHints.capture).toBe("Ctrl+N");
    expect(macShortcutHints.search).toBe("⌘K");
    expect(otherShortcutHints.search).toBe("Ctrl+K");
  });
});
