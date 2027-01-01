import type { Artifact, RawMaterial } from "./library";
import type { KnowledgeCard } from "../../domain/card";
import { invoke } from "../bridge/invoke";
import { NoteRestoreActionShell } from "./notes";
import { bytesToBase64 } from "../base64";

export interface DatabaseBackupSnapshot {
  materials: RawMaterial[];
  cards: KnowledgeCard[];
  notes: unknown[];
  noteRevisions: import("../../domain/note").NoteRevision[];
  subscriptions: import("../../domain/systemBackup").SubscriptionSnapshot | null;
  subscriptionsError: string | null;
  mail: import("../../domain/systemBackup").MailSnapshot | null;
  mailError: string | null;
  reviewHistory: import("../../domain/reviewHistory").ReviewHistorySnapshot | null;
  reviewHistoryError: string | null;
  knowledgeBases: import("../../domain/note").KnowledgeBase[];
  membership: Record<string, number>;
  artifacts: Artifact[];
  artifactsError: string | null;
  deletedRecords: import("../../domain/systemBackup").DeletedRecordsSnapshot | null;
  deletedRecordsError: string | null;
  /** 网页快照行（P1-2）；空表是 []，读失败是 null + 错误原因。 */
  snapshots: unknown[] | null;
  snapshotsError: string | null;
  /** 笔记属性定义与取值（P2-1，用户数据）。 */
  noteProperties: unknown | null;
  notePropertiesError: string | null;
  /** OCR 人工纠错行（P1-1.3）：用户亲手改的文字，重新识别不可能再生。 */
  ocrCorrections: unknown[] | null;
  ocrCorrectionsError: string | null;
  /** 标签/别名/视图/类型/核实记录（P2-3~P2-7）：用户亲手建的结构数据。 */
  noteMeta: unknown | null;
  noteMetaError: string | null;
  r4: unknown | null;
  r4Error: string | null;
}

export function backupCaptureDatabase(dir?: string): Promise<DatabaseBackupSnapshot> {
  return invoke("backup_capture_database", { dir: dir ?? null });
}

export function backupValidateR4(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_r4", { snapshot, dir: dir ?? null });
}

export function backupRestoreR4(snapshot: unknown, dir?: string): Promise<number> {
  return invoke("backup_restore_r4", { snapshot, dir: dir ?? null });
}

export function backupValidateSubscriptions(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_subscriptions", { snapshot, dir: dir ?? null });
}

export function backupRestoreSubscriptions(snapshot: unknown, dir?: string): Promise<number> {
  return invoke("backup_restore_subscriptions", { snapshot, dir: dir ?? null });
}

export function backupValidateMail(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_mail", { snapshot, dir: dir ?? null });
}

export function backupRestoreMail(snapshot: unknown, dir?: string): Promise<import("../../domain/systemBackup").MailRestoreCounts> {
  return invoke("backup_restore_mail", { snapshot, dir: dir ?? null });
}

export function backupValidateReviewHistory(snapshot: unknown, dir?: string): Promise<void> {
  return invoke("backup_validate_review_history", { snapshot, dir: dir ?? null });
}

export function backupRestoreReviewHistory(snapshot: unknown, dir?: string): Promise<import("../../domain/reviewHistory").ReviewRestoreCounts> {
  return invoke("backup_restore_review_history", { snapshot, dir: dir ?? null });
}

export function backupRestoreMaterial(binding: { protected: boolean; fingerprint: string | null }, material: RawMaterial, dir?: string): Promise<boolean> {
  return invoke("backup_restore_material", { ...binding, material, dir: dir ?? null });
}

export function backupRestoreCard(binding: { protected: boolean; fingerprint: string | null }, card: KnowledgeCard, dir?: string): Promise<boolean> {
  return invoke("backup_restore_card", { ...binding, card, dir: dir ?? null });
}

export function backupRestoreArtifact(artifact: Artifact, dir?: string): Promise<boolean> {
  return invoke("backup_restore_artifact", { artifact, dir: dir ?? null });
}

