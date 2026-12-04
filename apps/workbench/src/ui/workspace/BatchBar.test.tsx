import { describe, expect, it } from "vitest";
import { BatchBar } from "./BatchBar";
import { renderToString } from "react-dom/server";
import { cardFromJson } from "../../domain/card";
import { makeMaterial } from "./model";

const material = (id: string) => makeMaterial({ title: id, text: "正文", url: "" });
const card = (id: string) => cardFromJson({ id, headline: id, details: "d" });

const base = {
  batchCategory: null as string | null,
  loading: false,
  busy: false,
  onArchiveSelected: () => {},
  onExportSelected: () => {},
  onRunOnSelectedCards: () => {},
  onSetCategory: () => {},
  onExitBatch: () => {},
};

describe("BatchBar：选择器与「已选 N」文案", () => {
  it("`data-batch-count` 与 `ws-batch-bar` 必须原样渲染（冒烟与样式表盯着）", () => {
    const html = renderToString(BatchBar({ ...base, batchCards: [], batchMaterials: [material("m1")] }));
    expect(html).toContain("ws-batch-bar");
    expect(html).toContain("data-batch-count");
    // aria-label 逐字不变——冒烟按标签找按钮。
    expect(html).toContain('aria-label="批量操作"');
  });

  it("**只有素材时说「N 条素材」**", () => {
    const html = renderToString(BatchBar({ ...base, batchCards: [], batchMaterials: [material("m1"), material("m2")] }));
    expect(html).toContain("已选 2 条素材");
    expect(html).not.toContain("已选 2 张卡片");
  });

  it("**有卡片时说「N 张卡片」**（素材与卡片同时选中时也以卡片为准）", () => {
    // 计数口径反了会让「已选 2 条素材」显示成 2 张卡片，用户以为选了别的对象。
    const html = renderToString(BatchBar({ ...base, batchCards: [card("c1")], batchMaterials: [material("m1")] }));
    expect(html).toContain("已选 1 张卡片");
  });

  it("只有素材时才出现「批量归档素材」按钮（卡片不能归档）", () => {
    const onlyMaterial = renderToString(BatchBar({ ...base, batchCards: [], batchMaterials: [material("m1")] }));
    expect(onlyMaterial).toContain("批量归档素材");
    const onlyCards = renderToString(BatchBar({ ...base, batchCards: [card("c1")], batchMaterials: [] }));
    expect(onlyCards).not.toContain("批量归档素材");
  });
});

describe("BatchBar：统一分类的两种状态", () => {
  it("未进入输入态时只有「设置统一分类」按钮", () => {
    const html = renderToString(BatchBar({ ...base, batchCards: [card("c1")], batchMaterials: [] }));
    expect(html).toContain("设置统一分类");
    expect(html).not.toContain("统一分类名称");
  });

  it("进入输入态后出现输入框与确认、取消", () => {
    const html = renderToString(BatchBar({ ...base, batchCards: [card("c1")], batchMaterials: [], batchCategory: "工作" }));
    expect(html).toContain("统一分类名称");
    expect(html).toContain("确认设置分类");
    expect(html).toContain("取消设置分类");
  });
});
