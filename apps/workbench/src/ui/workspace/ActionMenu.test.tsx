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
});
