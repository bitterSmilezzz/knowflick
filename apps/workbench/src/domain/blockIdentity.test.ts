import { describe, expect, it } from "vitest";
import {
  blockFingerprint,
  blockReferenceUri,
  sliceBlocks,
  sliceByCodepoints,
  TARGET_CHUNK_CHARS,
} from "./blockIdentity";
import { parseReferenceUri } from "./noteReference";

describe("块切分与 Go chunker.go 对齐", () => {
  it("标题强制断开，合并小段时不跨标题", () => {
    const body = "# 甲\n\n第一段。\n\n## 乙\n\n第二段。";
    const blocks = sliceBlocks(body);
    // 第二块带一个前导换行——这是 Go 的真实行为（bufferStart 落在空行处，
    // 且 flush 只 TrimRight 不 TrimLeft）。TS 必须与之逐字一致，否则 hash 不同。
    expect(blocks.map((b) => b.content)).toEqual(["# 甲\n\n第一段。", "\n## 乙\n\n第二段。"]);
    expect(blocks.map((b) => b.content.trim())).toEqual(["# 甲\n\n第一段。", "## 乙\n\n第二段。"]);
  });

  it("短段落合并进同一块（低于 900 字符）", () => {
    const body = "第一段。\n\n第二段。\n\n第三段。";
    const blocks = sliceBlocks(body);
    expect(blocks).toHaveLength(1);
    expect(blocks[0].content).toContain("第一段。");
    expect(blocks[0].content).toContain("第三段。");
  });

  it("空正文返回空数组", () => {
    expect(sliceBlocks("")).toEqual([]);
    expect(sliceBlocks("   \n  ")).toEqual([]);
  });

  it("超过硬限的单段按 900 码点硬切，相邻块不重叠", () => {
    const para = "字".repeat(TARGET_CHUNK_CHARS * 2 + 100);
    const blocks = sliceBlocks(para);
    expect(blocks.length).toBe(3);
    expect(blocks[0].content.length).toBe(TARGET_CHUNK_CHARS);
    expect(blocks[2].content.length).toBe(100);
    let joined = "";
    for (const b of blocks) joined += para.slice(b.charStart, b.charEnd);
    expect(joined).toBe(para);
  });

  it("char_start/char_end 按码点计，取原文要经 sliceByCodepoints（emoji 不错位）", () => {
    const body = "🙋表情段落。\n\n第二段。";
    const blocks = sliceBlocks(body);
    expect(blocks).toHaveLength(1);
    // 直接用 body.slice 是 UTF-16 索引，含 emoji 时会截断；必须走码点换算。
    expect(sliceByCodepoints(body, blocks[0].charStart, blocks[0].charEnd)).toBe(body);
    expect(sliceByCodepoints(body, blocks[0].charStart, blocks[0].charEnd)).toContain("第二段。");
  });
});

describe("块指纹", () => {
  it("改一个字必变 hash", () => {
    const a = blockFingerprint("结论：采用分阶段上线");
    const b = blockFingerprint("结论：采用分阶段上线。");
    expect(a).not.toBe(b);
  });

  it("纯空白变化不改 hash（渲染等价）", () => {
    // 只在**已有空白处**做变化：连续空格压成一个、首尾空白去掉。
    const a = blockFingerprint("结论 采用 分阶段上线");
    const b = blockFingerprint("  结论    采用   分阶段上线  ");
    expect(a).toBe(b);
  });

  it("CRLF 与 LF 等价", () => {
    expect(blockFingerprint("行一\r\n行二")).toBe(blockFingerprint("行一\n行二"));
  });

  it("指纹稳定：同一文本两次计算一致", () => {
    expect(blockFingerprint("稳定文本")).toBe(blockFingerprint("稳定文本"));
  });
});

describe("块引用 URI", () => {
  it("bfp 与整篇 fp 并存且可解析", () => {
    const uri = blockReferenceUri("n1", "abc123");
    expect(uri).toBe("knowflick://note/n1?bfp=abc123");
    const parsed = parseReferenceUri(uri);
    expect(parsed?.id).toBe("n1");
  });
});
