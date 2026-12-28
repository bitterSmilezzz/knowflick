import type {
  MediaBlobInfo, MediaCleanupResult, MediaUsageReport, MeetingPackExport, RecordingUploadInfo,
} from "../../domain/media";
import { invoke } from "../bridge/invoke";
import { base64ToBytes, bytesToBase64 } from "../base64";
import type { RawMaterial } from "./library";

export interface MediaTranscodeInput {
  inputPath: string;
  outputPath: string;
  bitrateKbps?: number;
  sampleRate?: number;
  channels?: number;
}

export function triggerMediaTranscode(input: MediaTranscodeInput, dir?: string): Promise<string> {
  return invoke("trigger_media_transcode", {
    dir: dir ?? null,
    inputPath: input.inputPath,
    outputPath: input.outputPath,
    bitrateKbps: input.bitrateKbps ?? 0,
    sampleRate: input.sampleRate ?? 0,
    channels: input.channels ?? 0,
  });
}

export interface MeetingTranscribeInput {
  noteId: string;
  audioPath: string;
  sourceRef?: string;
  model?: string;
}

export function triggerMeetingTranscribe(input: MeetingTranscribeInput, dir?: string): Promise<string> {
  return invoke("trigger_meeting_transcribe", {
    dir: dir ?? null,
    noteId: input.noteId,
    audioPath: input.audioPath,
    sourceRef: input.sourceRef ?? "",
    model: input.model ?? "",
  });
}

export interface MeetingMinutesInput {
  noteId: string;
  noteTitle?: string;
  templateId: string;
  model?: string;
  sourceRef?: string;
  transcriptRev?: number;
}

export function triggerMeetingMinutes(input: MeetingMinutesInput, dir?: string): Promise<string> {
  return invoke("trigger_meeting_minutes", {
    dir: dir ?? null,
    noteId: input.noteId,
    noteTitle: input.noteTitle ?? "",
    templateId: input.templateId,
    model: input.model ?? "",
    sourceRef: input.sourceRef ?? "",
    transcriptRev: input.transcriptRev ?? 0,
  });
}

export interface TaskQueueJobInfo {
  id: string;
  kind: string;
  state: string;
  attempts: number;
  maxAttempts: number;
  lastError: string;
  progress: number;
  progressMessage: string;
  updatedAt: number;
  createdAt: number;
}

export interface TaskQueueSummaryInfo {
  counts: Record<string, number>;
  failures: TaskQueueJobInfo[];
  paused: string[];
}

/** 任务队列诊断视图：各状态计数 + 失败（dead）任务清单。 */
export function taskQueueSummary(dir?: string): Promise<TaskQueueSummaryInfo> {
  return invoke("task_queue_summary", { dir: dir ?? null });
}

/** 重新排队一条失败到上限的任务；返回是否真的发生了变化。 */
export function retryTask(id: string, dir?: string): Promise<boolean> {
  return invoke("task_retry", { dir: dir ?? null, id });
}

/** 暂停某类后台任务的领取（在跑的任务照常完成；队列里该类任务等恢复后再领）。 */
export function pauseTaskKind(kind: string, dir?: string): Promise<void> {
  return invoke("task_pause_kind", { dir: dir ?? null, kind });
}

/** 恢复某类后台任务的领取；返回是否真的发生了变化。 */
export function resumeTaskKind(kind: string, dir?: string): Promise<boolean> {
  return invoke("task_resume_kind", { dir: dir ?? null, kind });
}

/** 本地语音转写（official-speech-asr）。 */
export interface AsrModelStatus {
  model: string;
  installed: boolean;
  path: string | null;
  sizeBytes: number;
  expectedBytes: number;
}

export interface TranscriptionResult {
  text: string;
  audioMs: number;
  elapsedMs: number;
  model: string;
}

export function asrModelStatus(model: string): Promise<AsrModelStatus> {
  return invoke("asr_model_status", { model });
}

export function asrDownloadModel(model: string): Promise<AsrModelStatus> {
  return invoke("asr_download_model", { model });
}

export function asrTranscribe(path: string, model?: string): Promise<TranscriptionResult> {
  return invoke("asr_transcribe", { path, model: model ?? null });
}

/**
 * 保存一条笔记附件（录音 / 手写），返回库内相对路径。
 * 文件名由宿主生成，前端只决定类型与内容。
 *
 * 字节在 IPC 边界转 base64（见 ./base64）：数字数组会把 5 MB 录音放大成
 * ~18 MB 的 JSON，备份导出读全部附件时跟着库一起长。
 */
export async function saveMedia(kind: "audio" | "ink" | "image", mime: string, data: Uint8Array, dir?: string): Promise<string> {
  return invoke("save_media", { dir: dir ?? null, kind, mime, dataB64: await bytesToBase64(data) });
}

/**
 * 导入一份文档原件并登记它的定位分段（P1-3）。
 *
 * segments 是解析器给出的「第 n 页 / 第 n 张幻灯片 / 第 n 节」文本，宿主在**同一个事务**里
 * 写素材、原件与分段索引；空数组表示这份文档没有可信位置（例如缺少放映关系表的 PPTX）。
 */
