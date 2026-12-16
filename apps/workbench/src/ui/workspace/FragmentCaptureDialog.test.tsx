import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { FragmentCaptureDialog } from "./FragmentCaptureDialog";

describe("碎片捕获弹层", () => {
  const html = renderToString(createElement(FragmentCaptureDialog, {
    onClose: () => {},
    onSave: async () => {},
  }));

  it("给出类型、来源、保存意图与标题字段", () => {
    expect(html).toContain("保存碎片");
    expect(html).toContain("类型");
    expect(html).toContain("来源链接");
    expect(html).toContain("保存意图");
    expect(html).toContain("标题");
    expect(html).toContain("保存碎片");
  });

  it("类型选项覆盖链接/选段/截图/灵感等碎片类型", () => {
    expect(html).toContain("链接");
    expect(html).toContain("选段");
    expect(html).toContain("截图");
    expect(html).toContain("灵感");
    expect(html).toContain("音视频时间点");
  });
});
