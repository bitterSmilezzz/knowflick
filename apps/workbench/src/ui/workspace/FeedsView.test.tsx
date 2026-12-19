import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { setBridgeDispatcher, setBridgeGeneration } from "../../shell/bridge/invoke";
import { addFeedSourceFromForm, changeFeedItemState, FeedsPanel, FeedsView, pollFeedSource, promoteFeedItemWithNotice, runFeedDigest, saveFeedCredentialFromForm, saveFeedFiltersFromForm, toggleFeedSourceAction } from "./FeedsView";

afterEach(() => {
  setBridgeDispatcher(null);
  setBridgeGeneration(0);
});

const baseProps = {
  sources: [], items: [], counts: { unread: 0, read: 0, saved: 0, archived: 0 },
  url: "", title: "", filterInclude: "", filterExclude: "", credentialRef: "", credentialValue: "",
  editingSourceId: "", editInclude: "", editExclude: "", busy: false, error: "", notice: "",
  onUrlChange: () => {}, onTitleChange: () => {}, onFilterIncludeChange: () => {}, onFilterExcludeChange: () => {}, onCredentialRefChange: () => {}, onCredentialValueChange: () => {},
  onStartEditFilters: () => {}, onEditIncludeChange: () => {}, onEditExcludeChange: () => {}, onCancelEditFilters: () => {}, onSaveFilters: () => {},
  onAddSource: () => {}, onSaveCredential: () => {}, onPoll: () => {}, onDigest: () => {}, onMarkState: () => {}, onPromote: () => {}, onToggleSource: () => {},
};

