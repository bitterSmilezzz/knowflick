import { describe, expect, it } from "vitest";
import fixture from "./__fixtures__/chunk-fixture.json";
import { sliceBlocks, sliceByCodepoints } from "./blockIdentity";

/**
 * 块切分的跨端对拍：TS `sliceBlocks` 必须与 Go `ChunkMarkdown` 逐字一致。
 *
 * 夹具由 `TestExportChunkFixture`（KF_CHUNK_FIXTURE）从 Go 导出，两端共用同一份。
 * 为什么必须对拍：块引用在前端算 hash、块索引在 Go 建——口径不一致时，
 * 引用会指向库里不存在的块，而且**不会报错**，只会悄悄指到别处。
 */
interface GoChunk {
  Index: number;
  Content: string;
  CharStart: number;
  CharEnd: number;
}
interface GoCase {
  body: string;
  chunks: GoChunk[];
}

const cases = fixture as GoCase[];

describe("块切分与 Go chunker.go 逐字对拍", () => {
  it("夹具非空（防止对拍形同虚设）", () => {
    expect(cases.length).toBeGreaterThan(0);
    expect(cases.some((c) => c.chunks.length > 0)).toBe(true);
  });

  for (const [i, item] of cases.entries()) {
    it(`第 ${i} 例：块数、内容、偏移全部一致（body=${JSON.stringify(item.body).slice(0, 24)}）`, () => {
      const ts = sliceBlocks(item.body);
      expect(ts.length).toBe(item.chunks.length);
      for (const [j, want] of item.chunks.entries()) {
        const got = ts[j];
        expect(got.index, `第 ${j} 块 index`).toBe(want.Index);
        expect(got.content, `第 ${j} 块 content`).toBe(want.Content);
        expect(got.charStart, `第 ${j} 块 charStart`).toBe(want.CharStart);
        expect(got.charEnd, `第 ${j} 块 charEnd`).toBe(want.CharEnd);
      }
    });
  }

  it("偏移回原文必须复原整篇（含 emoji）", () => {
    for (const item of cases) {
      const ts = sliceBlocks(item.body);
      if (!ts.length) continue;
      const joined = ts.map((b) => sliceByCodepoints(item.body, b.charStart, b.charEnd)).join("");
      // Go 的块之间可能有前导空白差，但拼起来应覆盖原文所有非空白内容
      expect(joined.replace(/\s+/g, "")).toBe(item.body.replace(/\s+/g, ""));
    }
  });
});
