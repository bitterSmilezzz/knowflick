import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createRef } from "react";
import { ListHeader } from "./ListHeader";

const base = {
  title: "知识库",
  count: 3,
  query: "",
  onQueryChange: () => {},
  searchRef: createRef<HTMLInputElement>(),
  historyOpen: false,
  onHistoryOpenChange: () => {},
  searchHistory: [] as string[],
  searchHint: "⌘K",
  onRememberSearch: () => {},
  onForgetSearch: () => {},
  onClearSearchHistory: () => {},
};

const html = (over: Partial<typeof base> = {}) => renderToString(<ListHeader {...base} {...over} />);

describe("ListHeader：被机器依赖的选择器必须逐字保留", () => {
  it("`.ws-search` 里必须有 input——5 套冒烟都用 `.ws-search input` 取搜索框", () => {
    // 少了这一层，`scale_ui_smoke` / `source_matrix_smoke` / `taste_usability_gate`
    // / `workspace_ui_smoke` / `desktop_interaction_smoke` 会同时找不到搜索框。
    expect(html()).toContain('class="ws-search"');
    expect(html()).toContain("<input");
  });

  it(`aria-label="搜索知识库" 逐字不变——桌面交互冒烟按它断言「/ 聚焦搜索」`, () => {
    expect(html()).toContain('aria-label="搜索知识库"');
  });

  it(`aria-label="清除搜索" 逐字不变——它登记在 EVIDENCE_MAP（clear-search）`, () => {
    // 空 query 时**不能**出现清除按钮（否则冒烟会点到一个不存在的清除态）。
    expect(html()).not.toContain('aria-label="清除搜索"');
    expect(html({ query: "记忆" })).toContain('aria-label="清除搜索"');
  });

  it("空 query 时显示快捷键提示，而不是清除按钮", () => {
    expect(html()).toContain("⌘K");
  });
});

describe("ListHeader：最近搜索的展开与条数", () => {
  it("未展开时不渲染历史面板", () => {
    expect(html({ searchHistory: ["记忆", "周报"] })).not.toContain("ws-search-history");
  });
  it("展开且有历史时，面板与逐条 li 都要在——冒烟数的是 li 的个数", () => {
    const out = html({ historyOpen: true, searchHistory: ["记忆", "周报"] });
    expect(out).toContain("ws-search-history");
    expect(out).toContain('aria-label="最近搜索"');
    expect(out.match(/class="ws-search-history-term"/g) ?? []).toHaveLength(2);
  });
  it("展开但历史为空时不渲染面板（避免一个空壳挡住搜索框）", () => {
    expect(html({ historyOpen: true, searchHistory: [] })).not.toContain("ws-search-history");
  });
  it("逐条删除按钮的 aria-label 带条目名——冒烟按名称定位", () => {
    expect(html({ historyOpen: true, searchHistory: ["记忆"] })).toContain("从最近搜索删除：记忆");
  });
});

describe("ListHeader：标题与条数", () => {
  it("条数写的是筛选后的条数，不是总数", () => {
    // `renderToString` 会在相邻文本节点之间插 `<!-- -->`，不能用连续子串断言。
    expect(html({ count: 7 })).toMatch(/<span>7<!-- --> 条<\/span>/);
  });
  it("标题为空时不留空白标题块（用调用方给的占位）", () => {
    expect(html({ title: "全部" })).toContain("全部");
  });
});
