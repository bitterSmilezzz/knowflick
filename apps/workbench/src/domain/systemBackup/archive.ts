import type { KnowledgeCard } from "../card";
import { cardFromJson } from "../card";
import type { RawMaterial, Artifact } from "../../shell/store";
import type { KnowledgeBase, Note, NoteRevision } from "../note";
import { noteFromJson } from "../note";
import type { SettingsFile } from "../settings";
import { parseSettings, encodeSettings } from "../settings";
import { createZipArchive } from "../markdownExport";
import { sha256Hex } from "../sha256";
import { validateReviewHistory, type ReviewHistorySnapshot } from "../reviewHistory";
import { validateSearchHistorySnapshot } from "../searchHistory";
import {
  BACKUP_BROWSER_FORMAT_GAP,
  BACKUP_FORMAT_GAP,
  BACKUP_V5_FORMAT_GAP,
  BACKUP_V6_FORMAT_GAP,
  BACKUP_V6_NO_R4_GAP,
  BACKUP_V7_FORMAT_GAP,
  BACKUP_V7_NO_R4_GAP,
  BACKUP_V8_FORMAT_GAP,
  BACKUP_V8_NO_R4_GAP,
  BACKUP_V9_FORMAT_GAP,
  BACKUP_V9_NO_R4_GAP,
  BACKUP_V10_FORMAT_GAP,
  BACKUP_V10_NO_R4_GAP,
  BACKUP_V11_FORMAT_GAP,
  BACKUP_V11_NO_R4_GAP,
  computeChecksum,
  isBackupMediaPath,
  legacyFnvChecksum,
  snapshotCountMismatch,
  type BackupManifest,
  type DeletedRecordsSnapshot,
  type MailSnapshot,
  type OCRCorrectionRow,
  type RestoredBackup,
  type SubscriptionSnapshot,
} from "./constants";
import {
  R4_TABLES,
  countBackupNoteMeta,
  countBackupProperties,
  mailSourcesWithoutOriginal,
  parseSearchHistoryJson,
  r4Counts,
  validateDeletedMailBindings,
  validateDeletedRecords,
  validateMailSnapshot,
  validateNoteRevisions,
  validateOCRCorrections,
  validateSnapshots,
  validateSubscriptions,
} from "./validators";

/**
 * 将整套知识库打包生成系统级无损备份包 (.kfbackup / zip)
 */
