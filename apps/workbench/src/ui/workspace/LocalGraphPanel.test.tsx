import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { LocalGraphPanel, graphSummary } from "./LocalGraphPanel";

vi.mock("../../shell/store", () => ({
  graphNeighbors: vi.fn(async () => ({
    center: "n1", nodes: [], edges: [], truncated: false, remaining: 0,
  })),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<LocalGraphPanel noteId="n1" />);
}

describe("局部图谱面板", () => {
  it("浏览器体验不渲染（没有图谱存储）", () => {
    expect(render(false)).toBe("");
  });

  it("桌面壳渲染，并写明只查一跳、不全库渲染", () => {
    const html = render(true);
    expect(html).toContain("只显示这一篇的一跳邻居");
    expect(html).toContain("不会为整库画图");
  });

});

describe("图谱摘要文案", () => {
  it.each([
    [{ nodes: [], truncated: false, remaining: 0 }, "没有关联内容"],
    [{ nodes: [{ id: "a", title: "A", kind: "reference" }], truncated: false, remaining: 0 }, "1 个关联"],
    [{ nodes: [{ id: "a", title: "A", kind: "reference" }], truncated: true, remaining: 7 }, "还有 7 个未显示"],
  ])("摘要 %#", (input, want) => {
    expect(graphSummary(input as never)).toContain(want);
  });
});
