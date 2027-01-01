/** ActionMenu 的 SSR 断言：触发按钮的 ARIA 状态、菜单常驻但默认 hidden、菜单项齐全。 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { ActionMenu } from "./ActionMenu";

const html = renderToString(createElement(ActionMenu, {
  label: "简报操作",
  menuLabel: "简报操作菜单",
  items: [
    { key: "a", label: "重新分析", onSelect: () => {} },
    { key: "b", label: "存入产物库", onSelect: () => {} },
  ],
}));

describe("ActionMenu", () => {
  it("触发按钮声明 aria-haspopup=menu 且默认 aria-expanded=false", () => {
    expect(html).toContain('aria-haspopup="menu"');
    expect(html).toContain('aria-expanded="false"');
    expect(html).toContain('aria-label="简报操作"');
  });

  it("菜单默认 hidden，但菜单项常驻 DOM（旧测试按文字点按钮的路径不断）", () => {
    expect(html).toMatch(/role="menu"[^>]*hidden/);
    expect(html).toContain("重新分析");
    expect(html).toContain("存入产物库");
    expect(html.match(/role="menuitem"/g)?.length).toBe(2);
  });

  it("支持分组细线、右对齐快捷键、自定义 aria-label 与末尾红色破坏性项", () => {
    const menuHtml = renderToString(createElement(ActionMenu, {
      label: "笔记操作",
      menuLabel: "笔记操作菜单",
      items: [
        { key: "pin", label: "置顶笔记", ariaLabel: "置顶笔记", shortcut: "⌘P", onSelect: () => {} },
        { key: "trash", label: "移入回收站", separatorBefore: true, danger: true, armed: true, onSelect: () => {} },
      ],
    }));
    expect(menuHtml).toContain('role="separator"');
    expect(menuHtml).toContain('class="ws-action-menu-shortcut"');
    expect(menuHtml).toContain("⌘P");
    expect(menuHtml).toContain("ws-danger");
    expect(menuHtml).toContain("ws-armed");
    expect(menuHtml).toContain('aria-label="置顶笔记"');
  });
});