export function createKfBackupArchive(
  materials: RawMaterial[],
  cards: KnowledgeCard[],
  settingsFile: SettingsFile,
  artifacts: Artifact[] = [],
  media: Map<string, Uint8Array> = new Map(),
  notes: Note[] = [],
  knowledgeBases: KnowledgeBase[] = [],
  kbMembership: Record<string, number> = {},
  r4: unknown = null,
  noteRevisions: NoteRevision[] | null = null,
  subscriptions: SubscriptionSnapshot | null = null,
  mail: MailSnapshot | null = null,
  reviewHistory: ReviewHistorySnapshot | null = null,
  searchHistory: string[] | null = null,
  deletedRecords: DeletedRecordsSnapshot | null = null,
  browserSearchHistory: string[] | null = null,
  snapshots: unknown[] | null = null,
  ocrCorrections: unknown[] | null = null,
  noteProperties: unknown | null = null,
  noteMeta: unknown | null = null
): Uint8Array {
  const now = Date.now();
  const cardsStr = JSON.stringify(cards, null, 2);
  const materialsStr = JSON.stringify(materials, null, 2);
  const settingsStr = stripSecrets(encodeSettings(settingsFile));
  const artifactsStr = JSON.stringify(artifacts, null, 2);

  const notesStr = JSON.stringify(notes, null, 2);
  const kbsStr = JSON.stringify({ knowledgeBases, membership: kbMembership }, null, 2);
  const r4Str = r4 === null && noteRevisions === null ? null : JSON.stringify(r4, null, 2);
  const counts = r4 === null ? undefined : r4Counts(r4);
  const historyStr = noteRevisions === null ? null : JSON.stringify(validateNoteRevisions(noteRevisions, notes), null, 2);
  if (subscriptions !== null && historyStr === null) throw new Error("订阅备份需要笔记历史快照");
  const subscriptionsStr = subscriptions === null ? null : JSON.stringify(validateSubscriptions(subscriptions), null, 2);
  if (mail !== null && (subscriptionsStr === null || historyStr === null)) throw new Error("邮箱备份需要订阅与笔记历史快照");
  const mailSnapshot = mail === null ? null : validateMailSnapshot(mail, materials);
  const mailStr = mailSnapshot === null ? null : JSON.stringify(mailSnapshot, null, 2);
  if (reviewHistory !== null && (mailStr === null || subscriptionsStr === null || historyStr === null)) throw new Error("逐次复习历史备份需要邮箱、订阅与笔记历史快照");
  const reviewHistoryStr = reviewHistory === null ? null : JSON.stringify(validateReviewHistory(reviewHistory), null, 2);
  if (searchHistory !== null && reviewHistoryStr === null) throw new Error("搜索历史备份需要 v9 前置快照");
  const searchHistoryStr = searchHistory === null ? null : JSON.stringify(validateSearchHistorySnapshot(searchHistory), null, 2);
  if (deletedRecords !== null && searchHistoryStr === null) throw new Error("回收站备份需要 v10 前置快照");
  const deletedRecordsSnapshot = deletedRecords === null ? null : validateDeletedRecords(deletedRecords, materials, cards, artifacts);
  const deletedRecordsStr = deletedRecordsSnapshot === null ? null : JSON.stringify(deletedRecordsSnapshot, null, 2);
  if (browserSearchHistory !== null && (searchHistoryStr !== null || r4Str !== null || historyStr !== null || subscriptionsStr !== null || mailStr !== null || reviewHistoryStr !== null || deletedRecordsStr !== null)) {
    throw new Error("浏览器搜索历史必须使用独立的浏览器备份分支");
  }
  const browserSearchHistoryStr = browserSearchHistory === null ? null : JSON.stringify(validateSearchHistorySnapshot(browserSearchHistory), null, 2);
  if (snapshots !== null && deletedRecordsStr === null) throw new Error("网页快照备份需要 v11 前置快照");
  const snapshotsStr = snapshots === null ? null : JSON.stringify(validateSnapshots(snapshots), null, 2);
  if (ocrCorrections !== null && deletedRecordsStr === null) throw new Error("文字识别纠错备份需要 v11 前置快照");
  const ocrCorrectionsStr = ocrCorrections === null ? null : JSON.stringify(validateOCRCorrections(ocrCorrections), null, 2);
  const propertyCount = noteProperties === null ? 0 : countBackupProperties(noteProperties);
  if (propertyCount > 0 && deletedRecordsStr === null) throw new Error("笔记属性备份需要 v11 桌面备份基础");
  const notePropertiesStr = propertyCount === 0 ? null : JSON.stringify(noteProperties, null, 2);
  const noteMetaCount = noteMeta === null ? 0 : countBackupNoteMeta(noteMeta);
  if (noteMetaCount > 0 && deletedRecordsStr === null) throw new Error("笔记结构数据备份需要 v11 桌面备份基础");
  const noteMetaStr = noteMetaCount === 0 ? null : JSON.stringify(noteMeta, null, 2);
  validateDeletedMailBindings(mailSnapshot ?? undefined, deletedRecordsSnapshot ?? undefined);
  for (const path of media.keys()) {
    if (!isBackupMediaPath(path)) throw new Error("附件路径无效，无法生成备份");
  }

  const manifest: BackupManifest = {
    format: "knowflick-backup",
    schemaVersion: noteMetaStr !== null ? 15 : notePropertiesStr !== null ? 14 : snapshotsStr !== null || ocrCorrectionsStr !== null ? 13 : browserSearchHistoryStr !== null ? 12 : deletedRecordsStr !== null ? 11 : searchHistoryStr !== null ? 10 : reviewHistoryStr !== null ? 9 : mailStr !== null ? 8 : subscriptionsStr !== null ? 7 : historyStr !== null ? 6 : r4Str === null ? 4 : 5,
    ...(browserSearchHistoryStr === null ? {} : { profile: "browser" as const }),
    appName: "KnowFlick",
    appVersion: "0.1.0",
    exportedAt: now,
    exportedAtIso: new Date(now).toISOString(),
    limitations: [browserSearchHistoryStr !== null ? BACKUP_BROWSER_FORMAT_GAP : deletedRecordsStr !== null ? (r4 === null ? BACKUP_V11_NO_R4_GAP : BACKUP_V11_FORMAT_GAP) : searchHistoryStr !== null ? (r4 === null ? BACKUP_V10_NO_R4_GAP : BACKUP_V10_FORMAT_GAP) : reviewHistoryStr !== null ? (r4 === null ? BACKUP_V9_NO_R4_GAP : BACKUP_V9_FORMAT_GAP) : mailStr !== null ? (r4 === null ? BACKUP_V8_NO_R4_GAP : BACKUP_V8_FORMAT_GAP) : subscriptionsStr !== null ? (r4 === null ? BACKUP_V7_NO_R4_GAP : BACKUP_V7_FORMAT_GAP) : historyStr !== null ? (r4 === null ? BACKUP_V6_NO_R4_GAP : BACKUP_V6_FORMAT_GAP) : r4Str === null ? BACKUP_FORMAT_GAP : BACKUP_V5_FORMAT_GAP, ...(subscriptions?.excludedCount ? [`${subscriptions.excludedCount} 条订阅因地址含参数或格式不支持而未纳入`] : []), ...(mailSnapshot && mailSourcesWithoutOriginal(mailSnapshot, deletedRecordsSnapshot) > 0 ? [`${mailSourcesWithoutOriginal(mailSnapshot, deletedRecordsSnapshot)} 条邮箱导入记录指向已删除或缺失且原件未纳入本包的素材`] : [])],
    stats: {
      cards: cards.length,
      materials: materials.length,
      artifacts: artifacts.length,
      media: media.size,
      notes: notes.length,
      knowledgeBases: knowledgeBases.length,
      ...(counts ? { r4: counts } : {}),
      ...(noteRevisions === null ? {} : { noteRevisions: noteRevisions.length }),
      ...(subscriptions === null ? {} : { subscriptions: subscriptions.items.length, subscriptionsExcluded: subscriptions.excludedCount }),
      ...(mail === null ? {} : { mailAccounts: mail.accounts.length, mailSyncStates: mail.syncStates.length, mailImports: mail.imports.length, mailRejected: mail.rejected.length }),
      ...(reviewHistory === null ? {} : { reviewEvents: reviewHistory.events.length }),
      ...(searchHistoryStr === null && browserSearchHistoryStr === null ? {} : { searchHistory: (browserSearchHistory ?? searchHistory)!.length }),
      ...(deletedRecords === null ? {} : { deletedMaterials: deletedRecords.materials.length, deletedCards: deletedRecords.cards.length, deletedArtifacts: deletedRecords.artifacts.length }),
      ...(snapshotsStr === null ? {} : { snapshots: (snapshots ?? []).length }),
      ...(ocrCorrectionsStr === null ? {} : { ocrCorrections: (ocrCorrections ?? []).length }),
      ...(notePropertiesStr === null ? {} : { noteProperties: propertyCount }),
      ...(noteMetaStr === null ? {} : { noteMeta: noteMetaCount }),
    },
    checksums: {
      "cards.json": computeChecksum(cardsStr),
      "materials.json": computeChecksum(materialsStr),
      "settings.json": computeChecksum(settingsStr),
      "artifacts.json": computeChecksum(artifactsStr),
      "notes.json": computeChecksum(notesStr),
      "knowledge_bases.json": computeChecksum(kbsStr),
      ...(r4Str === null ? {} : { "r4.json": computeChecksum(r4Str) }),
      ...(historyStr === null ? {} : { "note_revisions.json": computeChecksum(historyStr) }),
      ...(subscriptionsStr === null ? {} : { "subscriptions.json": computeChecksum(subscriptionsStr) }),
      ...(mailStr === null ? {} : { "mail.json": computeChecksum(mailStr) }),
      ...(reviewHistoryStr === null ? {} : { "review_history.json": computeChecksum(reviewHistoryStr) }),
      ...(searchHistoryStr === null ? {} : { "search_history.json": computeChecksum(searchHistoryStr) }),
      ...(deletedRecordsStr === null ? {} : { "deleted_records.json": computeChecksum(deletedRecordsStr) }),
      ...(browserSearchHistoryStr === null ? {} : { "browser_search_history.json": computeChecksum(browserSearchHistoryStr) }),
      ...(snapshotsStr === null ? {} : { "snapshots.json": computeChecksum(snapshotsStr) }),
      ...(ocrCorrectionsStr === null ? {} : { "ocr_corrections.json": computeChecksum(ocrCorrectionsStr) }),
      ...(notePropertiesStr === null ? {} : { "note_properties.json": computeChecksum(notePropertiesStr) }),
      ...(noteMetaStr === null ? {} : { "note_meta.json": computeChecksum(noteMetaStr) }),
      ...Object.fromEntries([...media].map(([path, bytes]) => [path, `sha256:${sha256Hex(bytes)}`])),
    },
  };

  const manifestStr = JSON.stringify(manifest, null, 2);

  return createZipArchive([
    { path: "manifest.json", data: manifestStr },
    { path: "cards.json", data: cardsStr },
    { path: "materials.json", data: materialsStr },
    { path: "settings.json", data: settingsStr },
    { path: "artifacts.json", data: artifactsStr },
    { path: "notes.json", data: notesStr },
    { path: "knowledge_bases.json", data: kbsStr },
    ...(r4Str === null ? [] : [{ path: "r4.json", data: r4Str }]),
    ...(historyStr === null ? [] : [{ path: "note_revisions.json", data: historyStr }]),
    ...(subscriptionsStr === null ? [] : [{ path: "subscriptions.json", data: subscriptionsStr }]),
    ...(mailStr === null ? [] : [{ path: "mail.json", data: mailStr }]),
    ...(reviewHistoryStr === null ? [] : [{ path: "review_history.json", data: reviewHistoryStr }]),
    ...(searchHistoryStr === null ? [] : [{ path: "search_history.json", data: searchHistoryStr }]),
    ...(deletedRecordsStr === null ? [] : [{ path: "deleted_records.json", data: deletedRecordsStr }]),
    ...(browserSearchHistoryStr === null ? [] : [{ path: "browser_search_history.json", data: browserSearchHistoryStr }]),
    ...(snapshotsStr === null ? [] : [{ path: "snapshots.json", data: snapshotsStr }]),
    ...(ocrCorrectionsStr === null ? [] : [{ path: "ocr_corrections.json", data: ocrCorrectionsStr }]),
    ...(notePropertiesStr === null ? [] : [{ path: "note_properties.json", data: notePropertiesStr }]),
    ...(noteMetaStr === null ? [] : [{ path: "note_meta.json", data: noteMetaStr }]),
    ...[...media].map(([path, bytes]) => ({ path, data: bytes })),
  ]);
}

