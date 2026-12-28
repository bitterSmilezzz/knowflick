import type { KnowledgeCard } from "../card";
import type { RawMaterial, Artifact } from "../../shell/store";
import type { NoteRevision } from "../note";
import { validateSearchHistorySnapshot } from "../searchHistory";
import { sha256Hex } from "../sha256";
import {
  exactKeys,
  isBackupMediaPath,
  type DeletedRecordsSnapshot,
  type MailSnapshot,
  type OCRCorrectionRow,
  type SubscriptionSnapshot,
} from "./constants";

const MAIL_REASONS = ["邮件大小超过导入上限", "无法读取邮件正文或 MIME 结构"];
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/;
const CONTROL = /[\u0000-\u001f\u007f-\u009f]/;
const DELETED_MATERIAL_KEYS = "id sourceType title sourceUrl rawText cleanedMarkdown contentHash mediaPath mediaSizeBytes metadataJson inboxStatus createdAt updatedAt".split(" ");

export const R4_TABLES = ["projects", "goals", "profile_claims", "profile_denials", "project_members", "goal_evidence"] as const;

export function validateMailSnapshot(value: unknown, materials: RawMaterial[]): MailSnapshot {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("邮箱备份快照格式无效");
  const snapshot = value as Record<string, unknown>;
  if (Object.keys(snapshot).sort().join(",") !== "accounts,imports,materialBindings,rejected,syncStates,version" || snapshot.version !== 1 || !Array.isArray(snapshot.accounts) || !Array.isArray(snapshot.syncStates) || !Array.isArray(snapshot.imports) || !Array.isArray(snapshot.rejected) || !snapshot.materialBindings || typeof snapshot.materialBindings !== "object" || Array.isArray(snapshot.materialBindings)) throw new Error("邮箱备份版本或清单无效");
  const accounts = new Set<string>();
  const sync = new Set<string>();
  const imports = new Set<string>();
  const rejected = new Set<string>();
  const materialIds = new Set<string>();
  const packageMaterials = new Map<string, RawMaterial>();
  for (const material of materials) {
    if (!material || typeof material.id !== "string" || !material.id || packageMaterials.has(material.id)) throw new Error("邮件来源素材清单无效");
    packageMaterials.set(material.id, material);
  }
  const time = (n: unknown) => Number.isSafeInteger(n) && (n as number) >= 0;
  const optionalTime = (n: unknown) => n === null || time(n);
  const uid = (n: unknown) => Number.isSafeInteger(n) && (n as number) >= 1 && (n as number) <= 0xffffffff;
  const label = (n: unknown, max: number) => typeof n === "string" && n.length > 0 && new TextEncoder().encode(n).length <= max && !CONTROL.test(n);
  for (const item of snapshot.accounts) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("邮箱账号数据无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "config,createdAt,lastSyncAt,lastUid,uidValidity" || !row.config || typeof row.config !== "object" || Array.isArray(row.config)) throw new Error("邮箱账号字段无效");
    const config = row.config as Record<string, unknown>;
    if (Object.keys(config).sort().join(",") !== "email,folder,host,id,name,port,syncIntervalMinutes,syncLimit,username" || typeof config.id !== "string" || !UUID.test(config.id) || accounts.has(config.id) ||
        !label(config.name, 200) || typeof config.email !== "string" || !label(config.email, 320) || !config.email.includes("@") || typeof config.host !== "string" || !label(config.host, 253) || !/^[\x21-\x7e]+$/.test(config.host) || /[/\\:@[\]"'<>]/.test(config.host) ||
        !Number.isSafeInteger(config.port) || (config.port as number) < 1 || (config.port as number) > 65535 || !label(config.username, 320) || !label(config.folder, 512) ||
        !Number.isSafeInteger(config.syncLimit) || (config.syncLimit as number) < 1 || (config.syncLimit as number) > 200 || !Number.isSafeInteger(config.syncIntervalMinutes) || (config.syncIntervalMinutes as number) !== 0 && ((config.syncIntervalMinutes as number) < 5 || (config.syncIntervalMinutes as number) > 1440) ||
        !time(row.createdAt) || !optionalTime(row.lastSyncAt) || row.uidValidity !== null && !uid(row.uidValidity) || !Number.isSafeInteger(row.lastUid) || (row.lastUid as number) < 0 || (row.lastUid as number) > 0xffffffff) throw new Error("邮箱账号字段无效或重复");
    accounts.add(config.id);
  }
  for (const item of snapshot.syncStates) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("邮箱同步状态无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "accountId,historyBefore,historyComplete,lastAttemptAt" || typeof row.accountId !== "string" || !UUID.test(row.accountId) || sync.has(row.accountId) || row.historyBefore !== null && !uid(row.historyBefore) || typeof row.historyComplete !== "boolean" || !optionalTime(row.lastAttemptAt)) throw new Error("邮箱同步状态字段无效或重复");
    sync.add(row.accountId);
  }
  for (const id of accounts) if (!sync.has(id)) throw new Error("邮箱账号缺少同步状态");
  const keyOf = (row: Record<string, unknown>) => JSON.stringify([row.accountId, row.folder, row.uidValidity, row.uid]);
  for (const item of snapshot.imports) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("邮件去重记录无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "accountId,folder,materialId,messageId,uid,uidValidity" || typeof row.accountId !== "string" || !UUID.test(row.accountId) || !label(row.folder, 512) || !uid(row.uidValidity) || !uid(row.uid) || typeof row.messageId !== "string" || new TextEncoder().encode(row.messageId).length > 4096 || CONTROL.test(row.messageId) || !label(row.materialId, 512) || imports.has(keyOf(row))) throw new Error("邮件去重记录字段无效或重复");
    imports.add(keyOf(row)); materialIds.add(row.materialId as string);
  }
  for (const item of snapshot.rejected) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("邮件隔离记录无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "accountId,folder,reason,rejectedAt,uid,uidValidity" || typeof row.accountId !== "string" || !UUID.test(row.accountId) || !label(row.folder, 512) || !uid(row.uidValidity) || !uid(row.uid) || !MAIL_REASONS.includes(row.reason as string) || !time(row.rejectedAt) || rejected.has(keyOf(row)) || imports.has(keyOf(row))) throw new Error("邮件隔离记录字段无效或冲突");
    rejected.add(keyOf(row));
  }
  const bindings = snapshot.materialBindings as Record<string, unknown>;
  if (Object.keys(bindings).sort().join("\n") !== [...materialIds].sort().join("\n")) throw new Error("邮件素材绑定清单与去重记录不一致");
  for (const [id, raw] of Object.entries(bindings)) {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) throw new Error("邮件素材绑定无效");
    const binding = raw as Record<string, unknown>;
    if (Object.keys(binding).sort().join(",") !== "fingerprint,state" || !["active", "deleted", "missing"].includes(binding.state as string) ||
        (binding.state === "missing" ? binding.fingerprint !== null : typeof binding.fingerprint !== "string" || !/^[0-9a-f]{64}$/.test(binding.fingerprint))) throw new Error("邮件素材绑定字段无效");
    const material = packageMaterials.get(id);
    if (binding.state === "active") {
      if (!material) throw new Error("邮箱去重记录引用的有效素材未纳入备份");
      const actual = mailMaterialFingerprint(material, 0);
      if (actual !== binding.fingerprint) throw new Error("邮箱去重记录引用的素材与备份正文不一致");
    } else if (material) throw new Error("邮件去重记录的来源状态与素材备份不一致");
  }
  return value as MailSnapshot;
}