export async function importDocument(
  fileName: string, title: string, text: string, data: Uint8Array, segments: unknown[] = []
): Promise<RawMaterial> {
  return invoke("import_document", {
    fileName, title, text, segments: JSON.stringify(segments), dataB64: await bytesToBase64(data),
  });
}

/** 附件索引命中（P1-3）：materialId + 附件相对路径 + 页 / 幻灯片序号。 */
export const OCR_ATTACHMENT_PARSER = "ocr";

export interface AttachmentHit {
  ownerKind?: "material" | "note";
  materialId: string;
  materialTitle: string;
  relativePath: string;
  positionKind: string;
  positionIndex: number;
  label: string;
  parser: string;
  snippet: string;
}

/** 网页快照（P1-2）：剪藏那一刻的正文，用户数据，随备份迁移。 */
export interface SnapshotInfo {
  materialId: string;
  capturedAt: number;
  contentHash: string;
  htmlPath: string;
  textPath: string;
  htmlBytes: number;
  textBytes: number;
}

/** 读回来的快照内容；Missing 表示行还在但正文文件没了，不能当空文件。 */
export interface SnapshotBody extends SnapshotInfo {
  html: string;
  text: string;
}

/** 设置 → 存储里的单条快照。 */
export interface SnapshotEntry {
  materialId: string;
  capturedAt: number;
  contentHash: string;
  bytes: number;
  missing: boolean;
}

/** 按来源分组的占用。 */
export interface SnapshotUsage {
  totalBytes: number;
  totalCount: number;
  materials: Array<{
    materialId: string;
    title: string;
    sourceUrl: string | null;
    materialGone: boolean;
    materialInTrash: boolean;
    bytes: number;
    snapshots: SnapshotEntry[];
  }>;
}

export interface SnapshotDeleteResult {
  materialId: string;
  capturedAt: number;
  found: boolean;
  freedBytes: number;
}

export function saveSnapshot(materialID: string, html: string, text: string): Promise<SnapshotInfo> {
  return invoke("snapshot_save", { materialID, html, text });
}

export function readSnapshot(materialID: string, capturedAt = 0): Promise<SnapshotBody> {
  return invoke("snapshot_read", { materialID, capturedAt });
}

export function deleteSnapshot(materialID: string, capturedAt: number): Promise<SnapshotDeleteResult> {
  return invoke("snapshot_delete", { materialID, capturedAt });
}

export function listSnapshots(): Promise<SnapshotUsage> {
  return invoke("snapshot_list", {});
}

/**
 * 快照正文文件的库内路径。
 *
 * 快照不属于任何素材或笔记的引用闭包，导出备份时不显式问一次就无从得知，
 * 结果是「行迁过去了、正文没迁」——恢复后读不回当时的文字。
 */
export function snapshotMediaPaths(): Promise<string[]> {
  return invoke("snapshot_media_paths", {});
}

/** 一页附件的识别状态（P1-1）。 */
export interface OCRStatusRow {
  relativePath: string;
  page: number;
  status: "queued" | "running" | "done" | "failed" | "cancelled";
  error: string;
  provider: string;
  confidence: number | null;
  text: string;
  correctedText: string;
  hasCorrection: boolean;
}

export function enqueueOCR(ownerKind: "material" | "note", ownerID: string, relativePath: string, page = 1): Promise<boolean> {
  return invoke("ocr_enqueue", { ownerKind, ownerID, relativePath, page });
}

/** 跑一批排队中的识别；引擎缺失时如实记为失败，返回计数。 */
export function runOCR(): Promise<{ done: number; failed: number }> {
  return invoke("ocr_run", {});
}

/** 取消一条内容下排队中与识别中的页（真正落库，不只是停住循环）。 */
export function cancelOCR(ownerKind: "material" | "note", ownerID: string): Promise<number> {
  return invoke("ocr_cancel", { ownerKind, ownerID });
}

/** 一次补识别入队的回执（页数，不是份数）。 */
export interface OCRBackfillCounts {
  queued: number;
  skipped: number;
  /** 读不出页数的附件数（PDF 损坏之类，与识别失败原因不同）。 */
  unreadable: number;
  /** 本机没有识别引擎而跳过的附件数（不是「文件坏」）。 */
  engineMissing: number;
  /** 入队本身失败的页数。 */
  enqueueFailed: number;
  /** 游标之后是否还有没扫过的页。 */
  hasMore: boolean;
  /** 续扫位置：原样传给下一次调用。 */
  cursor: string;
}

/**
 * 给库里已有的图片与 PDF 逐页补入识别队列。
 *
 * limit 是本次最多入队多少**页**；cursor 是上一批返回的续扫位置（空串等于从头开始）。
 */
export function enqueueOCRBackfill(limit: number, cursor = ""): Promise<OCRBackfillCounts> {
  return invoke("ocr_backfill", { limit, cursor });
}

/** 停掉全库排队中与识别中的页（补识别的「停止」；真正落库，不只是停住循环）。 */
export function cancelOCRAll(): Promise<number> {
  return invoke("ocr_cancel_all", {});
}

