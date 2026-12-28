import type { KnowledgeCard } from "../card";
import type { RawMaterial, Artifact, SubscriptionRow } from "../../shell/store";
import type { KnowledgeBase, Note, NoteRevision } from "../note";
import type { SettingsFile } from "../settings";
import type { ReviewHistorySnapshot } from "../reviewHistory";
import { sha256Hex } from "../sha256";
import { attachmentKindOf } from "../attachmentKind";

/**
 * v13 的快照条数核对：清单声明的条数必须与包内行数一致。
 *
 * 单独抽出来是为了能直接单测——恢复器整条路径需要一整套 v5–v11 前置文件才能跑到
 * 这一步，靠造夹具测它会变成「测夹具」。规则本身很小：格式不对要报，条数不符要报。
 */
export function snapshotCountMismatch(declared: unknown, rows: unknown): string | null {
  if (!Array.isArray(rows)) return "网页快照清单格式无效";
  if (!Number.isSafeInteger(declared) || declared !== rows.length) {
    return `网页快照数量不匹配（清单声明 ${String(declared)}，包内 ${rows.length} 条）`;
  }
  return null;
}

export function isBackupMediaPath(path: string): boolean {
  if (path !== path.trim()) return false;
  // 网页快照（桌面 v13）也走 media/：它不是笔记附件，但同样是用户数据，必须随包迁移。
  if (/^media\/snapshot\/[A-Za-z0-9._-]+$/.test(path)) return true;
  return attachmentKindOf(path) !== null;
}

export function exactKeys(value: Record<string, unknown>, keys: readonly string[]): boolean {
  return Object.keys(value).sort().join(",") === [...keys].sort().join(",");
}

/**
 * 旧 v2 包的 FNV-1a 校验和——只在**读取** v2 包时使用（兼容不豁免：
 * 旧包被篡改同样要在恢复前拒绝）。新包一律 SHA-256。
 */
export function legacyFnvChecksum(content: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < content.length; i++) {
    h ^= content.charCodeAt(i);
    h = Math.imul(h, 0x01000193);
  }
  return (h >>> 0).toString(16).padStart(8, "0");
}

export function computeChecksum(content: string): string {
  return `sha256:${sha256Hex(content)}`;
}

/** 当前格式未覆盖的权威数据；同时写入清单并在导出、恢复和上传回执中说明。 */
export const BACKUP_FORMAT_GAP = "当前备份格式不含项目、目标、个人画像、订阅、邮箱账户及同步记录、外部连接授权、笔记历史版本、搜索历史、已删除的素材、卡片和产物";
export const BACKUP_V5_FORMAT_GAP = "当前备份格式不含订阅、邮箱账户及同步记录、外部连接授权、笔记历史版本、搜索历史、已删除的素材、卡片和产物；附件和设置与数据库不在同一事务";
export const BACKUP_V6_FORMAT_GAP = "当前备份格式不含订阅、邮箱账户及同步记录、外部连接授权、搜索历史、已删除的素材、卡片和产物；附件和设置与数据库不在同一事务";
export const BACKUP_V6_NO_R4_GAP = "当前备份格式不含项目、目标、个人画像、订阅、邮箱账户及同步记录、外部连接授权、搜索历史、已删除的素材、卡片和产物；附件和设置与数据库不在同一事务";
export const BACKUP_V7_FORMAT_GAP = "当前备份格式不含邮箱账户及同步记录、外部连接授权、搜索历史、已删除的素材、卡片和产物；附件和设置与数据库不在同一事务";
export const BACKUP_V7_NO_R4_GAP = "当前备份格式不含项目、目标、个人画像、邮箱账户及同步记录、外部连接授权、搜索历史、已删除的素材、卡片和产物；附件和设置与数据库不在同一事务";
export const BACKUP_V8_FORMAT_GAP = "当前备份格式不含外部连接授权、搜索历史、已删除的素材、卡片和产物；邮箱密码不随包迁移，附件和设置与数据库不在同一事务";
export const BACKUP_V8_NO_R4_GAP = "当前备份格式不含项目、目标、个人画像、外部连接授权、搜索历史、已删除的素材、卡片和产物；邮箱密码不随包迁移，附件和设置与数据库不在同一事务";
export const BACKUP_V9_FORMAT_GAP = "当前备份格式不含外部连接授权、搜索历史、已删除的素材、卡片和产物；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造，附件和设置与数据库不在同一事务";
export const BACKUP_V9_NO_R4_GAP = "当前备份格式不含项目、目标、个人画像、外部连接授权、搜索历史、已删除的素材、卡片和产物；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造，附件和设置与数据库不在同一事务";
export const BACKUP_V10_FORMAT_GAP = "当前备份格式仍不含外部连接授权、已删除的素材、卡片和产物；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造；搜索历史、附件和设置分别从数据库之外读取，不与 SQLite 快照处于同一事务";
export const BACKUP_V10_NO_R4_GAP = "当前备份格式仍不含项目、目标、个人画像、外部连接授权、已删除的素材、卡片和产物；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造；搜索历史、附件和设置分别从数据库之外读取，不与 SQLite 快照处于同一事务";
export const BACKUP_V11_FORMAT_GAP = "当前备份格式仍不含外部连接授权；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造；搜索历史、附件和设置分别从数据库之外读取，不与 SQLite 快照处于同一事务";
export const BACKUP_V11_NO_R4_GAP = "当前备份格式仍不含项目、目标、个人画像、外部连接授权；邮箱密码不随包迁移，历史覆盖起点之前的复习不补造；搜索历史、附件和设置分别从数据库之外读取，不与 SQLite 快照处于同一事务";
export const BACKUP_BROWSER_FORMAT_GAP = "浏览器备份包含最近搜索历史，但不含项目、目标、个人画像、逐次复习历史、订阅、邮箱账户及同步记录、外部连接授权、笔记历史版本和桌面回收站；附件与设置不在同一事务";

