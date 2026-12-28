import { feedItemCounts, listFeedItems, listFeedSources, promoteFeedItem, saveFeedSource, setFeedItemState, triggerFeedDigest, triggerFeedPoll, writeFeedCredential } from "../../../shell/store";
import type { FeedItem, FeedItemCounts, FeedItemState, FeedSource } from "../../../shell/store";
import { buildFeedFiltersJson } from "../../../domain/feeds";

// ---------- 场景页面领域组合（信息流 / 备考计划 / 会议） ----------
export async function loadFeedsData(dir?: string): Promise<{ sources: FeedSource[]; items: FeedItem[]; counts: FeedItemCounts }> {
  const [sources, items, counts] = await Promise.all([
    listFeedSources(true, dir), listFeedItems({ limit: 100 }, dir), feedItemCounts("", dir),
  ]);
  return { sources, items, counts };
}

export async function addFeedSourceFromForm(input: { url: string; title: string; include?: string; exclude?: string }, dir?: string): Promise<string> {
  if (!input.url.trim()) throw new Error("请填写订阅地址或 X 账号");
  const target = input.url.trim();
  await saveFeedSource({
    type: target.includes("x.com") || target.startsWith("@") ? "x" : "rss", title: input.title.trim() || target, targetUrl: target,
    filtersJson: buildFeedFiltersJson(input.include ?? "", input.exclude ?? ""),
  }, dir);
  return "已添加订阅源";
}

export async function saveFeedCredentialFromForm(credentialRef: string, value: string, dir?: string): Promise<string> {
  if (!credentialRef.trim()) throw new Error("请填写凭据引用名");
  await writeFeedCredential(credentialRef.trim(), value.trim(), dir);
  return "已保存信息流凭据";
}

export async function pollFeedSource(id: string, dir?: string): Promise<string> {
  await triggerFeedPoll(id, dir);
  return "已加入后台拉取任务";
}

export async function runFeedDigest(period: "daily" | "weekly", dir?: string): Promise<string> {
  await triggerFeedDigest(period, [], "", dir);
  return "已加入摘要任务";
}

export async function changeFeedItemState(id: string, state: FeedItemState, dir?: string): Promise<string> {
  await setFeedItemState(id, state, dir);
  return "条目状态已更新";
}

export async function promoteFeedItemWithNotice(id: string, dir?: string): Promise<string> {
  const result = await promoteFeedItem(id, dir);
  return `已提升为碎片（笔记 ${result.noteId}）`;
}

export async function toggleFeedSourceAction(source: { id: string; type: string; title: string; targetUrl: string; credentialRef: string; intervalMinutes: number; filtersJson: string; retentionDays: number; enabled: boolean }, dir?: string): Promise<string> {
  if (!source.id) throw new Error("订阅源缺少标识");
  const next = !source.enabled;
  await saveFeedSource({
    id: source.id, type: source.type as "rss" | "x" | "finance" | "other", title: source.title,
    targetUrl: source.targetUrl, credentialRef: source.credentialRef, intervalMinutes: source.intervalMinutes,
    filtersJson: source.filtersJson, retentionDays: source.retentionDays, enabled: next,
  }, dir);
  return next ? `已启用订阅源：${source.title || source.targetUrl}` : `已停用订阅源：${source.title || source.targetUrl}`;
}

export async function saveFeedFiltersFromForm(
  source: { id: string; type: string; title: string; targetUrl: string; credentialRef: string; intervalMinutes: number; filtersJson: string; retentionDays: number; enabled: boolean },
  include: string,
  exclude: string,
  dir?: string,
): Promise<string> {
  if (!source.id) throw new Error("订阅源缺少标识");
  await saveFeedSource({
    id: source.id, type: source.type as "rss" | "x" | "finance" | "other", title: source.title,
    targetUrl: source.targetUrl, credentialRef: source.credentialRef, intervalMinutes: source.intervalMinutes,
    filtersJson: buildFeedFiltersJson(include, exclude), retentionDays: source.retentionDays, enabled: source.enabled,
  }, dir);
  return `已保存筛选规则：${source.title || source.targetUrl}`;
}
