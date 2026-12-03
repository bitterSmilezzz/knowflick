/**
 * NavRow 的两条约定（批 2-C2 第七步）。
 *
 * 这两条以前只写在注释里，而「散在 22 份重复的 JSX 里、靠人记得」正是
 * 它们容易漂移的原因。用 renderToString 直接断言渲染结果。
 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { NavRow, type NavRowProps } from "./NavRow";

const base: NavRowProps = {
  icon: "inbox",
  label: "收件箱",
  onClick: () => {},
};

const render = (over: Partial<NavRowProps> = {}) =>
  renderToString(createElement(NavRow, { ...base, ...over }));

describe("NavRow 的两条约定", () => {
  it("aria-current 只在当前页那一行出现", () => {
    expect(render({ current: true })).toContain('aria-current="page"');
    expect(render({ current: false })).not.toContain('aria-current="page"');
    // 不传 current 也不能默认成当前页——那会让读屏同时听到多个「当前」。
    expect(render()).not.toContain('aria-current="page"');
  });

  it("计数为 0 时不渲染徽标（侧栏上出现一个 0 只会让人以为出了空集）", () => {
    expect(render({ count: 0 })).not.toContain("ws-count");
    expect(render({ count: 3 })).toContain("ws-count");
    // 完全不传 count 的行（如「导入文件」）也不该冒出徽标。
    expect(render()).not.toContain("ws-count");
  });

  it("必须保留 ws-nav-row 类名：侧栏滚动定位靠它选中当前行", () => {
    // Workspace.tsx 的 useEffect 用 querySelector('.ws-nav-row[aria-current="page"]')
    // 把当前行滚进视野；改成别的类名会让「小窗口下测验仍可见」的保证静默失效。
    expect(render({ current: true })).toContain("ws-nav-row");
  });

  it("disabled 必须透传：长操作期间不能重复触发导入", () => {
    // 收紧：必须是真的 disabled 属性（React 渲染成 disabled=""），
    // 不能用「包含 disabled 这几个字母」——`data-disabled-ignored` 之类也能骗过它，
    // 本轮就因此出现过一次假绿。
    expect(render({ action: true, disabled: true })).toMatch(/disabled=""/);
    expect(render({ action: true, disabled: false })).not.toMatch(/disabled=""/);
  });

  it("ellipsis 时渲染省略号三件套，不传时不含 text-overflow", () => {
    const withEllipsis = render({ ellipsis: true });
    expect(withEllipsis).toContain("text-overflow:ellipsis");
    expect(withEllipsis).toContain("overflow:hidden");
    expect(withEllipsis).toContain("white-space:nowrap");
    // 不传时不能默认加上——那会把一级入口的长标题也截断。
    expect(render()).not.toContain("text-overflow");
  });

  it("iconSize 落到 SVG 的 width/height 上，且 undefined 与不传等价", () => {
    expect(render({ iconSize: 14 })).toMatch(/width="14"/);
    expect(render({ iconSize: 14 })).toMatch(/height="14"/);
    // Icon.tsx 的默认是 16；这条钉住「传 undefined 不会让 22 行图标静默变形」。
    expect(render()).toMatch(/width="16"/);
    expect(render({ iconSize: undefined })).toMatch(/width="16"/);
  });
});
