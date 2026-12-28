import type { SyncRunV2Result } from "../../domain/media";
import { invoke } from "../bridge/invoke";
import { BackupCopyResult } from "./backup";

export function readWebdavCredential(dir?: string): Promise<string> {
  return invoke("read_webdav_credential", { dir: dir ?? null });
}

// —— 同步通道加密口令（P3-3）：与 WebDAV 凭据同一机制，独立凭据文件、不进 settings.json。
//
// 口令为空 = 未启用加密（引擎按明文兼容既有远端分片）。
export function readSyncPassphrase(dir?: string): Promise<string> {
  return invoke("sync_read_passphrase", { dir: dir ?? null });
}

export function writeSyncPassphrase(dir: string, value: string): Promise<void> {
  return invoke("sync_write_passphrase", { dir, value });
}

/**
 * 「远端就地加密」回执：把远端**已存在**的明文分片用密文同名覆盖一遍。
 *
 * 计数口径互斥且可相加（objects = shardObjects + notShards）：
 * 目录里除分片外还可能有备份包等别的东西，混在一起报会让文案失准。
 */
export interface SyncRepushReceipt {
  /** 远端列举到的对象总数（含非分片文件）。 */
  objects: number;
  /** 其中符合分片命名规则的对象数——「远端共 N 个分片」用它。 */
  shardObjects: number;
  /** 本次就地加密的分片数。 */
  sealed: number;
  /** 本来就是密文、跳过的分片数（重复执行安全）。 */
  alreadySealed: number;
  /** 不符合分片命名规则、原样没碰的对象数。 */
  notShards: number;
  failed: number;
  shards: string[];
}

export function syncRepushAll(
  baseURL: string,
  username: string,
  secret: string,
  dir?: string,
  // backend 与 syncRun **同形**（可选、默认空串，Go 侧空串即 WebDAV）：
  // 不能硬编码 "webdav"——S3 用户会拿 WebDAV 去请求 S3 地址。
  backend = "",
): Promise<SyncRepushReceipt> {
  return invoke("sync_repush_all", { backend, baseURL, username, secret, dir: dir ?? null });
}

/**
 * 把当前库备份单向复制到 WebDAV。
 *
 * passphrase 非空时由**后端**先口令加密再上传：备份字节不经过 WebView，
 * 上传对象名带 .enc，口令不落盘（丢了就解不开，界面必须如实说）。
 */
export async function webdavUploadBackup(
  baseUrl: string,
  username: string | null,
  password: string | null,
  passphrase: string | null,
  remember = false,
): Promise<BackupCopyResult> {
  return invoke("webdav_upload_backup", {
    baseUrl,
    username,
    password,
    remember,
    passphrase,
  });
}

export function readImportReport(dir?: string): Promise<string | null> {
  return invoke("read_import_report", { dir: dir ?? null });
}

export function saveImportReport(text: string, dir?: string): Promise<void> {
  return invoke("save_import_report", { dir: dir ?? null, text });
}

/** 同步设备（P3-4.1）。 */
export interface SyncDeviceInfo {
  id: string;
  name: string;
  lastSeenAt: number;
  lastCursor: string | null;
  revokedAt: number | null;
}

/** 同步冲突（P3-1.3）：两端副本都要给用户看，不能只给摘要。 */
export interface SyncConflictInfo {
  id: string;
  entityKind: string;
  entityId: string;
  localJson: string;
  remoteJson: string;
  localRev: number;
  remoteRev: number;
  detectedAt: number;
}

/** 一次同步的回执。 */
export interface SyncRunReceipt {
  pulled: { applied: number; skipped: number; conflicts: number; shards: string[] };
  pushed: { uploaded: number; skipped: number; cursor: number; shards: string[] };
  backfilled: number;
  /** 本次拉到的旧明文分片数（设置口令之前上传的）。 */
  plainShards: number;
}

