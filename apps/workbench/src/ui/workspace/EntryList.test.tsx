import { describe, expect, it } from "vitest";
import { renderToString } from "react-dom/server";
import { createRef } from "react";
import { EntryList } from "./EntryList";
import { entriesFor, makeMaterial, type Entry } from "./model";
import { createNoteDraft, emptyNotesState, upsertNote } from "../../domain/note";

// 夹具全部走**真实构造入口**（`makeMaterial` / `entriesFor` / 领域构造函数），
// 不用 `as` 断言——断言会让「字段改了就漏测」变成静默通过。
const materials = (ids: string[]) => entriesFor(
  ids.map((id) => ({ ...makeMaterial({ title: id, text: "正文", url: "" }), id })),
  [],
  "inbox",
);

const notes = (items: { id: string; notebook: string }[]) => {
  const withNotes = items.reduce(
    (state, item) => {
      const draft = { ...createNoteDraft(), title: item.id, bodyMd: "正文", notebook: item.notebook };
      return upsertNote(state, draft, 0).state;
    },
    emptyNotesState(),
  );
  return entriesFor([], [], "library", withNotes.notes);
};

const base = {
  loading: false,
  visibleCount: 60,
  onLoadMore: () => {},
  selectedId: "",
  batchIds: new Set<string>() as ReadonlySet<string>,
  onBatchIdsChange: () => {},
  onSelectId: () => {},
  layout: { compact: false, showCompactReader: () => {} },
  readerRef: createRef<HTMLElement>(),
  onOpenNote: () => {},
  query: "",
  tag: "",
  source: "all",
  collection: "inbox",
  onClearFilters: () => {},
  attachmentHits: [],
};

const html = (over: Partial<typeof base> & { entries: Entry[] }) =>
  renderToString(<EntryList {...base} {...over} />);

describe("EntryList：被机器依赖选择器", () => {
  it("外层必须是 `.ws-entries` + listbox + aria-label——桌面交互冒烟取它算可视边界", () => {
    const out = html({ entries: materials(["m1"]) });
    expect(out).toContain('class="ws-entries"');
    expect(out).toContain('role="listbox"');
    expect(out).toContain('aria-label="内容列表"');
  });

  it("每个条目带 `data-entry-id`——冒烟按 dataset.entryId 核对键盘选中项", () => {
    const out = html({ entries: materials(["m1", "m2"]) });
    expect([...out.matchAll(/data-entry-id="/g)]).toHaveLength(2);
    expect([...out.matchAll(/class="ws-entry"/g)]).toHaveLength(2);
  });

  it("选中项用 aria-selected=true，且只有它的 tabIndex 是 0", () => {
    // 键盘浏览靠这一对：选中项 Tab 可达，其余 -1（由方向键移动）。
    const out = html({ entries: materials(["m1", "m2"]), selectedId: "m2" });
    expect((out.match(/aria-selected="true"/g) ?? [])).toHaveLength(1);
    expect((out.match(/tabindex="0"/g) ?? [])).toHaveLength(1);
  });

  it("多选态同时给 `ws-entry-picked` 与 data-picked=true（样式表看 class，冒烟看属性）", () => {
    const out = html({ entries: materials(["m1"]), batchIds: new Set(["m1"]) });
    expect(out).toContain('class="ws-entry ws-entry-picked"');
    expect(out).toContain('data-picked="true"');
  });
});

describe("EntryList：空状态三类文案", () => {
  it("有筛选时说「没有找到匹配内容」并给「清除筛选」", () => {
    const out = html({ query: "zzz", entries: [] });
    expect(out).toContain("没有找到匹配内容");
    expect(out).toContain("清除筛选");
  });

  it("inbox 且无筛选时说「还没有待整理的内容」，**不给**「清除筛选」", () => {
    // 无筛选时放「清除筛选」会是个点了没反应的按钮。
    const out = html({ collection: "inbox", entries: [] });
    expect(out).toContain("还没有待整理的内容");
    expect(out).not.toContain("清除筛选");
  });

  it("其它集合且无筛选时说「这里还没有内容」", () => {
    const out = html({ collection: "library", entries: [] });
    expect(out).toContain("这里还没有内容");
    expect(out).not.toContain("还没有待整理的内容");
  });

  it("加载中只说「正在读取知识库…」，不说「这里还没有内容」", () => {
    // 加载中报空态会让用户以为库是空的。
    const out = html({ loading: true, entries: [] });
    expect(out).toContain("正在读取知识库");
    expect(out).not.toContain("这里还没有内容");
  });
});

describe("EntryList：切片与加载更多", () => {
  const many = (n: number) => materials(Array.from({ length: n }, (_, i) => `m${i}`));

  it("只渲染 visibleCount 条，不是全部", () => {
    const out = html({ entries: many(80), visibleCount: 60 });
    expect([...out.matchAll(/data-entry-id="/g)]).toHaveLength(60);
  });

  it("还有剩余时才出现「加载更多」，且写明剩余条数", () => {
    const out = html({ entries: many(80), visibleCount: 60 });
    expect(out).toContain("加载更多");
    expect(out).toMatch(/加载更多（还有 (<!-- -->)?20(<!-- -->)? 条）/);
  });

  it("全部可见时**不出现**「加载更多」", () => {
    const out = html({ entries: many(5), visibleCount: 60 });
    expect(out).not.toContain("加载更多");
  });
});

describe("EntryList：来源标签与日期", () => {
  it("笔记的来源标签用笔记本名", () => {
    const out = html({ entries: notes([{ id: "n1", notebook: "笔记本甲" }]) });
    expect(out).toContain("笔记本甲");
  });

  it("日期按「月/日」两位渲染", () => {
    const out = html({ entries: materials(["m1"]) });
    expect(out).toMatch(/<time>(<!-- -->)?\d{2}\/\d{2}(<!-- -->)?<\/time>/);
  });
});