/**
 * 纯客户端解包标准 ZIP 文件 (Store 模式)
 */
export function unpackZipStore(buffer: Uint8Array): Map<string, string> {
  const bytes = unpackZipStoreBinary(buffer);
  const decoder = new TextDecoder("utf-8");
  const text = new Map<string, string>();
  for (const [name, data] of bytes) text.set(name, decoder.decode(data));
  return text;
}

/**
 * 解包并保留原始字节。
 */
export function unpackZipStoreBinary(buffer: Uint8Array): Map<string, Uint8Array> {
  const result = new Map<string, Uint8Array>();
  const view = new DataView(buffer.buffer, buffer.byteOffset, buffer.byteLength);
  const decoder = new TextDecoder("utf-8");
  let pos = 0;

  while (pos + 30 <= buffer.length) {
    const sig = view.getUint32(pos, true);
    if (sig !== 0x04034b50) break;

    const compMethod = view.getUint16(pos + 8, true);
    const compSize = view.getUint32(pos + 18, true);
    const nameLen = view.getUint16(pos + 26, true);
    const extraLen = view.getUint16(pos + 28, true);

    const nameStart = pos + 30;
    const filename = decoder.decode(buffer.subarray(nameStart, nameStart + nameLen));
    const dataStart = nameStart + nameLen + extraLen;
    if (dataStart + compSize > buffer.length) {
      throw new Error(`备份包已截断（条目 ${filename} 不完整），可能传输损坏，拒绝恢复`);
    }

    if (compMethod === 0) {
      if (result.has(filename)) {
        throw new Error(`备份包含重复条目 ${filename}，结构损坏，拒绝恢复`);
      }
      result.set(filename, buffer.slice(dataStart, dataStart + compSize));
    } else {
      throw new Error(`备份包条目 ${filename} 使用了不支持的压缩方式（${compMethod}），拒绝恢复`);
    }
    pos = dataStart + compSize;
  }

  return result;
}

