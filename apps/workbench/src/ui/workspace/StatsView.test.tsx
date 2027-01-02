import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { StatsView } from "./StatsView";

describe("统计视图", () => {
  it("渲染带单色图标与真实占比条的 6 项指标，不除以零", () => {
    const html = renderToStaticMarkup(
      <StatsView
        stats={{
          totalCards: 4,
          totalMaterials: 6,
          inboxMaterials: 3,
          favoriteCards: 1,
          seenCards: 2,
          dueCards: 1,
        }}
      />,
    );
    expect(html).toContain('data-page="stats"');
    expect(html).toContain('data-stat="cards"');
    expect(html).toContain('data-stat="materials"');
    expect(html).toContain('data-stat="inbox"');
    expect(html).toContain('data-stat="favorites"');
    expect(html).toContain('data-stat="seen"');
    expect(html).toContain('data-stat="due"');
    expect(html).toContain("40%");
    expect(html).toContain("60%");
    expect(html).toContain("50%");
    expect(html).toContain("25%");
    expect(html).toContain("ws-stat-bar");
    expect(html).toContain("共 10 项内容");
    expect(html).toContain("4 张知识卡 · 6 条素材");
  });

  it("空库时不展示百分比也不出现 NaN", () => {
    const html = renderToStaticMarkup(<StatsView stats={null} />);
    expect(html).toContain("共 0 项内容");
    expect(html).not.toContain("NaN");
    expect(html).not.toContain("ws-stat-share");
  });
});
