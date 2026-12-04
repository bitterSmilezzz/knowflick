import { describe, expect, it, vi } from "vitest";
import { renderToStaticMarkup } from "react-dom/server";
import { inShell } from "../../shell/platform";
import { NoteFilterPanel } from "./NoteFilterPanel";

vi.mock("../../shell/store", () => ({
  listNoteProperties: vi.fn(async () => []),
  filterNotes: vi.fn(async () => ({ view: null, rows: [], groups: [], total: 0, hasMore: false, undatedCount: 0, unimagedCount: 0 })),
}));
vi.mock("../../shell/platform", () => ({ inShell: vi.fn() }));

function render(desktop = true) {
  vi.mocked(inShell).mockReturnValue(desktop);
  return renderToStaticMarkup(<NoteFilterPanel />);
}

describe("临时筛选面板", () => {
  it("浏览器体验说明只在桌面可用，不给空表单", () => {
    const html = render(false);
    expect(html).toContain("只在桌面客户端可用");
    expect(html).not.toContain('data-action="note-filter-run"');
  });

  it("桌面壳给出筛选入口，并写明与视图共用同一套语义", () => {
    const html = render(true);
    expect(html).toContain('data-action="note-filter-run"');
    // 这两条是 P2-1.3 的核心承诺，必须写在界面上而不是只留在规格里。
    expect(html).toContain("与视图共用同一套筛选与排序");
    expect(html).toContain("空值一律排在后面");
  });

  it.each(["等于", "包含", "大于", "小于", "为空"])("提供比较方式 %s", (op) => {
    // 参数化而不是循环内断言：空数组会零次执行直接通过，那是伪证据。
    expect(render(true)).toContain(op);
  });
});