/**
 * 从 .kfbackup 二进制包或 JSON 文本中无损还原整套知识库
 */
export function restoreKfBackup(input: Uint8Array | string): RestoredBackup {
  if (typeof input === "string") {
    const json = JSON.parse(input) as {
      materials?: unknown[];
      cards?: unknown[];
      settings?: unknown;
      artifacts?: unknown[];
    };
    const now = Date.now();
    const rawCards = Array.isArray(json.cards) ? json.cards : [];
    const rawMaterials = Array.isArray(json.materials) ? json.materials : [];
    const rawArtifacts = Array.isArray(json.artifacts) ? json.artifacts : [];

    const cards = rawCards.map((c) => cardFromJson(c));
    const materials = rawMaterials as RawMaterial[];
    const artifacts = rawArtifacts as Artifact[];
    const settings = json.settings ? parseSettings(JSON.stringify(json.settings)) : null;

    return {
      manifest: {
        format: "knowflick-backup",
        schemaVersion: 1,
        appName: "KnowFlick",
        appVersion: "0.1.0",
        exportedAt: now,
        exportedAtIso: new Date(now).toISOString(),
        stats: {
          cards: cards.length,
          materials: materials.length,
          artifacts: artifacts.length,
          media: 0,
          notes: 0,
          knowledgeBases: 0,
        },
        checksums: {},
      },
      cards,
      materials,
      settings,
      artifacts,
      media: new Map(),
      notes: [],
      knowledgeBases: [],
      kbMembership: {},
    };
  }

  const files = unpackZipStore(input);
  const rawFiles = unpackZipStoreBinary(input);
  const manifestRaw = files.get("manifest.json");
  if (!manifestRaw) {
    throw new Error("备份包缺少 manifest.json 元数据文件，可能不是有效的 KnowFlick 备份包");
  }

  const manifest = JSON.parse(manifestRaw) as BackupManifest;
  if (manifest.format !== "knowflick-backup") {
    throw new Error(`未知备份格式: ${manifest.format}`);
  }
  const isBrowserProfile = manifest.profile === "browser";
  if (manifest.profile !== undefined && !isBrowserProfile) throw new Error("备份包 profile 无效");
  const isBrowserV12 = manifest.schemaVersion === 12 && isBrowserProfile;
  const isDesktopV13 = (manifest.schemaVersion === 13 || manifest.schemaVersion === 14 || manifest.schemaVersion === 15) && !isBrowserProfile;
  if (!Number.isInteger(manifest.schemaVersion) || manifest.schemaVersion < 1
    || manifest.schemaVersion > 11 && !isBrowserV12 && !isDesktopV13
    || isBrowserProfile && !isBrowserV12) {
    throw new Error(`不支持的备份包版本 ${manifest.schemaVersion}（本应用支持 v1–v15 和浏览器 v12）`);
  }
  const contentVersion = isBrowserV12 ? 4 : manifest.schemaVersion;

  const checksumErrors: string[] = [];
  const coreFiles = ["cards.json", "materials.json", "settings.json", "artifacts.json", "notes.json", "knowledge_bases.json"];
  if (contentVersion >= 5) coreFiles.push("r4.json");
  if (contentVersion >= 6) coreFiles.push("note_revisions.json");
  if (contentVersion >= 7) coreFiles.push("subscriptions.json");
  if (contentVersion >= 8) coreFiles.push("mail.json");
  if (contentVersion >= 9) coreFiles.push("review_history.json");
  const legacyMissingSearch = contentVersion === 11 && !rawFiles.has("search_history.json") &&
    !Object.hasOwn(manifest.checksums ?? {}, "search_history.json") && !Object.hasOwn(manifest.stats ?? {}, "searchHistory");
  if (contentVersion >= 10 && !legacyMissingSearch) coreFiles.push("search_history.json");
  if (contentVersion >= 11) coreFiles.push("deleted_records.json");
  const declaredSnapshots = Object.hasOwn(manifest.checksums ?? {}, "snapshots.json");
  if (declaredSnapshots) coreFiles.push("snapshots.json");
  const declaredProperties = contentVersion === 14 || Object.hasOwn(manifest.checksums ?? {}, "note_properties.json");
  if (declaredProperties) coreFiles.push("note_properties.json");
  const declaredNoteMeta = Object.hasOwn(manifest.checksums ?? {}, "note_meta.json");
  if (declaredNoteMeta) coreFiles.push("note_meta.json");
  const declaredCorrections = Object.hasOwn(manifest.checksums ?? {}, "ocr_corrections.json")
    || Object.hasOwn(manifest.stats ?? {}, "ocrCorrections");
  if (declaredCorrections) coreFiles.push("ocr_corrections.json");
  if (isBrowserV12) coreFiles.push("browser_search_history.json");
  if (contentVersion >= 3) {
    for (const name of coreFiles) {
      if (!rawFiles.has(name) || !/^sha256:[0-9a-f]{64}$/.test(manifest.checksums?.[name] ?? "")) {
        checksumErrors.push(`${name}：文件或 SHA-256 校验和缺失`);
      }
    }
  }
  if (contentVersion >= 4) {
    for (const name of rawFiles.keys()) {
      if (name === "manifest.json" || coreFiles.includes(name)) continue;
      if (!isBackupMediaPath(name)) checksumErrors.push(`${name}：备份包含不支持的条目`);
      else if (!/^sha256:[0-9a-f]{64}$/.test(manifest.checksums?.[name] ?? "")) checksumErrors.push(`${name}：附件 SHA-256 校验和缺失`);
    }
  }
  for (const [file, declared] of Object.entries(manifest.checksums ?? {})) {
    const actual = rawFiles.get(file);
    if (actual === undefined) {
      checksumErrors.push(`${file}：manifest 声明了校验和但包里没有该文件`);
      continue;
    }
    const matches = typeof declared === "string" && (declared.startsWith("sha256:")
      ? `sha256:${sha256Hex(actual)}` === declared
      : contentVersion < 3 && legacyFnvChecksum(new TextDecoder("utf-8").decode(actual)) === declared);
    if (!matches) checksumErrors.push(`${file}：校验和不匹配（文件可能已被修改或损坏）`);
  }
  if (checksumErrors.length > 0) {
    throw new Error(`备份包校验失败，拒绝恢复：${checksumErrors.join("；")}`);
  }

  const statsErrors: string[] = [];
  const stats = manifest.stats ?? {};
  const subscriptions = contentVersion >= 7 ? validateSubscriptions(JSON.parse(files.get("subscriptions.json")!)) : undefined;
  const rawMail: unknown = contentVersion >= 8 ? JSON.parse(files.get("mail.json")!) : undefined;
  const reviewHistory = contentVersion >= 9 ? validateReviewHistory(JSON.parse(files.get("review_history.json")!)) : undefined;
  const searchHistory = isBrowserV12
    ? parseSearchHistoryJson(files.get("browser_search_history.json")!)
    : contentVersion >= 10 && !legacyMissingSearch ? parseSearchHistoryJson(files.get("search_history.json")!) : undefined;
  const rawActiveMaterials = JSON.parse(files.get("materials.json") ?? "[]") as unknown;
  const rawActiveCards = JSON.parse(files.get("cards.json") ?? "[]") as unknown;
  const rawActiveArtifacts = JSON.parse(files.get("artifacts.json") ?? "[]") as unknown;
  const deletedRecords = contentVersion >= 11
    ? validateDeletedRecords(JSON.parse(files.get("deleted_records.json")!),
      Array.isArray(rawActiveMaterials) ? rawActiveMaterials as RawMaterial[] : [],
      Array.isArray(rawActiveCards) ? rawActiveCards : [],
      Array.isArray(rawActiveArtifacts) ? rawActiveArtifacts as Artifact[] : [])
    : undefined;
  if (subscriptions && (!Number.isSafeInteger(stats.subscriptions) || stats.subscriptions !== subscriptions.items.length || !Number.isSafeInteger(stats.subscriptionsExcluded) || stats.subscriptionsExcluded !== subscriptions.excludedCount)) statsErrors.push("订阅快照数量不匹配");
  if (reviewHistory && (!Number.isSafeInteger(stats.reviewEvents) || stats.reviewEvents !== reviewHistory.events.length)) statsErrors.push("逐次复习事件数量不匹配");
  if (searchHistory && (!Number.isSafeInteger(stats.searchHistory) || stats.searchHistory !== searchHistory.length)) statsErrors.push("搜索历史数量不匹配");
  if (deletedRecords && (!Number.isSafeInteger(stats.deletedMaterials) || stats.deletedMaterials !== deletedRecords.materials.length ||
      !Number.isSafeInteger(stats.deletedCards) || stats.deletedCards !== deletedRecords.cards.length ||
      !Number.isSafeInteger(stats.deletedArtifacts) || stats.deletedArtifacts !== deletedRecords.artifacts.length)) statsErrors.push("回收站快照数量不匹配");
  let ocrCorrections: OCRCorrectionRow[] | undefined;
  if (declaredCorrections) {
    const raw: unknown = JSON.parse(files.get("ocr_corrections.json")!);
    const mismatch = snapshotCountMismatch(stats.ocrCorrections, raw);
    if (mismatch) statsErrors.push(mismatch.replace("网页快照", "文字识别纠错"));
    else ocrCorrections = validateOCRCorrections(raw);
  }
  let noteProperties: unknown;
  if (declaredProperties) {
    const raw: unknown = JSON.parse(files.get("note_properties.json")!);
    const count = countBackupProperties(raw);
    if (count === 0 || stats.noteProperties !== count) {
      statsErrors.push("笔记属性快照数量不匹配");
    } else noteProperties = raw;
  }
  let noteMeta: unknown;
  if (declaredNoteMeta) {
    const raw: unknown = JSON.parse(files.get("note_meta.json")!);
    const count = countBackupNoteMeta(raw);
    if (count === 0 || stats.noteMeta !== count) {
      statsErrors.push("笔记结构数据快照数量不匹配");
    } else noteMeta = raw;
  }
  let snapshots: Array<Record<string, unknown>> | undefined;
  if (declaredSnapshots) {
    const raw: unknown = JSON.parse(files.get("snapshots.json")!);
    const mismatch = snapshotCountMismatch(stats.snapshots, raw);
    if (mismatch) statsErrors.push(mismatch);
    else snapshots = validateSnapshots(raw);
  }
  let r4: unknown = undefined;
  if (contentVersion >= 5) {
    const rawR4: unknown = JSON.parse(files.get("r4.json")!);
    const declared = stats.r4;
    if (rawR4 === null && contentVersion >= 6) {
      if (declared !== undefined) statsErrors.push("项目与画像快照数量不匹配");
    } else {
      r4 = rawR4;
      const actual = r4Counts(r4);
      if (!declared || typeof declared !== "object" || Array.isArray(declared) || Object.keys(declared).length !== R4_TABLES.length ||
          R4_TABLES.some((name) => !Number.isSafeInteger(declared[name]) || declared[name] !== actual[name])) {
        statsErrors.push("项目与画像快照数量不匹配");
      }
    }
  }
  const notesRawStr = files.get("notes.json");
  const kbsRawStr = files.get("knowledge_bases.json");
  if (contentVersion >= 2) {
    if (!notesRawStr) statsErrors.push("v2+ 备份包缺少 notes.json");
    if (!kbsRawStr) statsErrors.push("v2+ 备份包缺少 knowledge_bases.json");
    if (statsErrors.length > 0) {
      throw new Error(`备份包结构不完整，拒绝恢复：${statsErrors.join("；")}`);
    }
  }
  const rawNotesCheck = JSON.parse(notesRawStr ?? "[]") as unknown;
  const noteRevisions = contentVersion >= 6 ? validateNoteRevisions(JSON.parse(files.get("note_revisions.json")!), rawNotesCheck) : undefined;
  if (noteRevisions && (!Number.isSafeInteger(stats.noteRevisions) || stats.noteRevisions !== noteRevisions.length)) statsErrors.push("笔记历史修订数量不匹配");
  const countOf = (raw: unknown) => (Array.isArray(raw) ? raw.length : null);
  const checks: Array<[string, number | undefined, number | null]> = [
    ["cards", stats.cards, countOf(JSON.parse(files.get("cards.json") ?? "[]"))],
    ["materials", stats.materials, countOf(JSON.parse(files.get("materials.json") ?? "[]"))],
    ["artifacts", stats.artifacts, countOf(JSON.parse(files.get("artifacts.json") ?? "[]"))],
    ["notes", stats.notes, countOf(rawNotesCheck)],
    ["knowledgeBases", stats.knowledgeBases, countOf(((JSON.parse(files.get("knowledge_bases.json") ?? "{}") as { knowledgeBases?: unknown[] }).knowledgeBases) ?? [])],
    ["media", stats.media, [...rawFiles.keys()].filter(isBackupMediaPath).length],
    ...(deletedRecords ? [
      ["deletedMaterials", stats.deletedMaterials, deletedRecords.materials.length] as [string, number | undefined, number | null],
      ["deletedCards", stats.deletedCards, deletedRecords.cards.length] as [string, number | undefined, number | null],
      ["deletedArtifacts", stats.deletedArtifacts, deletedRecords.artifacts.length] as [string, number | undefined, number | null],
    ] : []),
  ];
  for (const [label, declared, actual] of checks) {
    if (contentVersion >= 4 && (!Number.isSafeInteger(declared) || declared! < 0 || actual === null)) {
      statsErrors.push(`${label} 数量或数据结构无效`);
      continue;
    }
    if (declared !== undefined && actual !== null && declared !== actual) {
      statsErrors.push(`${label} 声称 ${declared} 条、包里实际 ${actual} 条`);
    }
  }
  if (statsErrors.length > 0) {
    throw new Error(`备份包计数对不上，拒绝恢复：${statsErrors.join("；")}`);
  }

  const cardsRaw = files.get("cards.json") ?? "[]";
  const rawCards = JSON.parse(cardsRaw) as unknown[];
  const cards = Array.isArray(rawCards) ? rawCards.map((c) => cardFromJson(c)) : [];

  const materialsRaw = files.get("materials.json") ?? "[]";
  const rawMaterials = JSON.parse(materialsRaw) as unknown[];
  const materials = Array.isArray(rawMaterials) ? (rawMaterials as RawMaterial[]) : [];
  const mail = rawMail === undefined ? undefined : validateMailSnapshot(rawMail, materials);
  validateDeletedMailBindings(mail, deletedRecords);
  if (mail && (stats.mailAccounts !== mail.accounts.length || stats.mailSyncStates !== mail.syncStates.length || stats.mailImports !== mail.imports.length || stats.mailRejected !== mail.rejected.length)) {
    throw new Error("邮箱备份快照数量不匹配，拒绝恢复");
  }

  const settingsRaw = files.get("settings.json");
  const settings = settingsRaw ? parseSettings(settingsRaw) : null;

  const artifactsRaw = files.get("artifacts.json") ?? "[]";
  const rawArtifacts = JSON.parse(artifactsRaw) as unknown[];
  const artifacts = Array.isArray(rawArtifacts) ? (rawArtifacts as Artifact[]) : [];

  const media = new Map<string, Uint8Array>();
  for (const [name, data] of rawFiles) {
    if (!isBackupMediaPath(name)) continue;
    media.set(name, data);
  }

  const notesRaw = files.get("notes.json") ?? "[]";
  const rawNotes = JSON.parse(notesRaw) as unknown[];
  const notes = Array.isArray(rawNotes) ? rawNotes.map(noteFromJson) : [];
  const kbsRaw = files.get("knowledge_bases.json") ?? "{}";
  const kbsParsed = JSON.parse(kbsRaw) as {
    knowledgeBases?: unknown[];
    membership?: Record<string, number>;
  };
  const knowledgeBases = (Array.isArray(kbsParsed.knowledgeBases) ? kbsParsed.knowledgeBases : []) as KnowledgeBase[];
  const kbMembership = kbsParsed.membership ?? {};

  return {
    manifest,
    cards,
    materials,
    settings,
    artifacts,
    media,
    notes,
    knowledgeBases,
    kbMembership,
    r4,
    noteRevisions,
    subscriptions,
    mail,
    reviewHistory,
    searchHistory,
    deletedRecords,
    snapshots,
    ocrCorrections,
    noteProperties,
    noteMeta,
    uncheckedMediaPaths: [...media.keys()].filter((name) => !/^sha256:[0-9a-f]{64}$/.test(manifest.checksums?.[name] ?? "")),
  };
}

