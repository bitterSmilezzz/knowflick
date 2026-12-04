import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { NoteAliasesPanel } from "./NoteAliasesPanel";

vi.mock("../../shell/store", () => ({
  noteAliases: vi.fn(async () => []),
  addNoteAlias: vi.fn(async () => undefined),
  removeNoteAlias: vi.fn(async () => undefined),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<NoteAliasesPanel noteId="n1" />);
}

describe("笔记别名面板", () => {
  it("浏览器体验不渲染（没有别名存储）", () => {
    expect(render(false)).toBe("");
  });

  it("桌面壳给出添加入口，并写明别名与标题同权、允许重名", () => {
    const html = render(true);
    expect(html).toContain('data-action="alias-add"');
    expect(html).toContain("别名与标题同权参与检索");
    // 重名时返回多条而不是取第一条——这条最容易被实现成「静默去重」.
    expect(html).toContain("重名时搜索会返回多条");
  });

  it("没有别名时说明还没有，而不是给空列表", () => {
    expect(render(true)).toContain("还没有别名");
  });
});