export function backupRestoreDeletedRecords(snapshot: import("../../domain/systemBackup").DeletedRecordsSnapshot, dir?: string): Promise<import("../../domain/systemBackup").DeletedRestoreCounts> {
  return invoke("backup_restore_deleted_records", { snapshot, dir: dir ?? null });
}

export function backupRestoreNote(binding: { protected: boolean; fingerprint: string | null }, note: import("../../domain/note").Note, dir?: string): Promise<NoteRestoreActionShell> {
  return invoke("backup_restore_note", { ...binding, note: { ...note, tagsJson: JSON.stringify(note.tags) }, dir: dir ?? null });
}

export function backupRestoreNoteHistory(binding: { protected: boolean; fingerprint: string | null }, note: import("../../domain/note").Note, history: import("../../domain/note").NoteRevision[], dir?: string): Promise<NoteRestoreActionShell> {
  return invoke("backup_restore_note_history", { ...binding, note: { ...note, tagsJson: JSON.stringify(note.tags) }, history, dir: dir ?? null });
}

export interface BackupCopyResult {
  fileName: string;
  sha256: string;
  bytes: number;
  sidecar: string;
  /** WebDAV 上传时由后端回报：内容是否口令加密。 */
  encrypted?: boolean;
  /** WebDAV 上传时由后端回报：**实际上传的包**的备份格式版本。 */
  version?: number;
}

/** R3：把打包好的备份字节写到用户指定目录（版本化文件名 + SHA-256 sidecar）。 */
export async function backupCopyToDirectory(targetDir: string, archiveBytes: Uint8Array): Promise<BackupCopyResult> {
  return invoke("backup_copy_to_directory", {
    targetDir,
    archiveB64: await bytesToBase64(archiveBytes),
  });
}

/** 加密备份的魔数：文件头是 KFENC + 版本 + 保留位。 */
export const E2EE_MAGIC = [0x4b, 0x46, 0x45, 0x4e, 0x43];

/** 判断一段字节是不是口令加密后的备份（而不是 zip 备份包）。 */
export function isEncryptedBackup(bytes: Uint8Array): boolean {
  return E2EE_MAGIC.every((value, index) => bytes[index] === value);
}

function toBase64(bytes: Uint8Array): string {
  let binary = "";
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary);
}

function fromBase64(text: string): Uint8Array {
  const binary = atob(text);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

/** 用口令解开加密备份；口令不对或数据损坏时由后端给出中文错误。 */
export async function e2eeDecryptBackup(passphrase: string, bytes: Uint8Array): Promise<Uint8Array> {
  const plain = await invoke<string>("e2ee_decrypt", { passphrase, blobB64: toBase64(bytes) });
  return fromBase64(plain);
}

export function backupRestoreSnapshots(snapshot: unknown, dir?: string): Promise<[number, number]> {
  return invoke("backup_restore_snapshots", { dir: dir ?? null, snapshot });
}

/** 恢复 OCR 人工纠错；Go 侧会在同一事务里重建该页 FTS。 */
export function backupRestoreProperties(snapshot: unknown, dir?: string): Promise<unknown> {
  return invoke("backup_restore_properties", { snapshot, dir: dir ?? null });
}

/** 恢复标签/别名/视图/类型/核实记录（v15）。 */
export function backupRestoreNoteMeta(snapshot: unknown, dir?: string): Promise<unknown> {
  return invoke("backup_restore_note_meta", { snapshot, dir: dir ?? null });
}

export function backupRestoreOcrCorrections(snapshot: unknown[], dir?: string): Promise<unknown> {
  return invoke("backup_restore_ocr_corrections", { dir: dir ?? null, snapshot });
}

export async function backupRestoreMedia(relative: string, data: Uint8Array, dir?: string): Promise<string> {
  return invoke("backup_restore_media", { dir: dir ?? null, relative, dataB64: await bytesToBase64(data) });
}
