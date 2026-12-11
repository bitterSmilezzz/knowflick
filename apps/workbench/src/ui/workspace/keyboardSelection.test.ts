import { describe, expect, it } from "vitest";
import { moveCursor, rangeEnds, shiftSelection } from "./keyboardSelection";

describe("键盘方向键导航", () => {
  it("下/上各移动一步", () => {
    expect(moveCursor(2, true, 5)).toBe(3);
    expect(moveCursor(2, false, 5)).toBe(1);
  });

  it("到顶到底时夹在范围内，不越界", () => {
    expect(moveCursor(0, false, 5)).toBe(0);
    expect(moveCursor(4, true, 5)).toBe(4);
  });

  it("空列表恒为 0", () => {
    expect(moveCursor(3, true, 0)).toBe(0);
  });
});

describe("Shift 范围多选", () => {
  const ids = ["a", "b", "c", "d", "e"];

  it("锚点在上、光标在下：取闭区间", () => {
    expect(rangeEnds(1, 3)).toEqual({ from: 1, to: 3 });
    expect(shiftSelection({ ids, index: 3, previous: new Set(["b"]), selectedId: "b" }))
      .toEqual(new Set(["b", "c", "d"]));
  });

  it("锚点在下、光标在上：反方向同样取闭区间", () => {
    expect(shiftSelection({ ids, index: 1, previous: new Set(["d"]), selectedId: "d" }))
      .toEqual(new Set(["b", "c", "d"]));
  });

  it("没有已有选择时以当前选中项为锚点", () => {
    expect(shiftSelection({ ids, index: 3, previous: new Set(), selectedId: "c" }))
      .toEqual(new Set(["c", "d"]));
  });

  it("锚点与当前项同一行时只选这一行", () => {
    expect(shiftSelection({ ids, index: 2, previous: new Set(["c"]), selectedId: "c" }))
      .toEqual(new Set(["c"]));
  });

  it("没有锚点时从列表开头算起（与旧实现一致；实际很少触发）", () => {
    // 旧代码 `Math.max(0, findIndex(...))`：找不到 → -1 → 夹成 0，
    // 于是一次 Shift+方向键会选中 0..index 整段。
    // 但 Workspace 的 selected 会回退到 filtered[0]，锚点几乎总有值，
    // 真正会走到的只剩「已有选择的第一个 id 被筛掉/删除」。
    // 所以这里钉住**现有行为**即可，不为它改语义（改动会变更批量操作的作用集合）。
    expect(shiftSelection({ ids, index: 3, previous: new Set(), selectedId: null }))
      .toEqual(new Set(["a", "b", "c", "d"]));
  });

  it("空列表返回空集合", () => {
    expect(shiftSelection({ ids: [], index: 0, previous: new Set(), selectedId: "a" })).toEqual(new Set());
  });

  it("锚点已不在列表里时从开头算起（与 Workspace 的 Math.max(0, …) 同一行为）", () => {
    // 这是原实现的行为，不是修复目标：写清楚是为了避免以后被误读。
    expect(shiftSelection({ ids, index: 2, previous: new Set(["已删除"]), selectedId: "已删除" }))
      .toEqual(new Set(["a", "b", "c"]));
  });
});