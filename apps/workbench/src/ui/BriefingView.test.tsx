import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { KnowledgeCard } from "../domain/card";
import { BriefingView } from "./BriefingView";

const card = (id: string, createdAt: number, category: string): KnowledgeCard =>
  ({
    id,
    headline: `卡片 ${id}`,
    summary: "摘要",
    details: "正文",
    category,
    tags: [],
    links: [],
    source: "imported",
    createdAt,
    editedAt: null,
    seenAt: null,
    swiped: null,
    isFavorite: false,
    favoritedAt: null,
    reviewCount: 0,
    masteryLevel: 0,
    lastReviewedAt: null,
    repetition: 0,
    intervalDays: 0,
    easeFactor: 2.5,
    stability: 0,
    difficulty: 0,
  }) as unknown as KnowledgeCard;

describe("认知简报视图", () => {
  it("渲染带单色图标的指标条与占比，不造假趋势", () => {
    const now = Date.now();
    const html = renderToStaticMarkup(
      <BriefingView
        cards={[
          card("c1", now - 60_000, "架构"),
          card("c2", now - 20 * 86_400_000, "数据库"),
        ]}
        onOpenCard={() => {}}
        loadArtifacts={async () => []}
        saveArtifact={async () => {}}
      />,
    );
    expect(html).toContain("每周认知复盘");
    expect(html).toContain("已沉淀知识卡");
    expect(html).toContain("近期新增卡片");
    expect(html).toContain("覆盖分类数");
    expect(html).toContain("50%");
    expect(html).toContain("复制 Markdown");
    expect(html).toContain("kpi-label-wrap");
  });

  it("空库时不展示百分比也不出现 NaN", () => {
    const html = renderToStaticMarkup(
      <BriefingView
        cards={[]}
        onOpenCard={() => {}}
        loadArtifacts={async () => []}
        saveArtifact={async () => {}}
      />,
    );
    expect(html).not.toContain("NaN");
    expect(html).not.toContain("kpi-share");
  });
});
