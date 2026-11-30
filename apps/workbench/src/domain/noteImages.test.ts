import { describe, expect, it } from "vitest";
import { noteImagePaths } from "./noteImages";

describe("笔记正文里的可识别图片", () => {
  it.each([
    { why: "单张库内图片", body: "![图](media/image/a.png)", want: ["media/image/a.png"] },
    { why: "外链不算", body: "![外](https://x/y.png)", want: [] },
    { why: "越界路径不算", body: "![坏](../../../etc/passwd)", want: [] },
    { why: "录音不算图片", body: "![声](media/audio/a.webm)", want: [] },
    { why: "同一张图多次引用只算一次", body: "![a](media/image/a.png)\n![再](media/image/a.png)", want: ["media/image/a.png"] },
    { why: "多张按出现顺序", body: "![b](media/image/b.png)\n![a](media/image/a.png)", want: ["media/image/b.png", "media/image/a.png"] },
  ])("$why", ({ body, want }) => {
    expect(noteImagePaths(body)).toEqual(want);
  });
});
