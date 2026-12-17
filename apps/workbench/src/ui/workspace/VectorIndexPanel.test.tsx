import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { VectorIndexPanel } from "./VectorIndexPanel";

// 这里只验浏览器体验这一支：没有桌面壳时说明原因，不给一个点不动的重建按钮。
// 桌面端的重建流程（取分块、批量嵌入、回写）只能在真机验证。
describe("笔记语义索引面板", () => {
  it("浏览器体验下说明为什么不能重建，且不给可点的重建按钮", () => {
    const html = renderToStaticMarkup(
      <VectorIndexPanel dir="/tmp/library" providerId="deepseek" baseURL="https://api.deepseek.com" apiKey="" />,
    );
    expect(html).toContain("笔记语义索引");
    expect(html).toContain("只在桌面客户端可用");
    expect(html).not.toContain("rebuild-vector-index");
  });
});
