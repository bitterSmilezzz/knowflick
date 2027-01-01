import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { InboxFragmentsPanel, InboxFragmentsStrip } from "./InboxFragmentsStrip";

const fragment = {
  noteId: "n1", kind: "link" as const, sourceUrl: "https://example.com/a", normalizedUrl: "https://example.com/a",
  site: "example.com", author: "", capturedAt: 1710000000000, intent: "稍后读", status: "inbox" as const,
  snapshotRef: "", createdAt: 1, updatedAt: 2,
};

describe("主收件箱碎片入口", () => {
  it("加载中、空态与错误态", () => {
    const loading = renderToStaticMarkup(<InboxFragmentsPanel fragments={[]} loading error="" onOpenFragments={() => {}} />);
    expect(loading).toContain("正在读取碎片");
    const emptyHidden = renderToStaticMarkup(<InboxFragmentsPanel fragments={[]} loading={false} error="" onOpenFragments={() => {}} />);
    expect(emptyHidden).toBe("");
    const emptyWithError = renderToStaticMarkup(<InboxFragmentsPanel fragments={[]} loading={false} error="读取失败" onOpenFragments={() => {}} />);
    expect(emptyWithError).toContain("还没有碎片");
    expect(emptyWithError).toContain("读取失败");
    expect(emptyWithError).toContain("打开碎片收件箱");
    expect(renderToStaticMarkup(<InboxFragmentsStrip dir="/lib" onOpenFragments={() => {}} />)).toContain("正在读取碎片");
  });

  it("展示前 3 条碎片与计数", () => {
    const many = Array.from({ length: 5 }, (_, index) => ({ ...fragment, noteId: `n${index + 1}` }));
    const html = renderToStaticMarkup(<InboxFragmentsPanel fragments={many} loading={false} error="" onOpenFragments={() => {}} />);
    expect(html).toContain("5 条待处理");
    expect(html).toContain("【链接】example.com");
    expect(html).toContain("稍后读");
    expect((html.match(/example\.com/g) ?? []).length).toBe(3);
  });
});