function mailMaterialFingerprint(material: RawMaterial, deleted: 0 | 1): string {
  return sha256Hex(JSON.stringify([
    material.id, material.sourceType, material.title, material.sourceUrl ?? null,
    material.rawText, material.cleanedMarkdown ?? null, material.contentHash,
    material.mediaPath ?? null, material.mediaSizeBytes ?? 0, material.metadataJson,
    material.inboxStatus, material.createdAt, material.updatedAt, deleted,
  ]));
}

export function validateDeletedMailBindings(mail: MailSnapshot | undefined, deletedRecords: DeletedRecordsSnapshot | undefined): void {
  if (!mail || !deletedRecords) return;
  const deletedById = new Map(deletedRecords.materials.map(({ material }) => [material.id, material]));
  for (const [id, binding] of Object.entries(mail.materialBindings)) {
    const deletedMaterial = deletedById.get(id);
    if (binding.state === "deleted") {
      if (!deletedMaterial) throw new Error("v11 邮件去重记录引用的已删除素材未纳入回收站快照");
      if (binding.fingerprint !== mailMaterialFingerprint(deletedMaterial, 1)) throw new Error("v11 邮件素材指纹与回收站原件不一致");
    } else if (binding.state === "missing" && deletedMaterial) {
      throw new Error("v11 邮件素材缺失状态与回收站快照冲突");
    }
  }
}

