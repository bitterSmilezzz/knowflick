import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { PropertySchemaPanel } from "./PropertySchemaPanel";
import { PropertyValuesPanel } from "./PropertyValuesPanel";

vi.mock("../../shell/store", () => ({
  listNoteProperties: vi.fn(async () => []),
  listNotePropertyValues: vi.fn(async () => []),
  setNotePropertyValue: vi.fn(async () => true),
  createNoteProperty: vi.fn(async () => undefined),
  deleteNoteProperty: vi.fn(async () => undefined),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function renderSchema(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<PropertySchemaPanel />);
}

function renderValues(noteId?: string, desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<PropertyValuesPanel noteId={noteId} />);
}

describe("笔记字段管理面板", () => {
  it("浏览器体验说明字段只在桌面可用，不给空表单", () => {
    const html = renderSchema(false);
    expect(html).toContain("只在桌面客户端可用");
    expect(html).not.toContain('data-action="property-create"');
  });

  it("桌面壳里给出新增字段入口，并写明类型不可改", () => {
    const html = renderSchema(true);
    expect(html).toContain('data-action="property-create"');
    // 「类型不能改」是这一批最容易误解的约束，必须写在界面上。
    expect(html).toContain("类型建好后不能改");
  });
});

describe("属性取值面板", () => {
  it("没有笔记归属时不渲染（属性挂在笔记上）", () => {
    expect(renderValues(undefined)).toBe("");
  });

  it("浏览器体验不渲染", () => {
    expect(renderValues("n1", false)).toBe("");
  });

  it("没有字段时说明先建字段，而不是给空列表", () => {
    const html = renderValues("n1");
    expect(html).toContain("还没有字段");
    expect(html).toContain("笔记属性");
  });
});
