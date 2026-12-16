import { describe, expect, it } from "vitest";
import { computeVirtualWindow } from "./virtualList";

describe("虚拟列表窗口计算", () => {
  it("首屏包含 overscan 缓冲区", () => {
    const win = computeVirtualWindow(100, 50, 0, 200, 2);
    expect(win.start).toBe(0);
    expect(win.end).toBe(6);
    expect(win.visibleCount).toBe(6);
    expect(win.topPadding).toBe(0);
    expect(win.bottomPadding).toBe((100 - 6) * 50);
  });

  it("滚动后窗口平移并封顶", () => {
    const mid = computeVirtualWindow(100, 50, 1000, 200, 2);
    expect(mid.start).toBe(18);
    expect(mid.end).toBe(26);
    expect(mid.topPadding).toBe(18 * 50);
    expect(mid.bottomPadding).toBe((100 - 26) * 50);
    const bottom = computeVirtualWindow(100, 50, 100000, 200, 2);
    expect(bottom.end).toBe(100);
    expect(bottom.bottomPadding).toBe(0);
    expect(bottom.start).toBeLessThan(100);
  });

  it("空列表与异常输入有界", () => {
    expect(computeVirtualWindow(0, 50, 0, 200)).toEqual({ start: 0, end: 0, topPadding: 0, bottomPadding: 0, visibleCount: 0 });
    const bad = computeVirtualWindow(-5, 0, -10, 0, -3);
    expect(bad.start).toBe(0);
    expect(bad.end).toBe(0);
    expect(bad.topPadding).toBe(0);
    expect(bad.bottomPadding).toBe(0);
    const nan = computeVirtualWindow(10, 40, Number.NaN, Number.NaN, 1);
    expect(nan.start).toBe(0);
    expect(nan.end).toBe(9);
  });
});