export function mailSourcesWithoutOriginal(
  mail: MailSnapshot | null | undefined,
  deletedRecords: DeletedRecordsSnapshot | null | undefined = null,
): number {
  if (!mail) return 0;
  const includedDeletedIds = new Set(deletedRecords?.materials.map(({ material }) => material.id) ?? []);
  return Object.entries(mail.materialBindings).filter(([id, binding]) =>
    binding.state === "missing" || (binding.state === "deleted" && !includedDeletedIds.has(id))
  ).length;
}

function safeSubscriptionTarget(type: string, target: string): boolean {
  if (target.length > 8192 || /[\u0000-\u001f\u007f-\u009f]/.test(target)) return false;
  if (type === "rss" || type === "tech_board") {
    try {
      const parsed = new URL(target);
      return ["http:", "https:"].includes(parsed.protocol) && !parsed.username && !parsed.password && !parsed.href.includes("?") && !parsed.href.includes("#");
    } catch { return false; }
  }
  if (type === "github_release") return /^[a-z0-9_.-]+\/[a-z0-9_.-]+$/i.test(target);
  if (type === "github_trending") return /^[a-z0-9+#.-]*$/i.test(target);
  return false;
}

export function validateSubscriptions(value: unknown): SubscriptionSnapshot {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("订阅快照结构无效");
  const snapshot = value as Record<string, unknown>;
  if (Object.keys(snapshot).sort().join(",") !== "excludedCount,items,version" || snapshot.version !== 1 || !Array.isArray(snapshot.items) || !Number.isSafeInteger(snapshot.excludedCount) || (snapshot.excludedCount as number) < 0) throw new Error("订阅快照字段无效");
  const ids = new Set<string>();
  for (const item of snapshot.items) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("订阅记录无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "createdAt,id,intervalMinutes,isActive,lastPolledAt,targetUrl,title,type" ||
        typeof row.id !== "string" || !row.id || ids.has(row.id) || typeof row.type !== "string" || typeof row.title !== "string" || typeof row.targetUrl !== "string" ||
        !safeSubscriptionTarget(row.type as string, row.targetUrl as string) || typeof row.isActive !== "boolean" || !Number.isSafeInteger(row.intervalMinutes) || (row.intervalMinutes as number) <= 0 || !Number.isSafeInteger(row.createdAt) ||
        (row.lastPolledAt !== null && !Number.isSafeInteger(row.lastPolledAt))) throw new Error("订阅记录字段无效或重复");
    ids.add(row.id);
  }
  return value as SubscriptionSnapshot;
}

export function validateNoteRevisions(value: unknown, notes: unknown): NoteRevision[] {
  if (!Array.isArray(value) || !Array.isArray(notes)) throw new Error("笔记历史结构无效");
  const byId = new Map<string, { currentRevision: number; title: string; bodyMd: string }>();
  for (const item of notes) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("备份笔记结构无效");
    const n = item as Record<string, unknown>;
    if (typeof n.id !== "string" || !n.id || byId.has(n.id) || !Number.isSafeInteger(n.currentRevision) || (n.currentRevision as number) < 1 || typeof n.title !== "string" || typeof n.bodyMd !== "string") throw new Error("备份笔记标识或修订无效");
    byId.set(n.id, { currentRevision: n.currentRevision as number, title: n.title, bodyMd: n.bodyMd });
  }
  const seen = new Set<string>();
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("笔记历史结构无效");
    const r = item as Record<string, unknown>;
    if (Object.keys(r).sort().join(",") !== "bodyMd,noteId,revision,savedAt,title" || typeof r.noteId !== "string" || typeof r.title !== "string" || typeof r.bodyMd !== "string" || !Number.isSafeInteger(r.revision) || !Number.isSafeInteger(r.savedAt)) throw new Error("笔记历史字段无效");
    const note = byId.get(r.noteId);
    const revision = r.revision as number;
    const key = JSON.stringify([r.noteId, revision]);
    if (!note || revision < 1 || revision > note.currentRevision || seen.has(key)) throw new Error("笔记历史引用或修订号无效");
    if (revision === note.currentRevision && (r.title !== note.title || r.bodyMd !== note.bodyMd)) throw new Error("当前笔记与历史修订不一致");
    seen.add(key);
  }
  return value as NoteRevision[];
}

