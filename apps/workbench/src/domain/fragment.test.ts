import { describe, expect, it } from "vitest";
import { validateCaptureFragmentInput, fragmentKindLabel } from "./fragment";

describe("碎片表单校验", () => {
  it("链接类型必须有来源地址", () => {
    expect(validateCaptureFragmentInput({ kind: "link", sourceUrl: "", intent: "", noteTitle: "" }))
      .toBe("链接碎片需要填写来源地址");
    expect(validateCaptureFragmentInput({ kind: "link", sourceUrl: "https://example.com/a", intent: "", noteTitle: "" }))
      .toBeNull();
  });

  it("只接受 http/https 来源地址", () => {
    expect(validateCaptureFragmentInput({ kind: "link", sourceUrl: "javascript:alert(1)", intent: "", noteTitle: "" }))
      .toBe("来源地址只支持 http/https");
    expect(validateCaptureFragmentInput({ kind: "idea", sourceUrl: "ftp://example.com", intent: "", noteTitle: "" }))
      .toBe("来源地址只支持 http/https");
  });

  it("无链接的灵感允许保存", () => {
    expect(validateCaptureFragmentInput({ kind: "idea", sourceUrl: "", intent: "灵光一闪", noteTitle: "" }))
      .toBeNull();
  });

  it("类型有中文标签", () => {
    expect(fragmentKindLabel("link")).toBe("链接");
    expect(fragmentKindLabel("av_timestamp")).toBe("音视频时间点");
  });
});
