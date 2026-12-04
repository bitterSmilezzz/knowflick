import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { TagTreePanel } from "./TagTreePanel";

vi.mock("../../shell/store", () => ({
  listTags: vi.fn(async () => []),
  createTag: vi.fn(async () => "t1"),
  renameTag: vi.fn(async () => 1),
  deleteTag: vi.fn(async () => undefined),
  migrateLegacyTags: vi.fn(async () => 0),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<TagTreePanel />);
}

describe("标签层级面板", () => {
  it("浏览器体验说明只在桌面可用，不给空表单", () => {
    const html = render(false);
    expect(html).toContain("只在桌面客户端可用");
    expect(html).not.toContain('data-action="tag-create"');
  });

  it("桌面壳给出新增与迁移入口，并写明同名不同父是两个标签", () => {
    const html = render(true);
    expect(html).toContain('data-action="tag-create"');
    expect(html).toContain('data-action="tag-migrate"');
    expect(html).toContain("同名不同父是两个标签");
  });

  it("没有标签时说明可以新增或迁移旧标签", () => {
    const html = render(true);
    expect(html).toContain("还没有标签");
    expect(html).toContain("迁移");
  });
});
