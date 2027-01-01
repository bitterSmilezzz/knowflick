import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { ListFilterBar, LIST_SOURCE_TABS } from "./ListFilterBar";
import type { KnowledgeBase } from "../../domain/note";

const kb = (id: string, name: string): KnowledgeBase => ({
  id, name, createdAt: 0, updatedAt: 0,
} as KnowledgeBase);

const base = {
  source: "all",
  onSourceChange: () => {},
  kbScope: "",
  onKbScopeChange: () => {},
  knowledgeBases: [] as KnowledgeBase[],
};

const html = (over: Partial<typeof base> = {}) => renderToString(<ListFilterBar {...base} {...over} />);

describe("ListFilterBar：被冒烟依赖的选择器与文案", () => {
  it("`.ws-filter-tabs` 里的页签必须是 button——默认收起在「筛选」叠层内（hidden）", () => {
    const out = html();
    expect(out).toContain('aria-label="筛选"');
    expect(out).toContain('aria-expanded="false"');
    expect(out).toMatch(/class="ws-filter-popover"[^>]*hidden/);
    expect(out).toContain('class="ws-filter-tabs"');
    // 1 个筛选触发按钮 + 5 个类型页签 = 6 个按钮（无激活条件时无「重置」）。
    expect((out.match(/<button/g) ?? [])).toHaveLength(6);
  });

  it("启用条件时显示计数徽标与重置按钮", () => {
    const out = html({ source: "note", kbScope: "kb-a", knowledgeBases: [kb("kb-a", "甲")] });
    expect(out).toContain('aria-label="已启用 2 项筛选"');
    expect(out).toContain(">重置</button>");
  });

  it("页签可见文案逐字不变——冒烟按 textContent 精确匹配", () => {
    // 冒烟里写着 textContent.trim() === "笔记" / "订阅" / "知识卡"，改一个字就找不到。
    // **这里必须写死字面量，不能从 LIST_SOURCE_TABS 取**——同源取值时改常量会让断言
    // 跟着改，退化验证跑不红（本步实测踩过）。
    const EXPECTED = ["全部", "素材", "知识卡", "笔记", "订阅"];
    const out = html();
    const missing = EXPECTED.filter((l) => !out.includes(`>${l}</button>`));
    expect(missing).toEqual([]);
    // 顺带锁住顺序：冒烟按下标或文本取页签，顺序变了会点错。
    expect(EXPECTED).toHaveLength(5);
    expect(LIST_SOURCE_TABS.map(([, l]) => l)).toEqual(EXPECTED);
  });

  it("选中态用 aria-pressed，不是 class", () => {
    expect(html({ source: "note" })).toContain('aria-pressed="true"');
    expect((html({ source: "note" }).match(/aria-pressed="false"/g) ?? [])).toHaveLength(4);
  });

  it('`select[aria-label="按知识库筛选"]` 逐字不变', () => {
    expect(html({ knowledgeBases: [kb("kb-a", "甲")] })).toContain('aria-label="按知识库筛选"');
  });
});

describe("ListFilterBar：知识库下拉的出现条件", () => {
  it("**没有知识库时整块不出现**（避免一个只有「全部」的空下拉）", () => {
    expect(html({ knowledgeBases: [] })).not.toContain("按知识库筛选");
  });

  it("有知识库时出现，且选项数 = 1（全部）+ 知识库数", () => {
    const out = html({ knowledgeBases: [kb("kb-a", "甲"), kb("kb-b", "乙")] });
    expect(out).toContain("按知识库筛选");
    expect((out.match(/<option/g) ?? [])).toHaveLength(3);
  });

  it("「全部」选项的值必须是空串——它就是「不按知识库筛选」", () => {
    const out = html({ knowledgeBases: [kb("kb-a", "甲")] });
    // `renderToString` 会给选中项补 `selected=""`，所以不能断言整段字面量；
    // 只锁「第一个选项值为空串」这一点——它就是「不按知识库筛选」。
    expect(out).toMatch(/<option value=""[^>]*>全部<\/option>/);
  });
});

describe("ListFilterBar：右侧标记", () => {
  it("「最近更新」始终在（它是排序说明，不是筛选）", () => {
    expect(html()).toContain("最近更新");
  });
});
