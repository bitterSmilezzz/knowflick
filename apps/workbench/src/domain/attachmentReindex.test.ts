import { describe, expect, it } from "vitest";
import { documentNameOf, rebuildAttachmentIndex, type ReindexIo, type ReindexTarget } from "./attachmentReindex";

const target = (materialId: string, title: string, relativePath: string): ReindexTarget => ({ materialId, title, relativePath });

function io(overrides: Partial<ReindexIo> = {}): ReindexIo {
  return {
    readBytes: async () => new Uint8Array([1, 2, 3]),
    parse: async () => ({ segments: [{ kind: "slide", index: 1, label: "第 1 张幻灯片", text: "正文" }] }),
    replace: async () => 1,
    ...overrides,
  };
}

describe("文档索引重建", () => {
  it("逐份重建并报告成功份数", async () => {
    const replaced: Array<[string, unknown[]]> = [];
    const result = await rebuildAttachmentIndex(
      [target("m1", "甲", "media/document/a.pptx"), target("m2", "乙", "media/document/b.docx")],
      io({ replace: async (id, segments) => { replaced.push([id, segments]); return segments.length; } }),
    );
    expect(result).toEqual({ finished: 2, failed: [], cancelled: false });
    expect(replaced.map(([id]) => id)).toEqual(["m1", "m2"]);
  });

  it("一份失败不影响其余，并如实列出失败原因", async () => {
    const result = await rebuildAttachmentIndex(
      [target("m1", "坏件", "media/document/bad.pptx"), target("m2", "好件", "media/document/ok.docx")],
      io({
        readBytes: async (path) => {
          if (path.includes("bad")) throw new Error("附件不存在或无法读取");
          return new Uint8Array([9]);
        },
      }),
    );
    expect(result.finished).toBe(1);
    expect(result.failed).toEqual([{ title: "坏件", reason: "附件不存在或无法读取" }]);
  });

  it("取消后不再处理剩余文档，已完成的不回滚", async () => {
    let done = 0;
    const result = await rebuildAttachmentIndex(
      [target("m1", "甲", "media/document/a.pdf"), target("m2", "乙", "media/document/b.pdf"), target("m3", "丙", "media/document/c.pdf")],
      io({ replace: async () => { done++; return 1; } }),
      { isCancelled: () => done >= 1 },
    );
    expect(result).toMatchObject({ finished: 1, cancelled: true });
    expect(done).toBe(1);
  });

  it("空分段也照常落库：扫描件没有文字层不代表失败", async () => {
    const replaced: unknown[][] = [];
    const result = await rebuildAttachmentIndex(
      [target("m1", "扫描件", "media/document/scan.pdf")],
      io({ parse: async () => ({ segments: [] }), replace: async (_id, segments) => { replaced.push(segments); return 0; } }),
    );
    expect(result).toEqual({ finished: 1, failed: [], cancelled: false });
    expect(replaced).toEqual([[]]);
  });

  it("文件名取自相对路径，取不到才退回标题", async () => {
    expect(documentNameOf(target("m1", "标题", "media/document/季度复盘.pptx"))).toBe("季度复盘.pptx");
    expect(documentNameOf(target("m2", "标题二", "media/document/无扩展名"))).toBe("标题二");
  });

  it("进度按已处理份数回调，失败也计数", async () => {
    const seen: string[] = [];
    await rebuildAttachmentIndex(
      [target("m1", "甲", "media/document/a.pdf"), target("m2", "乙", "media/document/b.pdf")],
      io({ readBytes: async (path) => { if (path.includes("a.pdf")) throw new Error("读不到"); return new Uint8Array([1]); } }),
      { onProgress: (done, total) => seen.push(`${done}/${total}`) },
    );
    expect(seen).toEqual(["1/2", "2/2"]);
  });
});