export function r4Counts(value: unknown): Record<string, number> {
  if (!value || typeof value !== "object" || Array.isArray(value)) throw new Error("项目与画像快照格式无效");
  const snapshot = value as Record<string, unknown>;
  if (snapshot.version !== 1 || !snapshot.tables || typeof snapshot.tables !== "object" || Array.isArray(snapshot.tables)) throw new Error("项目与画像快照版本或表清单无效");
  const tables = snapshot.tables as Record<string, unknown>;
  if (Object.keys(tables).length !== R4_TABLES.length || R4_TABLES.some((name) => !Array.isArray(tables[name]))) throw new Error("项目与画像快照表清单无效");
  return Object.fromEntries(R4_TABLES.map((name) => [name, (tables[name] as unknown[]).length]));
}

/** Called only after desktop validation has checked the R4 wire structure. */
export function r4SourceBinding(value: unknown, kind: "material" | "card" | "note", id: string): { protected: boolean; fingerprint: string | null } {
  const snapshot = value as { note_bindings: Record<string, string>; evidence_bindings: Record<string, string | null>; profile_bindings: Record<string, { material: string | null; card: string | null; note: string | null }> };
  if (kind === "note" && Object.hasOwn(snapshot.note_bindings, id)) return { protected: true, fingerprint: snapshot.note_bindings[id] };
  const key = `${kind}\n${id}`;
  if (Object.hasOwn(snapshot.evidence_bindings, key)) return { protected: true, fingerprint: snapshot.evidence_bindings[key] };
  if (Object.hasOwn(snapshot.profile_bindings, id)) return { protected: true, fingerprint: snapshot.profile_bindings[id][kind] };
  return { protected: false, fingerprint: null };
}

