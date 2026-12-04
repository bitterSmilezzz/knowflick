import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { ViewBody, ViewsPanel } from "./ViewsPanel";

vi.mock("../../shell/store", () => ({
  listNoteViews: vi.fn(async () => []),
  createNoteView: vi.fn(async () => undefined),
  updateNoteView: vi.fn(async () => undefined),
  renameNoteView: vi.fn(async () => undefined),
  deleteNoteView: vi.fn(async () => undefined),
  queryNoteView: vi.fn(async () => null),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<ViewsPanel />);
}

const baseView = {
  id: "v1", name: "在读", kind: "table" as const,
  filterJson: '{"conditions":[]}', sortJson: "[]",
  groupProperty: null, dateProperty: null, imageProperty: null,
  columnsJson: "[]", createdAt: 1, updatedAt: 1,
};

describe("保存的视图面板", () => {
  it("浏览器体验说明只在桌面可用，不给空表单", () => {
    const html = render(false);
    expect(html).toContain("只在桌面客户端可用");
    expect(html).not.toContain('data-action="view-create"');
  });

  it("桌面壳给出新增入口，并写明不复制数据", () => {
    const html = render(true);
    expect(html).toContain('data-action="view-create"');
    expect(html).toContain("不复制数据");
  });
});

describe("视图渲染共用同一份结果", () => {
  it("日历把未填日期的条数单独报出来", () => {
    const html = renderToStaticMarkup(<ViewBody result={{
      view: { ...baseView, kind: "calendar", dateProperty: "p-date" },
      rows: [{ noteId: "n1", title: "一本书", body: "", values: {} }],
      groups: [], total: 3, hasMore: false, undatedCount: 2, unimagedCount: 0,
    }} />);
    expect(html).toContain("另有 2 条没有日期");
  });

  it("画廊把没有图片的条数单独报出来", () => {
    const html = renderToStaticMarkup(<ViewBody result={{
      view: { ...baseView, kind: "gallery" },
      rows: [{ noteId: "n1", title: "一本书", body: "", values: {} }],
      groups: [], total: 4, hasMore: false, undatedCount: 0, unimagedCount: 3,
    }} />);
    expect(html).toContain("另有 3 条没有图片");
  });

  it("看板按分组摆行，未设置的单独一组", () => {
    const html = renderToStaticMarkup(<ViewBody result={{
      view: { ...baseView, kind: "kanban", groupProperty: "p-status" },
      rows: [],
      groups: [
        { optionId: "reading", label: "在读", rows: [{ noteId: "n1", title: "一本书", body: "", values: {} }] },
        { optionId: "", label: "未设置", rows: [{ noteId: "n2", title: "另一本", body: "", values: {} }] },
      ],
      total: 2, hasMore: false, undatedCount: 0, unimagedCount: 0,
    }} />);
    expect(html).toContain("在读（1）");
    expect(html).toContain("未设置（1）");
  });
});