export function ocrStatus(ownerKind: "material" | "note", ownerID: string): Promise<OCRStatusRow[]> {
  return invoke("ocr_status", { ownerKind, ownerID });
}

export function saveOCRCorrection(ownerKind: "material" | "note", ownerID: string, relativePath: string, page: number, corrected: string): Promise<boolean> {
  return invoke("ocr_save_correction", { ownerKind, ownerID, relativePath, page, corrected });
}

/** 可重建索引的文档原件（P1-3.4）：needsRebuild 为真表示缺行、修订过期或解析器已换。 */
export interface AttachmentIndexTarget {
  materialId: string;
  title: string;
  relativePath: string;
  mime: string;
  parser: string;
  needsRebuild: boolean;
}

export function listAttachmentIndexTargets(): Promise<AttachmentIndexTarget[]> {
  return invoke("attachment_index_targets", {});
}

/** 按素材重写附件分段索引；返回写入段数（0 表示这份文档没有可索引文字）。 */
export function replaceAttachmentSegments(materialID: string, segments: unknown[]): Promise<number> {
  return invoke("attachment_replace_segments", { materialID, segments: JSON.stringify(segments) });
}

export function searchAttachmentTexts(query: string, limit = 20): Promise<AttachmentHit[]> {
  return invoke("attachment_search", { query, limit });
}

export async function readMedia(relative: string, dir?: string): Promise<Uint8Array> {
  const b64 = await invoke<string>("read_media", { dir: dir ?? null, relative });
  return base64ToBytes(b64);
}

export async function pickAudioFile(): Promise<string | null> {
  const { open } = await import("../bridge/dialog");
  const selected = await open({
    multiple: false,
    filters: [{ name: "音频", extensions: ["wav", "m4a", "mp3", "aiff", "aif", "caf", "flac"] }],
  });
  return typeof selected === "string" ? selected : null;
}

/** 选择一张图片（笔记内插入附件用）。与 `pickAudioFile` 同一套对话框封装。 */
export async function pickImageFile(): Promise<string | null> {
  const { open } = await import("../bridge/dialog");
  const selected = await open({
    multiple: false,
    filters: [{ name: "图片", extensions: ["png", "jpg", "jpeg", "webp", "gif", "heic"] }],
  });
  return typeof selected === "string" ? selected : null;
}

/** 本地语义向量（fastembed / multilingual-e5-small，384 维）。 */
export interface LocalEmbedStatus {
  model: string;
  dim: number;
  downloaded: boolean;
  cacheDir: string;
}

export function localEmbedStatus(): Promise<LocalEmbedStatus> {
  return invoke("local_embed_status");
}

export function localEmbedWarmUp(): Promise<LocalEmbedStatus> {
  return invoke("local_embed_warm_up");
}

export function localEmbed(texts: string[], isQuery = false): Promise<number[][]> {
  return invoke("local_embed", { texts, isQuery });
}

export type { MediaKindUsage, MediaUsageReport, MediaCleanupResult, MediaBlobInfo, MeetingPackExport, RecordingUploadInfo } from "../../domain/media";

export function exportMeetingPack(noteId: string, dir?: string): Promise<MeetingPackExport> {
  return invoke("meeting_pack_export", { dir: dir ?? null, noteId });
}

export function mediaStorageUsage(limitBytes = 0, dir?: string): Promise<MediaUsageReport> {
  return invoke("media_storage_usage", { dir: dir ?? null, limitBytes });
}

export function generateImageThumbnail(sourceSha: string, maxSide = 320, dir?: string): Promise<MediaBlobInfo> {
  return invoke("media_thumbnail_generate", { dir: dir ?? null, sourceSHA: sourceSha, maxSide });
}

export function cleanupDerivedMedia(dir?: string): Promise<MediaCleanupResult> {
  return invoke("media_derived_cleanup", { dir: dir ?? null });
}

export interface SelectionAssistInput {
  noteId?: string;
  noteTitle?: string;
  selection: string;
  mode?: string;
  context?: string;
  model?: string;
}

export function triggerSelectionAssist(input: SelectionAssistInput, dir?: string): Promise<string> {
  return invoke("trigger_selection_assist", { dir: dir ?? null, input });
}

export async function uploadRecordingChunk(uploadId: string, mimeType: string, index: number, data: Uint8Array, dir?: string): Promise<number> {
  return invoke("recording_chunk_upload", { dir: dir ?? null, uploadID: uploadId, mimeType, index, dataB64: await bytesToBase64(data) });
}

export function finalizeRecordingUpload(uploadId: string, mimeType: string, totalChunks: number, dir?: string): Promise<string> {
  return invoke("recording_upload_finalize", { dir: dir ?? null, uploadID: uploadId, mimeType, totalChunks });
}

export function listRecordingUploads(dir?: string): Promise<RecordingUploadInfo[]> {
  return invoke("recording_uploads_list", { dir: dir ?? null });
}

export function discardRecordingUpload(uploadId: string, dir?: string): Promise<void> {
  return invoke("recording_upload_discard", { dir: dir ?? null, uploadID: uploadId });
}
