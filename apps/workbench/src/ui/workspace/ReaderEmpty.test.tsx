/**
 * ReaderEmpty 的三条分支断言（批 2-C2 第十二步）。
 *
 * 为什么必须有：这块是首次打开应用时唯一看得见的内容，而三条分支的文案与入口
 * 各被**真实冒烟**按选择器断言着——
 *   · `tools/workspace_ui_smoke.mjs:619` 断言 `[data-action="clear-search"]` 存在且文案含「搜索」「标签」；
 *   · `:112` 断言 `[data-workspace-pane]` 恰好 3 个；
 *   · `taste_usability_gate.mjs:298` 与 `desktop_interaction_smoke.mjs:91` 按
 *     `[data-workspace-pane="inspector"]` 定位阅读区（含「Enter 聚焦阅读区」那条）。
 * 这三处一旦被改掉名字，覆盖会**静默失效**——所以这里把两个选择器也钉住。
 */
import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createElement } from "react";
import { ReaderEmpty, type ReaderEmptyProps } from "./ReaderEmpty";

const base: ReaderEmptyProps = {
  hasEntries: false,
  query: "",
  tag: "",
  onClearFilters: () => {},
  onNavigate: () => {},
};

const render = (over: Partial<ReaderEmptyProps> = {}) =>
  renderToString(createElement(ReaderEmpty, { ...base, ...over }));

describe("阅读区空态的三条分支", () => {
  it("有内容但没选中 → 提示「选择一条内容，开始阅读」", () => {
    const html = render({ hasEntries: true });
    expect(html).toContain("选择一条内容，开始阅读");
    expect(html).not.toContain("从一个想法开始");
  });

  it("无内容且无筛选 → 引导「从一个想法开始」+ 邮箱/订阅入口", () => {
    const html = render();
    expect(html).toContain("从一个想法开始");
    expect(html).toContain("连接邮箱");
    expect(html).toContain("添加订阅");
    // 这一支不该出现清空按钮：没有筛选可清。
    expect(html).not.toContain("clear-search");
  });

  it("无内容但有筛选 → 「这个条件下没有内容」+ 必须给能点的清空入口", () => {
    const html = render({ query: "不存在的词" });
    expect(html).toContain("这个条件下没有内容");
    // 文案承诺了「清空筛选」，就必须有按钮；data-action 名字被冒烟按选择器依赖。
    expect(html).toContain('data-action="clear-search"');
    expect(html).toContain("清空搜索与标签");
  });

  it("标签筛选也算「有筛选」：只有 tag 时同样要给清空入口", () => {
    const html = render({ tag: "工作" });
    expect(html).toContain("这个条件下没有内容");
    expect(html).toContain('data-action="clear-search"');
  });

  it("必须保留 data-workspace-pane=\"inspector\"：三条冒烟按它定位阅读区", () => {
    // 改名会让「三栏渲染」「Enter 聚焦阅读区」「品味门禁定位右栏」同时静默失效。
    expect(render({ hasEntries: true })).toContain('data-workspace-pane="inspector"');
    expect(render()).toContain('data-workspace-pane="inspector"');
  });
});
