import { describe, expect, it } from "vitest";
import { androidImportMessage } from "./androidImportMessage";

describe("安卓导入回执", () => {
  it("五类计数分别报，不混成一句成功", () => {
    const text = androidImportMessage({ Created: 2, Updated: 1, Current: 3, SkippedLocalNewer: 1, SkippedDivergent: 2, Failed: null });
    expect(text).toContain("新增 2");
    expect(text).toContain("已在本地 3");
    expect(text).toContain("跳过（本地更新）1");
    expect(text).toContain("跳过（有分歧）2");
  });

  it("有失败时必须露出来，且带原因", () => {
    const text = androidImportMessage({ Created: 1, Updated: 0, Current: 0, SkippedLocalNewer: 0, SkippedDivergent: 0, Failed: [{ ID: "n1", Error: "当前笔记与历史修订不一致" }] });
    expect(text).toContain("失败 1 篇");
    expect(text).toContain("当前笔记与历史修订不一致");
  });

  it("失败很多时只列前三条并标总数，不刷屏", () => {
    const many = Array.from({ length: 6 }, (_, i) => ({ ID: "n" + i, Error: "坏" }));
    const text = androidImportMessage({ Created: 0, Updated: 0, Current: 0, SkippedLocalNewer: 0, SkippedDivergent: 0, Failed: many });
    expect(text).toContain("失败 6 篇");
    expect(text).toContain("n0");
    expect(text).not.toContain("n5");
  });
});