/** Desktop v11 carries deleted records as trash entries and never revives them. */
export interface DeletedRecordsSnapshot {
  version: 1;
  materials: Array<{ material: RawMaterial; deletedAt: number | null }>;
  cards: Array<{ card: KnowledgeCard; deletedAt: number | null }>;
  artifacts: Artifact[];
}

export interface DeletedRestoreCounts {
  materials: number;
  cards: number;
  artifacts: number;
  alreadyPresent: number;
}

export interface SubscriptionSnapshot {
  version: 1;
  items: SubscriptionRow[];
  excludedCount: number;
}

export interface MailSnapshot {
  version: 1;
  accounts: Array<{
    config: { id: string; name: string; email: string; host: string; port: number; username: string; folder: string; syncLimit: number; syncIntervalMinutes: number };
    createdAt: number; lastSyncAt: number | null; uidValidity: number | null; lastUid: number;
  }>;
  syncStates: Array<{ accountId: string; historyBefore: number | null; historyComplete: boolean; lastAttemptAt: number | null }>;
  imports: Array<{ accountId: string; folder: string; uidValidity: number; uid: number; messageId: string; materialId: string }>;
  rejected: Array<{ accountId: string; folder: string; uidValidity: number; uid: number; reason: string; rejectedAt: number }>;
  materialBindings: Record<string, { state: "active" | "deleted" | "missing"; fingerprint: string | null }>;
}

export interface MailRestoreCounts { accounts: number; syncStates: number; imports: number; rejected: number }

export interface BackupManifest {
  format: "knowflick-backup";
  schemaVersion: number;
  profile?: "browser";
  appName: string;
  appVersion: string;
  exportedAt: number;
  exportedAtIso: string;
  limitations?: string[];
  stats: {
    cards: number;
    materials: number;
    artifacts: number;
    media: number;
    notes?: number;
    knowledgeBases?: number;
    r4?: Record<string, number>;
    noteRevisions?: number;
    subscriptions?: number;
    subscriptionsExcluded?: number;
    mailAccounts?: number;
    mailSyncStates?: number;
    mailImports?: number;
    mailRejected?: number;
    reviewEvents?: number;
    searchHistory?: number;
    deletedMaterials?: number;
    deletedCards?: number;
    deletedArtifacts?: number;
    snapshots?: number;
    ocrCorrections?: number;
    noteProperties?: number;
    noteMeta?: number;
  };
  checksums: Record<string, string>;
}

/** 一页 OCR 人工纠错（P1-1.3）。它是用户数据：重新识别不可能再生成同一份。 */
export interface OCRCorrectionRow {
  ownerKind: string;
  ownerId: string;
  relativePath: string;
  page: number;
  correctedText: string;
  text: string;
  provider: string;
  confidence: number | null;
  updatedAt: number;
}

export interface RestoredBackup {
  manifest: BackupManifest;
  cards: KnowledgeCard[];
  materials: RawMaterial[];
  settings: SettingsFile | null;
  artifacts: Artifact[];
  media: Map<string, Uint8Array>;
  notes: Note[];
  knowledgeBases: KnowledgeBase[];
  kbMembership: Record<string, number>;
  uncheckedMediaPaths?: string[];
  r4?: unknown;
  noteRevisions?: NoteRevision[];
  subscriptions?: SubscriptionSnapshot;
  mail?: MailSnapshot;
  reviewHistory?: ReviewHistorySnapshot;
  searchHistory?: string[];
  deletedRecords?: DeletedRecordsSnapshot;
  snapshots?: Array<Record<string, unknown>>;
  ocrCorrections?: OCRCorrectionRow[];
  noteProperties?: unknown;
  noteMeta?: unknown;
}
