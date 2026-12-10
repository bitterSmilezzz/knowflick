import { describe, expect, it } from "vitest";
import { fitPaneWidths, loadPaneWidths, paneLimits, paneResizeCeiling } from "./paneLayout";

describe("workspace split layout", () => {
  it("preserves room for reading when both panes request their maximum width", () => {
    const fit = fitPaneWidths({ nav: 360, list: 480 }, 1040, true);
    expect(fit.nav + fit.list).toBeLessThanOrEqual(680);
    expect(fit.list).toBeGreaterThanOrEqual(240);
    expect(fitPaneWidths({ nav: 360, list: 480 }, 900, false)).toEqual({ nav: 360, list: 480 });
  });
  it("restores requested widths when a larger window can accommodate them", () => {
    expect(fitPaneWidths({ nav: 300, list: 420 }, 1440, true)).toEqual({ nav: 300, list: 420 });
  });
  it("recovers from invalid or unavailable stored preferences", () => {
    expect(loadPaneWidths({ getItem: () => "NaN" })).toEqual({ nav: 200, list: 320 });
    expect(loadPaneWidths({ getItem: () => { throw new Error("unavailable"); } })).toEqual({ nav: 200, list: 320 });
  });

  it("拖动上限不低于自身下限（窗口极窄时宁可挤阅读区，也不能把窗格压到不可用）", () => {
    expect(paneResizeCeiling("nav", 300, 320)).toBe(paneLimits.navMin);
    expect(paneResizeCeiling("list", 200, 0)).toBe(paneLimits.listMin);
  });

  it("拖动上限把另一个窗格的**下限**算进预算（这是原先缺的那条）", () => {
    // 1440 宽、列表 240（下限）：侧栏最多只能到 1440-360-240=840 → 受 navMax 360 约束。
    expect(paneResizeCeiling("nav", 1440, 240)).toBe(paneLimits.navMax);
    // 1040 宽、列表 320：预算 1040-360-320=360 → 正好 navMax。
    expect(paneResizeCeiling("nav", 1040, 320)).toBe(paneLimits.navMax);
    // 1000 宽、列表 480（超过预算）：侧栏预算 1000-360-480=160，低于下限 160 → 恰为 navMin。
    // 旧实现同样得 160，但它没把「列表最多也只剩 240」这层约束讲清楚，随后 fit 会把列表拉回，
    // 于是拖动中看到的宽度与松手后不一致。
    expect(paneResizeCeiling("nav", 1000, 480)).toBe(paneLimits.navMin);
  });

  it("另一个窗格隐藏时它不占预算（这正是旧实现的缺陷）", () => {
    // 700 宽、列表**隐藏**：侧栏预算 700-360=340，可以拖到 340。
    // 旧实现照样扣掉 widths.list（默认 320）→ 只剩 20，被夹到 navMin 160。
    // 也就是说：窗口变窄、列表已隐藏，侧栏却拖不动——这条用例就是钉这个差值的。
    expect(paneResizeCeiling("nav", 700, 320, false)).toBe(340);
    expect(paneResizeCeiling("nav", 700, 320, true)).toBe(paneLimits.navMin);
    // 列表隐藏一侧同理：侧栏隐藏时列表可用 700-360=340。
    expect(paneResizeCeiling("list", 700, 200, false)).toBe(340);
    expect(paneResizeCeiling("list", 700, 200, true)).toBe(240);
    // 宽窗口下两种情形都能到上限，差值被 navMax/listMax 吃掉。
    expect(paneResizeCeiling("nav", 1440, 320, false)).toBe(paneLimits.navMax);
    expect(paneResizeCeiling("list", 1440, 200, false)).toBe(paneLimits.listMax);
  });

  it("拖到上限后再 fit，宽度不该被再改一次（拖动值与松手后一致）", () => {
    // 逐条写死，不用循环：循环体里的断言在空数组时会直接通过（门禁的
    // check_doc_consistency 会点出来）。这四个断点覆盖了「窄到刚够」与「宽到上限被吃住」两种情况。
    const fitted1000 = fitPaneWidths({ nav: paneResizeCeiling("nav", 1000, 320), list: 320 }, 1000, true);
    expect(fitted1000).toEqual({ nav: paneResizeCeiling("nav", 1000, 320), list: 320 });
    const fitted1040 = fitPaneWidths({ nav: paneResizeCeiling("nav", 1040, 320), list: 320 }, 1040, true);
    expect(fitted1040).toEqual({ nav: paneResizeCeiling("nav", 1040, 320), list: 320 });
    const fitted1200 = fitPaneWidths({ nav: paneResizeCeiling("nav", 1200, 320), list: 320 }, 1200, true);
    expect(fitted1200).toEqual({ nav: paneResizeCeiling("nav", 1200, 320), list: 320 });
    const fitted1440 = fitPaneWidths({ nav: paneResizeCeiling("nav", 1440, 320), list: 320 }, 1440, true);
    expect(fitted1440).toEqual({ nav: paneResizeCeiling("nav", 1440, 320), list: 320 });
  });
});
