import { cleanupDerivedMedia, discardRecordingUpload, exportMeetingPack, finalizeRecordingUpload, generateImageThumbnail, listFragments, listRecordingUploads, mediaStorageUsage, saveMedia, setFragmentStatus, triggerMediaTranscode, triggerMeetingMinutes, triggerMeetingTranscribe, triggerSelectionAssist, uploadRecordingChunk, writeFileBytes } from "../../../shell/store";
import type { MediaUsageReport } from "../../../shell/store";
import type { RecordingUploadInfo } from "../../../domain/media";
import { save as saveDialog } from "../../../shell/bridge/dialog";
import { formatBytes } from "../../../domain/media";
import type { FragmentKind, FragmentRecord, FragmentStatus } from "../../../domain/fragment";

export type { RecordingUploadInfo } from "../../../domain/media";

export async function startMeetingTranscribeAction(
  input: { noteId: string; audioPath: string; sourceRef?: string; model?: string }, dir?: string,
): Promise<string> {
  if (!input.noteId.trim() || !input.audioPath.trim()) throw new Error("转写需要会议笔记 ID 与音频路径");
  await triggerMeetingTranscribe({
    noteId: input.noteId.trim(), audioPath: input.audioPath.trim(),
    sourceRef: input.sourceRef?.trim() ?? "", model: input.model?.trim() ?? "",
  }, dir);
  return "转写任务已加入后台队列";
}

export async function startMeetingMinutesAction(
  input: { noteId: string; templateId: string; sourceRef?: string; model?: string }, dir?: string,
): Promise<string> {
  if (!input.noteId.trim()) throw new Error("生成纪要需要会议笔记 ID");
  await triggerMeetingMinutes({
    noteId: input.noteId.trim(), templateId: input.templateId,
    model: input.model?.trim() ?? "", sourceRef: input.sourceRef?.trim() ?? "",
  }, dir);
  return `纪要任务已加入后台队列（${input.templateId === "minutes.decisions_todos" ? "决策与待办" : input.templateId === "minutes.segment_digest" ? "逐段精要" : "结构化摘要"}）`;
}

export async function exportMeetingPackAction(
  noteId: string,
  dir?: string,
  deps: { save?: typeof saveDialog; write?: (dest: string, data: Uint8Array) => Promise<string> } = {},
): Promise<string> {
  if (!noteId.trim()) throw new Error("导出会议包需要会议笔记 ID");
  const pack = await exportMeetingPack(noteId.trim(), dir);
  const savePath = deps.save ?? saveDialog;
  const write = deps.write ?? writeFileBytes;
  const dest = await savePath({ defaultPath: pack.fileName, title: "保存会议笔记包", filters: [{ name: "会议笔记包", extensions: ["zip"] }] });
  if (!dest) return "已取消保存会议包";
  const bytes = Uint8Array.from(atob(pack.dataBase64), (char) => char.charCodeAt(0));
  await write(dest, bytes);
  return `已导出会议包：${pack.fileName}（纪要 ${pack.minutes}，转写 ${pack.transcripts}，附件 ${pack.attachments.length}，跳过 ${pack.skipped?.length ?? 0}）`;
}

export async function loadMediaUsage(limitBytes: number, dir?: string): Promise<MediaUsageReport> {
  return mediaStorageUsage(limitBytes, dir);
}

export async function cleanupDerivedMediaWithNotice(dir?: string): Promise<string> {
  const result = await cleanupDerivedMedia(dir);
  return `已清理 ${result.removed} 项派生媒体，释放 ${formatBytes(result.freedBytes)}`;
}

export async function generateImageThumbnailWithNotice(sha: string, maxSide: number, dir?: string): Promise<string> {
  if (!sha.trim()) throw new Error("请填写原图 SHA-256");
  const side = Number.isFinite(maxSide) && maxSide > 0 ? Math.round(maxSide) : 320;
  const blob = await generateImageThumbnail(sha.trim(), side, dir);
  return `已生成缩略图（${formatBytes(blob.sizeBytes)}）`;
}

