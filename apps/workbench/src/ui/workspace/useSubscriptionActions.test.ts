/**
 * 订阅操作三条判定的行为锁（批 2-C2 第三步）。
 *
 * 为什么不测 hook 本身：本仓前端单测跑在 environment: node，没有 React 渲染环境
 * （也未引入 @testing-library/react）。所以把判定抽成纯函数，在这里钉住。
 */
import { describe, expect, it } from "vitest";
import { needsSecondConfirm, shouldPersistToggle, shouldRejectAdd } from "./useSubscriptionActions";

describe("订阅操作的三条约定", () => {
  it("浏览器体验下添加必须拒绝：没有 SQLite 就没有持久化", () => {
    expect(shouldRejectAdd(false)).toBe(true);
    expect(shouldRejectAdd(true)).toBe(false);
  });

  it("浏览器体验下开关只改内存，不假装已持久化", () => {
    expect(shouldPersistToggle(false)).toBe(false);
    expect(shouldPersistToggle(true)).toBe(true);
  });

  it("删除不再二次确认：确认由订阅页的删除按钮负责", () => {
    // 这条钉住「别在 hook 里再加一次确认」——加了会让用户点两遍。
    expect(needsSecondConfirm()).toBe(false);
  });
});
