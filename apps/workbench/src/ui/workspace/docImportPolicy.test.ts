import { describe, expect, it } from "vitest";
import { assertDocExtractorEnabled, DOC_EXTRACTOR_DISABLED_MESSAGE, planDocImport } from "./docImportPolicy";

describe("assertDocExtractorEnabled：模块开关", () => {
  it("**关闭时必须拒绝**，且给出下一步", () => {
    // 这不是「把按钮藏起来」：执行层要真的拒绝，否则开关没生效。
    expect(() => assertDocExtractorEnabled(false)).toThrow(DOC_EXTRACTOR_DISABLED_MESSAGE);
    // 文案要指路（设置 → 模块管理 + 具体的模块名），否则用户不知道去哪开。
    expect(DOC_EXTRACTOR_DISABLED_MESSAGE).toContain("设置 → 模块管理");
    expect(DOC_EXTRACTOR_DISABLED_MESSAGE).toContain("本地文档大纲与切片解析器");
  });

  it("开启时放行", () => {
    expect(() => assertDocExtractorEnabled(true)).not.toThrow();
  });
});

describe("planDocImport：走哪条写入路径", () => {
  it("桌面端 + PDF/DOCX/PPTX → retained（保留原件并分段）", () => {
    // **不写成循环内 expect**：数组被清空时循环不执行、用例会静默通过。
    const names = ["a.pdf", "b.docx", "c.pptx"];
    const notRetained = names.filter((name) => planDocImport({ name, inShell: true }).kind !== "retained");
    expect(notRetained).toEqual([]);
    expect(names).toHaveLength(3);
  });

  it("浏览器端即使 PDF 也只建素材行（没有可写库目录，声称保留是假承诺）", () => {
    expect(planDocImport({ name: "a.pdf", inShell: false }).kind).toBe("material-only");
  });

  it("Markdown/TXT/JSON 一律不保留原件（正文本身就是全部内容）", () => {
    const names = ["a.md", "b.txt", "c.json"];
    const retained = names.filter((name) => planDocImport({ name, inShell: true }).kind !== "material-only");
    expect(retained).toEqual([]);
    expect(names).toHaveLength(3);
  });
});
