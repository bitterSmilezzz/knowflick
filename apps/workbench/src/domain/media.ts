export interface MediaKindUsage {
  kind: string;
  count: number;
  bytes: number;
}

export interface MediaUsageReport {
  usedBytes: number;
  limitBytes: number;
  remainingBytes: number;
  exceeded: boolean;
  originalBytes: number;
  derivedBytes: number;
  reclaimableBytes: number;
  reclaimableCount: number;
  kinds: MediaKindUsage[];
}

export interface MediaCleanupResult {
  removed: number;
  freedBytes: number;
  removedKinds: string[];
}

export interface MediaBlobInfo {
  sha256: string;
  sizeBytes: number;
  mime: string;
  kind: string;
  refCount: number;
  createdAt: number;
  lastVerifiedAt: number;
}

export interface MeetingPackExport {
  fileName: string;
  dataBase64: string;
  minutes: number;
  transcripts: number;
  attachments: string[];
  skipped?: string[];
}

export interface SyncRunV2Result {
  pulled: { applied: number; skipped: number; conflicts: number; shards: string[]; batches: number };
  pushed: { uploaded: number; skipped: number; cursor: number; shards: string[]; batches: string[] };
  blobsPulled: { applied: number; skipped: number; downloadedChunks: number; totalBytes: number };
  blobsPushed: { blobs: number; uploadedChunks: number; skippedChunks: number; manifests: string[] };
  backfilled: number;
  plainShards: number;
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index++;
  }
  const digits = value >= 100 || index === 0 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[index]}`;
}

export function mediaUsagePercent(report: Pick<MediaUsageReport, "usedBytes" | "limitBytes">): number {
  if (!report.limitBytes || report.limitBytes <= 0) return 0;
  const percent = (report.usedBytes / report.limitBytes) * 100;
  return Math.max(0, Math.min(100, Math.round(percent)));
}

export function authorityKindLabel(kind: string): string {
  switch (kind) {
    case "audio": return "录音";
    case "image": return "图片";
    case "document": return "文档";
    case "ink": return "手写";
    case "thumbnail": return "缩略图";
    case "derived": return "派生件";
    default: return kind || "其它";
  }
}

export interface RecordingUploadInfo {
  uploadId: string;
  chunks: number;
  totalBytes: number;
  mime: string;
  updatedAt: number;
}
