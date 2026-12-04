import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { NoteTypesPanel } from "./NoteTypesPanel";

vi.mock("../../shell/store", () => ({
  listNoteTypes: vi.fn(async () => []),
  listNoteProperties: vi.fn(async () => []),
  createNoteType: vi.fn(async () => undefined),
  deleteNoteType: vi.fn(async () => undefined),
  applyNoteType: vi.fn(async () => 0),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true, noteId?: string) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<NoteTypesPanel noteId={noteId} />);
}

describe("对象类型面板", () => {
  it("浏览器体验说明只在桌面可用", () => {
    expect(render(false)).toContain("只在桌面客户端可用");
  });

  it("桌面壳给出新建入口，并写明类型不拥有字段", () => {
    const html = render(true);
    expect(html).toContain('data-action="type-create"');
    // 「不删已填的值」是这一批最容易被实现错的约束，必须写出来。
    expect(html).toContain("不删已填的值");
  });

  it("没有笔记归属时不显示「应用到这篇」", () => {
    expect(render(true, undefined)).not.toContain("应用到这篇");
  });
});
