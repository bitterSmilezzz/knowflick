import { describe, expect, it } from "vitest";
import {
  assertImportable,
  BROWSER_IMAGE_LIMIT_BYTES,
  documentFallback,
  emlDedupeKey,
  FILE_LIMIT_BYTES,
  IMAGE_LIMIT_BYTES,
  imageDedupeKey,
  isEmlFile,
  isImageFile,
  isJsonFile,
  retainedFileKey,
  shouldRetainOriginal,
} from "./importPolicy";

const MB = 1024 * 1024;

describe("assertImportable：大小上限与格式判定", () => {
  it("超过 32 MB 一律拒绝，且**先说大小**而不是先说格式", () => {
    // 顺序有意义：一个 40 MB 的 .xyz 应当提示「超过 32 MB」——
    // 用户改了格式还是传不上去，说格式等于把人引到死路。
    expect(() => assertImportable("a.xyz", FILE_LIMIT_BYTES + 1, { inShell: true })).toThrow("超过 32 MB");
  });

  it("图片有单独的 16 MB 上限，且比整包上限更早给出更具体的原因", () => {
    expect(() => assertImportable("a.png", 17 * MB, { inShell: true })).toThrow("图片超过 16 MB 上限");
    // 恰好 16 MB 是允许的（边界不该被顺手排除）。
    expect(() => assertImportable("a.png", IMAGE_LIMIT_BYTES, { inShell: true })).not.toThrow();
  });

  it("浏览器体验里图片限 1 MB，并说明该改用桌面客户端", () => {
    // 整库只有一个 localStorage key（约 6 MB），一张大图会把配额吃满、
    // 之后连编辑都存不进去——所以要提前拦，而不是等写坏。
    expect(() => assertImportable("a.png", 2 * MB, { inShell: false })).toThrow("请改用桌面客户端");
    expect(() => assertImportable("a.png", BROWSER_IMAGE_LIMIT_BYTES, { inShell: false })).not.toThrow();
    // 桌面端不受 1 MB 限制（那边存原图）。
    expect(() => assertImportable("a.png", 2 * MB, { inShell: true })).not.toThrow();
  });

  it("不支持的格式要说清支持哪些", () => {
    expect(() => assertImportable("a.xyz", 100, { inShell: true })).toThrow("暂不支持这种格式");
    expect(() => assertImportable("a.xyz", 100, { inShell: true })).toThrow("Markdown");
  });

  it("EML 不走「支持的文档格式」那条判定（它有独立分支）", () => {
    // 若把 eml 交给格式白名单，邮件分支就永远进不去。
    expect(() => assertImportable("mail.eml", 100, { inShell: true })).not.toThrow();
    expect(isEmlFile("mail.eml")).toBe(true);
  });

  it("常见文档格式都放行", () => {
    // **不要写成 for 循环里逐个 expect**：数组一旦被清空，循环不执行、用例静默通过。
    // 这里先用 filter 收集「被拒的」，再用单个 expect 比对完整清单——
    // 清单被改空或漏掉一种格式，都会红。
    const names = ["a.md", "a.markdown", "a.txt", "a.json", "a.docx", "a.pptx", "a.pdf"];
    const rejected = names.filter((name) => {
      try {
        assertImportable(name, 100, { inShell: true });
        return false;
      } catch {
        return true;
      }
    });
    expect(rejected).toEqual([]);
    expect(names).toHaveLength(7);
  });
});

describe("去重键：形状决定「什么算同一份」", () => {
  it("图片按「文件名 + 字节数」判重", () => {
    // 只比文本指纹会把不同的截图当成同一张。
    expect(imageDedupeKey("截图.png", 123)).toBe("image:截图.png:123");
    expect(imageDedupeKey("截图.png", 124)).not.toBe(imageDedupeKey("截图.png", 123));
  });

  it("邮件优先用 messageId，缺失时退回文件名", () => {
    expect(emlDedupeKey("<id@x>", "mail.eml", 100)).toBe("eml:<id@x>:100");
    expect(emlDedupeKey("", "mail.eml", 100)).toBe("eml:mail.eml:100");
  });
});

describe("保留原件与解析失败兜底", () => {
  it("只有桌面端 + PDF/DOCX/PPTX 才保留原件", () => {
    // 浏览器没有可写的库目录，声称保留是假承诺。
    expect(shouldRetainOriginal("a.pdf", true)).toBe(true);
    expect(shouldRetainOriginal("a.docx", true)).toBe(true);
    expect(shouldRetainOriginal("a.pdf", false)).toBe(false);
    // Markdown 不保留原件（正文本身就是全部内容）。
    expect(shouldRetainOriginal("a.md", true)).toBe(false);
  });

  it("保留原件的键含文件名与内容哈希", () => {
    expect(retainedFileKey("a.pdf", "abc123")).toBe("document:a.pdf:abc123");
    // 同名不同内容必须是两个键，否则第二份会被当成重复跳过。
    expect(retainedFileKey("a.pdf", "abc123")).not.toBe(retainedFileKey("a.pdf", "def456"));
  });

  it("解析失败的兜底只留文件名、正文留空、**不编造分段**", () => {
    // 编造分段会让检索命中一个不存在的位置。
    const fb = documentFallback("报告.pdf");
    expect(fb.title).toBe("报告");
    expect(fb.markdown).toBe("");
    expect(fb.indexSegments).toBeUndefined();
  });
});

describe("分支判定与导入主体同源", () => {
  it("图片 / 邮件 / JSON 各自只命中自己的分支", () => {
    expect(isImageFile("a.PNG")).toBe(true);
    expect(isImageFile("a.pdf")).toBe(false);
    expect(isJsonFile("a.json")).toBe(true);
    expect(isJsonFile("a.eml")).toBe(false);
    expect(isEmlFile("a.EML")).toBe(true);
  });
});
