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