/** 导入安卓「导出给桌面」的两份 JSON 的回执（P3-5.3 之前的回传路径）。 */
export interface AndroidImportReport {
  Created: number;
  Updated: number;
  Current: number;
  SkippedLocalNewer: number;
  SkippedDivergent: number;
  Failed: Array<{ ID: string; Error: string }> | null;
}

/**
 * 导入安卓导出的笔记。
 *
 * 走专用恢复写入而不是普通编辑：保留修订号与时间，本地更新时跳过、同修订分歧拒绝。
 * 回执分五类计数——跳过与失败要分开报，用户得知道是「已在本地」（安全）
 * 还是「有分歧没覆盖」（要人工处理）。
 */
export function importAndroidNotes(notesJSON: string, revisionsJSON: string, dir?: string): Promise<AndroidImportReport> {
  return invoke("import_android_notes", { notesJSON, revisionsJSON, dir: dir ?? null });
}

/** 跑一次同步：补状态 → 拉取 → 推送（顺序在服务层固定）。 */
export function syncRun(baseURL: string, username: string, secret: string, dir?: string, backend = ""): Promise<SyncRunReceipt> {
  return invoke("sync_run", { backend, baseURL, username, secret, dir: dir ?? null });
}

export function syncListDevices(dir?: string): Promise<SyncDeviceInfo[]> {
  return invoke("sync_list_devices", { dir: dir ?? null });
}

export function syncRevokeDevice(id: string, dir?: string): Promise<void> {
  return invoke("sync_revoke_device", { id, dir: dir ?? null });
}

export function syncListConflicts(dir?: string): Promise<SyncConflictInfo[]> {
  return invoke("sync_list_conflicts", { dir: dir ?? null });
}

/**
 * 被「采用远端」覆盖掉的本地历史（最新在前）。
 *
 * 只在库里可查：这些内容**不在备份包里**。给出口是为了让用户真能取回自己写过的东西，
 * 而不是只有一句「我们替你留着」。
 */
export function syncListDisplacedRevisions(dir: string, before: number, limit: number): Promise<Array<{ id: number; noteId: string; revision: number; title: string; bodyMd: string; savedAt: number }>> {
  return invoke("sync_list_displaced_revisions", { before, limit, dir });
}

/**
 * 处理一条冲突并**把结果写进本库**。
 *
 * 这是唯一入口：早先还有个只写 `resolved_at` 的 `sync_resolve_conflict`，
 * 它标完冲突就从列表里消失而内容一个字都不动——「采用远端」点完从不生效。
 * 那个入口连同命令表登记一起删掉了：留着只会让后续调用方又踩一遍。
 */
export function syncResolveConflictWithBody(id: string, resolution: "keep_local" | "keep_remote" | "merged", title: string, bodyMd: string, dir?: string): Promise<void> {
  return invoke("sync_resolve_conflict_with_body", { id, resolution, title, bodyMd, dir: dir ?? null });
}

/** 可回退的合并前快照（最新在前）。 */
export interface MergeSnapshotRestoreCounts {
  notes: number;
  materials: number;
  revisions: number;
}

export function syncListSnapshots(dir?: string): Promise<string[]> {
  return invoke("sync_list_snapshots", { dir: dir ?? null });
}

export function syncRestoreMergeSnapshot(snapshotPath: string, dir?: string): Promise<MergeSnapshotRestoreCounts> {
  return invoke("sync_restore_merge_snapshot", { snapshotPath, dir: dir ?? null });
}

export type { SyncRunV2Result } from "../../domain/media";

// ---------- 同步 v2 与媒体配额 / 会议包 / 权威候选（WP-03/06/07/08/09） ----------
export function runSyncV2(backend: string, baseURL: string, username: string, secret: string, dir?: string): Promise<SyncRunV2Result> {
  return invoke("sync_run_v2", { backend, baseURL, username, secret, dir: dir ?? null });
}
