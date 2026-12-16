import { afterEach, describe, expect, it, vi } from "vitest";
import { feedItemCounts, listFeedItems, listFeedSources, promoteFeedItem, saveFeedSource, setFeedItemState } from "../store";
import { setBridgeDispatcher, setBridgeGeneration } from "./invoke";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

describe("信息流桥接", () => {
  it("来源列表与保存传 generation 和输入对象", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListFeedSources")) return [];
      if (name.endsWith("SaveFeedSource")) return { id: "s1", type: "rss", title: "AI 观察" };
      if (name.endsWith("FeedItemCounts")) return { unread: 1, read: 0, saved: 0, archived: 0 };
      return null;
    });
    setBridgeGeneration(4);
    setBridgeDispatcher(dispatch);
    await listFeedSources(true, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListFeedSources", 4, true);
    await saveFeedSource({ type: "rss", title: "AI 观察", targetUrl: "https://example.com/feed.xml" }, "/lib");
    expect(dispatch).toHaveBeenCalledWith(
      "main.PreviewService.SaveFeedSource", 4,
      expect.objectContaining({ type: "rss", title: "AI 观察", targetUrl: "https://example.com/feed.xml" }),
    );
    await feedItemCounts("s1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.FeedItemCounts", 4, "s1");
  });

  it("条目筛选与状态更新", async () => {
    const dispatch = vi.fn(async (name: string) => {
      if (name.endsWith("ListFeedItems")) return [];
      if (name.endsWith("SetFeedItemState")) return true;
      if (name.endsWith("PromoteFeedItem")) return { noteId: "n1", created: true, revision: 1, fragment: { noteId: "n1" } };
      return null;
    });
    setBridgeGeneration(5);
    setBridgeDispatcher(dispatch);
    await listFeedItems({ sourceId: "s1", state: "unread", limit: 20 }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.ListFeedItems", 5, { sourceId: "s1", state: "unread", limit: 20 });
    await setFeedItemState("item-1", "saved", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SetFeedItemState", 5, "item-1", "saved");
    const promoted = await promoteFeedItem("item-1", "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.PromoteFeedItem", 5, "item-1");
    expect(promoted.noteId).toBe("n1");
  });
});
