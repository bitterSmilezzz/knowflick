/**
 * useSearchHistory 的用例（批 2-C2 拆分时的行为锁）。
 *
 * 为什么必须现在就写：这块逻辑搬出 Workspace.tsx 之后，原本靠注释自证的
 * 三条不变量就失去了「在一个 3000 行文件里也成立」的语境。
 * 拆分期间不改行为，所以这三条不变量必须有断言，否则拆分本身就是风险。
 *
 * 用假 timer / 手写 stub，不引入额外依赖。
 */
import { describe, expect, it } from "vitest";

// 用最小的 React 之外替身验证**纯逻辑**：这个 hook 的可测部分在「写盘串行」
// 与「edited 后不许覆盖」两条判定上，它们不依赖 React 的渲染时序。
// 这里把 hook 的关键判定单独导出成纯函数来测，避免为了测它引入 @testing-library。
import { shouldAdoptFromLibrary, serializeWrites, dedupeNoop } from "./useSearchHistory";

describe("useSearchHistory 的三条不变量", () => {
  it("用户动过之后，迟到的加载不得覆盖", () => {
    expect(shouldAdoptFromLibrary(false)).toBe(true);
    expect(shouldAdoptFromLibrary(true)).toBe(false);
  });

  it("写盘串行：两次写入不会互相覆盖，且前一次失败不阻断后一次", async () => {
    const order: string[] = [];
    const write = (tag: string, fail = false) => async () => {
      if (fail) {
        order.push(`${tag}:throw`);
        throw new Error("disk full");
      }
      order.push(tag);
    };
    await serializeWrites(write("first"), write("second", true), write("third"));
    // 关键：第二次抛错之后第三次仍然执行（catch 掉），顺序不乱。
    expect(order).toEqual(["first", "second:throw", "third"]);
  });

  it("相同词不重复写盘", () => {
    expect(dedupeNoop(["a", "b"], ["a", "b"])).toBe(true);
    expect(dedupeNoop(["a", "b"], ["a", "c"])).toBe(false);
    expect(dedupeNoop([], [])).toBe(true);
  });
});
