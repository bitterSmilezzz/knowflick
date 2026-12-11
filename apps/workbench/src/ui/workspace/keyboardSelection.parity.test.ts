import { describe, expect, it } from "vitest";
import { moveCursor, shiftSelection } from "./keyboardSelection";

/**
 * 对拍：把 Workspace 里**原来那段内联逻辑逐字抄写**成基准实现，
 * 用随机输入比对新旧结果。
 *
 * 为什么需要它：抽纯函数时最怕「看起来一样、边界不一样」——
 * 而这段区间会直接喂给会写库的批量操作。只写几个手挑用例不足以证明等价。
 */
function legacyIndex(current: number, down: boolean, length: number): number {
  return Math.max(0, Math.min(length - 1, current + (down ? 1 : -1)));
}

function legacyShift(
  ids: readonly string[],
  index: number,
  previous: ReadonlySet<string>,
  selectedId: string | null | undefined,
): Set<string> {
  const anchorId = [...(previous.size ? previous : [])][0] ?? selectedId;
  const anchor = Math.max(0, ids.findIndex((it) => it === anchorId));
  const from = Math.min(anchor, index);
  const to = Math.max(anchor, index);
  return new Set(ids.slice(from, to + 1));
}

// 固定种子式伪随机，保证可复现（不用 Math.random，避免偶发不可重现）。
function makeRng(seed: number): () => number {
  let s = seed;
  return () => {
    s = (s * 1103515245 + 12345) & 0x7fffffff;
    return s / 0x7fffffff;
  };
}

describe("重构等价性对拍", () => {
  it("moveCursor 与旧实现的 3000 组随机输入完全一致", () => {
    const rng = makeRng(42);
    // 先把随机输入**物化成数组**再遍历：这样循环外能做长度断言，
    // 零轮执行不会静默通过（docs 守卫专门盯这一条，第一版就被它抓到）。
    const cases = Array.from({ length: 3000 }, () => ({
      length: Math.floor(rng() * 12),
      current: Math.floor(rng() * 14) - 1,
      down: rng() < 0.5,
    }));
    expect(cases.length).toBe(3000);
    for (const c of cases) {
      // 旧实现在 length=0 时会算出 -1；新实现返回 0。
      // 这是**有意的差异**：空列表没有可移动的光标，0 比 -1 安全。
      if (c.length === 0) {
        expect(moveCursor(c.current, c.down, c.length)).toBe(0);
        continue;
      }
      expect(moveCursor(c.current, c.down, c.length)).toBe(legacyIndex(c.current, c.down, c.length));
    }
  });

  it("shiftSelection 与旧实现的 2000 组随机输入完全一致", () => {
    const rng = makeRng(7);
    const cases = Array.from({ length: 2000 }, () => {
      const len = Math.floor(rng() * 8);
      const ids = Array.from({ length: len }, (_, k) => `id-${k}`);
      const index = len === 0 ? 0 : Math.floor(rng() * len);
      const prevSize = Math.floor(rng() * 3);
      const previous = new Set(ids.slice(0, prevSize));
      const selectedId = len > 0 && rng() < 0.7 ? ids[Math.floor(rng() * len)] : null;
      return { ids, index, previous, selectedId };
    });
    expect(cases.length).toBe(2000);
    for (const c of cases) {
      expect(shiftSelection(c)).toEqual(legacyShift(c.ids, c.index, c.previous, c.selectedId));
    }
  });
  it("空列表时新旧都是空集合（不是全选）", () => {
    expect(shiftSelection({ ids: [], index: 0, previous: new Set(), selectedId: "x" })).toEqual(new Set());
    expect(legacyShift([], 0, new Set(), "x")).toEqual(new Set());
  });
});