describe("信息流页面", () => {
  it("空状态渲染入口与提示", () => {
    const html = renderToStaticMarkup(<FeedsPanel {...baseProps} error="读取失败" notice="已保存" />);
    expect(html).toContain("信息流");
    expect(html).toContain("还没有订阅源");
    expect(html).toContain("暂无信息流条目");
    expect(html).toContain("已保存");
    expect(html).toContain("读取失败");
    const container = renderToStaticMarkup(<FeedsView dir="/lib" />);
    expect(container).toContain("添加订阅源");
  });

  it("列表渲染来源状态与条目操作", () => {
    const html = renderToStaticMarkup(
      <FeedsPanel
        {...baseProps}
        counts={{ unread: 2, read: 1, saved: 3, archived: 4 }}
        sources={[
          { id: "s1", type: "x", title: "OpenAI 动态", targetUrl: "@openai", credentialRef: "x.credential", intervalMinutes: 60, filtersJson: '{"include":["AI"],"exclude":["广告"]}', retentionDays: 30, enabled: true, lastCursor: "200", lastStatus: "rate_limited", lastError: "X API 限流", lastSuccessAt: 1000, lastPolledAt: 2000, createdAt: 1, updatedAt: 2 },
          { id: "s2", type: "rss", title: "", targetUrl: "https://example.com/feed", credentialRef: "", intervalMinutes: 60, filtersJson: "{}", retentionDays: 30, enabled: true, lastCursor: "", lastStatus: "idle", lastError: "", lastSuccessAt: 0, lastPolledAt: 0, createdAt: 1, updatedAt: 2 },
        ]}
        items={[
          { id: "i1", sourceId: "s1", guid: "x:1", url: "https://x.com/openai/status/1", normalizedUrl: "https://x.com/openai/status/1", title: "新模型发布", summary: "", author: "@openai", publishedAt: 1710000000000, fetchedAt: 1, contentHash: "", state: "unread", snapshotRef: "", createdAt: 1, updatedAt: 2 },
          { id: "i2", sourceId: "s1", guid: "x:2", url: "https://x.com/openai/status/2", normalizedUrl: "https://x.com/openai/status/2", title: "已读条目", summary: "", author: "", publishedAt: 0, fetchedAt: 1, contentHash: "", state: "archived", snapshotRef: "", createdAt: 1, updatedAt: 2 },
        ]}
      />,
    );
    expect(html).toContain("OpenAI 动态");
    expect(html).toContain("X 官方 API");
    expect(html).toContain("限流");
    expect(html).toContain("https://example.com/feed");
    expect(html).toContain("新模型发布");
    expect(html).toContain("停用");
    expect(html).toContain("标记已读");
    expect(html).toContain("未知来源");
    expect(html).toContain("编辑规则");
    expect(html).toContain("筛选：包含 AI；排除 广告");
    expect(html).toContain("筛选：不过滤");
  });

  it("展开某条订阅源时显示可编辑的关键词输入", () => {
    const html = renderToStaticMarkup(
      <FeedsPanel
        {...baseProps}
        editingSourceId="s1"
        editInclude="AI, 模型"
        editExclude="广告"
        sources={[
          { id: "s1", type: "rss", title: "科技新闻", targetUrl: "https://example.com/feed", credentialRef: "", intervalMinutes: 60, filtersJson: '{"include":["AI"]}', retentionDays: 30, enabled: true, lastCursor: "", lastStatus: "idle", lastError: "", lastSuccessAt: 0, lastPolledAt: 0, createdAt: 1, updatedAt: 2 },
        ]}
      />,
    );
    expect(html).toContain('aria-label="编辑包含关键词"');
    expect(html).toContain('aria-label="编辑排除关键词"');
    expect(html).toContain('value="AI, 模型"');
    expect(html).toContain("保存规则");
    expect(html).toContain("取消");
  });

  it("动作函数校验并调用桥接", async () => {
    const dispatch = vi.fn(async (name: string) => name.endsWith("PromoteFeedItem") ? { noteId: "note-9" } : null);
    setBridgeGeneration(8);
    setBridgeDispatcher(dispatch);
    await expect(addFeedSourceFromForm({ url: "  ", title: "" }, "/lib")).rejects.toThrow("请填写订阅地址");
    await expect(addFeedSourceFromForm({ url: "https://example.com/feed.xml", title: "", include: "AI,模型", exclude: "广告" }, "/lib")).resolves.toBe("已添加订阅源");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveFeedSource", 8, expect.objectContaining({ type: "rss", targetUrl: "https://example.com/feed.xml", filtersJson: '{"include":["AI","模型"],"exclude":["广告"]}' }));
    await addFeedSourceFromForm({ url: "@openai", title: "OpenAI" }, "/lib");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveFeedSource", 8, expect.objectContaining({ type: "x", targetUrl: "@openai" }));
    await expect(saveFeedCredentialFromForm(" ", "token")).rejects.toThrow("凭据引用名");
    await expect(saveFeedCredentialFromForm("x.credential", " token ")).resolves.toBe("已保存信息流凭据");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.WriteFeedCredential", 8, "x.credential", "token");
    await expect(pollFeedSource("s1")).resolves.toBe("已加入后台拉取任务");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerFeedPoll", 8, "s1");
    await expect(runFeedDigest("weekly")).resolves.toBe("已加入摘要任务");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.TriggerFeedDigest", 8, "weekly", [], "");
    await expect(changeFeedItemState("i1", "read")).resolves.toBe("条目状态已更新");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SetFeedItemState", 8, "i1", "read");
    await expect(promoteFeedItemWithNotice("i1")).resolves.toBe("已提升为碎片（笔记 note-9）");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.PromoteFeedItem", 8, "i1");
    const source = {
      id: "s1", type: "rss", title: "新闻", targetUrl: "https://example.com/feed", credentialRef: "", intervalMinutes: 60,
      filtersJson: "{}", retentionDays: 30, enabled: true, lastCursor: "", lastStatus: "ok", lastError: "",
      lastSuccessAt: 1, lastPolledAt: 1, createdAt: 1, updatedAt: 1,
    };
    await expect(toggleFeedSourceAction(source, "/lib")).resolves.toBe("已停用订阅源：新闻");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveFeedSource", 8, expect.objectContaining({ id: "s1", enabled: false }));
    await expect(toggleFeedSourceAction({ ...source, enabled: false }, "/lib")).resolves.toBe("已启用订阅源：新闻");
    await expect(toggleFeedSourceAction({ ...source, id: "" })).rejects.toThrow("订阅源缺少标识");
    await expect(saveFeedFiltersFromForm(source, "AI,模型", "广告", "/lib")).resolves.toBe("已保存筛选规则：新闻");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveFeedSource", 8, expect.objectContaining({
      id: "s1", title: "新闻", targetUrl: "https://example.com/feed", enabled: true,
      filtersJson: '{"include":["AI","模型"],"exclude":["广告"]}',
    }));
    await expect(saveFeedFiltersFromForm(source, "", "")).resolves.toBe("已保存筛选规则：新闻");
    expect(dispatch).toHaveBeenCalledWith("main.PreviewService.SaveFeedSource", 8, expect.objectContaining({ filtersJson: "{}" }));
    await expect(saveFeedFiltersFromForm({ ...source, id: "" }, "AI", "")).rejects.toThrow("订阅源缺少标识");
  });
});
