export type FeedKind = "rss" | "x" | "finance" | "other";
export type FeedItemState = "unread" | "read" | "saved" | "archived";

export interface FeedSource {
  id: string;
  type: FeedKind;
  title: string;
  targetUrl: string;
  credentialRef: string;
  intervalMinutes: number;
  filtersJson: string;
  retentionDays: number;
  enabled: boolean;
  lastCursor: string;
  lastStatus: string;
  lastError: string;
  lastSuccessAt: number;
  lastPolledAt: number;
  createdAt: number;
  updatedAt: number;
}

export interface FeedSourceInput {
  id?: string;
  type?: FeedKind;
  title?: string;
  targetUrl?: string;
  credentialRef?: string;
  intervalMinutes?: number;
  filtersJson?: string;
  retentionDays?: number;
  enabled?: boolean;
}

export interface FeedItem {
  id: string;
  sourceId: string;
  guid: string;
  url: string;
  normalizedUrl: string;
  title: string;
  summary: string;
  author: string;
  publishedAt: number;
  fetchedAt: number;
  contentHash: string;
  state: FeedItemState;
  snapshotRef: string;
  createdAt: number;
  updatedAt: number;
}

export interface FeedItemFilter {
  sourceId?: string;
  state?: FeedItemState;
  limit?: number;
}

export type FeedItemCounts = Record<FeedItemState, number>;

export function parseKeywordList(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(/[,，]/)) {
    const value = part.trim();
    if (!value || seen.has(value.toLowerCase())) continue;
    seen.add(value.toLowerCase());
    out.push(value);
  }
  return out;
}

export function buildFeedFiltersJson(includeRaw: string, excludeRaw: string): string {
  const include = parseKeywordList(includeRaw);
  const exclude = parseKeywordList(excludeRaw);
  const value: Record<string, string[]> = {};
  if (include.length > 0) value.include = include;
  if (exclude.length > 0) value.exclude = exclude;
  return JSON.stringify(value);
}

export function parseFeedFiltersJson(filtersJson: string): { include: string; exclude: string } {
  let raw: unknown;
  try {
    raw = JSON.parse(filtersJson || "{}");
  } catch {
    return { include: "", exclude: "" };
  }
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return { include: "", exclude: "" };
  const record = raw as Record<string, unknown>;
  const keywords = (value: unknown): string[] => {
    if (!Array.isArray(value)) return [];
    return parseKeywordList(value.filter((item): item is string => typeof item === "string").join(","));
  };
  return {
    include: keywords(record.include).join(", "),
    exclude: keywords(record.exclude).join(", "),
  };
}

export function describeFeedFilters(filtersJson: string): string {
  const { include, exclude } = parseFeedFiltersJson(filtersJson);
  const parts: string[] = [];
  if (include) parts.push(`包含 ${parseKeywordList(include).join("、")}`);
  if (exclude) parts.push(`排除 ${parseKeywordList(exclude).join("、")}`);
  return parts.length > 0 ? parts.join("；") : "不过滤";
}