export async function enqueueMediaTranscodeFromForm(
  input: { inputPath: string; outputPath: string; bitrateKbps: string; sampleRate: string; channels: string },
  dir?: string,
): Promise<string> {
  const inputPath = input.inputPath.trim();
  const outputPath = input.outputPath.trim();
  if (!inputPath) throw new Error("请填写待转码音频路径");
  if (!outputPath) throw new Error("请填写转码输出路径");
  const parsePositive = (value: string) => {
    const parsed = Number.parseInt(value, 10);
    return Number.isFinite(parsed) && parsed > 0 ? parsed : 0;
  };
  const jobId = await triggerMediaTranscode({
    inputPath, outputPath,
    bitrateKbps: parsePositive(input.bitrateKbps),
    sampleRate: parsePositive(input.sampleRate),
    channels: parsePositive(input.channels),
  }, dir);
  return `已加入转码任务（${jobId}）`;
}

export async function triggerSelectionAssistAction(
  input: { selection: string; noteId?: string; noteTitle?: string; mode?: string; model?: string }, dir?: string,
): Promise<string> {
  if (!input.selection.trim()) throw new Error("选区 AI 需要选中的文本");
  await triggerSelectionAssist({
    selection: input.selection.trim(), noteId: input.noteId?.trim() ?? "", noteTitle: input.noteTitle?.trim() ?? "",
    mode: input.mode?.trim() || "explain", model: input.model?.trim() ?? "",
  }, dir);
  return "选区 AI 任务已加入后台队列";
}

export async function saveRecordedAudio(data: Uint8Array, mime: string, dir?: string): Promise<string> {
  if (data.length === 0) throw new Error("录音内容为空，未保存");
  return saveMedia("audio", mime.trim() || "audio/webm", data, dir);
}

export async function uploadRecordingChunkAction(uploadId: string, mimeType: string, index: number, data: Uint8Array, dir?: string): Promise<number> {
  if (!uploadId) throw new Error("录音分片缺少上传标识");
  if (data.length === 0) throw new Error("录音分片内容为空");
  return uploadRecordingChunk(uploadId, mimeType || "audio/webm", index, data, dir);
}

export async function finalizeRecordingUploadAction(uploadId: string, mimeType: string, totalChunks: number, dir?: string): Promise<string> {
  if (!uploadId) throw new Error("录音缺少上传标识");
  if (!Number.isFinite(totalChunks) || totalChunks <= 0) throw new Error("录音分片数量无效");
  const path = await finalizeRecordingUpload(uploadId, mimeType || "audio/webm", Math.round(totalChunks), dir);
  if (!path) throw new Error("录音合并没有返回保存路径");
  return path;
}

export async function loadPendingRecordings(dir?: string): Promise<RecordingUploadInfo[]> {
  return listRecordingUploads(dir);
}

export async function resumeRecordingUploadAction(info: { uploadId: string; chunks: number; mime: string }, dir?: string): Promise<string> {
  const path = await finalizeRecordingUploadAction(info.uploadId, info.mime || "audio/webm", info.chunks, dir);
  return `已恢复录音：${path}`;
}

export async function discardRecordingUploadAction(uploadId: string, dir?: string): Promise<string> {
  await discardRecordingUpload(uploadId, dir);
  return "已丢弃未完成的录音上传";
}

export async function loadFragmentsAction(filter: { kind?: FragmentKind | ""; status?: FragmentStatus | "" } = {}, dir?: string): Promise<FragmentRecord[]> {
  return listFragments({ kind: filter.kind ?? "", status: filter.status ?? "", limit: 200 }, dir);
}

export async function setFragmentStatusAction(noteId: string, status: FragmentStatus, dir?: string): Promise<string> {
  if (!noteId) throw new Error("碎片缺少笔记标识");
  await setFragmentStatus(noteId, status, dir);
  return `碎片状态已更新：${status}`;
}

export async function batchSetFragmentStatusAction(noteIds: string[], status: FragmentStatus, dir?: string): Promise<string> {
  if (noteIds.length === 0) throw new Error("请先选择要处理的碎片");
  for (const noteId of noteIds) {
    await setFragmentStatus(noteId, status, dir);
  }
  return `已处理 ${noteIds.length} 个碎片：${status}`;
}
