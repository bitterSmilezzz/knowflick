import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { AttachmentIndexPanel } from "./AttachmentIndexPanel";

// 这里只验浏览器体验这一支：没有桌面壳时不该假装能重建，而要说明原因。
// 桌面端的重建流程（读原件、重新解析、逐份回写）只能在真机验证：
// node 环境没有宿主读文件，浏览器体验不走这条路径。
describe("文档索引面板", () => {
  it("浏览器体验下说明为什么不能重建，且不给可点的重建按钮", () => {
    const html = renderToStaticMarkup(<AttachmentIndexPanel dir="/tmp/library" />);
    expect(html).toContain("文档索引");
    expect(html).toContain("只在桌面客户端保存");
    expect(html).not.toContain("rebuild-attachment-index");
  });
});
