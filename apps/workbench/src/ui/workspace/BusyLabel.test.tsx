/** BusyLabel 的断言：两态文案都在 DOM 里（宽度才锁得住），且隐藏方对读屏不可见。 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { BusyLabel } from "./BusyLabel";

const render = (busy: boolean) =>
  renderToString(createElement(BusyLabel, { busy, idle: "保存设置", busyText: "正在保存…" }));

describe("BusyLabel 宽度锁定", () => {
  it("空闲与忙碌文案都在 DOM 里（隐藏方仍占宽）", () => {
    const html = render(false);
    expect(html).toContain("保存设置");
    expect(html).toContain("正在保存…");
  });

  it("空闲时忙碌文案 aria-hidden，忙碌时空闲文案 aria-hidden", () => {
    expect(render(false)).toMatch(/aria-hidden="true"[^>]*>正在保存…/);
    expect(render(true)).toMatch(/aria-hidden="true"[^>]*>保存设置/);
  });
});