export function validateDeletedRecords(
  value: unknown,
  activeMaterials: unknown[],
  activeCards: unknown[],
  activeArtifacts: unknown[],
): DeletedRecordsSnapshot {
  const fail = (): never => { throw new Error("回收站快照结构无效或与活动记录冲突"); };
  if (!value || typeof value !== "object" || Array.isArray(value)) fail();
  const snapshot = value as Record<string, unknown>;
  if (!exactKeys(snapshot, ["version", "materials", "cards", "artifacts"]) || snapshot.version !== 1 ||
      !Array.isArray(snapshot.materials) || !Array.isArray(snapshot.cards) || !Array.isArray(snapshot.artifacts)) fail();

  const validTime = (time: unknown) => time === null || (Number.isSafeInteger(time) && (time as number) >= 0);
  const idsOf = (items: unknown[]): Set<string> => {
    const ids = new Set<string>();
    for (const item of items) {
      if (!item || typeof item !== "object" || Array.isArray(item)) fail();
      const id = (item as Record<string, unknown>).id;
      if (typeof id !== "string" || !id.trim() || ids.has(id)) fail();
      ids.add(id as string);
    }
    return ids;
  };
  const activeMaterialIds = idsOf(activeMaterials);
  const materialIds = new Set(activeMaterialIds);
  const materials = (snapshot.materials as unknown[]).map((raw: unknown) => {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) fail();
    const record = raw as Record<string, unknown>;
    if (!exactKeys(record, ["material", "deletedAt"]) || !validTime(record.deletedAt) ||
        !record.material || typeof record.material !== "object" || Array.isArray(record.material)) fail();
    const material = record.material as Record<string, unknown>;
    if (!exactKeys(material, DELETED_MATERIAL_KEYS) ||
        typeof material.id !== "string" || !material.id.trim() || materialIds.has(material.id) ||
        typeof material.sourceType !== "string" || typeof material.title !== "string" ||
        material.sourceUrl !== null && typeof material.sourceUrl !== "string" || typeof material.rawText !== "string" ||
        material.cleanedMarkdown !== null && typeof material.cleanedMarkdown !== "string" || typeof material.contentHash !== "string" ||
        material.mediaPath !== null && (typeof material.mediaPath !== "string" || !isBackupMediaPath(material.mediaPath)) ||
        !Number.isSafeInteger(material.mediaSizeBytes) || (material.mediaSizeBytes as number) < 0 || typeof material.metadataJson !== "string" ||
        !["inbox", "processed", "dismissed"].includes(material.inboxStatus as string) ||
        !Number.isSafeInteger(material.createdAt) || (material.createdAt as number) < 0 || !Number.isSafeInteger(material.updatedAt) || (material.updatedAt as number) < 0) fail();
    materialIds.add(material.id as string);
    return { material: material as unknown as RawMaterial, deletedAt: record.deletedAt as number | null };
  });

  const cardIds = idsOf(activeCards);
  const cards = (snapshot.cards as unknown[]).map((raw: unknown) => {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) fail();
    const record = raw as Record<string, unknown>;
    if (!exactKeys(record, ["card", "deletedAt"]) || !validTime(record.deletedAt) || !record.card || typeof record.card !== "object" || Array.isArray(record.card)) fail();
    const card = record.card as Record<string, unknown>;
    if (!exactKeys(card, ["id", "materialId", "category", "headline", "summary", "details", "links", "tags", "source", "createdAt", "editedAt", "seenAt", "swiped", "isFavorite", "favoritedAt", "reviewCount", "masteryLevel", "lastReviewedAt", "repetition", "intervalDays", "easeFactor", "stability", "difficulty", "subject", "branch", "level", "track", "orderKey", "prereq"]) ||
        typeof card.id !== "string" || !card.id.trim() || cardIds.has(card.id) ||
        card.materialId !== null && typeof card.materialId !== "string" ||
        !["category", "headline", "summary", "details"].every((key) => typeof card[key] === "string") ||
        !Array.isArray(card.links) || !card.links.every((link) => !!link && typeof link === "object" && !Array.isArray(link) &&
          exactKeys(link as Record<string, unknown>, ["title", "url"]) && typeof (link as Record<string, unknown>).title === "string" && typeof (link as Record<string, unknown>).url === "string") ||
        !Array.isArray(card.tags) || !card.tags.every((tag) => typeof tag === "string") ||
        !Array.isArray(card.prereq) || !card.prereq.every((item) => typeof item === "string") ||
        !["seed", "ai", "imported"].includes(card.source as string) ||
        !Number.isSafeInteger(card.createdAt) || (card.createdAt as number) < 0 ||
        !["editedAt", "seenAt", "favoritedAt", "lastReviewedAt"].every((key) => validTime(card[key])) ||
        card.swiped !== null && !["left", "right", "skip"].includes(card.swiped as string) || typeof card.isFavorite !== "boolean" ||
        !["reviewCount", "masteryLevel", "repetition"].every((key) => Number.isSafeInteger(card[key]) && (card[key] as number) >= 0) ||
        !["intervalDays", "easeFactor", "stability", "difficulty"].every((key) => typeof card[key] === "number" && Number.isFinite(card[key])) ||
        !["subject", "branch", "track", "orderKey"].every((key) => card[key] === null || typeof card[key] === "string") ||
        card.level !== null && (!Number.isSafeInteger(card.level) || (card.level as number) < 1 || (card.level as number) > 5)) fail();
    cardIds.add(card.id as string);
    return { card: card as unknown as KnowledgeCard, deletedAt: record.deletedAt as number | null };
  });

  const availableMaterialIds = new Set(materialIds);
  const artifactIds = idsOf(activeArtifacts);
  const artifacts = (snapshot.artifacts as unknown[]).map((raw: unknown) => {
    if (!raw || typeof raw !== "object" || Array.isArray(raw)) fail();
    const artifact = raw as Record<string, unknown>;
    if (!exactKeys(artifact, ["id", "artifactType", "title", "contentMarkdown", "sourceCardIds", "sourceNoteIds", "dateScopeStart", "dateScopeEnd", "createdAt", "updatedAt", "isDeleted"]) ||
        typeof artifact.id !== "string" || !artifact.id.trim() || artifactIds.has(artifact.id) || artifact.isDeleted !== true ||
        typeof artifact.artifactType !== "string" || typeof artifact.title !== "string" || typeof artifact.contentMarkdown !== "string" ||
        !Array.isArray(artifact.sourceCardIds) || !artifact.sourceCardIds.every((id) => typeof id === "string") ||
        !Array.isArray(artifact.sourceNoteIds) || !artifact.sourceNoteIds.every((id) => typeof id === "string") ||
        !validTime(artifact.dateScopeStart) || !validTime(artifact.dateScopeEnd) ||
        !Number.isSafeInteger(artifact.createdAt) || (artifact.createdAt as number) < 0 ||
        !Number.isSafeInteger(artifact.updatedAt) || (artifact.updatedAt as number) < 0) fail();
    artifactIds.add(artifact.id as string);
    return artifact as unknown as Artifact;
  });
  for (const record of cards) {
    if (record.card.materialId !== null && record.card.materialId !== undefined && !availableMaterialIds.has(record.card.materialId)) fail();
  }
  return { version: 1, materials, cards, artifacts };
}

