import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import {
  batchSetFragmentStatusAction,
  FragmentsInboxPanel,
  FragmentsInboxView,
  loadFragmentsAction,
  setFragmentStatusAction,
} from "./FragmentsInboxView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const fragment = {
  noteId: "note-1", kind: "link" as const, sourceUrl: "https://example.com/a", normalizedUrl: "https://example.com/a",
  site: "example.com", author: "", capturedAt: 1710000000000, intent: "稍后读", status: "inbox" as const,
  snapshotRef: "", createdAt: 1, updatedAt: 2,
};

const baseProps = {
  fragments: [] as (typeof fragment)[], filterKind: "", filterStatus: "", selected: {} as Record<string, boolean>,
  busy: false, error: "", notice: "",
  onFilterKindChange: () => {}, onFilterStatusChange: () => {}, onToggleSelect: () => {}, onToggleAll: () => {},
  onSetStatus: () => {}, onBatchStatus: () => {}, onRefresh: () => {},
};

describe("碎片收件箱页面", () => {
  it("空状态与筛选控件渲染", () => {
    const html = renderToStaticMarkup(<FragmentsInboxPanel {...baseProps} error="失败" notice="已刷新" />);
    expect(html).toContain("碎片收件箱");
    expect(html).toContain("全部类型");
    expect(html).toContain("全部状态");
    expect(html).toContain("共 0 个碎片");
    expect(html).toContain("没有符合条件的碎片");
    expect(html).toContain("已刷新");
    expect(html).toContain("失败");
    expect(renderToStaticMarkup(<FragmentsInboxView dir="/lib" />)).toContain("批量归档");
  });

  it("列表渲染、选中与状态操作", () => {
    const html = renderToStaticMarkup(
      <FragmentsInboxPanel
        {...baseProps}
        fragments={[fragment, { ...fragment, noteId: "note-2", kind: "idea", sourceUrl: "", site: "", status: "archived", intent: "" }]}
        selected={{ "note-1": true }}
      />,
    );
    expect(html).toContain("【链接】example.com");
    expect(html).toContain("稍后读");
    expect(html).toContain("收件箱");
    expect(html).toContain("移回收件箱");
    expect(html).toContain("本地碎片");
    expect(html).toContain("归档");
    expect(html).toContain("已选 1 个");
  });

  it("动作函数调用桥接", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListFragments")) return [fragment];
      if (name.endsWith("SetFragmentStatus")) return fragment;
      return null;
    });
    setBridgeGeneration(14);
    setBridgeDispatcher(dispatch);
    await expect(loadFragmentsAction({ kind: "link", status: "inbox" }, "/lib")).resolves.toHaveLength(1);
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListFragments", 14, { kind: "link", status: "inbox", limit: 200 });
    await expect(setFragmentStatusAction("note-1", "archived", "/lib")).resolves.toBe("碎片状态已更新：archived");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SetFragmentStatus", 14, "note-1", "archived");
    await expect(setFragmentStatusAction("", "archived")).rejects.toThrow("笔记标识");
    await expect(batchSetFragmentStatusAction([], "archived")).rejects.toThrow("先选择");
    await expect(batchSetFragmentStatusAction(["note-1", "note-2"], "active", "/lib")).resolves.toBe("已处理 2 个碎片：active");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SetFragmentStatus", 14, "note-2", "active");
  });
});
