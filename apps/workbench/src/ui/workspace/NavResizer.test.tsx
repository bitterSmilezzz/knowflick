/**
 * NavResizer 的键盘步进（批 2-C2 第九步）。
 *
 * 只测纯函数：本仓前端单测跑在 environment: node，没有测试库；
 * 而这块真正会出错的是「哪个键加、哪个键减、不认识的键怎么办」。
 */
import { describe, expect, it } from "vitest";
import { RESIZE_STEP, resizeStepForKey } from "./NavResizer";

describe("侧栏宽度调整条的键盘步进", () => {
  it("右方向键加宽、左方向键收窄（方向反了用户会觉得方向感错乱）", () => {
    expect(resizeStepForKey("ArrowRight")).toBe(RESIZE_STEP);
    expect(resizeStepForKey("ArrowLeft")).toBe(-RESIZE_STEP);
  });

  it("不认识的键返回 null，调用方据此放行，不 preventDefault", () => {
    // 这条是关键：如果返回 0 或「原样返回宽度」，调用方会照样 preventDefault，
    // 把 Tab / Enter 这类正常按键吃掉——键盘用户就 Tab 不出这一格了。
    // 逐条断言而不是循环：循环里的断言在空数组时会「直接通过」，
    // 而列表一旦被改空就变成什么都没检查——仓库的文档守卫会拦这种写法。
    expect(resizeStepForKey("Tab")).toBeNull();
    expect(resizeStepForKey("Enter")).toBeNull();
    expect(resizeStepForKey("ArrowUp")).toBeNull();
    expect(resizeStepForKey("a")).toBeNull();
    expect(resizeStepForKey("")).toBeNull();
  });
});