export function parseSearchHistoryJson(content: string): string[] {
  try {
    return validateSearchHistorySnapshot(JSON.parse(content) as unknown);
  } catch {
    throw new Error("搜索历史快照格式无效");
  }
}

export function validateSnapshots(value: unknown): Array<Record<string, unknown>> {
  if (!Array.isArray(value)) throw new Error("网页快照清单格式无效");
  const seen = new Set<string>();
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("网页快照记录格式无效");
    const row = item as Record<string, unknown>;
    const keys = Object.keys(row).sort().join(",");
    if (keys !== "capturedAt,contentHash,htmlPath,sourceId,textPath") throw new Error("网页快照记录字段无效");
    if (typeof row.sourceId !== "string" || !row.sourceId) throw new Error("网页快照记录缺少来源标识");
    if (!Number.isSafeInteger(row.capturedAt) || (row.capturedAt as number) <= 0) throw new Error("网页快照记录的抓取时间无效");
    if (typeof row.contentHash !== "string" || !row.contentHash) throw new Error("网页快照记录缺少内容指纹");
    if (typeof row.htmlPath !== "string" || !isBackupMediaPath(row.htmlPath)) throw new Error("网页快照记录的正文路径无效");
    if (row.textPath !== null && (typeof row.textPath !== "string" || !isBackupMediaPath(row.textPath))) throw new Error("网页快照记录的文本路径无效");
    const key = `${row.sourceId}\n${row.capturedAt}`;
    if (seen.has(key)) throw new Error("网页快照记录重复");
    seen.add(key);
  }
  return value as Array<Record<string, unknown>>;
}

export function validateOCRCorrections(value: unknown): OCRCorrectionRow[] {
  if (!Array.isArray(value)) throw new Error("文字识别纠错清单格式无效");
  const seen = new Set<string>();
  for (const item of value) {
    if (!item || typeof item !== "object" || Array.isArray(item)) throw new Error("文字识别纠错记录格式无效");
    const row = item as Record<string, unknown>;
    if (Object.keys(row).sort().join(",") !== "confidence,correctedText,ownerId,ownerKind,page,provider,relativePath,text,updatedAt") {
      throw new Error("文字识别纠错记录字段无效");
    }
    if (!["material", "note"].includes(String(row.ownerKind))) throw new Error("文字识别纠错记录的归属类型无效");
    if (typeof row.ownerId !== "string" || !row.ownerId) throw new Error("文字识别纠错记录缺少归属标识");
    if (typeof row.relativePath !== "string" || !isBackupMediaPath(row.relativePath)) throw new Error("文字识别纠错记录的附件路径无效");
    if (!Number.isSafeInteger(row.page) || (row.page as number) < 1) throw new Error("文字识别纠错记录的页码无效");
    if (typeof row.correctedText !== "string" || !row.correctedText.trim()) throw new Error("文字识别纠错记录的纠错文本不能为空");
    const key = `${row.ownerKind}\n${row.ownerId}\n${row.relativePath}\n${row.page}`;
    if (seen.has(key)) throw new Error("文字识别纠错记录重复");
    seen.add(key);
  }
  return value as OCRCorrectionRow[];
}

export function countBackupNoteMeta(raw: unknown): number {
  const snapshot = raw as Record<string, unknown> | null;
  if (!snapshot || typeof snapshot !== "object" || Array.isArray(snapshot)) {
    throw new Error("笔记结构数据快照格式无效");
  }
  let total = 0;
  for (const key of ["tags", "noteTags", "aliases", "views", "types", "typeMembers", "verifications", "verificationLog"]) {
    const value = snapshot[key];
    if (!Array.isArray(value)) throw new Error("笔记结构数据快照缺少 " + key);
    total += value.length;
  }
  return total;
}

export function countBackupProperties(raw: unknown): number {
  const snapshot = raw as { properties?: unknown; values?: unknown } | null;
  if (!Array.isArray(snapshot?.properties) || !Array.isArray(snapshot.values)) {
    throw new Error("笔记属性快照格式无效");
  }
  return snapshot.properties.length + snapshot.values.length;
}
