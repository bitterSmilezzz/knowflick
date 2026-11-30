import { describe, expect, it } from "vitest";
import { autoEnqueueFailure, shouldAutoEnqueueOCR } from "./ocrQueue";

describe("图片导入后的识别入队判定（P1-1 入口 1）", () => {
  it.each([
    { inShell: true, mediaPath: "media/image/a.png", ocrEnabled: true, want: true, why: "桌面、有附件、模块开" },
    { inShell: true, mediaPath: "media/image/a.png", ocrEnabled: false, want: false, why: "模块关闭时不入队" },
    { inShell: false, mediaPath: "media/image/a.png", ocrEnabled: true, want: false, why: "浏览器体验没有识别存储" },
    { inShell: true, mediaPath: null, ocrEnabled: true, want: false, why: "没有附件文件（内嵌 data URL）" },
    { inShell: true, mediaPath: "", ocrEnabled: true, want: false, why: "空路径不能入队" },
    { inShell: true, mediaPath: undefined, ocrEnabled: true, want: false, why: "缺路径" },
  ])("$why → $want", ({ inShell, mediaPath, ocrEnabled, want }) => {
    expect(shouldAutoEnqueueOCR({ inShell, mediaPath, ocrEnabled })).toBe(want);
  });

  it("入队失败只给日志文案，不抛给导入流程", () => {
    expect(autoEnqueueFailure("截图.png", "库只读")).toContain("截图.png");
    expect(autoEnqueueFailure("截图.png", "库只读")).toContain("库只读");
  });
});
