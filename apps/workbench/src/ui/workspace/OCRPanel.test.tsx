import { describe, expect, it } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { OCRPanel } from "./OCRPanel";

// 这里只验浏览器体验这一支：没有桌面壳就没有引擎，也不该给出可点的识别按钮。
// 桌面端的识别与纠错只能在真机验证（node 环境没有宿主进程）。
describe("附件文字识别面板", () => {
  it("浏览器体验下不渲染可点的识别入口", () => {
    const html = renderToStaticMarkup(<OCRPanel ownerKind="material" ownerID="m1" attachments={["media/image/a.png"]} />);
    expect(html).toBe("");
  });
});