/**
 * 去掉设置 JSON 里像凭据的键。
 */
export function stripSecrets(settingsJson: string): string {
  let parsed: unknown;
  try {
    parsed = JSON.parse(settingsJson) as unknown;
  } catch {
    return settingsJson;
  }
  if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) return settingsJson;
  const SECRET_KEY = /(api[-_]?key|apikey|token|secret|password|passwd|credential|auth)/i;
  const out: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(parsed as Record<string, unknown>)) {
    if (SECRET_KEY.test(key)) continue;
    out[key] = value;
  }
  return JSON.stringify(out);
}

/** 生成系统级备份包的字节（壳内写盘与浏览器下载共用）。 */
export function kfBackupBytes(
  materials: RawMaterial[],
  cards: KnowledgeCard[],
  settingsFile: SettingsFile,
  artifacts: Artifact[] = [],
  media: Map<string, Uint8Array> = new Map(),
  notes: Note[] = [],
  knowledgeBases: KnowledgeBase[] = [],
  kbMembership: Record<string, number> = {},
  r4: unknown = null,
  noteRevisions: NoteRevision[] | null = null,
  subscriptions: SubscriptionSnapshot | null = null,
  mail: MailSnapshot | null = null,
  reviewHistory: ReviewHistorySnapshot | null = null,
  searchHistory: string[] | null = null,
  deletedRecords: DeletedRecordsSnapshot | null = null,
  browserSearchHistory: string[] | null = null,
  snapshots: unknown[] | null = null,
  ocrCorrections: unknown[] | null = null,
  noteProperties: unknown | null = null,
  noteMeta: unknown | null = null
): Uint8Array {
  return createKfBackupArchive(materials, cards, settingsFile, artifacts, media, notes, knowledgeBases, kbMembership, r4, noteRevisions, subscriptions, mail, reviewHistory, searchHistory, deletedRecords, browserSearchHistory, snapshots, ocrCorrections, noteProperties, noteMeta);
}

/** 触发浏览器下载系统级备份包 */
export function downloadKfBackup(
  materials: RawMaterial[],
  cards: KnowledgeCard[],
  settingsFile: SettingsFile,
  artifacts: Artifact[] = [],
  media: Map<string, Uint8Array> = new Map(),
  notes: Note[] = [],
  knowledgeBases: KnowledgeBase[] = [],
  kbMembership: Record<string, number> = {},
  r4: unknown = null,
  noteRevisions: NoteRevision[] | null = null,
  subscriptions: SubscriptionSnapshot | null = null,
  mail: MailSnapshot | null = null,
  reviewHistory: ReviewHistorySnapshot | null = null,
  searchHistory: string[] | null = null,
  deletedRecords: DeletedRecordsSnapshot | null = null,
  browserSearchHistory: string[] | null = null,
  snapshots: unknown[] | null = null,
  ocrCorrections: unknown[] | null = null,
  noteProperties: unknown | null = null,
  noteMeta: unknown | null = null
): void {
  const bytes = kfBackupBytes(materials, cards, settingsFile, artifacts, media, notes, knowledgeBases, kbMembership, r4, noteRevisions, subscriptions, mail, reviewHistory, searchHistory, deletedRecords, browserSearchHistory, snapshots, ocrCorrections, noteProperties, noteMeta);
  const copy = new Uint8Array(bytes.length);
  copy.set(bytes);
  const blob = new Blob([copy.buffer], { type: "application/zip" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  const dateStr = new Date().toISOString().slice(0, 10);
  a.href = url;
  a.download = `knowflick-backup-${dateStr}.kfbackup`;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 2000);
}
